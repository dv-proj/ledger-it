import {describe, expect, it} from 'vitest'
import {formatMoney, formatQuantity, formatScaled, limitQtyInput, parseScaled, scaledDigits} from './scaled'

describe('scaledDigits', () => {
  it('counts the fraction digits of a decimal denom', () => {
    expect([1, 10, 100, 1000, 1000000].map(scaledDigits)).toEqual([0, 1, 2, 3, 6])
  })
  it('uses the digits of denom-1 for a non-decimal denom', () => {
    expect([2, 60, 500].map(scaledDigits)).toEqual([1, 2, 3])
  })
})

describe('formatScaled', () => {
  it('shows the quantity by the unit denom with the DB separator', () => {
    expect(formatScaled('1500', 1000, ',')).toBe('1,500')
    expect(formatScaled('5', 1000, '.')).toBe('0.005')
    expect(formatScaled('7', 1, ',')).toBe('7')
    expect(formatScaled('1250', 100, '.')).toBe('12.50')
  })
  it('handles negative values and keeps the sign only for a non-zero result', () => {
    expect(formatScaled('-1500', 1000, '.')).toBe('-1.500')
    expect(formatScaled('-5', 1000, '.')).toBe('-0.005')
    expect(formatScaled('0', 1000, '.')).toBe('0.000')
  })
  it('does not lose precision above 2^53', () => {
    expect(formatScaled('9223372036854775807', 100, '.')).toBe('92233720368547758.07')
    expect(formatScaled('-9223372036854775808', 1000, ',')).toBe('-9223372036854775,808')
  })
  it('rounds a non-decimal denom away from zero', () => {
    expect(formatScaled('90', 60, '.')).toBe('1.50')
    expect(formatScaled('-1', 60, '.')).toBe('-0.02')
  })
  it('returns an empty text for a non-numeric value', () => {
    expect(formatScaled('', 100, '.')).toBe('')
    expect(formatScaled('1.5', 100, '.')).toBe('')
  })
})

describe('formatQuantity and formatMoney', () => {
  it('appends the unit code', () => {
    expect(formatQuantity('2500', {denom: 1000, code: 'kg'}, ',')).toBe('2,500 kg')
    expect(formatQuantity('3', {denom: 1, code: 'pcs'}, ',')).toBe('3 pcs')
    expect(formatQuantity('3', undefined, ',')).toBe('3')
  })
  it('appends the currency symbol or the code when there is no symbol', () => {
    expect(formatMoney('123456', {id: 'USD', denom: 100, symbol: '$'}, '.')).toBe('1\u00A0234.56 $')
    expect(formatMoney('-100', {id: 'UZS', denom: 1, symbol: ''}, '.')).toBe('-100 UZS')
  })
})

describe('parseScaled', () => {
  it('converts text to minimal units for denom 1, 100 and 1000', () => {
    expect(parseScaled('7', 1, ',')).toBe('7')
    expect(parseScaled('12,5', 100, ',')).toBe('1250')
    expect(parseScaled('12.50', 100, ',')).toBe('1250')
    expect(parseScaled('1,5', 1000, ',')).toBe('1500')
    expect(parseScaled('0,005', 1000, ',')).toBe('5')
  })
  it('keeps the sign and gives 0 for empty or zero input', () => {
    expect(parseScaled('-1,5', 1000, ',')).toBe('-1500')
    expect(parseScaled('-0', 1000, ',')).toBe('0')
    expect(parseScaled('', 1000, ',')).toBe('0')
    expect(parseScaled('-', 100, ',')).toBe('0')
  })
  it('does not lose precision above 2^53', () => {
    expect(parseScaled('92233720368547758.07', 100, '.')).toBe('9223372036854775807')
    expect(parseScaled('-9223372036854775,808', 1000, ',')).toBe('-9223372036854775808')
  })
  it('handles a non-decimal denom', () => {
    expect(parseScaled('1.50', 60, '.')).toBe('90')
  })
  it('is the inverse of formatScaled', () => {
    for (const denom of [1, 100, 1000]) {
      for (const raw of ['0', '5', '-5', '1234567', '-9007199254740993']) {
        expect(parseScaled(formatScaled(raw, denom, ','), denom, ',')).toBe(raw)
      }
    }
  })
})

describe('limitQtyInput', () => {
  it('allows a leading minus, digits and the limited fraction', () => {
    expect(limitQtyInput('-12,3456', 3, ',')).toBe('-12,345')
    expect(limitQtyInput('1a2-3', 0, ',')).toBe('123')
    expect(limitQtyInput('-1,5', 0, ',')).toBe('-1')
    expect(limitQtyInput('1,567', 2, ',')).toBe('1,56')
    expect(limitQtyInput('1,5', 60 > 1 ? scaledDigits(60) : 0, ',')).toBe('1,5')
    expect(limitQtyInput('-', 3, ',')).toBe('-')
    expect(limitQtyInput('12.5', 3, ',')).toBe('12,5')
  })
})

describe('grouping', () => {
  const nb = '\u00A0'
  it('groups money and quantities, keeps formatScaled ungrouped by default', () => {
    expect(formatMoney('123456789', {id: 'USD', denom: 100, symbol: '$'}, ',')).toBe(`1${nb}234${nb}567,89 $`)
    expect(formatQuantity('-1500000', {denom: 1000, code: 'kg'}, '.')).toBe(`-1${nb}500.000 kg`)
    expect(formatScaled('123456789', 100, '.')).toBe('1234567.89')
    expect(formatScaled('123456789', 100, '.', true)).toBe(`1${nb}234${nb}567.89`)
  })

  it('parses grouped quantities', () => {
    expect(parseScaled(`-1${nb}500.5`, 1000, '.')).toBe('-1500500')
    expect(parseScaled('1 500,5', 1000, ',')).toBe('1500500')
    expect(limitQtyInput(`-1${nb}500`, 0, '.')).toBe('-1500')
  })
})
