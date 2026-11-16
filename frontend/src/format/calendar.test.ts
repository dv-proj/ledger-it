import {describe, expect, it} from 'vitest'
import {addDays, daysInMonth, hasSeconds, intlLocale, monthGrid, monthNames, shiftMonth, weekdayNames, withTimePart, withYearMonth} from './calendar'

describe('calendar', () => {
  it('builds a 6x7 grid starting on Monday', () => {
    // февраль 2024: 1-е - четверг
    const grid = monthGrid(2024, 1)
    expect(grid).toHaveLength(42)
    expect(grid[0]!.date.getDay()).toBe(1)
    expect(grid[0]!.date.getDate()).toBe(29)
    expect(grid[0]!.inMonth).toBe(false)
    expect(grid[3]!.date.getDate()).toBe(1)
    expect(grid[3]!.inMonth).toBe(true)
    expect(grid.filter((c) => c.inMonth)).toHaveLength(29)
  })

  it('starts the grid on the 1st when the month begins on Monday', () => {
    const grid = monthGrid(2024, 0)
    expect(grid[0]!.date.getDate()).toBe(1)
    expect(grid[0]!.inMonth).toBe(true)
  })

  it('clamps the day when the month changes', () => {
    expect(shiftMonth(new Date(2024, 0, 31), 1).getDate()).toBe(29)
    expect(shiftMonth(new Date(2023, 0, 31), 1).getDate()).toBe(28)
    expect(shiftMonth(new Date(2024, 0, 15), -1).getFullYear()).toBe(2023)
    expect(shiftMonth(new Date(2024, 11, 31), 1).getMonth()).toBe(0)
    expect(withYearMonth(new Date(2024, 1, 29), 2023, 1).getDate()).toBe(28)
    expect(daysInMonth(2024, 1)).toBe(29)
  })

  it('adds days across month borders', () => {
    expect(addDays(new Date(2024, 0, 31), 1).getMonth()).toBe(1)
    expect(addDays(new Date(2024, 0, 1), -1).getFullYear()).toBe(2023)
  })

  it('names months and weekdays in the language', () => {
    expect(intlLocale('en_US')).toBe('en-US')
    expect(monthNames('en_US')[0]).toBe('January')
    expect(monthNames('ru_RU')[0]).toMatch(/январ/i)
    expect(weekdayNames('en_US')[0]).toBe('Mon')
    expect(weekdayNames('ru_RU')[0]).toMatch(/пн/i)
  })

  it('replaces one time part and keeps the others', () => {
    expect(withTimePart('10:20', 'hh:mm', 'hours', 5)).toBe('05:20')
    expect(withTimePart('10:20', 'hh:mm', 'minutes', 7)).toBe('10:07')
    expect(withTimePart('10:20:30', 'hh:mm:ss', 'seconds', 59)).toBe('10:20:59')
    expect(withTimePart('10:20:30', 'hh:mm:ss', 'hours', 1)).toBe('01:20:30')
  })

  it('starts from zeros when the text is invalid', () => {
    expect(withTimePart('', 'hh:mm', 'minutes', 15)).toBe('00:15')
    expect(withTimePart('xx', 'hh:mm:ss', 'hours', 9)).toBe('09:00:00')
  })

  it('detects seconds in the format', () => {
    expect(hasSeconds('hh:mm:ss')).toBe(true)
    expect(hasSeconds('hh:mm')).toBe(false)
  })
})
