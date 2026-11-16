import {describe, expect, it} from 'vitest'
import {formatMinor, fractionDigits, limitAmountInput, parseMinor} from './amount'

describe('fractionDigits', () => {
  it.each([[1, 0], [10, 1], [100, 2], [1000000, 6]])('denom %i -> %i digits', (denom, digits) => {
    expect(fractionDigits(denom)).toBe(digits)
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
    ['12.5', 0, '.', '125'],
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
