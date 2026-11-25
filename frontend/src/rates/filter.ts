import type {ListExchangeRatesRequest} from '@/api/gen/exchangerate'
import {parseMoment, toStamp} from '@/format/datetime'

// Поля фильтра списка курсов в том виде, как их вводит пользователь
export interface RateFilter {
  dateFrom: string
  dateTo: string
  currency: string
}

export const EMPTY_FILTER: RateFilter = {dateFrom: '', dateTo: '', currency: ''}

// Граница периода: пустой текст - без ограничения ("0"); только дата - начало или конец локального дня;
// дата со временем (нужен timeFormat) - ровно этот момент. Локальное время переводится в UTC; нечитаемый текст даёт undefined.
export function bound(text: string, dateFormat: string, endOfDay: boolean, timeFormat = ''): string | undefined {
  if (!text.trim()) return '0'
  const moment = parseMoment(text, dateFormat, timeFormat)
  if (!moment) return undefined
  if (endOfDay && !moment.hasTime) moment.date.setHours(23, 59, 59, 0)
  return toStamp(moment.date)
}

/** Текст границы читается (или пуст) - для пометки поля как неверного. */
export const isBoundValid = (text: string, dateFormat: string, timeFormat = ''): boolean => bound(text, dateFormat, false, timeFormat) !== undefined

/** Ввод фильтра -> запрос списка; undefined, если непустая дата не соответствует формату БД. */
export function toListRequest(filter: RateFilter, dateFormat: string): ListExchangeRatesRequest | undefined {
  const dateFrom = bound(filter.dateFrom, dateFormat, false)
  const dateTo = bound(filter.dateTo, dateFormat, true)
  if (dateFrom === undefined || dateTo === undefined) return undefined
  return {date_from: dateFrom, date_to: dateTo, currency_id: filter.currency.trim().toUpperCase()}
}
