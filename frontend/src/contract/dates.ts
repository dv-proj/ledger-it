import {formatDate, parseDate} from '@/format/datetime'

// Даты договора в API - целое YYYYMMDD ("0" - даты нет). Значение, которое backend гарантированно отвергнет: нераспознанный ввод не должен превращаться в "нет даты"
const INVALID_DATE = '1'

/** Дата из API (YYYYMMDD) -> локальная полночь этого дня; "0" и некорректное значение дают undefined. */
export function apiDate(value: string): Date | undefined {
  const m = /^(\d{4})(\d{2})(\d{2})$/.exec(value)
  if (!m) return undefined
  const date = new Date(2000, 0, 1)
  date.setFullYear(Number(m[1]), Number(m[2]) - 1, Number(m[3]))
  return Number.isNaN(date.getTime()) ? undefined : date
}

/** Дата из API (YYYYMMDD) -> текст в формате даты БД; "0" и некорректное значение дают ''. */
export function apiDateText(value: string, format: string): string {
  const date = apiDate(value)
  return date ? formatDate(date, format) : ''
}

/** Локальная дата -> значение для API (YYYYMMDD). */
export function dateToApi(date: Date): string {
  const pad = (n: number, w: number): string => String(n).padStart(w, '0')
  return `${pad(date.getFullYear(), 4)}${pad(date.getMonth() + 1, 2)}${pad(date.getDate(), 2)}`
}

/** Текст поля даты -> значение для API (YYYYMMDD); пустой текст - "0" (даты нет), нераспознанный - значение, которое отвергнет backend. */
export function dateTextToApi(text: string, format: string): string {
  if (text.trim() === '') return '0'
  const date = parseDate(text, format)
  return date ? dateToApi(date) : INVALID_DATE
}
