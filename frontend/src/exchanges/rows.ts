import type {Exchange, ExchangeAccount} from '@/api/gen/exchange'
import {lineAccountText} from '@/batches/rows'
import {formatMoney} from '@/format/scaled'

// Строка таблицы обменов: готовые к выводу тексты
export interface ExchangeRow {
  id: string
  dateTime: string
  counterparty: string
  fromAccount: string
  fromAmount: string
  toAccount: string
  toAmount: string
  note: string
  posted: boolean
}

export interface ExchangeRowFormat {
  decimalSeparator: string
  codeSeparator: string
  dateTime: (stamp: string) => string
}

// Полный код счета (разделитель БД) и название
const accountText = (a: ExchangeAccount | undefined, codeSeparator: string): string => (a ? lineAccountText(a.full_code, a.name, codeSeparator) : '')

/** Строки таблицы в порядке сервера (дата по убыванию). */
export function exchangeRows(exchanges: readonly Exchange[], fmt: ExchangeRowFormat): ExchangeRow[] {
  return exchanges.map((e) => ({
    id: e.id,
    dateTime: fmt.dateTime(e.date_time),
    counterparty: e.counterparty && e.counterparty.id !== '0' ? lineAccountText(e.counterparty.full_code, e.counterparty.name, fmt.codeSeparator) : '',
    fromAccount: accountText(e.from_account, fmt.codeSeparator),
    fromAmount: formatMoney(e.from_amount, e.from_account?.currency, fmt.decimalSeparator),
    toAccount: accountText(e.to_account, fmt.codeSeparator),
    toAmount: formatMoney(e.to_amount, e.to_account?.currency, fmt.decimalSeparator),
    note: e.note,
    posted: e.posted,
  }))
}
