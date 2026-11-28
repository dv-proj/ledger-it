import type {SalesLine, SalesTable} from '@/api/gen/sales'
import {locationLabel} from '@/format/refs'
import {lineAccountText} from '@/batches/rows'
import {formatMoney, formatQuantity} from '@/format/scaled'

// Строка таблицы продаж: готовые к выводу тексты
export interface SalesRow {
  id: string
  dateTime: string
  counterparty: string
  location: string
  // счет расчетов шапки
  account: string
  // сумма документа в валюте счета шапки
  amount: string
  posted: boolean
  note: string
}

// Строка дерева: продажа (разворачивается в свои строки) или строка продажи
export interface SalesTableRow extends SalesRow {
  kind: 'sales'
  key: string
  expandable: boolean
  collapsed: boolean
}

export interface SalesLineRow {
  kind: 'line'
  key: string
  // id продажи, которой принадлежит строка
  id: string
  // номенклатура, количество с единицей, счет и сумма с валютой счета строки
  item: string
  qty: string
  account: string
  amount: string
}

export type SalesTreeRow = SalesTableRow | SalesLineRow

export interface SalesRowFormat {
  decimalSeparator: string
  codeSeparator: string
  dateTime: (stamp: string) => string
}

export const salesKey = (id: string): string => `p${id}`

const hasRef = (a: {id: string} | undefined): boolean => !!a && a.id !== '0'

/** Строки таблицы в порядке сервера (дата по убыванию). */
export function salesRows(tables: readonly SalesTable[], fmt: SalesRowFormat): SalesRow[] {
  return tables.map((t) => ({
    id: t.id,
    dateTime: fmt.dateTime(t.date_time),
    counterparty: t.counterparty && hasRef(t.counterparty) ? lineAccountText(t.counterparty.full_code, t.counterparty.name, fmt.codeSeparator) : '',
    location: locationLabel(t.location),
    account: t.account && hasRef(t.account) ? lineAccountText(t.account.full_code, t.account.name, fmt.codeSeparator) : '',
    amount: formatMoney(t.amount_sum, t.currency, fmt.decimalSeparator),
    posted: t.posted,
    note: t.note,
  }))
}

function lineRow(t: SalesTable, l: SalesLine, fmt: SalesRowFormat): SalesLineRow {
  return {
    kind: 'line', key: `l${t.id}-${l.id}`, id: t.id,
    item: l.item?.name ?? '',
    qty: l.item ? formatQuantity(l.qty, l.item.unit, fmt.decimalSeparator) : '',
    account: l.account && hasRef(l.account) ? lineAccountText(l.account.full_code, l.account.name, fmt.codeSeparator) : '',
    // выручка строки - в валюте счета шапки
    amount: formatMoney(l.amount, t.currency, fmt.decimalSeparator),
  }
}

/** Дерево строк: продажа, затем ее строки (если продажа не свернута). Порядок сервера сохраняется. */
export function salesTreeRows(tables: readonly SalesTable[], collapsed: ReadonlySet<string>, fmt: SalesRowFormat): SalesTreeRow[] {
  const heads = salesRows(tables, fmt)
  const rows: SalesTreeRow[] = []
  tables.forEach((t, i) => {
    const isCollapsed = collapsed.has(t.id)
    rows.push({...heads[i]!, kind: 'sales', key: salesKey(t.id), expandable: t.lines.length > 0, collapsed: isCollapsed})
    if (!isCollapsed) for (const l of t.lines) rows.push(lineRow(t, l, fmt))
  })
  return rows
}
