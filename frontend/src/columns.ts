import type {Directive} from 'vue'
import {ColumnWidths, SaveColumnWidths} from '../wailsjs/go/desktop/App'
import {t} from './i18n'

// Изменение ширины колонок таблиц перетаскиванием правой границы заголовка.
// Использование: <table v-col-widths="'имя-таблицы'"> и у каждой изменяемой колонки <th data-col="ключ">.
// Ширины хранятся в state.json (привязки ColumnWidths/SaveColumnWidths); без сохраненных ширин таблица
// остается с автоматической раскладкой. Двойной щелчок по границе возвращает колонку к автоширине.

const MIN_WIDTH = 48
const FIXED_CLASS = 'col-fixed'

// Ширины общие для всех таблиц с одним именем (например, по таблице на каждую проводку в журнале).
interface State {
  name: string
  widths: Record<string, number>
  tables: Set<HTMLTableElement>
  loaded?: Promise<void>
}

const byName = new Map<string, State>()
const states = new WeakMap<HTMLTableElement, State>()

function applyAll(st: State) {
  for (const t of st.tables) apply(t, st.widths)
}

function headers(table: HTMLTableElement): HTMLTableCellElement[] {
  return Array.from(table.querySelectorAll<HTMLTableCellElement>('thead th[data-col]'))
}

// apply переносит ширины на th (и на col из colgroup, если он есть) и включает фиксированную раскладку.
function apply(table: HTMLTableElement, widths: Record<string, number>) {
  const cols = table.querySelectorAll<HTMLTableColElement>('colgroup col')
  let any = false
  for (const th of Array.from(table.querySelectorAll<HTMLTableCellElement>('thead th'))) {
    const w = th.dataset.col ? widths[th.dataset.col] : 0
    const col = cols[th.cellIndex]
    if (w > 0) {
      th.style.width = w + 'px'
      if (col) col.style.width = w + 'px'
      any = true
    } else if (th.dataset.col) {
      th.style.width = ''
      if (col) col.style.width = ''
    }
  }
  table.classList.toggle(FIXED_CLASS, any)
  if (any) table.style.tableLayout = 'fixed'
  else if (!table.querySelector('colgroup')) table.style.tableLayout = ''
}

async function save(st: State) {
  try {
    await SaveColumnWidths(st.name, st.widths)
  } catch (e) {
    console.warn('save column widths', e)
  }
}

function addHandle(table: HTMLTableElement, th: HTMLTableCellElement, st: State) {
  if (th.querySelector(':scope > .col-handle')) return
  if (getComputedStyle(th).position === 'static') th.style.position = 'relative'
  const h = document.createElement('span')
  h.className = 'col-handle'
  h.title = t('table.resizeHint')
  h.addEventListener('click', e => e.stopPropagation())
  h.addEventListener('dblclick', e => {
    e.stopPropagation()
    e.preventDefault()
    delete st.widths[th.dataset.col!]
    applyAll(st)
    void save(st)
  })
  h.addEventListener('mousedown', e => {
    if (e.button !== 0) return
    e.stopPropagation()
    e.preventDefault()
    // Первый раз фиксируем текущие ширины всех колонок, чтобы остальные не «поплыли».
    if (!table.classList.contains(FIXED_CLASS)) {
      for (const c of headers(table)) st.widths[c.dataset.col!] = Math.round(c.getBoundingClientRect().width)
      applyAll(st)
    }
    const startX = e.clientX
    const startW = th.getBoundingClientRect().width
    const key = th.dataset.col!
    document.body.classList.add('col-resizing')
    const move = (ev: MouseEvent) => {
      st.widths[key] = Math.max(MIN_WIDTH, Math.round(startW + ev.clientX - startX))
      applyAll(st)
    }
    const up = (ev: MouseEvent) => {
      document.removeEventListener('mousemove', move)
      document.removeEventListener('mouseup', up, true)
      document.body.classList.remove('col-resizing')
      ev.stopPropagation()
      void save(st)
    }
    document.addEventListener('mousemove', move)
    document.addEventListener('mouseup', up, true)
  })
  th.appendChild(h)
}

function ensure(table: HTMLTableElement) {
  const st = states.get(table)
  if (!st) return
  for (const th of headers(table)) addHandle(table, th, st)
}

export const vColWidths: Directive<HTMLTableElement, string> = {
  async mounted(table, binding) {
    let st = byName.get(binding.value)
    if (!st) {
      st = {name: binding.value, widths: {}, tables: new Set()}
      const cur = st
      cur.loaded = ColumnWidths(cur.name).then(saved => {
        if (saved) Object.assign(cur.widths, saved)
      }).catch(e => console.warn('load column widths', e))
      byName.set(binding.value, st)
    }
    st.tables.add(table)
    states.set(table, st)
    ensure(table)
    await st.loaded
    apply(table, st.widths)
  },
  updated(table) {
    ensure(table)
  },
  unmounted(table) {
    states.get(table)?.tables.delete(table)
  },
}
