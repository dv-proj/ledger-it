// Чистая логика календаря и выбора времени для DateInput/TimeInput.
import {formatTime, parseTime} from './datetime'

export interface DayCell {
  date: Date
  // Входит ли день в показываемый месяц (остальные - хвосты соседних месяцев)
  inMonth: boolean
}

/** Локальная дата без времени (полночь). */
export function dayOf(year: number, month: number, day: number): Date {
  const d = new Date(2000, 0, 1)
  d.setFullYear(year, month, day)
  return d
}

export const sameDay = (a: Date, b: Date): boolean =>
  a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate()

/** Число дней в месяце (month: 0-11). */
export const daysInMonth = (year: number, month: number): number => dayOf(year, month + 1, 0).getDate()

/** Дата в другом месяце/году: день сжимается до последнего дня месяца (31 января -> 28/29 февраля). */
export function shiftMonth(date: Date, months: number): Date {
  const total = date.getFullYear() * 12 + date.getMonth() + months
  const year = Math.floor(total / 12)
  const month = total - year * 12
  return dayOf(year, month, Math.min(date.getDate(), daysInMonth(year, month)))
}

/** Дата с заменой года и месяца; день сжимается так же, как в shiftMonth. */
export function withYearMonth(date: Date, year: number, month: number): Date {
  return dayOf(year, month, Math.min(date.getDate(), daysInMonth(year, month)))
}

export const addDays = (date: Date, days: number): Date => dayOf(date.getFullYear(), date.getMonth(), date.getDate() + days)

/** Сетка месяца: 6 недель по 7 дней, неделя начинается с понедельника. */
export function monthGrid(year: number, month: number): DayCell[] {
  const first = dayOf(year, month, 1)
  const offset = (first.getDay() + 6) % 7
  return Array.from({length: 42}, (_, i) => {
    const date = dayOf(year, month, 1 - offset + i)
    return {date, inMonth: date.getMonth() === month}
  })
}

/** Название локали интерфейса (en_US) в BCP 47 (en-US). */
export const intlLocale = (language: string): string => language.replace('_', '-')

/** Названия месяцев (индекс 0-11) в языке интерфейса. */
export function monthNames(language: string): string[] {
  const f = new Intl.DateTimeFormat(intlLocale(language), {month: 'long'})
  return Array.from({length: 12}, (_, m) => f.format(dayOf(2024, m, 1)))
}

/** Краткие названия дней недели, начиная с понедельника. */
export function weekdayNames(language: string): string[] {
  const f = new Intl.DateTimeFormat(intlLocale(language), {weekday: 'short'})
  // 1 января 2024 - понедельник
  return Array.from({length: 7}, (_, i) => f.format(dayOf(2024, 0, 1 + i)))
}

export type TimePart = 'hours' | 'minutes' | 'seconds'

/** Есть ли в формате времени секунды. */
export const hasSeconds = (format: string): boolean => format.includes('ss')

/** Значения частей времени из текста; пустой или неверный текст даёт нули. */
export function timeParts(text: string, format: string): { hours: number; minutes: number; seconds: number } {
  return parseTime(text, format) ?? {hours: 0, minutes: 0, seconds: 0}
}

/** Текст времени с заменённой одной частью; остальные части сохраняются (при неверном тексте они нулевые). */
export function withTimePart(text: string, format: string, part: TimePart, value: number): string {
  const p = {...timeParts(text, format), [part]: value}
  const d = new Date(2000, 0, 1, p.hours, p.minutes, p.seconds)
  return formatTime(d, format)
}

/** Ряд чисел 0..count-1 для списков часов/минут/секунд. */
export const range = (count: number): number[] => Array.from({length: count}, (_, i) => i)

/** Сегодняшний день (локальная полночь). */
export function today(): Date {
  const n = new Date()
  return dayOf(n.getFullYear(), n.getMonth(), n.getDate())
}
