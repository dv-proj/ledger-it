import {PostedFilter, type ListBatchesRequest} from '@/api/gen/ledger'
import {bound} from '@/rates/filter'

// Поля фильтра списка проводок в том виде, как их вводит пользователь
export interface BatchFilter {
  dateFrom: string
  dateTo: string
  // полный код счета; пусто - любые счета
  account: string
  // фильтр по признаку проведения; решает бэкенд
  posted: PostedFilter
}

export const EMPTY_BATCH_FILTER: BatchFilter = {dateFrom: '', dateTo: '', account: '', posted: PostedFilter.POSTED_FILTER_UNSPECIFIED}

/** Ввод фильтра -> запрос списка; undefined, если непустая дата не соответствует формату БД. accountId - id выбранного счета ("0" - любые). */
export function toBatchRequest(filter: BatchFilter, dateFormat: string, accountId: string): ListBatchesRequest | undefined {
  const dateFrom = bound(filter.dateFrom, dateFormat, false)
  const dateTo = bound(filter.dateTo, dateFormat, true)
  if (dateFrom === undefined || dateTo === undefined) return undefined
  return {date_from: dateFrom, date_to: dateTo, account_id: accountId, posted: filter.posted}
}
