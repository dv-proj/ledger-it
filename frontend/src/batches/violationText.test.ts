import {describe, expect, it} from 'vitest'
import type {Violation} from '@/api/gen/ledger'
import {violationText} from './violationText'

const ctx = {language: 'en_US', decimalSeparator: ',', denomOf: (id: string) => ({USD: 100, UZS: 1})[id], dateTime: (s: string) => `at ${s}`}
const v = (key: string, params: Record<string, string>): Violation => ({field: 'lines', key, params, message: 'fallback'})

describe('violationText', () => {
  it('formats the unbalanced difference and falls back to the backend message', () => {
    expect(violationText(v('error.batch_unbalanced', {currency_id: 'USD', sum: '-150', denom: '100'}), ctx)).toContain('difference -1,50')
    expect(violationText(v('error.unknown_key', {}), ctx)).toBe('fallback')
  })

  it('formats the currency list of the max-currencies violation', () => {
    expect(violationText(v('error.batch_max_currencies', {currencies: 'EUR,USD,UZS'}), ctx)).toContain('at most two currencies')
  })
})
