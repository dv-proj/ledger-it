import {computed, type Ref, ref} from 'vue'
import type {Violation} from '@/api/gen/common'
import type {AnalyticValue} from '@/api/gen/analytic'
import {analyticService} from '@/api/rpc'
import {createCollapse} from '@/accounts/collapse'
import {filterNodes, parentOf, visibleNodes} from '@/accounts/tree'
import {textMatches} from '@/catalog/filter'
import {bumpRevision, reloadOnRevision} from '@/catalog/revisions'
import {violationText} from '@/catalog/violationText'
import {useDialogs} from '@/dialogs/store'
import {t} from '@/i18n'
import {useShell} from '@/shell/store'
import {valueCode, valueLabel} from './options'

// Свернутые значения аналитик (id уникальны среди всех аналитик): до закрытия приложения
export const useAnalyticValueCollapse = createCollapse()

// Состояние окна значений аналитики: дерево значений выбранной аналитики, выбор, развертывание/свертывание, удаление.
// analyticId - аналитика, значения которой показываются ('' - не выбрана, список пуст)
export function useAnalyticValueList(analyticId: Readonly<Ref<string>>) {
  const dialogs = useDialogs()
  const shell = useShell()
  const {collapsed, isCollapsed, setCollapsed, toggle} = useAnalyticValueCollapse()

  const items = ref<AnalyticValue[]>([])
  const selectedId = ref('')
  const loading = ref(false)
  const loaded = ref(false)
  let loadSeq = 0

  // Текст фильтра: непустой - показываются подходящие значения и их предки, свертывание не действует
  const filterText = ref('')
  const matches = (v: AnalyticValue): boolean => textMatches(filterText.value, v.code, valueCode(v, shell.codeSeparator.value), v.name)
  const rows = computed(() => (filterText.value.trim() ? filterNodes(items.value, matches) : visibleNodes(items.value, collapsed.value)))
  const selected = computed(() => rows.value.find((v) => v.id === selectedId.value))

  function selectFirstMatch(): void {
    const sel = rows.value.find((v) => v.id === selectedId.value)
    if (sel && matches(sel)) return
    selectedId.value = rows.value.find(matches)?.id ?? ''
  }

  // preferId - выбрать это значение и развернуть цепочку его родителей
  const reload = reloadOnRevision(['analytics', 'analyticValues'], load)

  async function load(preferId?: string): Promise<void> {
    const seq = ++loadSeq
    const id = analyticId.value
    if (id === '' || id === '0') {
      items.value = []
      selectedId.value = ''
      loaded.value = true
      return
    }
    loading.value = true
    try {
      const values = (await analyticService.listAnalyticValues({analytic_id: id})).values
      if (seq !== loadSeq) return
      items.value = values
      loaded.value = true
      const preferred = preferId === undefined ? undefined : values.find((v) => v.id === preferId)
      if (preferred) {
        for (let p = parentOf(values, preferred); p; p = parentOf(values, p)) setCollapsed(p.id, false)
        selectedId.value = preferred.id
      } else if (preferId !== undefined) {
        selectedId.value = ''
      }
      if (!rows.value.some((v) => v.id === selectedId.value)) selectedId.value = rows.value[0]?.id ?? ''
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  const select = (id: string): void => {
    selectedId.value = id
  }

  // Удаляет выбранное значение после подтверждения (вместе с наборами, в которые оно входит)
  async function removeSelected(): Promise<void> {
    const item = selected.value
    if (!item) return
    const index = rows.value.findIndex((v) => v.id === item.id)
    const ok = await dialogs.askConfirm(t('dialog.analytic_value_delete.title'), t('dialog.analytic_value_delete.text', {value: valueLabel(item, shell.codeSeparator.value)}), t('dialog.delete'))
    if (!ok) return
    let violations: Violation[]
    try {
      violations = (await analyticService.deleteAnalyticValue({id: item.id})).violations
    } catch (err) {
      dialogs.showError(err)
      return
    }
    if (violations.length > 0) {
      dialogs.showMessage(t('dialog.analytic_value_delete.error_title'), violations.map(violationText).join('\n'))
      await reload()
      return
    }
    bumpRevision('analyticValues')
    const neighbour = rows.value[index + 1] ?? rows.value[index - 1]
    await reload(neighbour?.id ?? '')
  }

  function move(delta: number): void {
    if (rows.value.length === 0) return
    const index = rows.value.findIndex((v) => v.id === selectedId.value)
    const next = index < 0 ? (delta > 0 ? 0 : rows.value.length - 1) : Math.min(Math.max(index + delta, 0), rows.value.length - 1)
    selectedId.value = rows.value[next]!.id
  }

  // Влево: свернуть развернутый узел, иначе перейти к родителю
  function collapseOrParent(): void {
    const v = selected.value
    if (!v) return
    if (v.has_children && !isCollapsed(v.id)) {
      setCollapsed(v.id, true)
      return
    }
    const parent = parentOf(items.value, v)
    if (parent) selectedId.value = parent.id
  }

  // Возвращает true, если клавиша обработана (Enter обрабатывает компонент)
  function onKey(key: string): boolean {
    const v = selected.value
    switch (key) {
      case 'ArrowDown': move(1); return true
      case 'ArrowUp': move(-1); return true
      case 'ArrowLeft': collapseOrParent(); return true
      case 'ArrowRight': if (v?.has_children) setCollapsed(v.id, false); return true
      case ' ': if (v?.has_children) toggle(v.id); return true
      default: return false
    }
  }

  return {items, rows, filterText, selectFirstMatch, selectedId, selected, loading, loaded, isCollapsed, toggle, select, reload, removeSelected, onKey}
}
