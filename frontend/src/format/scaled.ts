import {formatMinor, limitAmountInput, parseMinor} from '@/rates/amount'

// Целое значение в минимальных единицах (строка int64) -> текст в целых единицах: количество по denom единицы, сумма по denom валюты.
// Арифметика только на BigInt, без чисел с плавающей точкой.

/** Число знаков дроби по denom: 1 -> 0, 100 -> 2, 1000 -> 3 (для не-степеней десяти - число цифр denom - 1, например 60 -> 2). */
export const scaledDigits = (denom: number): number => (denom > 1 ? String(Math.trunc(denom) - 1).length : 0)

/** Значение в минимальных единицах -> десятичный текст с разделителем БД; пустой или нечисловой ввод даёт ''. Остаток округляется от нуля.
 * group = true - для показа (разделитель групп разрядов), для полей ввода - false. */
export function formatScaled(raw: string, denom: number, separator: string, group = false): string {
  if (!/^-?\d+$/.test(raw)) return ''
  const d = BigInt(Math.max(Math.trunc(denom), 1))
  const digits = scaledDigits(Number(d))
  const value = BigInt(raw)
  const negative = value < 0n
  const scaled = (negative ? -value : value) * 10n ** BigInt(digits)
  let q = scaled / d
  if ((scaled % d) * 2n >= d) q += 1n
  return formatMinor(`${negative && q !== 0n ? '-' : ''}${q}`, digits, separator, group)
}

/** Количество с кодом единицы: "1,500 kg". */
export function formatQuantity(qty: string, unit: { denom: number; code: string } | undefined, separator: string): string {
  const text = formatScaled(qty, unit?.denom ?? 1, separator, true)
  return text !== '' && unit?.code ? `${text} ${unit.code}` : text
}

/** Сумма с обозначением валюты (при пустом обозначении - код валюты): "12,50 $". */
export function formatMoney(amount: string, currency: { id: string; denom: number; symbol: string } | undefined, separator: string): string {
  const text = formatScaled(amount, currency?.denom ?? 1, separator, true)
  const mark = currency ? currency.symbol || currency.id : ''
  return text !== '' && mark ? `${text} ${mark}` : text
}

/** Ограничение ввода количества: необязательный минус в начале, цифры, не более digits знаков после разделителя БД. */
export function limitQtyInput(text: string, digits: number, separator: string): string {
  const body = limitAmountInput(text, digits, separator)
  return text.trimStart().startsWith('-') ? `-${body}` : body
}

/**
 * Текст количества в целых единицах -> значение в минимальных единицах по denom (строка int64 со знаком).
 * Пустой или нечисловой текст даёт "0". Остаток округляется от нуля. Арифметика только на BigInt.
 */
export function parseScaled(text: string, denom: number, separator: string): string {
  const d = BigInt(Math.max(Math.trunc(denom), 1))
  const digits = scaledDigits(Number(d))
  const unit = 10n ** BigInt(digits)
  const scaled = BigInt(parseMinor(text, digits, separator)) * d
  let q = scaled / unit
  if ((scaled % unit) * 2n >= unit) q += 1n
  return text.trimStart().startsWith('-') && q !== 0n ? `-${q}` : q.toString()
}
