import {describe, expect, it} from 'vitest'
import {formatMinor, groupDigits, fractionDigits, limitAmountInput, parseMinor} from './amount'

describe('fractionDigits', () => {
  it.each([[1, 0], [10, 1], [100, 2], [1000000, 6]])('denom %i -> %i digits', (denom, digits) => {
    expect(fractionDigits(denom)).toBe(digits)
  })
})

describe('fractionDigits by denom', () => {
  it.each([[1, 0], [60, 2], [100, 2], [1000, 3]])('denom %i -> %i', (denom, digits) => {
    expect(fractionDigits(denom)).toBe(digits)
  })
})

describe('limitAmountInput typing and pasting', () => {
  it('typing a separator in a 0-decimal field is not accepted', () => {
    expect(limitAmountInput('1,', 0, ',')).toBe('1')
    expect(limitAmountInput('1.', 0, ',')).toBe('1')
  })
  it('pasting into a 0-decimal field cuts at the separator', () => {
    expect(limitAmountInput('1,5', 0, ',')).toBe('1')
  })
  it('typing stops accepting extra fraction digits', () => {
    let text = ''
    for (const ch of '1,567') text = limitAmountInput(text + ch, 2, ',')
    expect(text).toBe('1,56')
  })
  it('keeps a trailing separator while typing with decimals allowed', () => {
    expect(limitAmountInput('1,', 2, ',')).toBe('1,')
  })
})

describe('limitAmountInput', () => {
  it.each([
    ['12', 2, '.', '12'],
    ['12.345', 2, '.', '12.34'],
    ['12,5', 2, '.', '12.5'],
    ['12.5', 2, ',', '12,5'],
    ['1a2b', 2, '.', '12'],
    ['1.2.', 2, '.', '1.2'],
    ['1.2.3', 2, '.', '1.23'],
    ['12.', 2, '.', '12.'],
    ['.5', 2, '.', '.5'],
    ['12.5', 0, '.', '12'],
    ['1,5', 0, ',', '1'],
    ['1,', 0, ',', '1'],
    ['1,567', 2, ',', '1,56'],
    ['1,567', 3, ',', '1,567'],
    ['1,5678', 3, ',', '1,567'],
    ['1,567', 1, ',', '1,5'],
    ['-5', 2, '.', '5'],
  ])('%j with %i digits and %j -> %j', (text, digits, sep, expected) => {
    expect(limitAmountInput(text, digits, sep)).toBe(expected)
  })
})

describe('parseMinor', () => {
  it.each([
    ['1', 2, '.', '100'],
    ['1.5', 2, '.', '150'],
    ['1,05', 2, ',', '105'],
    ['0.01', 2, '.', '1'],
    ['11950.75', 2, '.', '1195075'],
    ['12', 0, '.', '12'],
    ['0.000001', 6, '.', '1'],
    ['', 2, '.', '0'],
    ['abc', 2, '.', '0'],
    ['.5', 2, '.', '50'],
    ['1.239', 2, '.', '123'],
  ])('%j (%i digits, %j) -> %j', (text, digits, sep, expected) => {
    expect(parseMinor(text, digits, sep)).toBe(expected)
  })

  it('keeps full precision above 2^53 (no floating point)', () => {
    expect(parseMinor('92233720368547758.07', 2, '.')).toBe('9223372036854775807')
  })
})

describe('formatMinor', () => {
  it.each([
    ['1195075', 2, '.', '11950.75'],
    ['5', 2, ',', '0,05'],
    ['100', 2, '.', '1.00'],
    ['12', 0, '.', '12'],
    ['1', 6, '.', '0.000001'],
    ['9223372036854775807', 2, '.', '92233720368547758.07'],
    ['-150', 2, '.', '-1.50'],
    ['x', 2, '.', ''],
  ])('%j (%i digits, %j) -> %j', (minor, digits, sep, expected) => {
    expect(formatMinor(minor, digits, sep)).toBe(expected)
  })

  it('round-trips with parseMinor', () => {
    expect(parseMinor(formatMinor('123456789', 2, ','), 2, ',')).toBe('123456789')
  })
})

describe('grouping', () => {
  const nb = '\u00A0'
  it('groups the integer part only for display', () => {
    expect(formatMinor('0', 2, '.', true)).toBe('0.00')
    expect(formatMinor('99900', 2, '.', true)).toBe('999.00')
    expect(formatMinor('100000', 2, '.', true)).toBe(`1${nb}000.00`)
    expect(formatMinor('1234567', 2, ',', true)).toBe(`12${nb}345,67`)
    expect(formatMinor('-1234567', 0, '.', true)).toBe(`-1${nb}234${nb}567`)
    expect(formatMinor('-1234567', 0, '.')).toBe('-1234567')
    expect(groupDigits('999')).toBe('999')
  })

  it('parses grouped text with regular and non-breaking spaces', () => {
    expect(parseMinor(`12${nb}345,67`, 2, ',')).toBe('1234567')
    expect(parseMinor('1 234 567', 0, '.')).toBe('1234567')
    expect(limitAmountInput(`1${nb}234.5`, 2, '.')).toBe('1234.5')
  })
})
