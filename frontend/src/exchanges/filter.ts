import type {ListExchangesRequest} from '@/api/gen/exchange'
import {bound} from '@/rates/filter'

// Поля фильтра списка обменов в том виде, как их вводит пользователь
export interface ExchangeFilter {
  dateFrom: string
  dateTo: string
  // номер документа (подстрока id); пусто - любой
  number: string
}

export const EMPTY_EXCHANGE_FILTER: ExchangeFilter = {dateFrom: '', dateTo: '', number: ''}

/** Ввод фильтра -> запрос списка; undefined, если непустая дата не соответствует формату БД. Пустая дата - без ограничения ("0"). */
export function toExchangeRequest(filter: ExchangeFilter, dateFormat: string, timeFormat = ''): ListExchangesRequest | undefined {
  const dateFrom = bound(filter.dateFrom, dateFormat, false, timeFormat)
  const dateTo = bound(filter.dateTo, dateFormat, true, timeFormat)
  if (dateFrom === undefined || dateTo === undefined) return undefined
  return {date_from: dateFrom, date_to: dateTo, number: filter.number}
}
