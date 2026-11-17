import {type GridLine, isEmptyLine} from './lines'
import {parseMinor} from '@/rates/amount'
import {rateText} from '@/rates/rateText'
import type {Currency} from '@/api/gen/ledger'

// Тип операции "обмен валюты"
export const EXCHANGE_OPERATION = 'currency_exchange'
// Ключи строк формы обмена (отрицательные, чтобы не пересекаться с ключами строк сетки)
export const GIVE_KEY = -1
export const RECEIVE_KEY = -2

// Сторона обмена: счет, контрагент и положительная сумма в целых единицах валюты счета
export interface ExchangeSide {
  key: number
  account: string
  counterparty: string
  amount: string
}

export interface ExchangeForm {
  give: ExchangeSide
  receive: ExchangeSide
}

export const emptyExchange = (): ExchangeForm => ({
  give: {key: GIVE_KEY, account: '', counterparty: '', amount: ''},
  receive: {key: RECEIVE_KEY, account: '', counterparty: '', amount: ''},
})

const isEmptySide = (s: ExchangeSide): boolean => s.account.trim() === '' && s.counterparty.trim() === '' && s.amount.trim() === ''

/**
 * Строки сетки -> форма обмена: кредитовая строка - "отдаю", дебетовая - "получаю".
 * Пустые строки игнорируются; без непустых получается пустая форма. undefined - строки не подходят форме
 * (не две, одного знака или без суммы, в одной и той же валюте).
 */
export function linesToExchange(lines: readonly GridLine[], currencyOf: (line: GridLine) => string | undefined): ExchangeForm | undefined {
  const used = lines.filter((l) => !isEmptyLine(l))
  const form = emptyExchange()
  if (used.length === 0) return form
  if (used.length !== 2) return undefined
  const credit = used.filter((l) => l.credit.trim() !== '' && l.debit.trim() === '')
  const debit = used.filter((l) => l.debit.trim() !== '' && l.credit.trim() === '')
  if (credit.length !== 1 || debit.length !== 1) return undefined
  const [give, receive] = [credit[0]!, debit[0]!]
  const [c1, c2] = [currencyOf(give), currencyOf(receive)]
  if (c1 !== undefined && c1 === c2) return undefined
  form.give = {key: GIVE_KEY, account: give.account, counterparty: give.counterparty, amount: give.credit}
  form.receive = {key: RECEIVE_KEY, account: receive.account, counterparty: receive.counterparty, amount: receive.debit}
  return form
}

/** Форма обмена -> строки сетки (сначала "отдаю" как кредит, затем "получаю" как дебет); пустые стороны пропускаются. */
export function exchangeToLines(form: ExchangeForm, nextKey: () => number): GridLine[] {
  const lines: GridLine[] = []
  if (!isEmptySide(form.give)) lines.push({key: nextKey(), account: form.give.account, counterparty: form.give.counterparty, debit: '', credit: form.give.amount})
  if (!isEmptySide(form.receive)) lines.push({key: nextKey(), account: form.receive.account, counterparty: form.receive.counterparty, debit: form.receive.amount, credit: ''})
  return lines
}

/** Строки формы для отправки: отправляются в порядке give, receive (ключ строки - ключ стороны). */
export function exchangeSendLines(form: ExchangeForm): GridLine[] {
  return [
    {key: form.give.key, account: form.give.account, counterparty: form.give.counterparty, debit: '', credit: form.give.amount},
    {key: form.receive.key, account: form.receive.account, counterparty: form.receive.counterparty, debit: form.receive.amount, credit: ''},
  ]
}

// Сторона для текста курса: валюта и введенная сумма
export interface RatePart {
  currency: Currency | undefined
  amount: string
  digits: number
}

/** Предварительный текст курса "1 EUR = 1.10 USD" по введенным суммам; пусто, пока не заполнены обе стороны с разными валютами. */
export function exchangeRatePreview(give: RatePart, receive: RatePart, separator: string): string {
  if (!give.currency || !receive.currency || give.currency.id === receive.currency.id) return ''
  return rateText(
    {id: give.currency.id, amount: parseMinor(give.amount, give.digits, separator), denom: give.currency.denom},
    {id: receive.currency.id, amount: parseMinor(receive.amount, receive.digits, separator), denom: receive.currency.denom},
    separator,
  )
}
