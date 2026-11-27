import type {AccountMovement} from '@/api/gen/account_movement'
import {lineAccountText} from '@/batches/rows'
import {formatMoney} from '@/format/scaled'

// Строка таблицы документов «Движение по счету»: готовые к выводу тексты (суммы - с разделением разрядов)
export interface MovementRow {
  id: string
  dateTime: string
  account: string
  currency: string
  income: string
  expense: string
  saldo: string
  posted: boolean
  note: string
}

export interface MovementRowFormat {
  decimalSeparator: string
  codeSeparator: string
  dateTime: (stamp: string) => string
}

/** Строки таблицы в порядке сервера (дата по убыванию); нулевые приход и расход не показываются. */
export function movementRows(docs: readonly AccountMovement[], fmt: MovementRowFormat): MovementRow[] {
  const money = (raw: string, d: AccountMovement): string => (/[1-9]/.test(raw) ? formatMoney(raw, d.currency, fmt.decimalSeparator) : '')
  return docs.map((d) => ({
    id: d.id,
    dateTime: fmt.dateTime(d.date_time),
    account: d.account && d.account.id !== '0' ? lineAccountText(d.account.full_code, d.account.name, fmt.codeSeparator) : '',
    currency: d.currency?.id ?? '',
    income: money(d.income_sum, d),
    expense: money(d.expense_sum, d),
    saldo: formatMoney(d.saldo, d.currency, fmt.decimalSeparator),
    posted: d.posted,
    note: d.note,
  }))
}
