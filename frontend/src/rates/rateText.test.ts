import {describe, expect, it} from 'vitest'
import {rateText} from './rateText'

const side = (id: string, amount: string, denom = 100) => ({id, amount, denom})

describe('rateText', () => {
  it('takes the more expensive currency as 1 (from is more expensive)', () => {
    // 100.00 USD = 1195075.00 UZS
    expect(rateText(side('USD', '10000'), side('UZS', '119507500'), '.')).toBe('1 USD = 11\u00A0950.75 UZS')
  })

  it('takes the more expensive currency as 1 (to is more expensive)', () => {
    // 1195075.00 UZS = 100.00 USD
    expect(rateText(side('UZS', '119507500'), side('USD', '10000'), '.')).toBe('1 USD = 11\u00A0950.75 UZS')
  })

  it('uses the DB decimal separator and trims trailing zeros', () => {
    expect(rateText(side('EUR', '100'), side('USD', '110'), ',')).toBe('1 EUR = 1,1 USD')
  })

  it('shows a whole number without a fraction', () => {
    expect(rateText(side('EUR', '100'), side('USD', '200'), '.')).toBe('1 EUR = 2 USD')
  })

  it('treats an equal value as 1 from-currency', () => {
    expect(rateText(side('EUR', '100'), side('USD', '100'), '.')).toBe('1 EUR = 1 USD')
  })

  it('accounts for different denominators of the currencies', () => {
    // 100 JPY (denom 1) = 0.65 USD (denom 100)
    expect(rateText(side('JPY', '100', 1), side('USD', '65', 100), '.')).toBe('1 USD = 153.846154 JPY')
  })

  it('rounds to six decimals', () => {
    expect(rateText(side('AAA', '3'), side('BBB', '20000'), '.')).toBe('1 AAA = 6\u00A0666.666667 BBB')
  })

  it('does not lose precision on large amounts', () => {
    expect(rateText(side('AAA', '9223372036854775807'), side('BBB', '9223372036854775806'), '.')).toBe('1 BBB = 1 AAA')
  })

  it('returns an empty string for non-positive or invalid amounts', () => {
    expect(rateText(side('A', '0'), side('B', '5'), '.')).toBe('')
    expect(rateText(side('A', '5'), side('B', '0'), '.')).toBe('')
    expect(rateText(side('A', 'x'), side('B', '5'), '.')).toBe('')
  })

  it('falls back to a dot for an empty separator', () => {
    expect(rateText(side('A', '100'), side('B', '250'), '')).toBe('1 A = 2.5 B')
  })
})
