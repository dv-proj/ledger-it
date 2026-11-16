import {describe, expect, it} from 'vitest'
import {defaultDateRange} from './defaultRange'

describe('defaultDateRange', () => {
  it('spans one year back and one year forward in the DB date format', () => {
    expect(defaultDateRange(new Date(2026, 10, 16, 15, 30), 'DD.MM.YYYY')).toEqual({dateFrom: '16.11.2025', dateTo: '16.11.2027'})
    expect(defaultDateRange(new Date(2026, 10, 16), 'YYYY-MM-DD')).toEqual({dateFrom: '2025-11-16', dateTo: '2027-11-16'})
  })

  it('moves February 29 to the last day of February in non-leap years', () => {
    expect(defaultDateRange(new Date(2028, 1, 29), 'DD.MM.YYYY')).toEqual({dateFrom: '28.02.2027', dateTo: '28.02.2029'})
  })

  it('keeps February 28 and a leap target year intact', () => {
    expect(defaultDateRange(new Date(2027, 1, 28), 'DD.MM.YYYY')).toEqual({dateFrom: '28.02.2026', dateTo: '28.02.2028'})
    expect(defaultDateRange(new Date(2025, 1, 28), 'DD.MM.YYYY').dateTo).toBe('28.02.2026')
  })

  it('keeps month ends', () => {
    expect(defaultDateRange(new Date(2026, 0, 31), 'DD.MM.YYYY')).toEqual({dateFrom: '31.01.2025', dateTo: '31.01.2027'})
    expect(defaultDateRange(new Date(2026, 11, 31), 'DD.MM.YYYY')).toEqual({dateFrom: '31.12.2025', dateTo: '31.12.2027'})
  })

  it('returns empty texts for a format without tokens', () => {
    expect(defaultDateRange(new Date(2026, 10, 16), '')).toEqual({dateFrom: '', dateTo: ''})
  })
})
