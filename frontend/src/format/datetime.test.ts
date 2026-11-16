import {describe, expect, it} from 'vitest'
import {formatDate, formatDecimal, formatStamp, formatTime, parseStamp} from './datetime'

const moment = new Date(2026, 10, 5, 7, 8, 9)

describe('formatDate', () => {
  it.each([
    ['YYYY-MM-DD', '2026-11-05'],
    ['DD.MM.YYYY', '05.11.2026'],
    ['MM/DD/YYYY', '11/05/2026'],
    ['YYYY.MM.DD', '2026.11.05'],
    ['DD MM YYYY', '05 11 2026'],
  ])('%s -> %s', (format, expected) => {
    expect(formatDate(moment, format)).toBe(expected)
  })

  it('pads the year to four digits', () => {
    const early = new Date(2026, 0, 1)
    early.setFullYear(5)
    expect(formatDate(early, 'YYYY')).toBe('0005')
  })

  it('returns an empty string for an empty or token-less format', () => {
    expect(formatDate(moment, '')).toBe('')
    expect(formatDate(moment, 'xyz')).toBe('')
    expect(formatDate(moment, 'hh:mm')).toBe('')
  })

  it('returns an empty string for an invalid date', () => {
    expect(formatDate(new Date(NaN), 'YYYY')).toBe('')
  })

  it('formats a partial format', () => {
    expect(formatDate(moment, 'YYYY')).toBe('2026')
    expect(formatDate(moment, 'DD/MM')).toBe('05/11')
  })
})

describe('formatTime', () => {
  it.each([
    ['hh:mm:ss', '07:08:09'],
    ['hh:mm', '07:08'],
    ['hh.mm.ss', '07.08.09'],
    ['hh-mm', '07-08'],
  ])('%s -> %s', (format, expected) => {
    expect(formatTime(moment, format)).toBe(expected)
  })

  it('does not mix up month and minute tokens', () => {
    expect(formatTime(moment, 'MM')).toBe('')
    expect(formatDate(moment, 'mm')).toBe('')
  })

  it('returns an empty string for an empty format or an invalid date', () => {
    expect(formatTime(moment, '')).toBe('')
    expect(formatTime(new Date(NaN), 'hh')).toBe('')
  })
})

describe('formatDecimal', () => {
  it('uses the separator and the number of fraction digits', () => {
    expect(formatDecimal(1234.5, 2, '.')).toBe('1234.50')
    expect(formatDecimal(1234.5, 2, ',')).toBe('1234,50')
    expect(formatDecimal(7, 0, ',')).toBe('7')
  })

  it('falls back to a dot for an empty separator', () => {
    expect(formatDecimal(1.5, 1, '')).toBe('1.5')
  })

  it('returns an empty string for a non-finite value', () => {
    expect(formatDecimal(Number.NaN, 2, '.')).toBe('')
    expect(formatDecimal(Number.POSITIVE_INFINITY, 2, '.')).toBe('')
  })

  it('clamps the number of fraction digits', () => {
    expect(formatDecimal(1, -3, '.')).toBe('1')
    expect(formatDecimal(1, 100, '.')).toHaveLength(2 + 20)
  })
})

describe('parseStamp', () => {
  it('parses a UTC stamp given as a string', () => {
    expect(parseStamp('20261115102030')?.toISOString()).toBe('2026-11-15T10:20:30.000Z')
  })

  it('rejects a malformed stamp', () => {
    expect(parseStamp('0')).toBeUndefined()
    expect(parseStamp('')).toBeUndefined()
    expect(parseStamp('2026111510203')).toBeUndefined()
  })
})

describe('formatStamp', () => {
  it('formats date and time in local time with the given formats', () => {
    const local = parseStamp('20261115102030')!
    expect(formatStamp('20261115102030', 'YYYY-MM-DD', 'hh:mm:ss'))
      .toBe(`${formatDate(local, 'YYYY-MM-DD')} ${formatTime(local, 'hh:mm:ss')}`)
  })

  it('skips a part with an unusable format', () => {
    expect(formatStamp('20261115102030', 'YYYY', '')).toMatch(/^\d{4}$/)
  })

  it('returns an empty string for a bad stamp', () => {
    expect(formatStamp('0', 'YYYY', 'hh')).toBe('')
  })
})
