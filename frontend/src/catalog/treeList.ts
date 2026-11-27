import {computed, ref, shallowRef} from 'vue'
import type {Violation} from '@/api/gen/common'
import {filterNodes, parentOf, type TreeNode, visibleNodes} from '@/accounts/tree'
import {useDialogs} from '@/dialogs/store'
import {type MessageKey, t} from '@/i18n'
import {bumpRevision, reloadOnRevision, type RevKind} from './revisions'
import {violationText} from './violationText'

// Узел дерева справочника в порядке сервера (родитель раньше потомков)
export interface CatalogNode extends TreeNode {
  has_children: boolean
}

export interface TreeCatalogOptions<T extends CatalogNode> {
  load: () => Promise<T[]>
  // Удаление: возвращает нарушения backend
  remove: (id: string) => Promise<Violation[]>
  // Состояние свертывания (createCollapse)
  collapse: {
    collapsed: { value: ReadonlySet<string> }
    isCollapsed: (id: string) => boolean
    setCollapsed: (id: string, value: boolean) => void
    toggle: (id: string) => void
  }
  // Справочник списка: удаление увеличивает его ревизию; смена ревизий (его и dependsOn) перечитывает список
  revision: RevKind
  // Справочники, данные которых видны в строках (например, единица и группа у номенклатуры)
  dependsOn?: readonly RevKind[]
  deleteTitle: MessageKey
  deleteErrorTitle: MessageKey
  deleteText: (node: T) => string
  // Узел подходит под текст фильтра (окно выбора); без функции фильтр не действует
  matches?: (node: T, text: string) => boolean
}

// Состояние окна дерева-справочника: дерево с сервера, выбор, развертывание/свертывание, удаление
export function useTreeCatalog<T extends CatalogNode>(options: TreeCatalogOptions<T>) {
  const dialogs = useDialogs()
  const {collapsed, isCollapsed, setCollapsed, toggle} = options.collapse

  const items = shallowRef<T[]>([])
  const selectedId = ref('')
  const loading = ref(false)
  const loaded = ref(false)
  let loadSeq = 0

  // Текст фильтра: непустой - показываются подходящие узлы и их предки, свертывание не действует
  const filterText = ref('')
  const rows = computed(() => {
    const {matches} = options
    return matches && filterText.value.trim()
      ? filterNodes(items.value, (n) => matches(n, filterText.value))
      : visibleNodes(items.value, collapsed.value)
  })

  // При смене фильтра выбирается первый подходящий узел, если выбранный скрыт или сам не подходит
  function selectFirstMatch(): void {
    const match = (n: T): boolean => !options.matches || !filterText.value.trim() || options.matches(n, filterText.value)
    const sel = rows.value.find((n) => n.id === selectedId.value)
    if (sel && match(sel)) return
    selectedId.value = rows.value.find(match)?.id ?? ''
  }
  const selected = computed(() => rows.value.find((n) => n.id === selectedId.value))

  // Перезагрузка сохраняет выбор (если узел остался видимым) и свертывание;
  // preferId - выбрать этот узел и развернуть цепочку его родителей
  const reload = reloadOnRevision([options.revision, ...(options.dependsOn ?? [])], load)

  async function load(preferId?: string): Promise<void> {
    const seq = ++loadSeq
    loading.value = true
    try {
      const list = await options.load()
      if (seq !== loadSeq) return
      items.value = list
      loaded.value = true
      const preferred = preferId === undefined ? undefined : list.find((n) => n.id === preferId)
      if (preferred) {
        for (let p = parentOf(list, preferred); p; p = parentOf(list, p)) setCollapsed(p.id, false)
        selectedId.value = preferred.id
      } else if (preferId !== undefined) {
        selectedId.value = ''
      }
      if (!rows.value.some((n) => n.id === selectedId.value)) selectedId.value = rows.value[0]?.id ?? ''
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  const select = (id: string): void => {
    selectedId.value = id
  }

  // Удаляет выбранный узел после подтверждения; затем выбирается следующая строка, а если ее нет - предыдущая.
  // Нарушения (есть потомки или записи) показываются сообщением; список перечитывается в любом случае
  async function removeSelected(): Promise<void> {
    const node = selected.value
    if (!node) return
    const index = rows.value.findIndex((n) => n.id === node.id)
    const ok = await dialogs.askConfirm(t(options.deleteTitle), options.deleteText(node), t('dialog.delete'))
    if (!ok) return
    let violations: Violation[]
    try {
      violations = await options.remove(node.id)
    } catch (err) {
      dialogs.showError(err)
      return
    }
    if (violations.length > 0) {
      dialogs.showMessage(t(options.deleteErrorTitle), violations.map(violationText).join('\n'))
      await reload()
      return
    }
    bumpRevision(options.revision)
    const neighbour = rows.value[index + 1] ?? rows.value[index - 1]
    await reload(neighbour?.id ?? '')
  }

  function move(delta: number): void {
    if (rows.value.length === 0) return
    const index = rows.value.findIndex((n) => n.id === selectedId.value)
    const next = index < 0 ? (delta > 0 ? 0 : rows.value.length - 1) : Math.min(Math.max(index + delta, 0), rows.value.length - 1)
    selectedId.value = rows.value[next]!.id
  }

  // Влево: свернуть развернутый узел, иначе перейти к родителю
  function collapseOrParent(): void {
    const n = selected.value
    if (!n) return
    if (n.has_children && !isCollapsed(n.id)) {
      setCollapsed(n.id, true)
      return
    }
    const parent = parentOf(items.value, n)
    if (parent) selectedId.value = parent.id
  }

  // Возвращает true, если клавиша обработана (Enter открывает редактор - это делает компонент)
  function onKey(key: string): boolean {
    switch (key) {
      case 'ArrowDown': move(1); return true
      case 'ArrowUp': move(-1); return true
      case 'ArrowLeft': collapseOrParent(); return true
      case 'ArrowRight': if (selected.value?.has_children) setCollapsed(selected.value.id, false); return true
      case ' ': if (selected.value?.has_children) toggle(selected.value.id); return true
      default: return false
    }
  }

  return {items, rows, filterText, selectFirstMatch, selectedId, selected, loading, loaded, isCollapsed, toggle, select, init: reload, reload, removeSelected, onKey}
}
