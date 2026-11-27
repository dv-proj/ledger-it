import {describe, expect, it} from 'vitest'
import {expandYear, formatDate, formatDecimal, formatStamp, formatTime, parseDate, parseDateTime, parseStamp, parseMoment, parseTime, parseTimeLoose, toStamp} from './datetime'

const moment = new Date(2026, 10, 5, 7, 8, 9)

describe('formatDate', () => {
  it.each([
    ['YYYY-MM-DD', '2026-11-05'],
    ['DD.MM.YYYY', '05.11.2026'],
    ['MM/DD/YYYY', '11/05/2026'],
    ['YYYY.MM.DD', '2026.11.05'],
    ['DD MM YYYY', '05 11 2026'],
    ['DD.MM.YY', '05.11.26'],
    ['YYMMDD', '261105'],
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

describe('parseDate', () => {
  it.each([
    ['2026-11-05', 'YYYY-MM-DD'],
    ['05.11.2026', 'DD.MM.YYYY'],
    ['11/05/2026', 'MM/DD/YYYY'],
    ['5.11.2026', 'DD.MM.YYYY'],
    ['26-11-05', 'YYYY-MM-DD'],
    ['05.11.26', 'DD.MM.YY'],
    ['05.11.2026', 'DD.MM.YY'],
    ['5/11/2026', 'DD.MM.YYYY'],
  ])('%s by %s is 5 November 2026', (text, format) => {
    const date = parseDate(text, format)
    expect([date?.getFullYear(), date?.getMonth(), date?.getDate()]).toEqual([2026, 10, 5])
    expect([date?.getHours(), date?.getMinutes()]).toEqual([0, 0])
  })

  it('round-trips with formatDate', () => {
    expect(formatDate(parseDate(' 05.11.2026 ', 'DD.MM.YYYY')!, 'DD.MM.YYYY')).toBe('05.11.2026')
  })

  it.each([
    ['2026-02-30', 'YYYY-MM-DD'],
    ['2026-13-01', 'YYYY-MM-DD'],
    ['05.11.2026', 'YYYY-MM-DD'],
    ['2026-11-05x', 'YYYY-MM-DD'],
    ['', 'YYYY-MM-DD'],
    ['2026-11-05-01', 'YYYY-MM-DD'],
    ['205-11-05', 'YYYY-MM-DD'],
    ['2026-011-05', 'YYYY-MM-DD'],
    ['12345', 'DD.MM.YYYY'],
    ['2026-11-05', ''],
    ['2026-11-05', 'hh:mm'],
  ])('rejects %j by %j', (text, format) => {
    expect(parseDate(text, format)).toBeUndefined()
  })
})

describe('parseTime', () => {
  it('parses hours, minutes and optional seconds', () => {
    expect(parseTime('07:08:09', 'hh:mm:ss')).toEqual({hours: 7, minutes: 8, seconds: 9})
    expect(parseTime('7:08', 'hh:mm')).toEqual({hours: 7, minutes: 8, seconds: 0})
  })

  it.each([['24:00', 'hh:mm'], ['12:60', 'hh:mm'], ['12:00', 'hh:mm:ss'], ['', 'hh:mm'], ['12:00', 'YYYY']])('rejects %j by %j', (text, format) => {
    expect(parseTime(text, format)).toBeUndefined()
  })
})

describe('parseDateTime and toStamp', () => {
  it('combines date and time into a local moment', () => {
    const date = parseDateTime('05.11.2026', '07:08', 'DD.MM.YYYY', 'hh:mm')
    expect(date).toEqual(new Date(2026, 10, 5, 7, 8, 0))
  })

  it('returns undefined when either part is invalid', () => {
    expect(parseDateTime('x', '07:08', 'DD.MM.YYYY', 'hh:mm')).toBeUndefined()
    expect(parseDateTime('05.11.2026', 'x', 'DD.MM.YYYY', 'hh:mm')).toBeUndefined()
  })

  it('toStamp is the inverse of parseStamp', () => {
    expect(toStamp(new Date(Date.UTC(2026, 10, 5, 7, 8, 9)))).toBe('20261105070809')
    expect(toStamp(parseStamp('20261231235959')!)).toBe('20261231235959')
  })
})

describe('parseTimeLoose', () => {
  it.each([
    ['10:49:23', {hours: 10, minutes: 49, seconds: 23}],
    ['10:49', {hours: 10, minutes: 49, seconds: 0}],
    ['7', {hours: 7, minutes: 0, seconds: 0}],
  ])('reads %s', (text, expected) => {
    expect(parseTimeLoose(text, 'hh:mm:ss')).toEqual(expected)
  })

  it('rejects out-of-range and garbage values', () => {
    expect(parseTimeLoose('24', 'hh:mm:ss')).toBeUndefined()
    expect(parseTimeLoose('10:60', 'hh:mm:ss')).toBeUndefined()
    expect(parseTimeLoose('ab', 'hh:mm:ss')).toBeUndefined()
  })
})

describe('parseMoment', () => {
  it('reads a date only as local midnight without time', () => {
    expect(parseMoment('2026-11-25', 'YYYY-MM-DD', 'hh:mm:ss')).toEqual({date: new Date(2026, 10, 25), hasTime: false})
  })

  it('reads a full and a partial time', () => {
    expect(parseMoment('2026-11-25 10:49:23', 'YYYY-MM-DD', 'hh:mm:ss')).toEqual({date: new Date(2026, 10, 25, 10, 49, 23), hasTime: true})
    expect(parseMoment('25.11.2026  10:49', 'DD.MM.YYYY', 'hh:mm:ss')).toEqual({date: new Date(2026, 10, 25, 10, 49, 0), hasTime: true})
  })

  it('returns undefined for invalid text', () => {
    expect(parseMoment('2026-11-25 25:00', 'YYYY-MM-DD', 'hh:mm:ss')).toBeUndefined()
    expect(parseMoment('2026-13-25', 'YYYY-MM-DD', 'hh:mm:ss')).toBeUndefined()
    expect(parseMoment('x 10:00', 'YYYY-MM-DD', 'hh:mm:ss')).toBeUndefined()
  })
})

describe('digits without separators', () => {
  it('parses a compact date', () => {
    expect(parseDate('20261231', 'YYYY-MM-DD')?.getDate()).toBe(31)
    expect(parseDate('31122026', 'DD.MM.YYYY')?.getMonth()).toBe(11)
    expect(parseDate('20261331', 'YYYY-MM-DD')).toBeUndefined()
  })
  it('parses compact moments', () => {
    const a = parseMoment('202512261233', 'YYYY-MM-DD', 'hh:mm:ss')
    expect(a?.hasTime).toBe(true)
    expect([a?.date.getFullYear(), a?.date.getMonth(), a?.date.getDate(), a?.date.getHours(), a?.date.getMinutes()]).toEqual([2025, 11, 26, 12, 33])
    const b = parseMoment('20251226123345', 'YYYY-MM-DD', 'hh:mm:ss')
    expect(b?.date.getSeconds()).toBe(45)
    expect(parseMoment('20261231 1233', 'YYYY-MM-DD', 'hh:mm:ss')?.date.getMinutes()).toBe(33)
    expect(parseMoment('20261231', 'YYYY-MM-DD', 'hh:mm:ss')?.hasTime).toBe(false)
    expect(parseMoment('202612312577', 'YYYY-MM-DD', 'hh:mm:ss')).toBeUndefined()
  })
})

describe('lenient date input', () => {
  // «сегодня» в тестах - 27.11.2026
  const now = new Date(2026, 10, 27, 15, 0, 0)
  const ymd = (d: Date | undefined): number[] | undefined => (d ? [d.getFullYear(), d.getMonth() + 1, d.getDate()] : undefined)

  it.each([
    ['5', 'DD.MM.YYYY', [2026, 11, 5]],
    ['5.3', 'DD.MM.YYYY', [2026, 3, 5]],
    ['5.3.25', 'DD.MM.YYYY', [2025, 3, 5]],
    ['050325', 'DD.MM.YYYY', [2025, 3, 5]],
    ['0503', 'DD.MM.YYYY', [2026, 3, 5]],
    ['05.03.2025', 'DD.MM.YYYY', [2025, 3, 5]],
    ['03-05', 'YYYY-MM-DD', [2026, 3, 5]],
    ['5', 'YYYY-MM-DD', [2026, 11, 5]],
    ['25-3-5', 'YYYY-MM-DD', [2025, 3, 5]],
    ['250305', 'YYYY-MM-DD', [2025, 3, 5]],
    ['3/5', 'MM/DD/YYYY', [2026, 3, 5]],
    ['5.3', 'DD.MM.YY', [2026, 3, 5]],
    ['050325', 'DD.MM.YY', [2025, 3, 5]],
    ['05032025', 'DD.MM.YY', [2025, 3, 5]],
    ['5.3.99', 'DD.MM.YYYY', [1999, 3, 5]],
    ['5.3.76', 'DD.MM.YYYY', [2076, 3, 5]],
    ['5.3.77', 'DD.MM.YYYY', [1977, 3, 5]],
  ])('%s by %s -> %j', (text, format, expected) => {
    expect(ymd(parseDate(text, format, now))).toEqual(expected)
  })

  it.each([
    ['31.02', 'DD.MM.YYYY'],
    ['32', 'DD.MM.YYYY'],
    ['5.13', 'DD.MM.YYYY'],
    ['123', 'DD.MM.YYYY'],
    ['5.3.202', 'DD.MM.YYYY'],
    ['5a', 'DD.MM.YYYY'],
  ])('rejects %j by %j', (text, format) => {
    expect(parseDate(text, format, now)).toBeUndefined()
  })

  it('expands a short year within +/-50 years of now', () => {
    expect(expandYear(26, now)).toBe(2026)
    expect(expandYear(0, now)).toBe(2000)
    expect(expandYear(76, now)).toBe(2076)
    expect(expandYear(77, now)).toBe(1977)
    expect(expandYear(30, new Date(2090, 0, 1))).toBe(2130)
    expect(expandYear(50, new Date(2090, 0, 1))).toBe(2050)
  })

  it('round-trips the YY format', () => {
    expect(formatDate(parseDate('05.03.25', 'DD.MM.YY', now)!, 'DD.MM.YY')).toBe('05.03.25')
  })

  it('completes the date part of a moment and keeps the loose time', () => {
    expect(parseMoment('5 10:49', 'DD.MM.YYYY', 'hh:mm:ss', now)).toEqual({date: new Date(2026, 10, 5, 10, 49, 0), hasTime: true})
    expect(parseMoment('5.3.25 10', 'DD.MM.YYYY', 'hh:mm:ss', now)).toEqual({date: new Date(2025, 2, 5, 10, 0, 0), hasTime: true})
    expect(parseMoment('5.3', 'DD.MM.YYYY', 'hh:mm:ss', now)).toEqual({date: new Date(2026, 2, 5), hasTime: false})
    expect(parseMoment('0503251233', 'DD.MM.YY', 'hh:mm:ss', now)?.date).toEqual(new Date(2025, 2, 5, 12, 33, 0))
    expect(parseMoment('05032025', 'DD.MM.YY', 'hh:mm:ss', now)).toEqual({date: new Date(2025, 2, 5), hasTime: false})
    expect(parseMoment('31.02 10:00', 'DD.MM.YYYY', 'hh:mm:ss', now)).toBeUndefined()
  })
})
