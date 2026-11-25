import {PostedFilter} from '@/api/gen/batch'
import type {ListSalesTablesRequest} from '@/api/gen/sales'
import {bound} from '@/rates/filter'

// Поля фильтра списка продаж в том виде, как их вводит пользователь
export interface SalesFilter {
  dateFrom: string
  dateTo: string
  // id покупательа; '' - любой
  counterparty: string
  // id склада; '' - любой
  location: string
  // фильтр по признаку разноски; решает бэкенд
  posted: PostedFilter
  // номер документа (подстрока id); пусто - любой
  number: string
}

export const EMPTY_SALES_FILTER: SalesFilter = {dateFrom: '', dateTo: '', counterparty: '', location: '', posted: PostedFilter.POSTED_FILTER_UNSPECIFIED, number: ''}

/** Ввод фильтра -> запрос списка; undefined, если непустая дата не соответствует формату БД. Пустая дата и пустой выбор - без ограничения ("0"). */
export function toSalesRequest(filter: SalesFilter, dateFormat: string, timeFormat = ''): ListSalesTablesRequest | undefined {
  const dateFrom = bound(filter.dateFrom, dateFormat, false, timeFormat)
  const dateTo = bound(filter.dateTo, dateFormat, true, timeFormat)
  if (dateFrom === undefined || dateTo === undefined) return undefined
  return {date_from: dateFrom, date_to: dateTo, counterparty_id: filter.counterparty || '0', location_id: filter.location || '0', posted: filter.posted, number: filter.number}
}
