import {describe, expect, it} from 'vitest'
import {PostedFilter} from '@/api/gen/batch'
import {toStamp} from '@/format/datetime'
import {EMPTY_INVENT_FILTER, toInventRequest} from './filter'

describe('toInventRequest', () => {
  it('builds the request from the date range and the posted filter', () => {
    const req = toInventRequest({dateFrom: '01.11.2026', dateTo: '30.11.2026', posted: PostedFilter.POSTED_FILTER_NO, operationIds: ['income', 'writeoff'], number: '7'}, 'DD.MM.YYYY')
    expect(req).toMatchObject({operation_id: '', operation_ids: ['income', 'writeoff'], number: '7', posted: PostedFilter.POSTED_FILTER_NO})
    // границы - UTC-момент местных начала и конца дня
    expect(req?.date_from).toMatch(/^\d{14}$/)
    expect(Number(req?.date_to)).toBeGreaterThan(Number(req?.date_from))
  })

  it('treats empty dates as no limit and rejects an invalid date', () => {
    expect(toInventRequest(EMPTY_INVENT_FILTER, 'DD.MM.YYYY')).toMatchObject({date_from: '0', date_to: '0', operation_ids: []})
    expect(toInventRequest({...EMPTY_INVENT_FILTER, dateFrom: 'abc'}, 'DD.MM.YYYY')).toBeUndefined()
  })
})

describe('toInventRequest with time', () => {
  it('uses the exact moments when the time is given', () => {
    const req = toInventRequest({...EMPTY_INVENT_FILTER, dateFrom: '2026-11-25 10:49:23', dateTo: '2026-11-25 11:00'}, 'YYYY-MM-DD', 'hh:mm:ss')
    expect(req?.date_from).toBe(toStamp(new Date(2026, 10, 25, 10, 49, 23)))
    expect(req?.date_to).toBe(toStamp(new Date(2026, 10, 25, 11, 0, 0)))
  })
})
