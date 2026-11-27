import {describe, expect, it} from 'vitest'
import {currencyCode, currencyLabel, locationLabel} from './refs'

describe('refs labels', () => {
  it('currency: code name for fields, code for columns', () => {
    expect(currencyLabel({id: 'USD', name: 'US Dollar'})).toBe('USD US Dollar')
    expect(currencyLabel({id: 'UZS'})).toBe('UZS')
    expect(currencyLabel(undefined)).toBe('')
    expect(currencyCode({id: 'USD', name: 'US Dollar'})).toBe('USD')
  })
  it('location: code name, empty ref is blank', () => {
    expect(locationLabel({id: '1', code: 'W1', name: 'Main'})).toBe('W1 Main')
    expect(locationLabel({id: '0', code: '', name: ''})).toBe('')
    expect(locationLabel(undefined)).toBe('')
  })
})
