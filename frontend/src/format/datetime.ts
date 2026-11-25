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

const escapeRegExp = (s: string): string => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

// Разбор текста по формату с токенами: возвращает значения токенов или undefined, если текст не подходит.
// Каждый токен берёт 1-2 цифры (YYYY - ровно 4); остальные символы формата - литералы.
function matchTokens(text: string, format: string, tokens: RegExp, width: Record<string, string>): Record<string, number> | undefined {
  const names: string[] = []
  let pattern = ''
  let last = 0
  for (const m of format.matchAll(tokens)) {
    pattern += escapeRegExp(format.slice(last, m.index)) + `(${width[m[0]]})`
    names.push(m[0])
    last = m.index + m[0].length
  }
  if (names.length === 0) return undefined
  pattern += escapeRegExp(format.slice(last))
  const match = new RegExp(`^${pattern}$`).exec(text.trim())
  if (!match) return undefined
  const values: Record<string, number> = {}
  names.forEach((name, i) => {
    values[name] = Number(match[i + 1])
  })
  return values
}

/** Дата (локальная полночь) из текста в формате даты БД; текст не по формату или несуществующая дата дают undefined. */
export function parseDate(text: string, format: string): Date | undefined {
  const v = matchTokens(text, format, DATE_TOKENS, {YYYY: '\\d{4}', MM: '\\d{1,2}', DD: '\\d{1,2}'}) ?? digitsByFormat(text, format, DATE_TOKENS, {YYYY: 4, MM: 2, DD: 2})
  if (!v || v.YYYY === undefined || v.MM === undefined || v.DD === undefined) return undefined
  const date = new Date(2000, 0, 1)
  date.setFullYear(v.YYYY, v.MM - 1, v.DD)
  const same = date.getFullYear() === v.YYYY && date.getMonth() === v.MM - 1 && date.getDate() === v.DD
  return same ? date : undefined
}

// Текст из одних цифр («20261231», «1233»), раскладываемый по порядку токенов формата без разделителей;
// длина должна точно совпадать с суммой ширин токенов формата, иначе undefined.
function digitsByFormat(text: string, format: string, tokens: RegExp, widths: Record<string, number>): Record<string, number> | undefined {
  const digits = text.trim()
  if (!/^\d+$/.test(digits)) return undefined
  const names = [...format.matchAll(tokens)].map((m) => m[0])
  if (names.length === 0 || names.reduce((n, name) => n + (widths[name] ?? 0), 0) !== digits.length) return undefined
  const result: Record<string, number> = {}
  let at = 0
  for (const name of names) {
    result[name] = Number(digits.slice(at, at + widths[name]!))
    at += widths[name]!
  }
  return result
}

/** Время суток из текста в формате времени БД (без токена ss секунды равны 0); некорректное значение даёт undefined. */
export function parseTime(text: string, format: string): { hours: number; minutes: number; seconds: number } | undefined {
  const v = matchTokens(text, format, TIME_TOKENS, {hh: '\\d{1,2}', mm: '\\d{1,2}', ss: '\\d{1,2}'})
  if (!v || v.hh === undefined || v.mm === undefined) return undefined
  const seconds = v.ss ?? 0
  if (v.hh > 23 || v.mm > 59 || seconds > 59) return undefined
  return {hours: v.hh, minutes: v.mm, seconds}
}

/** Локальный момент из текстов даты и времени по форматам БД; некорректный ввод даёт undefined. */
export function parseDateTime(dateText: string, timeText: string, dateFormat: string, timeFormat: string): Date | undefined {
  const date = parseDate(dateText, dateFormat)
  const time = parseTime(timeText, timeFormat)
  if (!date || !time) return undefined
  date.setHours(time.hours, time.minutes, time.seconds, 0)
  return date
}

/** Целое YYYYMMDDhhmmss в UTC (строкой, как в API) из момента; обратное к parseStamp. */
export function toStamp(date: Date): string {
  return [
    pad(date.getUTCFullYear(), 4), pad(date.getUTCMonth() + 1, 2), pad(date.getUTCDate(), 2),
    pad(date.getUTCHours(), 2), pad(date.getUTCMinutes(), 2), pad(date.getUTCSeconds(), 2),
  ].join('')
}

/**
 * Время суток из текста, в котором часть токенов может быть опущена: «10:49» или «10» при формате hh:mm:ss.
 * Опущенные минуты и секунды равны 0; формат должен начинаться с hh.
 */
export function parseTimeLoose(text: string, format: string): { hours: number; minutes: number; seconds: number } | undefined {
  const strict = parseTime(text, format)
  if (strict) return strict
  const tokens = [...format.matchAll(TIME_TOKENS)]
  if (tokens.length < 2 || tokens[0]![0] !== 'hh') return undefined
  // формат, обрезанный после второго токена (hh:mm), и одиночные часы
  const second = tokens[1]!
  const cut = format.slice(0, second.index + second[0].length)
  const short = tokens.length > 2 ? parseTime(text, cut) : undefined
  if (short) return short
  const hours = /^(\d{1,2})$/.exec(text.trim())
  if (hours && Number(hours[1]) <= 23) return {hours: Number(hours[1]), minutes: 0, seconds: 0}
  // цифры без разделителей: «1233» (hhmm) или «123345» (hhmmss)
  const compact = digitsByFormat(text, format, TIME_TOKENS, {hh: 2, mm: 2, ss: 2})
    ?? digitsByFormat(text, cut, TIME_TOKENS, {hh: 2, mm: 2, ss: 2})
  if (compact && compact.hh !== undefined && compact.mm !== undefined && compact.hh <= 23 && compact.mm <= 59 && (compact.ss ?? 0) <= 59) {
    return {hours: compact.hh, minutes: compact.mm, seconds: compact.ss ?? 0}
  }
  return undefined
}

/**
 * Момент из текста «дата[ время]» по форматам БД (локальное время).
 * hasTime = false - введена только дата (локальная полночь); нечитаемый текст даёт undefined.
 */
export function parseMoment(text: string, dateFormat: string, timeFormat: string): { date: Date; hasTime: boolean } | undefined {
  let trimmed = text.trim()
  // цифры без разделителей: «20261231», «202612311233», «20261231123345» - дата (8 цифр) и время
  if (/^\d{9,}$/.test(trimmed)) trimmed = `${trimmed.slice(0, 8)} ${trimmed.slice(8)}`
  const space = trimmed.search(/\s/)
  if (space < 0 || !timeFormat) {
    const date = parseDate(trimmed, dateFormat)
    return date ? {date, hasTime: false} : undefined
  }
  const date = parseDate(trimmed.slice(0, space), dateFormat)
  const time = parseTimeLoose(trimmed.slice(space + 1).trim(), timeFormat)
  if (!date || !time) return undefined
  date.setHours(time.hours, time.minutes, time.seconds, 0)
  return {date, hasTime: true}
}
