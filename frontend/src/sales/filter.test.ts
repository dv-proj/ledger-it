import {describe, expect, it} from 'vitest'
import {PostedFilter} from '@/api/gen/batch'
import {EMPTY_SALES_FILTER, toSalesRequest} from './filter'

describe('toSalesRequest', () => {
  it('maps empty fields to "no limit"', () => {
    expect(toSalesRequest(EMPTY_SALES_FILTER, 'DD.MM.YYYY')).toEqual({date_from: '0', date_to: '0', counterparty_id: '0', location_id: '0', posted: PostedFilter.POSTED_FILTER_UNSPECIFIED, number: ''})
  })

  it('sends the chosen counterparty, warehouse, posted status and the day bounds', () => {
    const r = toSalesRequest({dateFrom: '01.11.2026', dateTo: '30.11.2026', counterparty: '3', location: '2', posted: PostedFilter.POSTED_FILTER_NO, number: '15'}, 'DD.MM.YYYY')!
    expect(r).toMatchObject({counterparty_id: '3', location_id: '2', number: '15', posted: PostedFilter.POSTED_FILTER_NO})
    expect(r.date_from).toMatch(/^\d{14}$/)
    expect(r.date_to > r.date_from).toBe(true)
  })

  it('returns undefined for an invalid date', () => {
    expect(toSalesRequest({...EMPTY_SALES_FILTER, dateFrom: 'x'}, 'DD.MM.YYYY')).toBeUndefined()
  })
})
