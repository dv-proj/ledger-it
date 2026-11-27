// Текст курса вида "1 USD = 11950.75 UZS": за единицу берётся более дорогая валюта.

import {groupDigits} from './amount'

export interface RateSide {
  id: string
  // Сумма в минимальных единицах (строка, int64)
  amount: string
  denom: number
}

const PRECISION = 6
const SCALE = 10n ** BigInt(PRECISION)

// Отношение num/den, округлённое до PRECISION знаков, без хвостовых нулей; целая часть с разделителем групп разрядов
function formatRatio(num: bigint, den: bigint, separator: string): string {
  const scaled = (2n * num * SCALE + den) / (2n * den)
  const whole = groupDigits((scaled / SCALE).toString())
  const fraction = (scaled % SCALE).toString().padStart(PRECISION, '0').replace(/0+$/, '')
  return fraction ? `${whole}${separator || '.'}${fraction}` : whole
}

const isPositive = (amount: string): boolean => /^\d+$/.test(amount) && BigInt(amount) > 0n

/**
 * Курс "1 X = Y Z": в целых единицах считается, сколько to приходится на 1 from.
 * Если оно не меньше 1, за единицу берётся from, иначе to - так число справа не меньше 1.
 * Пустая строка, если хотя бы одна сумма не положительна.
 */
export function rateText(from: RateSide, to: RateSide, separator: string): string {
  if (!isPositive(from.amount) || !isPositive(to.amount)) return ''
  // to_whole / from_whole = (to.amount * from.denom) / (from.amount * to.denom)
  const toPerFrom = BigInt(to.amount) * BigInt(from.denom)
  const fromPerTo = BigInt(from.amount) * BigInt(to.denom)
  return toPerFrom >= fromPerTo
    ? `1 ${from.id} = ${formatRatio(toPerFrom, fromPerTo, separator)} ${to.id}`
    : `1 ${to.id} = ${formatRatio(fromPerTo, toPerFrom, separator)} ${from.id}`
}
