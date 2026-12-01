import type {Currency} from '@/api/gen/common'
import type {PeriodClose, PeriodCloseLine, PeriodCloseTotal} from '@/api/gen/period_close'
import {lineAccountText} from '@/batches/rows'
import {formatScaled} from '@/format/scaled'
import {apiDate, apiDateText} from '@/contract/dates'
import {formatDate} from '@/format/datetime'

// Форматы вывода: разделители и формат даты БД
export interface PeriodCloseFormat {
  decimalSeparator: string
  codeSeparator: string
  dateFormat: string
}

/** Сумма в минимальных единицах с кодом валюты: «1 234,50 USD». */
export function amountWithCode(raw: string, currency: Currency | undefined, separator: string): string {
  const text = formatScaled(raw, currency?.denom ?? 1, separator, true)
  return text !== '' && currency?.id ? `${text} ${currency.id}` : text
}

// Итоги по валютам для ячеек таблицы: по строке на валюту
export interface TotalsText {
  income: string[]
  expense: string[]
  result: string[]
}

export function totalsText(totals: readonly PeriodCloseTotal[], separator: string): TotalsText {
  const of = (pick: (x: PeriodCloseTotal) => string): string[] => totals.map((x) => amountWithCode(pick(x), x.currency, separator))
  return {income: of((x) => x.income), expense: of((x) => x.expense), result: of((x) => x.result)}
}

// Строка списка закрытий: готовые к выводу тексты
export interface PeriodCloseRow extends TotalsText {
  id: string
  date: string
  note: string
  batchId: string
}

/** Строки списка в порядке сервера (по убыванию даты). */
export function periodCloseRows(items: readonly PeriodClose[], fmt: PeriodCloseFormat): PeriodCloseRow[] {
  return items.map((x) => ({
    id: x.id, date: apiDateText(x.close_date, fmt.dateFormat), note: x.note, batchId: x.ledger_batch_id === '0' ? '' : x.ledger_batch_id,
    ...totalsText(x.totals, fmt.decimalSeparator),
  }))
}

// Строка предпросмотра проводок: дебет - положительная сумма, кредит - отрицательная
export interface PreviewLineRow {
  key: number
  account: string
  analyticSet: string
  debit: string
  credit: string
}

// newMark - пометка счета, который будет создан закрытием (у него id 0, код и имя - будущие)
export function previewLineRows(lines: readonly PeriodCloseLine[], newMark: string, fmt: PeriodCloseFormat): PreviewLineRow[] {
  return lines.map((l, key) => {
    const negative = l.amount.startsWith('-')
    const amount = amountWithCode(negative ? l.amount.slice(1) : l.amount, l.currency, fmt.decimalSeparator)
    return {
      key,
      account: l.account && l.new_account ? `${lineAccountText(l.account.full_code, l.account.name, fmt.codeSeparator)} ${newMark}`
        : l.account && l.account.id !== '0' ? lineAccountText(l.account.full_code, l.account.name, fmt.codeSeparator) : '',
      analyticSet: l.analytic_set && l.analytic_set.id !== '0' ? lineAccountText(l.analytic_set.code, l.analytic_set.name, fmt.codeSeparator) : '',
      debit: negative ? '' : amount,
      credit: negative ? amount : '',
    }
  })
}

/**
 * Период закрытия id для отчетов (тексты дат в формате БД): со дня после предыдущего закрытия (раньше по дате) по
 * дату этого закрытия; первое закрытие - без начала. undefined - закрытия нет в списке.
 */
export function closePeriodRange(items: readonly PeriodClose[], id: string, dateFormat: string): {dateFrom: string; dateTo: string} | undefined {
  const close = items.find((x) => x.id === id)
  if (!close) return undefined
  const prev = items.reduce<PeriodClose | undefined>((best, x) =>
    (Number(x.close_date) < Number(close.close_date) && (!best || Number(x.close_date) > Number(best.close_date)) ? x : best), undefined)
  const prevDate = prev ? apiDate(prev.close_date) : undefined
  if (prevDate) prevDate.setDate(prevDate.getDate() + 1)
  return {dateFrom: prevDate ? formatDate(prevDate, dateFormat) : '', dateTo: apiDateText(close.close_date, dateFormat)}
}
