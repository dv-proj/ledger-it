import type {ListExchangeRatesRequest} from '@/api/gen/exchangerate'
import {parseDate, toStamp} from '@/format/datetime'

// Поля фильтра списка курсов в том виде, как их вводит пользователь
export interface RateFilter {
  dateFrom: string
  dateTo: string
  currency: string
}

export const EMPTY_FILTER: RateFilter = {dateFrom: '', dateTo: '', currency: ''}

// Начало и конец локального дня переводятся в UTC; пустая дата - без ограничения ("0")
export function bound(text: string, dateFormat: string, endOfDay: boolean): string | undefined {
  if (!text.trim()) return '0'
  const date = parseDate(text, dateFormat)
  if (!date) return undefined
  if (endOfDay) date.setHours(23, 59, 59, 0)
  return toStamp(date)
}

/** Ввод фильтра -> запрос списка; undefined, если непустая дата не соответствует формату БД. */
export function toListRequest(filter: RateFilter, dateFormat: string): ListExchangeRatesRequest | undefined {
  const dateFrom = bound(filter.dateFrom, dateFormat, false)
  const dateTo = bound(filter.dateTo, dateFormat, true)
  if (dateFrom === undefined || dateTo === undefined) return undefined
  return {date_from: dateFrom, date_to: dateTo, currency_id: filter.currency.trim().toUpperCase()}
}
