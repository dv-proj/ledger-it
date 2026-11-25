import {PostedFilter, type ListBatchesRequest} from '@/api/gen/batch'
import {bound} from '@/rates/filter'

// Поля фильтра списка проводок в том виде, как их вводит пользователь
export interface BatchFilter {
  dateFrom: string
  dateTo: string
  // полный код счета; пусто - любые счета
  account: string
  // полный код контрагента; пусто - любые
  counterparty: string
  // фильтр по признаку проведения; решает бэкенд
  posted: PostedFilter
  // типы операций (множественный выбор); пусто - любые
  operationIds: string[]
  // номер операции (подстрока id); пусто - любой
  number: string
}

export const EMPTY_BATCH_FILTER: BatchFilter = {dateFrom: '', dateTo: '', account: '', counterparty: '', posted: PostedFilter.POSTED_FILTER_UNSPECIFIED, operationIds: [], number: ''}

/** Ввод фильтра -> запрос списка; undefined, если непустая дата не соответствует формату БД. accountId, counterpartyId - id выбранных счета и контрагента ("0" - любые). */
export function toBatchRequest(filter: BatchFilter, dateFormat: string, accountId: string, counterpartyId = '0', timeFormat = ''): ListBatchesRequest | undefined {
  const dateFrom = bound(filter.dateFrom, dateFormat, false, timeFormat)
  const dateTo = bound(filter.dateTo, dateFormat, true, timeFormat)
  if (dateFrom === undefined || dateTo === undefined) return undefined
  return {date_from: dateFrom, date_to: dateTo, account_id: accountId, posted: filter.posted, counterparty_id: counterpartyId, operation_ids: [...filter.operationIds], number: filter.number}
}
