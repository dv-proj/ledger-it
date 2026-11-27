import {describe, expect, it} from 'vitest'
import {acc, usd, uzs} from './testData'
import {accountCurrencyLabel, displayMinor, formatBalance, isNegative, missingRatesText, parentOf, visibleAccounts} from './tree'

// 1 -> (2 -> 3), 4; 5
const tree = [acc('1', '0', 0, {has_children: true}), acc('2', '1', 1, {has_children: true}), acc('3', '2', 2), acc('4', '1', 1), acc('5', '0', 0)]

describe('visibleAccounts', () => {
  it('shows everything when nothing is collapsed', () => {
    expect(visibleAccounts(tree, new Set()).map((a) => a.id)).toEqual(['1', '2', '3', '4', '5'])
  })
  it('hides all descendants of a collapsed account', () => {
    expect(visibleAccounts(tree, new Set(['1'])).map((a) => a.id)).toEqual(['1', '5'])
  })
  it('hides only the subtree of a collapsed nested account', () => {
    expect(visibleAccounts(tree, new Set(['2'])).map((a) => a.id)).toEqual(['1', '2', '4', '5'])
  })
})

describe('formatBalance', () => {
  it('uses the denom digits, separator and symbol', () => {
    expect(formatBalance('123456', usd, ',')).toBe('1\u00A0234,56 $')
    expect(formatBalance('-5', usd, '.')).toBe('-0.05 $')
  })
  it('falls back to the currency id and keeps big values exact', () => {
    expect(formatBalance('9223372036854775807', uzs, ',')).toBe('9\u00A0223\u00A0372\u00A0036\u00A0854\u00A0775\u00A0807 UZS')
  })
  it('returns empty text for a non-numeric value', () => {
    expect(formatBalance('x', usd, ',')).toBe('')
  })
})

describe('helpers', () => {
  it('detects negatives', () => {
    expect(isNegative('-1')).toBe(true)
    expect(isNegative('0')).toBe(false)
  })
  it('lists missing pairs', () => {
    expect(missingRatesText([{from_currency_id: 'USD', to_currency_id: 'UZS'}, {from_currency_id: 'EUR', to_currency_id: 'UZS'}])).toBe('USD → UZS, EUR → UZS')
  })
  it('labels currency and finds parent', () => {
    expect(accountCurrencyLabel(usd)).toBe('USD US Dollar')
    expect(parentOf(tree, tree[2]!)?.id).toBe('2')
    expect(parentOf(tree, tree[0]!)).toBeUndefined()
  })
})

describe('displayMinor', () => {
  it('flips the sign only for inverted kinds and keeps zero', () => {
    expect(displayMinor('500', true)).toBe('-500')
    expect(displayMinor('-500', true)).toBe('500')
    expect(displayMinor('0', true)).toBe('0')
    expect(displayMinor('-0', true)).toBe('-0')
    expect(displayMinor('-500', false)).toBe('-500')
  })
})
