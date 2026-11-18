import {computed, ref, shallowRef} from 'vue'
import type {Violation} from '@/api/gen/ledger'
import {useDialogs} from '@/dialogs/store'
import {type MessageKey, t} from '@/i18n'
import {violationText} from './violationText'

export interface FlatCatalogOptions<T> {
  idOf: (item: T) => string
  // Список с сервера в порядке ответа
  load: () => Promise<T[]>
  // Удаление: возвращает нарушения backend
  remove: (id: string) => Promise<Violation[]>
  deleteTitle: MessageKey
  deleteErrorTitle: MessageKey
  // Текст подтверждения удаления
  deleteText: (item: T) => string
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

  const selected = computed(() => items.value.find((item) => idOf(item) === selectedId.value))

  // Загружает список; выбор сохраняется, если строка осталась, иначе выбирается первая; preferId - выбрать эту строку
  async function reload(preferId?: string): Promise<void> {
    const seq = ++loadSeq
    loading.value = true
    try {
      const list = await options.load()
      if (seq !== loadSeq) return
      items.value = list
      loaded.value = true
      const want = preferId ?? selectedId.value
      selectedId.value = list.some((item) => idOf(item) === want) ? want : list[0] ? idOf(list[0]) : ''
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
    if (items.value.length === 0) return
    const index = items.value.findIndex((item) => idOf(item) === selectedId.value)
    const next = index < 0 ? (step > 0 ? 0 : items.value.length - 1) : Math.min(Math.max(index + step, 0), items.value.length - 1)
    selectedId.value = idOf(items.value[next]!)
  }

  // Удаляет выбранную запись после подтверждения; затем выбирается следующая строка, а если ее нет - предыдущая.
  // Нарушения показываются сообщением, список перечитывается в любом случае
  async function removeSelected(): Promise<void> {
    const item = selected.value
    if (!item) return
    const index = items.value.indexOf(item)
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
    const neighbour = items.value[index + 1] ?? items.value[index - 1]
    await reload(neighbour ? idOf(neighbour) : '')
  }

  return {items, selectedId, selected, loading, loaded, init: reload, reload, select, move, removeSelected}
}
