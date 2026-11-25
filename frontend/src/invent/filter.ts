import {PostedFilter} from '@/api/gen/batch'
import type {ListInventJournalsRequest} from '@/api/gen/invent'
import {bound} from '@/rates/filter'

// Поля фильтра списка журналов в том виде, как их вводит пользователь
export interface InventFilter {
  dateFrom: string
  dateTo: string
  // фильтр по признаку разноски; решает бэкенд
  posted: PostedFilter
  // типы документов (множественный выбор); пусто - любой
  operationIds: string[]
  // номер документа (подстрока id); пусто - любой
  number: string
}

export const EMPTY_INVENT_FILTER: InventFilter = {dateFrom: '', dateTo: '', posted: PostedFilter.POSTED_FILTER_UNSPECIFIED, operationIds: [], number: ''}

/** Ввод фильтра -> запрос списка; undefined, если непустая дата не соответствует формату БД. Пустая дата - без ограничения ("0"). */
export function toInventRequest(filter: InventFilter, dateFormat: string, timeFormat = ''): ListInventJournalsRequest | undefined {
  const dateFrom = bound(filter.dateFrom, dateFormat, false, timeFormat)
  const dateTo = bound(filter.dateTo, dateFormat, true, timeFormat)
  if (dateFrom === undefined || dateTo === undefined) return undefined
  return {date_from: dateFrom, date_to: dateTo, operation_id: '', operation_ids: [...filter.operationIds], posted: filter.posted, number: filter.number}
}
