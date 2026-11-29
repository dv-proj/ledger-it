import {describe, expect, it} from 'vitest'
import type {AccountActivityLine} from '@/api/gen/account_activity'
import {activityRow, activityTotalRow, currentMonthRange, emptyActivityParams, toActivityRequest} from './accountActivity'

const usd = {id: 'USD', symbol: '$', name: 'US dollar', denom: 100}

const line = (over: Partial<AccountActivityLine> = {}): AccountActivityLine => ({
  trans_id: '11',
  batch_id: '5',
  date_time: '20261103101500',
  operation: {id: 'general', label: 'General', is_auto: false},
  posted: true,
  batch_notes: 'Rent',
  account: {id: '7', full_code: '10~2', name: 'Cash'},
  currency: usd,
  amount: '123456',
  counterparty: {id: '0', full_code: '', name: ''},
  note: '',
  location: undefined,
  item: undefined,
  qty: '0',
  ...over,
})

const fmt = {decimalSeparator: '.', codeSeparator: ':', dateTime: (s: string) => `dt${s}`}

describe('currentMonthRange', () => {
  it('spans the first to the last day of the month', () => {
    expect(currentMonthRange(new Date(2026, 1, 14), 'DD.MM.YYYY')).toEqual({dateFrom: '01.02.2026', dateTo: '28.02.2026'})
    expect(currentMonthRange(new Date(2026, 11, 31), 'YYYY-MM-DD')).toEqual({dateFrom: '2026-12-01', dateTo: '2026-12-31'})
  })
})

describe('toActivityRequest', () => {
  it('converts local dates to stamps; the end date includes the whole day', () => {
    const req = toActivityRequest({dateFrom: '2026-11-01', dateTo: '2026-11-30', accountId: '7', excludeSubaccounts: true, includeUnposted: true}, 'YYYY-MM-DD', 'hh:mm:ss')!
    expect(req.account_id).toBe('7')
    expect(req.exclude_subaccounts).toBe(true)
    expect(req.include_unposted).toBe(true)
    // локальное время переводится в UTC: проверяется через тот же перевод
    const local = (y: number, m: number, d: number, h: number, mi: number, s: number) => {
      const x = new Date(y, m, d, h, mi, s)
      const p = (n: number) => String(n).padStart(2, '0')
      return `${x.getUTCFullYear()}${p(x.getUTCMonth() + 1)}${p(x.getUTCDate())}${p(x.getUTCHours())}${p(x.getUTCMinutes())}${p(x.getUTCSeconds())}`
    }
    expect(req.date_from).toBe(local(2026, 10, 1, 0, 0, 0))
    expect(req.date_to).toBe(local(2026, 10, 30, 23, 59, 59))
  })

  it('sends empty values as no bound and no account', () => {
    expect(toActivityRequest(emptyActivityParams(), 'YYYY-MM-DD')).toEqual({account_id: '0', date_from: '0', date_to: '0', exclude_subaccounts: false, include_unposted: false})
  })

  it('returns undefined for an unreadable date', () => {
    expect(toActivityRequest({...emptyActivityParams(), dateTo: 'abc'}, 'YYYY-MM-DD')).toBeUndefined()
  })
})

describe('activityRow', () => {
  it('puts a positive amount into debit', () => {
    expect(activityRow(line(), fmt)).toEqual({
      key: '11', batchId: '5', dateTime: 'dt20261103101500', operation: 'General', account: '10:2 Cash', counterparty: '', notes: 'Rent',
      debit: '1 234.56', credit: '', currency: 'USD', posted: true,
    })
  })

  it('puts a negative amount into credit without the sign, joins notes and shows the counterparty', () => {
    const r = activityRow(line({amount: '-500', note: 'part', posted: false, counterparty: {id: '3', full_code: 'C~1', name: 'Acme'}}), fmt)
    expect([r.debit, r.credit, r.notes, r.counterparty, r.posted]).toEqual(['', '5.00', 'Rent / part', 'C:1 Acme', false])
  })
})

describe('activityTotalRow', () => {
  it('formats totals by the currency denom keeping the sign', () => {
    expect(activityTotalRow({currency: usd, opening: '-100', debit: '2000', credit: '50', closing: '1850', line_count: 2}, ',')).toEqual({
      currency: 'USD', opening: '-1,00', debit: '20,00', credit: '0,50', closing: '18,50',
    })
  })
})
