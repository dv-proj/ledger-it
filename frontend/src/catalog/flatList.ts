import {computed, ref, shallowRef} from 'vue'
import type {Violation} from '@/api/gen/common'
import {useDialogs} from '@/dialogs/store'
import {type MessageKey, t} from '@/i18n'
import {bumpRevision, reloadOnRevision, type RevKind} from './revisions'
import {violationText} from './violationText'

export interface FlatCatalogOptions<T> {
  idOf: (item: T) => string
  // Список с сервера в порядке ответа
  load: () => Promise<T[]>
  // Удаление: возвращает нарушения backend
  remove: (id: string) => Promise<Violation[]>
  // Справочник списка: удаление увеличивает его ревизию; смена ревизий (его и dependsOn) перечитывает список
  revision: RevKind
  // Справочники, данные которых видны в строках (например, единица и группа у номенклатуры)
  dependsOn?: readonly RevKind[]
  deleteTitle: MessageKey
  deleteErrorTitle: MessageKey
  // Текст подтверждения удаления
  deleteText: (item: T) => string
  // Строка подходит под текст фильтра (окно выбора); без функции фильтр не действует
  matches?: (item: T, text: string) => boolean
}

// Состояние окна плоского справочника (места хранения, единицы измерения): список, выбор, удаление
export function useFlatCatalog<T>(options: FlatCatalogOptions<T>) {
  const dialogs = useDialogs()
  const {idOf} = options

  const items = shallowRef<T[]>([])
  const selectedId = ref('')
  const loading = ref(false)
  const loaded = ref(false)
  let loadSeq = 0

  // Текст фильтра: непустой - показываются только подходящие строки
  const filterText = ref('')
  const rows = computed(() => {
    const {matches} = options
    return matches && filterText.value.trim() ? items.value.filter((item) => matches(item, filterText.value)) : items.value
  })
  const selected = computed(() => rows.value.find((item) => idOf(item) === selectedId.value))

  // При смене фильтра выбирается первая подходящая строка, если выбранная скрыта
  function selectFirstMatch(): void {
    if (rows.value.some((item) => idOf(item) === selectedId.value)) return
    selectedId.value = rows.value[0] ? idOf(rows.value[0]) : ''
  }

  // Загружает список; выбор сохраняется, если строка осталась, иначе выбирается первая; preferId - выбрать эту строку
  const reload = reloadOnRevision([options.revision, ...(options.dependsOn ?? [])], load)

  async function load(preferId?: string): Promise<void> {
    const seq = ++loadSeq
    loading.value = true
    try {
      const list = await options.load()
      if (seq !== loadSeq) return
      items.value = list
      loaded.value = true
      const want = preferId ?? selectedId.value
      selectedId.value = rows.value.some((item) => idOf(item) === want) ? want : rows.value[0] ? idOf(rows.value[0]) : ''
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  const select = (id: string): void => {
    selectedId.value = id
  }

  // Перемещение выбора по строкам; без выбора начинает с первой/последней
  function move(step: number): void {
    const list = rows.value
    if (list.length === 0) return
    const index = list.findIndex((item) => idOf(item) === selectedId.value)
    const next = index < 0 ? (step > 0 ? 0 : list.length - 1) : Math.min(Math.max(index + step, 0), list.length - 1)
    selectedId.value = idOf(list[next]!)
  }

  // Удаляет выбранную запись после подтверждения; затем выбирается следующая строка, а если ее нет - предыдущая.
  // Нарушения показываются сообщением, список перечитывается в любом случае
  async function removeSelected(): Promise<void> {
    const item = selected.value
    if (!item) return
    const index = rows.value.indexOf(item)
    const ok = await dialogs.askConfirm(t(options.deleteTitle), options.deleteText(item), t('dialog.delete'))
    if (!ok) return
    let violations: Violation[]
    try {
      violations = await options.remove(idOf(item))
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
    await reload(neighbour ? idOf(neighbour) : '')
  }

  return {items, rows, filterText, selectFirstMatch, selectedId, selected, loading, loaded, init: reload, reload, select, move, removeSelected}
}
