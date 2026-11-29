import {computed, ref} from 'vue'
import type {Violation} from '@/api/gen/common'
import type {EnumItem} from '@/api/gen/enum'
import {enumService} from '@/api/rpc'
import {violationText} from '@/catalog/violationText'
import {useDialogs} from '@/dialogs/store'
import type {EnumCode} from './codes'
import {useEnums} from './store'

// Поля строки перечисления, которые можно править (имена полей API)
export type EnumField = 'label' | 'sort_order'

// Порядок хранится в int64: в поле только цифры, не длиннее 18 (допустимость значения проверяет backend)
export const SORT_ORDER_MAX_LENGTH = 18

/** Ограничение ввода порядка: только цифры, не длиннее SORT_ORDER_MAX_LENGTH. */
export const limitSortOrder = (text: string): string => text.replace(/\D/g, '').slice(0, SORT_ORDER_MAX_LENGTH)

// Строка окна: текущие значения полей и значения из БД (по ним видно, изменена ли строка)
export interface EnumRow {
  id: string
  label: string
  sortOrder: string
  saved: EnumItem
}

const FIELD_RE = /^items\[(\d+)]\.(label|sort_order)$/

const toRow = (item: EnumItem): EnumRow => ({id: item.id, label: item.label, sortOrder: item.sort_order, saved: item})
const isChanged = (r: EnumRow): boolean => r.label !== r.saved.label || r.sortOrder !== r.saved.sort_order

// Состояние окна правки перечисления: загрузка строк, правка названия и порядка, перестановка, сохранение
// изменённых строк и привязка нарушений backend к строкам; без привязки к компоненту
export function useEnumItemsForm(code: EnumCode) {
  const dialogs = useDialogs()
  const rows = ref<EnumRow[]>([])
  const selectedId = ref<string | null>(null)
  const loaded = ref(false)
  const busy = ref(false)
  const violations = ref<Violation[]>([])
  // id строк последнего запроса на сохранение: items[i] в нарушениях - это sentIds[i]
  const sentIds = ref<string[]>([])

  const dirty = computed(() => rows.value.some(isChanged))
  const selectedIndex = computed(() => rows.value.findIndex((r) => r.id === selectedId.value))

  function setItems(items: readonly EnumItem[]): void {
    rows.value = items.map(toRow)
    if (!rows.value.some((r) => r.id === selectedId.value)) selectedId.value = rows.value[0]?.id ?? null
  }

  async function load(): Promise<void> {
    try {
      const res = await enumService.listEnumItems({enum_code: code})
      setItems(res.items)
      violations.value = []
      loaded.value = true
    } catch (err) {
      dialogs.showError(err)
    }
  }

  const select = (id: string): void => {
    selectedId.value = id
  }

  // Переход на соседнюю строку (стрелки в таблице)
  function step(delta: number): void {
    const i = selectedIndex.value
    const next = rows.value[Math.max(0, Math.min(rows.value.length - 1, (i < 0 ? 0 : i + delta)))]
    if (next) selectedId.value = next.id
  }

  // Место нарушения: id строки и поле; нарушения без такого места - общие
  const locate = (v: Violation): { id: string; field: EnumField } | undefined => {
    const m = FIELD_RE.exec(v.field)
    const id = m ? sentIds.value[Number(m[1])] : undefined
    return id !== undefined && m ? {id, field: m[2] as EnumField} : undefined
  }

  function error(id: string, field: EnumField): string {
    const v = violations.value.find((x) => {
      const at = locate(x)
      return at?.id === id && at.field === field
    })
    return v ? violationText(v) : ''
  }

  // Правка поля снимает его ошибки
  function clearError(id: string, field: EnumField): void {
    violations.value = violations.value.filter((v) => {
      const at = locate(v)
      return !(at?.id === id && at.field === field)
    })
  }

  const generalErrors = computed(() => violations.value.filter((v) => !locate(v) || !rows.value.some((r) => r.id === locate(v)!.id)).map(violationText))

  function setLabel(row: EnumRow, value: string): void {
    row.label = value
    clearError(row.id, 'label')
  }

  function setSortOrder(row: EnumRow, value: string): void {
    row.sortOrder = limitSortOrder(value)
    clearError(row.id, 'sort_order')
  }

  // Перестановка текущей строки с соседней: строки обмениваются местами и значениями порядка
  function moveSelected(delta: -1 | 1): void {
    const i = selectedIndex.value
    const j = i + delta
    const a = rows.value[i]
    const b = rows.value[j]
    if (i < 0 || !a || !b) return
    ;[a.sortOrder, b.sortOrder] = [b.sortOrder, a.sortOrder]
    const next = [...rows.value]
    next[i] = b
    next[j] = a
    rows.value = next
    clearError(a.id, 'sort_order')
    clearError(b.id, 'sort_order')
  }

  // Сохраняет изменённые строки; true - сохранено (или нечего сохранять), false - нарушения показаны у строк либо показана ошибка
  async function submit(): Promise<boolean> {
    if (busy.value) return false
    const changed = rows.value.filter(isChanged)
    if (changed.length === 0) return true
    busy.value = true
    try {
      // Пустой порядок уходит как 0: недопустимое значение отклонит backend
      const items = changed.map((r) => ({id: r.id, label: r.label.trim(), sort_order: r.sortOrder || '0'}))
      sentIds.value = changed.map((r) => r.id)
      const res = await enumService.updateEnumItems({enum_code: code, items})
      violations.value = res.violations
      if (res.violations.length > 0) return false
      setItems(res.items)
      // Названия и порядок перечислений в остальных окнах берутся из кэша сеанса
      await useEnums().load()
      return true
    } catch (err) {
      dialogs.showError(err)
      return false
    } finally {
      busy.value = false
    }
  }

  return {rows, selectedId, selectedIndex, loaded, busy, dirty, load, select, step, setLabel, setSortOrder, moveSelected, submit, error, generalErrors}
}
