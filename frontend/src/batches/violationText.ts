import type {Violation} from '@/api/gen/ledger'
import {translate} from '@/i18n'
import {fractionDigits, formatMinor} from '@/rates/amount'

export const RATE_CONFLICT_KEY = 'error.batch_rate_conflict'
export const SINGLE_CURRENCY_KEY = 'error.batch_single_currency'

// Контекст форматирования параметров нарушений
export interface ViolationContext {
  language: string
  decimalSeparator: string
  // denom валюты по коду; undefined - валюта неизвестна
  denomOf: (currencyId: string) => number | undefined
  dateTime: (stamp: string) => string
}

const formatAmount = (value: string | undefined, denom: number | undefined, separator: string): string | undefined =>
  value !== undefined && denom !== undefined ? formatMinor(value, fractionDigits(denom), separator) || value : value

// Параметры с суммами в минимальных единицах и моментом переводятся в читаемый вид
function prepare(v: Violation, ctx: ViolationContext): Record<string, string> {
  const p = {...v.params}
  const sep = ctx.decimalSeparator
  if (v.key === 'error.batch_unbalanced') {
    p.sum = formatAmount(p.sum, p.denom !== undefined ? Number(p.denom) : ctx.denomOf(p.currency_id ?? ''), sep) ?? ''
  } else if (v.key === SINGLE_CURRENCY_KEY) {
    // список валют приходит через запятую: приводится к единому виду "A, B"
    p.currencies = (p.currencies ?? '').split(',').map((c) => c.trim()).filter(Boolean).join(', ')
  } else if (v.key === RATE_CONFLICT_KEY) {
    const fromDenom = ctx.denomOf(p.from ?? '')
    const toDenom = ctx.denomOf(p.to ?? '')
    for (const name of ['existing_from_amount', 'new_from_amount']) p[name] = formatAmount(p[name], fromDenom, sep) ?? ''
    for (const name of ['existing_to_amount', 'new_to_amount']) p[name] = formatAmount(p[name], toDenom, sep) ?? ''
    if (p.date_time) p.date_time = ctx.dateTime(p.date_time) || p.date_time
  }
  return p
}

/** Текст нарушения на языке интерфейса; при отсутствии перевода - сообщение backend. */
export function violationText(v: Violation, ctx: ViolationContext): string {
  const text = translate(ctx.language, v.key, prepare(v, ctx))
  return text === v.key ? v.message : text
}
