import {describe, expect, it} from 'vitest'
import {PostedFilter} from '@/api/gen/batch'
import {EMPTY_MOVEMENT_FILTER, toMovementRequest} from './filter'

describe('toMovementRequest', () => {
  it('maps empty fields to "no limit"', () => {
    expect(toMovementRequest(EMPTY_MOVEMENT_FILTER, 'DD.MM.YYYY')).toEqual({date_from: '0', date_to: '0', account_id: '0', posted: PostedFilter.POSTED_FILTER_UNSPECIFIED, number: ''})
  })

  it('sends the chosen account, posted status, number and the day bounds', () => {
    const r = toMovementRequest({dateFrom: '01.11.2026', dateTo: '30.11.2026', account: '4', posted: PostedFilter.POSTED_FILTER_YES, number: '15'}, 'DD.MM.YYYY')!
    expect(r).toMatchObject({account_id: '4', number: '15', posted: PostedFilter.POSTED_FILTER_YES})
    expect(r.date_from).toMatch(/^\d{14}$/)
    expect(r.date_to > r.date_from).toBe(true)
  })

  it('returns undefined for an invalid date', () => {
    expect(toMovementRequest({...EMPTY_MOVEMENT_FILTER, dateTo: 'x'}, 'DD.MM.YYYY')).toBeUndefined()
  })
})
