import {describe, expect, it} from 'vitest'
import type {Violation} from '@/api/gen/ledger'
import {violationText} from './violationText'

const ctx = {language: 'en_US', decimalSeparator: ',', denomOf: (id: string) => ({USD: 100, UZS: 1})[id], dateTime: (s: string) => `at ${s}`}
const v = (key: string, params: Record<string, string>): Violation => ({field: 'lines', key, params, message: 'fallback'})

describe('violationText', () => {
  it('formats the amounts of a rate conflict by currency denom', () => {
    const text = violationText(v('error.batch_rate_conflict', {
      from: 'USD', to: 'UZS', date_time: '20260101000000', existing_from_amount: '10000', existing_to_amount: '120000', new_from_amount: '10000', new_to_amount: '130000',
    }), ctx)
    expect(text).toBe('An exchange rate USD / UZS already exists at at 20260101000000: 100,00 USD = 120000 UZS, but the operation implies 100,00 USD = 130000 UZS.')
  })

  it('formats the unbalanced difference and falls back to the backend message', () => {
    expect(violationText(v('error.batch_unbalanced', {currency_id: 'USD', sum: '-150', denom: '100'}), ctx)).toContain('difference -1,50')
    expect(violationText(v('error.unknown_key', {}), ctx)).toBe('fallback')
  })
})
