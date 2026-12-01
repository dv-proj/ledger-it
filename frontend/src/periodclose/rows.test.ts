import {describe, expect, it} from 'vitest'
import {closePeriodRange} from './rows'
import {periodClose} from './testData'

describe('closePeriodRange', () => {
  // Порядок списка не важен: предыдущее закрытие ищется по дате
  const items = [periodClose('1', {close_date: '20260930'}), periodClose('3', {close_date: '20261231'}), periodClose('2', {close_date: '20261031'})]

  it('runs from the day after the previous closing to the closing date', () => {
    expect(closePeriodRange(items, '3', 'DD.MM.YYYY')).toEqual({dateFrom: '01.11.2026', dateTo: '31.12.2026'})
    expect(closePeriodRange(items, '2', 'YYYY-MM-DD')).toEqual({dateFrom: '2026-10-01', dateTo: '2026-10-31'})
  })

  it('the first closing has no start; an unknown closing gives undefined', () => {
    expect(closePeriodRange(items, '1', 'DD.MM.YYYY')).toEqual({dateFrom: '', dateTo: '30.09.2026'})
    expect(closePeriodRange(items, '9', 'DD.MM.YYYY')).toBeUndefined()
  })
})
