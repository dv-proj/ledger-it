import {computed, ref} from 'vue'
import type {Violation} from '@/api/gen/common'
import type {Counterparty} from '@/api/gen/counterparty'
import {counterpartyService} from '@/api/rpc'
import {bumpRevision, reloadOnRevision} from '@/catalog/revisions'
import {filterNodes, parentOf, visibleNodes} from '@/accounts/tree'
import {textMatches} from '@/catalog/filter'
import {useDialogs} from '@/dialogs/store'
import {t, translate, useI18n} from '@/i18n'
import {useCounterpartyCollapse} from './collapse'

// Состояние окна контрагентов: дерево с сервера, выбор, развертывание/свертывание, удаление
export function useCounterpartyList() {
  const dialogs = useDialogs()
  const {language} = useI18n()
  const {collapsed, isCollapsed, setCollapsed, toggle} = useCounterpartyCollapse()

  const items = ref<Counterparty[]>([])
  const selectedId = ref('')
  const loading = ref(false)
  const loaded = ref(false)
  let loadSeq = 0

  // Текст фильтра: непустой - показываются подходящие контрагенты и их предки, свертывание не действует
  const filterText = ref('')
  const matches = (c: Counterparty): boolean => textMatches(filterText.value, c.code, c.full_code, c.name)
  const rows = computed(() => (filterText.value.trim() ? filterNodes(items.value, matches) : visibleNodes(items.value, collapsed.value)))

  // При смене фильтра выбирается первый подходящий контрагент, если выбранный скрыт или сам не подходит
  function selectFirstMatch(): void {
    const sel = rows.value.find((c) => c.id === selectedId.value)
    if (sel && matches(sel)) return
    selectedId.value = rows.value.find(matches)?.id ?? ''
  }
  const selected = computed(() => rows.value.find((c) => c.id === selectedId.value))

  // Перезагрузка сохраняет выбор (если узел остался видимым) и свертывание;
  // preferId - выбрать этот узел и развернуть цепочку его родителей
  const reload = reloadOnRevision('counterparties', load)

  async function load(preferId?: string): Promise<void> {
    const seq = ++loadSeq
    loading.value = true
    try {
      const resp = await counterpartyService.listCounterparties({})
      if (seq !== loadSeq) return
      items.value = resp.counterparties
      loaded.value = true
      const preferred = preferId === undefined ? undefined : resp.counterparties.find((c) => c.id === preferId)
      if (preferred) {
        for (let p = parentOf(resp.counterparties, preferred); p; p = parentOf(resp.counterparties, p)) setCollapsed(p.id, false)
        selectedId.value = preferred.id
      } else if (preferId !== undefined) {
        selectedId.value = ''
      }
      if (!rows.value.some((c) => c.id === selectedId.value)) selectedId.value = rows.value[0]?.id ?? ''
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  const select = (id: string): void => {
    selectedId.value = id
  }

  const violationText = (v: Violation): string => {
    const text = translate(language.value, v.key, v.params)
    return text === v.key ? v.message : text
  }

  // Удаляет выбранного контрагента после подтверждения; затем выбирается следующая строка, а если ее нет - предыдущая.
  // Нарушения (есть потомки или проводки) показываются сообщением; список перечитывается в любом случае
  async function removeSelected(): Promise<void> {
    const item = selected.value
    if (!item) return
    const index = rows.value.findIndex((c) => c.id === item.id)
    const label = [item.full_code || item.code, item.name].filter(Boolean).join(' ')
    const ok = await dialogs.askConfirm(t('dialog.counterparty_delete.title'), t('dialog.counterparty_delete.text', {counterparty: label}), t('dialog.delete'))
    if (!ok) return
    let violations: Violation[]
    try {
      violations = (await counterpartyService.deleteCounterparty({id: item.id})).violations
    } catch (err) {
      dialogs.showError(err)
      return
    }
    if (violations.length > 0) {
      dialogs.showMessage(t('dialog.counterparty_delete.error_title'), violations.map(violationText).join('\n'))
      await reload()
      return
    }
    bumpRevision('counterparties')
    const neighbour = rows.value[index + 1] ?? rows.value[index - 1]
    await reload(neighbour?.id ?? '')
  }

  function move(delta: number): void {
    if (rows.value.length === 0) return
    const index = rows.value.findIndex((c) => c.id === selectedId.value)
    const next = index < 0 ? (delta > 0 ? 0 : rows.value.length - 1) : Math.min(Math.max(index + delta, 0), rows.value.length - 1)
    selectedId.value = rows.value[next]!.id
  }

  function toggleSelected(): void {
    const c = selected.value
    if (c?.has_children) toggle(c.id)
  }

  // Влево: свернуть развернутый узел, иначе перейти к родителю
  function collapseOrParent(): void {
    const c = selected.value
    if (!c) return
    if (c.has_children && !isCollapsed(c.id)) {
      setCollapsed(c.id, true)
      return
    }
    const parent = parentOf(items.value, c)
    if (parent) selectedId.value = parent.id
  }

  // Вправо: развернуть свернутый узел
  function expand(): void {
    const c = selected.value
    if (c?.has_children) setCollapsed(c.id, false)
  }

  // Возвращает true, если клавиша обработана (Enter открывает редактор - это делает компонент)
  function onKey(key: string): boolean {
    switch (key) {
      case 'ArrowDown': move(1); return true
      case 'ArrowUp': move(-1); return true
      case 'ArrowLeft': collapseOrParent(); return true
      case 'ArrowRight': expand(); return true
      case ' ': toggleSelected(); return true
      default: return false
    }
  }

  return {items, rows, filterText, selectFirstMatch, selectedId, selected, loading, loaded, isCollapsed, toggle, select, init: reload, reload, removeSelected, onKey}
}
