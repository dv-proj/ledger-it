import type {Directive} from 'vue'

// Навигация по сетке строк документа: Ctrl+↑ / Ctrl+↓ переводят фокус в тот же столбец предыдущей / следующей строки,
// Ctrl+Shift+↑ / Ctrl+Shift+↓ - в первое поле ввода предыдущей / следующей строки.
// Обработчик ставится на таблицу в фазе перехвата, поэтому вложенные компоненты (PickerSelect, поля дат, select) клавишу
// не получают. Открытые окна выбора закрываются сами, когда фокус уходит из поля.

// Элементы, которые могут получить фокус в ячейке
const FOCUSABLE = 'input, select, textarea, button, [tabindex]'

// Первый доступный для ввода элемент ячейки: без disabled, readonly, tabindex="-1" и скрытых полей
export function firstFocusable(cell: Element): HTMLElement | null {
  for (const el of cell.querySelectorAll<HTMLElement>(FOCUSABLE)) {
    if (el.getAttribute('tabindex') === '-1') continue
    if ((el as HTMLInputElement).disabled || el.hasAttribute('readonly')) continue
    if (el instanceof HTMLInputElement && el.type === 'hidden') continue
    return el
  }
  return null
}

// Элемент в том же столбце соседней строки (delta: -1 - выше, 1 - ниже) или null, если строки нет либо в ячейке нечего фокусировать.
// table - таблица сетки; ячейки вложенных таблиц не учитываются
export function gridTarget(table: Element, from: Element, delta: -1 | 1): HTMLElement | null {
  const cell = from.closest('td, th')
  if (!(cell instanceof HTMLTableCellElement) || cell.closest('table') !== table) return null
  const row = cell.parentElement
  if (!(row instanceof HTMLTableRowElement)) return null
  const next = delta < 0 ? row.previousElementSibling : row.nextElementSibling
  if (!(next instanceof HTMLTableRowElement)) return null
  const target = next.cells[cell.cellIndex]
  return target ? firstFocusable(target) : null
}

// Первое поле ввода соседней строки (delta: -1 - выше, 1 - ниже) или null, если строки нет либо в ней нечего фокусировать
export function rowStartTarget(table: Element, from: Element, delta: -1 | 1): HTMLElement | null {
  const cell = from.closest('td, th')
  if (!(cell instanceof HTMLTableCellElement) || cell.closest('table') !== table) return null
  const row = cell.parentElement
  if (!(row instanceof HTMLTableRowElement)) return null
  const next = delta < 0 ? row.previousElementSibling : row.nextElementSibling
  if (!(next instanceof HTMLTableRowElement)) return null
  for (const c of Array.from(next.cells)) {
    const el = firstFocusable(c)
    if (el) return el
  }
  return null
}

// Текстовые поля, содержимое которых выделяется при переходе (как при Tab)
const SELECTABLE = new Set(['text', 'search', 'tel', 'url', 'email', 'password', 'number', ''])

// Фокус на элемент; содержимое текстового поля выделяется, как при переходе по Tab
export function focusCell(el: HTMLElement): void {
  el.focus()
  if ((el instanceof HTMLInputElement && SELECTABLE.has(el.type)) || el instanceof HTMLTextAreaElement) el.select()
}

// Обработчик keydown таблицы: true, если клавиша обработана
export function onGridKeydown(table: Element, e: KeyboardEvent): boolean {
  if (!e.ctrlKey || e.altKey || e.metaKey) return false
  if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return false
  if (!(e.target instanceof Element) || e.target.closest('td, th')?.closest('table') !== table) return false
  // Клавиша не доходит до поля (смена значения, открытие списка) даже на краю сетки
  e.preventDefault()
  e.stopPropagation()
  const delta = e.key === 'ArrowUp' ? -1 : 1
  const target = e.shiftKey ? rowStartTarget(table, e.target, delta) : gridTarget(table, e.target, delta)
  if (target) focusCell(target)
  return true
}

const handlers = new WeakMap<HTMLElement, (e: KeyboardEvent) => void>()

// Директива v-grid-nav для <table> сетки строк
export const vGridNav: Directive<HTMLElement> = {
  mounted(el) {
    // Метка сетки строк: по ней находится строка с ошибкой (docform/violationReport)
    el.dataset.gridNav = ''
    const handler = (e: KeyboardEvent): void => void onGridKeydown(el, e)
    handlers.set(el, handler)
    el.addEventListener('keydown', handler, true)
  },
  unmounted(el) {
    const handler = handlers.get(el)
    if (handler) el.removeEventListener('keydown', handler, true)
    handlers.delete(el)
  },
}
