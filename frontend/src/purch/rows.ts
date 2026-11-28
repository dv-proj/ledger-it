import type {PurchLine, PurchTable} from '@/api/gen/purch'
import {locationLabel} from '@/format/refs'
import {lineAccountText} from '@/batches/rows'
import {formatMoney, formatQuantity} from '@/format/scaled'

// Строка таблицы закупок: готовые к выводу тексты
export interface PurchRow {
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

// Строка дерева: закупка (разворачивается в свои строки) или строка закупки
export interface PurchTableRow extends PurchRow {
  kind: 'purch'
  key: string
  expandable: boolean
  collapsed: boolean
}

export interface PurchLineRow {
  kind: 'line'
  key: string
  // id закупки, которой принадлежит строка
  id: string
  // номенклатура, количество с единицей, счет и сумма с валютой счета строки
  item: string
  qty: string
  account: string
  amount: string
}

export type PurchTreeRow = PurchTableRow | PurchLineRow

export interface PurchRowFormat {
  decimalSeparator: string
  codeSeparator: string
  dateTime: (stamp: string) => string
}

export const purchKey = (id: string): string => `p${id}`

const hasRef = (a: {id: string} | undefined): boolean => !!a && a.id !== '0'

/** Строки таблицы в порядке сервера (дата по убыванию). */
export function purchRows(tables: readonly PurchTable[], fmt: PurchRowFormat): PurchRow[] {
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

function lineRow(t: PurchTable, l: PurchLine, fmt: PurchRowFormat): PurchLineRow {
  return {
    kind: 'line', key: `l${t.id}-${l.id}`, id: t.id,
    item: l.item?.name ?? '',
    qty: l.item ? formatQuantity(l.qty, l.item.unit, fmt.decimalSeparator) : '',
    account: l.account && hasRef(l.account) ? lineAccountText(l.account.full_code, l.account.name, fmt.codeSeparator) : '',
    // сумма строки - в валюте счета шапки
    amount: formatMoney(l.amount, t.currency, fmt.decimalSeparator),
  }
}

/** Дерево строк: закупка, затем ее строки (если закупка не свернута). Порядок сервера сохраняется. */
export function purchTreeRows(tables: readonly PurchTable[], collapsed: ReadonlySet<string>, fmt: PurchRowFormat): PurchTreeRow[] {
  const heads = purchRows(tables, fmt)
  const rows: PurchTreeRow[] = []
  tables.forEach((t, i) => {
    const isCollapsed = collapsed.has(t.id)
    rows.push({...heads[i]!, kind: 'purch', key: purchKey(t.id), expandable: t.lines.length > 0, collapsed: isCollapsed})
    if (!isCollapsed) for (const l of t.lines) rows.push(lineRow(t, l, fmt))
  })
  return rows
}
