import type {PurchLine, PurchTable} from '@/api/gen/purch'
import {locationLabel} from '@/format/refs'
import {lineAccountText} from '@/batches/rows'
import {formatMoney, formatQuantity} from '@/format/scaled'

// Строка таблицы закупок: готовые к выводу тексты
export interface PurchRow {
  id: string
  dateTime: string
  analyticSet: string
  location: string
  // счет расчетов шапки
  account: string
  // сумма документа в валюте счета шапки
  amount: string
  posted: boolean
  note: string
}

export interface PurchLineRow {
  key: string
  // номенклатура, количество с единицей и сумма с валютой счета шапки
  item: string
  qty: string
  amount: string
}

export interface PurchRowFormat {
  decimalSeparator: string
  codeSeparator: string
  dateTime: (stamp: string) => string
}

const hasRef = (a: {id: string} | undefined): boolean => !!a && a.id !== '0'

/** Строки таблицы в порядке сервера (дата по убыванию). */
export function purchRows(tables: readonly PurchTable[], fmt: PurchRowFormat): PurchRow[] {
  return tables.map((t) => ({
    id: t.id,
    dateTime: fmt.dateTime(t.date_time),
    analyticSet: t.analytic_set && hasRef(t.analytic_set) ? lineAccountText(t.analytic_set.code, t.analytic_set.name, fmt.codeSeparator) : '',
    location: locationLabel(t.location),
    account: t.account && hasRef(t.account) ? lineAccountText(t.account.full_code, t.account.name, fmt.codeSeparator) : '',
    amount: formatMoney(t.amount_sum, t.currency, fmt.decimalSeparator),
    posted: t.posted,
    note: t.note,
  }))
}

function lineRow(t: PurchTable, l: PurchLine, fmt: PurchRowFormat): PurchLineRow {
  return {
    key: `l${t.id}-${l.id}`,
    item: l.item?.name ?? '',
    qty: l.item ? formatQuantity(l.qty, l.item.unit, fmt.decimalSeparator) : '',
    // сумма строки - в валюте счета шапки
    amount: formatMoney(l.amount, t.currency, fmt.decimalSeparator),
  }
}

/** Строки выбранного документа в порядке сервера. */
export function purchLineRows(t: PurchTable, fmt: PurchRowFormat): PurchLineRow[] {
  return t.lines.map((l) => lineRow(t, l, fmt))
}
