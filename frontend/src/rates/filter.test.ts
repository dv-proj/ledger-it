import {describe, expect, it} from 'vitest'
import {toStamp} from '@/format/datetime'
import {bound, EMPTY_FILTER, isBoundValid, toListRequest} from './filter'

describe('toListRequest', () => {
  it('maps an empty filter to "no limits"', () => {
    expect(toListRequest(EMPTY_FILTER, 'YYYY-MM-DD')).toEqual({date_from: '0', date_to: '0', currency_id: ''})
  })

  it('converts the local start and end of the days to UTC stamps', () => {
    const request = toListRequest({dateFrom: '05.11.2026', dateTo: '07.11.2026', currency: ''}, 'DD.MM.YYYY')
    expect(request?.date_from).toBe(toStamp(new Date(2026, 10, 5, 0, 0, 0)))
    expect(request?.date_to).toBe(toStamp(new Date(2026, 10, 7, 23, 59, 59)))
  })

  it('maps only the filled bound', () => {
    expect(toListRequest({dateFrom: '', dateTo: '2026-11-07', currency: ''}, 'YYYY-MM-DD')?.date_from).toBe('0')
    expect(toListRequest({dateFrom: '2026-11-05', dateTo: '  ', currency: ''}, 'YYYY-MM-DD')?.date_to).toBe('0')
  })

  it('normalizes the currency code', () => {
    expect(toListRequest({...EMPTY_FILTER, currency: ' usd '}, 'YYYY-MM-DD')?.currency_id).toBe('USD')
  })

  it('returns undefined for a date that does not match the DB format', () => {
    expect(toListRequest({...EMPTY_FILTER, dateFrom: '2026-11-05'}, 'DD.MM.YYYY')).toBeUndefined()
    expect(toListRequest({...EMPTY_FILTER, dateTo: '31.02.2026'}, 'DD.MM.YYYY')).toBeUndefined()
  })
})

describe('bound with time', () => {
  const fmt = 'YYYY-MM-DD'
  const tfmt = 'hh:mm:ss'

  it('takes the exact moment when the time is given, for both bounds', () => {
    const stamp = toStamp(new Date(2026, 10, 25, 10, 49, 23))
    expect(bound('2026-11-25 10:49:23', fmt, false, tfmt)).toBe(stamp)
    expect(bound('2026-11-25 10:49:23', fmt, true, tfmt)).toBe(stamp)
    expect(bound('2026-11-25 10:49', fmt, true, tfmt)).toBe(toStamp(new Date(2026, 10, 25, 10, 49, 0)))
  })

  it('keeps the day bounds for a date only', () => {
    expect(bound('2026-11-25', fmt, false, tfmt)).toBe(toStamp(new Date(2026, 10, 25, 0, 0, 0)))
    expect(bound('2026-11-25', fmt, true, tfmt)).toBe(toStamp(new Date(2026, 10, 25, 23, 59, 59)))
  })

  it('maps empty to "0" and invalid text to undefined', () => {
    expect(bound('  ', fmt, false, tfmt)).toBe('0')
    expect(bound('2026-11-25 99:00', fmt, false, tfmt)).toBeUndefined()
    expect(isBoundValid('2026-11-25 10:00', fmt, tfmt)).toBe(true)
    expect(isBoundValid('2026-11-25 10:99', fmt, tfmt)).toBe(false)
  })

  it('ignores a time part when no time format is given', () => {
    expect(bound('2026-11-25 10:00', fmt, false)).toBeUndefined()
  })
})
