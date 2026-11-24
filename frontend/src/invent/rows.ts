import type {InventJournal, InventLine} from '@/api/gen/invent'
import {lineAccountText} from '@/batches/rows'
import {formatMoney, formatQuantity} from '@/format/scaled'

// Строка таблицы журналов: готовые к выводу тексты
export interface InventRow {
  id: string
  dateTime: string
  operation: string
  counterparty: string
  location: string
  account: string
  amount: string
  posted: boolean
}

// Строка дерева: журнал (разворачивается в свои строки) или строка журнала
export interface InventJournalRow extends InventRow {
  kind: 'journal'
  key: string
  expandable: boolean
  collapsed: boolean
}

export interface InventLineRow {
  kind: 'line'
  key: string
  // id журнала, которому принадлежит строка
  id: string
  // номенклатура, количество с единицей, счет и сумма с валютой счета строки
  item: string
  qty: string
  account: string
  amount: string
}

export type InventTreeRow = InventJournalRow | InventLineRow

export interface InventRowFormat {
  decimalSeparator: string
  codeSeparator: string
  dateTime: (stamp: string) => string
}

export const journalKey = (id: string): string => `j${id}`

/** Строки таблицы в порядке сервера (дата по убыванию). Сумма - в валюте счета шапки. */
export function inventRows(journals: readonly InventJournal[], fmt: InventRowFormat): InventRow[] {
  return journals.map((j) => ({
    id: j.id,
    dateTime: fmt.dateTime(j.date_time),
    operation: j.operation?.label ?? '',
    counterparty: j.counterparty && j.counterparty.id !== '0' ? lineAccountText(j.counterparty.full_code, j.counterparty.name, fmt.codeSeparator) : '',
    location: j.location && j.location.id !== '0' ? j.location.code : '',
    account: j.header_account && j.header_account.id !== '0' ? lineAccountText(j.header_account.full_code, j.header_account.name, fmt.codeSeparator) : '',
    amount: formatMoney(j.amount_sum, j.header_currency, fmt.decimalSeparator),
    posted: j.posted,
  }))
}

function lineRow(j: InventJournal, l: InventLine, fmt: InventRowFormat): InventLineRow {
  return {
    kind: 'line', key: `l${j.id}-${l.id}`, id: j.id,
    item: l.item?.name ?? '',
    qty: l.item ? formatQuantity(l.qty, l.item.unit, fmt.decimalSeparator) : '',
    account: l.account && l.account.id !== '0' ? lineAccountText(l.account.full_code, l.account.name, fmt.codeSeparator) : '',
    amount: formatMoney(l.amount, l.currency, fmt.decimalSeparator),
  }
}

/** Дерево строк: журнал, затем его строки (если журнал не свернут). Порядок сервера сохраняется. */
export function inventTreeRows(journals: readonly InventJournal[], collapsed: ReadonlySet<string>, fmt: InventRowFormat): InventTreeRow[] {
  const heads = inventRows(journals, fmt)
  const rows: InventTreeRow[] = []
  journals.forEach((j, i) => {
    const isCollapsed = collapsed.has(j.id)
    rows.push({...heads[i]!, kind: 'journal', key: journalKey(j.id), expandable: j.lines.length > 0, collapsed: isCollapsed})
    if (!isCollapsed) for (const l of j.lines) rows.push(lineRow(j, l, fmt))
  })
  return rows
}
