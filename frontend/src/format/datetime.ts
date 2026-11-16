// Форматирование даты, времени и чисел по настройкам БД (date_format, time_format, decimal_separator).
// Модуль чистый: форматы передаются аргументами, проверка их корректности - на backend.

const DATE_TOKENS = /YYYY|MM|DD/g
const TIME_TOKENS = /hh|mm|ss/g

const pad = (value: number, width: number): string => String(value).padStart(width, '0')

// Подставляет значения вместо токенов; пустой результат - если формат пуст или не содержит токенов
function substitute(format: string, tokens: RegExp, values: Record<string, string>): string {
  let found = false
  const result = format.replace(tokens, (token) => {
    found = true
    return values[token] ?? token
  })
  return found ? result : ''
}

/** Формат даты: токены YYYY, MM, DD; остальные символы - разделители. Без токенов возвращает ''. */
export function formatDate(date: Date, format: string): string {
  if (Number.isNaN(date.getTime())) return ''
  return substitute(format, DATE_TOKENS, {
    YYYY: pad(date.getFullYear(), 4),
    MM: pad(date.getMonth() + 1, 2),
    DD: pad(date.getDate(), 2),
  })
}

/** Формат времени: токены hh, mm, ss; остальные символы - разделители. Без токенов возвращает ''. */
export function formatTime(date: Date, format: string): string {
  if (Number.isNaN(date.getTime())) return ''
  return substitute(format, TIME_TOKENS, {
    hh: pad(date.getHours(), 2),
    mm: pad(date.getMinutes(), 2),
    ss: pad(date.getSeconds(), 2),
  })
}

/**
 * Число с заданным числом знаков дроби и разделителем дробной части.
 * Пустой разделитель - точка; нечисловое значение даёт ''.
 */
export function formatDecimal(value: number, fractionDigits: number, decimalSeparator: string): string {
  if (!Number.isFinite(value)) return ''
  const digits = Math.min(Math.max(Math.trunc(fractionDigits), 0), 20)
  return value.toFixed(digits).replace('.', decimalSeparator || '.')
}

/**
 * Момент из целого YYYYMMDDhhmmss в UTC (в JSON приходит строкой) как локальная дата.
 * Некорректное значение (в том числе "0") даёт undefined.
 */
export function parseStamp(stamp: string | number): Date | undefined {
  const digits = String(stamp)
  if (!/^\d{14}$/.test(digits)) return undefined
  const part = (from: number, to: number): number => Number(digits.slice(from, to))
  const date = new Date(Date.UTC(part(0, 4), part(4, 6) - 1, part(6, 8), part(8, 10), part(10, 12), part(12, 14)))
  return Number.isNaN(date.getTime()) ? undefined : date
}

/** Дата и время из YYYYMMDDhhmmss по форматам БД; некорректное значение даёт ''. */
export function formatStamp(stamp: string | number, dateFormat: string, timeFormat: string): string {
  const date = parseStamp(stamp)
  if (!date) return ''
  return [formatDate(date, dateFormat), formatTime(date, timeFormat)].filter(Boolean).join(' ')
}
