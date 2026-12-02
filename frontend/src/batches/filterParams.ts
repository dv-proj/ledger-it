import {PostedFilter} from '@/api/gen/batch'
import {dateCode, dateFromCode, idCode, idFromCode, type ReportParamCodes, stringFromCode} from '@/reports/reportParams'
import type {BatchFilter} from './filter'

// Идентификатор сохраненного фильтра списка проводок в report_params
export const BATCH_FILTER_PARAMS = 'batches'

const POSTED_CODES: [PostedFilter, string | null][] = [
  [PostedFilter.POSTED_FILTER_UNSPECIFIED, null], [PostedFilter.POSTED_FILTER_YES, 'yes'], [PostedFilter.POSTED_FILTER_NO, 'no'],
]

/**
 * Фильтр -> коды для сохранения: счет и набор аналитик - id (accountId, analyticSetId: '' - не задан, undefined - введенный
 * код не найден), типы операций - строка через запятую. undefined, если что-то из введенного не читается.
 */
export function toBatchFilterCodes(filter: BatchFilter, dateFormat: string, timeFormat: string,
  accountId: string | undefined, analyticSetId: string | undefined): ReportParamCodes | undefined {
  const dateFrom = dateCode(filter.dateFrom, dateFormat, timeFormat)
  const dateTo = dateCode(filter.dateTo, dateFormat, timeFormat)
  if (dateFrom === undefined || dateTo === undefined || accountId === undefined || analyticSetId === undefined) return undefined
  return {
    date_from: dateFrom,
    date_to: dateTo,
    account_id: idCode(accountId),
    analytic_set_id: idCode(analyticSetId),
    posted: POSTED_CODES.find(([value]) => value === filter.posted)?.[1] ?? null,
    operation_ids: filter.operationIds.join(',') || null,
    number: filter.number || null,
  }
}

/** Накладывает сохраненные коды на фильтр; отсутствующие и неверные значения (в том числе удаленные счет и набор) пропускаются. */
export function applyBatchFilterCodes(filter: BatchFilter, saved: Record<string, unknown>, dateFormat: string, timeFormat: string,
  accountCode: (id: string) => string | undefined, analyticSetCode: (id: string) => string | undefined): void {
  const dateFrom = dateFromCode(saved.date_from, dateFormat, timeFormat)
  if (dateFrom !== undefined) filter.dateFrom = dateFrom
  const dateTo = dateFromCode(saved.date_to, dateFormat, timeFormat)
  if (dateTo !== undefined) filter.dateTo = dateTo
  const reference = (code: unknown, find: (id: string) => string | undefined): string | undefined => {
    const id = idFromCode(code)
    return id ? find(id) : id
  }
  const account = reference(saved.account_id, accountCode)
  if (account !== undefined) filter.account = account
  const analyticSet = reference(saved.analytic_set_id, analyticSetCode)
  if (analyticSet !== undefined) filter.analyticSet = analyticSet
  const posted = POSTED_CODES.find(([, code]) => code === saved.posted)
  if (posted) filter.posted = posted[0]
  const operations = stringFromCode(saved.operation_ids)
  if (operations !== undefined) filter.operationIds = operations ? operations.split(',') : []
  const number = stringFromCode(saved.number)
  if (number !== undefined) filter.number = number
}
