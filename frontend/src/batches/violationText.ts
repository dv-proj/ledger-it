import type {Violation} from '@/api/gen/common'
import {displayParams} from '@/docform/violations'
import {translate} from '@/i18n'
import {fractionDigits, formatMinor} from '@/rates/amount'

// Контекст форматирования параметров нарушений
export interface ViolationContext {
  language: string
  decimalSeparator: string
  // denom валюты по коду; undefined - валюта неизвестна
  denomOf: (currencyId: string) => number | undefined
  dateTime: (stamp: string) => string
  // Разделитель кодов БД (для полных кодов счетов в параметрах); не задан - коды показываются как пришли
  codeSeparator?: string
}

const formatAmount = (value: string | undefined, denom: number | undefined, separator: string): string | undefined =>
  value !== undefined && denom !== undefined ? formatMinor(value, fractionDigits(denom), separator, true) || value : value

// Параметры с суммами в минимальных единицах и моментом переводятся в читаемый вид
function prepare(v: Violation, ctx: ViolationContext): Record<string, string> {
  const p = ctx.codeSeparator === undefined ? {...v.params} : displayParams(v.params, ctx.codeSeparator)
  const sep = ctx.decimalSeparator
  if (v.key === 'error.batch_unbalanced') {
    p.sum = formatAmount(p.sum, p.denom !== undefined ? Number(p.denom) : ctx.denomOf(p.currency_id ?? ''), sep) ?? ''
  } else if (v.key === 'error.batch_max_currencies') {
    // список валют приходит через запятую: приводится к единому виду "A, B"
    p.currencies = (p.currencies ?? '').split(',').map((c) => c.trim()).filter(Boolean).join(', ')
  }
  return p
}

/** Текст нарушения на языке интерфейса; при отсутствии перевода - сообщение backend. */
export function violationText(v: Violation, ctx: ViolationContext): string {
  const text = translate(ctx.language, v.key, prepare(v, ctx))
  return text === v.key ? v.message : text
}
