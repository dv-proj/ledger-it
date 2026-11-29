import {describe, expect, it} from 'vitest'
import type {AccountActivityLine} from '@/api/gen/account_activity'
import {PostedFilter} from '@/api/gen/batch'
import {activityRow, activityTotalRow, currentMonthRange, emptyActivityParams, markBatchHeads, toActivityRequest} from './accountActivity'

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
  balance_before: '-10000',
  balance_after: '113456',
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
    const req = toActivityRequest({dateFrom: '2026-11-01', dateTo: '2026-11-30', accountId: '7', excludeSubaccounts: true, posted: PostedFilter.POSTED_FILTER_NO}, 'YYYY-MM-DD', 'hh:mm:ss')!
    expect(req.account_id).toBe('7')
    expect(req.exclude_subaccounts).toBe(true)
    expect(req.posted).toBe(PostedFilter.POSTED_FILTER_NO)
    // локальное время переводится в UTC: проверяется через тот же перевод
    const local = (y: number, m: number, d: number, h: number, mi: number, s: number) => {
      const x = new Date(y, m, d, h, mi, s)
      const p = (n: number) => String(n).padStart(2, '0')
      return `${x.getUTCFullYear()}${p(x.getUTCMonth() + 1)}${p(x.getUTCDate())}${p(x.getUTCHours())}${p(x.getUTCMinutes())}${p(x.getUTCSeconds())}`
    }
    expect(req.date_from).toBe(local(2026, 10, 1, 0, 0, 0))
    expect(req.date_to).toBe(local(2026, 10, 30, 23, 59, 59))
  })

  it('sends empty values as no bound and no account; posted only by default', () => {
    expect(toActivityRequest(emptyActivityParams(), 'YYYY-MM-DD')).toEqual({account_id: '0', date_from: '0', date_to: '0', exclude_subaccounts: false, posted: PostedFilter.POSTED_FILTER_YES})
  })

  it('passes all and unposted filters as is', () => {
    expect(toActivityRequest({...emptyActivityParams(), posted: PostedFilter.POSTED_FILTER_UNSPECIFIED}, 'YYYY-MM-DD')!.posted).toBe(PostedFilter.POSTED_FILTER_UNSPECIFIED)
  })

  it('returns undefined for an unreadable date', () => {
    expect(toActivityRequest({...emptyActivityParams(), dateTo: 'abc'}, 'YYYY-MM-DD')).toBeUndefined()
  })
})

describe('activityRow', () => {
  it('puts a positive amount into debit', () => {
    expect(activityRow(line(), fmt)).toEqual({
      key: '11', batchId: '5', dateTime: 'dt20261103101500', operation: 'General', posted: true, batchNotes: 'Rent', batchHead: true, transId: '11',
      account: '10:2', balanceBefore: '-100.00', debit: '1\u00a0234.56', credit: '', balanceAfter: '1\u00a0134.56', currency: 'USD', counterparty: '', location: '', item: '', qty: '', unit: '', note: '',
    })
  })

  it('puts a negative amount into credit without the sign and shows the counterparty and the note', () => {
    const r = activityRow(line({amount: '-500', note: 'part', posted: false, counterparty: {id: '3', full_code: 'C~1', name: 'Acme'}}), fmt)
    expect([r.debit, r.credit, r.batchNotes, r.counterparty, r.posted]).toEqual(['', '5.00', 'Rent', 'C:1 Acme', false])
  })

  it('shows location, item, signed quantity by the unit denom and the unit', () => {
    const item = {id: '9', sku: '', name: 'Bolt', group_full_code: '', type: undefined, unit: {id: '2', code: 'kg', name: 'Kilogram', denom: 1000}}
    const r = activityRow(line({location: {id: '4', code: 'W1', name: 'Main'}, item, qty: '1500'}), fmt)
    expect([r.location, r.item, r.qty, r.unit]).toEqual(['W1 Main', 'Bolt', '+1.500', 'kg'])
    expect(activityRow(line({item, qty: '-2000'}), fmt).qty).toBe('-2.000')
  })
})

describe('markBatchHeads', () => {
  it('marks only the first line of each consecutive group of one batch', () => {
    const rows = [line({trans_id: '1', batch_id: '5'}), line({trans_id: '2', batch_id: '5'}), line({trans_id: '3', batch_id: '6'}), line({trans_id: '4', batch_id: '5'})]
      .map((l) => activityRow(l, fmt))
    expect(markBatchHeads(rows).map((r) => r.batchHead)).toEqual([true, false, true, true])
    expect(markBatchHeads([])).toEqual([])
  })
})

describe('activityTotalRow', () => {
  it('formats totals by the currency denom keeping the sign', () => {
    expect(activityTotalRow({currency: usd, opening: '-100', debit: '2000', credit: '50', closing: '1850', line_count: 2}, ',')).toEqual({
      currency: 'USD', opening: '-1,00', debit: '20,00', credit: '0,50', closing: '18,50',
    })
  })
})
