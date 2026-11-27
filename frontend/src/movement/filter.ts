import {PostedFilter} from '@/api/gen/batch'
import type {ListAccountMovementsRequest} from '@/api/gen/account_movement'
import {bound} from '@/rates/filter'

// Поля фильтра списка документов «Движение по счету» в том виде, как их вводит пользователь
export interface MovementFilter {
  dateFrom: string
  dateTo: string
  // id счета шапки; '' - любой
  account: string
  // фильтр по признаку разноски; решает бэкенд
  posted: PostedFilter
  // номер документа (подстрока id); пусто - любой
  number: string
}

export const EMPTY_MOVEMENT_FILTER: MovementFilter = {dateFrom: '', dateTo: '', account: '', posted: PostedFilter.POSTED_FILTER_UNSPECIFIED, number: ''}

/** Ввод фильтра -> запрос списка; undefined, если непустая дата не соответствует формату БД. Пустая дата и пустой выбор - без ограничения ("0"). */
export function toMovementRequest(filter: MovementFilter, dateFormat: string, timeFormat = ''): ListAccountMovementsRequest | undefined {
  const dateFrom = bound(filter.dateFrom, dateFormat, false, timeFormat)
  const dateTo = bound(filter.dateTo, dateFormat, true, timeFormat)
  if (dateFrom === undefined || dateTo === undefined) return undefined
  return {date_from: dateFrom, date_to: dateTo, account_id: filter.account || '0', posted: filter.posted, number: filter.number}
}
