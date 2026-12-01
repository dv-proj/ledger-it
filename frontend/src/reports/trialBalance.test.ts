import {describe, expect, it} from 'vitest'
import {PostedFilter} from '@/api/gen/batch'
import type {TrialBalanceRow} from '@/api/gen/trial_balance'
import {
  applyTrialBalanceCodes, canCollapse, emptyTrialBalanceParams, rowIndent, splitSigned, toTrialBalanceCodes, toTrialBalanceRequest, trialBalanceDepth,
  trialBalanceRow, trialBalanceRowsWithTurnover, trialBalanceTotalRow, type TrialBalanceViewRow, visibleTrialBalanceRows,
} from './trialBalance'

const usd = {id: 'USD', symbol: '$', name: 'US dollar', denom: 100}
const fmt = {decimalSeparator: '.', codeSeparator: ':', noAnalyticSet: 'No analytics'}

const row = (over: Partial<TrialBalanceRow> = {}): TrialBalanceRow => ({
  account: {id: '7', full_code: '10~2', name: 'Cash'}, level: 1, is_leaf: true, currency: usd, is_analytic: false, analytic_set: undefined,
  opening: '0', debit: '0', credit: '0', closing: '0', ...over,
})

// Строка таблицы для проверки видимости: счет id на уровне level; a - строка аналитик счета
const view = (id: string, level: number, isLeaf = true, isAnalytic = false): TrialBalanceViewRow => ({
  key: `${id}${isAnalytic ? 'a' : ''}`, accountId: id, level, isLeaf, isAnalytic, label: id, currency: 'USD',
  openingDebit: '', openingCredit: '', debit: '', credit: '', closingDebit: '', closingCredit: '',
})

describe('trial balance params', () => {
  it('defaults: no dates, all accounts, posted only, no analytics, no zero rows, all levels', () => {
    expect(emptyTrialBalanceParams()).toEqual({dateFrom: '', dateTo: '', accountId: '', posted: PostedFilter.POSTED_FILTER_YES, byAnalytics: false, includeZero: false, onlyTurnover: false, level: 0})
  })

  it('saves codes: ids and dates as numbers, posted as a string code, all levels as null', () => {
    expect(toTrialBalanceCodes({...emptyTrialBalanceParams(), dateFrom: '2026-11-01', accountId: '7', posted: PostedFilter.POSTED_FILTER_UNSPECIFIED, byAnalytics: true}, 'YYYY-MM-DD', 'hh:mm:ss'))
      .toEqual({account_id: 7, date_from: 20261101, date_to: null, posted: 'any', by_analytics: true, include_zero: false, only_turnover: false, level: null})
    expect(toTrialBalanceCodes({...emptyTrialBalanceParams(), level: 2, includeZero: true, onlyTurnover: true}, 'YYYY-MM-DD', '')).toMatchObject({level: 2, include_zero: true, only_turnover: true, account_id: null})
    expect(toTrialBalanceCodes({...emptyTrialBalanceParams(), dateTo: 'abc'}, 'YYYY-MM-DD', '')).toBeUndefined()
  })

  it('restores saved codes over the defaults and skips unknown or invalid values', () => {
    const p = {...emptyTrialBalanceParams(), dateFrom: '2026-12-01', dateTo: '2026-12-31'}
    applyTrialBalanceCodes(p, {account_id: 7, date_from: 20260105, date_to: null, posted: 'no', by_analytics: true, include_zero: true, only_turnover: true, level: 3, extra: 1}, 'YYYY-MM-DD', '')
    expect(p).toEqual({dateFrom: '2026-01-05', dateTo: '', accountId: '7', posted: PostedFilter.POSTED_FILTER_NO, byAnalytics: true, includeZero: true, onlyTurnover: true, level: 3})

    const q = {...emptyTrialBalanceParams(), dateFrom: '2026-12-01', level: 2}
    applyTrialBalanceCodes(q, {account_id: 'x', date_from: 20261340, posted: 'maybe', by_analytics: 1, include_zero: 'yes', only_turnover: 'yes', level: -1}, 'YYYY-MM-DD', '')
    expect(q).toEqual({...emptyTrialBalanceParams(), dateFrom: '2026-12-01', level: 2})
    applyTrialBalanceCodes(q, {level: null}, 'YYYY-MM-DD', '')
    expect(q.level).toBe(0)
  })

  it('builds the request: the end date covers the whole day, empty values mean no bound and all accounts', () => {
    const req = toTrialBalanceRequest({...emptyTrialBalanceParams(), dateFrom: '2026-11-01', dateTo: '2026-11-30', accountId: '7', byAnalytics: true, includeZero: true}, 'YYYY-MM-DD')!
    const local = (y: number, m: number, d: number, h: number, mi: number, s: number) => {
      const x = new Date(y, m, d, h, mi, s)
      const p = (n: number) => String(n).padStart(2, '0')
      return `${x.getUTCFullYear()}${p(x.getUTCMonth() + 1)}${p(x.getUTCDate())}${p(x.getUTCHours())}${p(x.getUTCMinutes())}${p(x.getUTCSeconds())}`
    }
    expect(req).toEqual({date_from: local(2026, 10, 1, 0, 0, 0), date_to: local(2026, 10, 30, 23, 59, 59), posted: PostedFilter.POSTED_FILTER_YES, account_id: '7', by_analytics: true, include_zero: true})
    expect(toTrialBalanceRequest(emptyTrialBalanceParams(), 'YYYY-MM-DD')).toEqual({date_from: '0', date_to: '0', posted: PostedFilter.POSTED_FILTER_YES, account_id: '0', by_analytics: false, include_zero: false})
    expect(toTrialBalanceRequest({...emptyTrialBalanceParams(), dateFrom: 'abc'}, 'YYYY-MM-DD')).toBeUndefined()
  })
})

describe('splitSigned', () => {
  it('puts a positive balance into debit and the absolute negative one into credit; zero is empty', () => {
    expect(splitSigned('123456', 100, '.')).toEqual({debit: '1 234.56', credit: ''})
    expect(splitSigned('-500', 100, ',')).toEqual({debit: '', credit: '5,00'})
    expect(splitSigned('0', 100, '.')).toEqual({debit: '', credit: ''})
  })
})

describe('trialBalanceRow', () => {
  it('shows the account with full code and splits opening and closing', () => {
    expect(trialBalanceRow(row({opening: '-1000', debit: '2500', credit: '500', closing: '1000'}), fmt)).toEqual({
      key: '7:USD', accountId: '7', level: 1, isLeaf: true, isAnalytic: false, label: '10:2 Cash', currency: 'USD',
      openingDebit: '', openingCredit: '10.00', debit: '25.00', credit: '5.00', closingDebit: '10.00', closingCredit: '',
    })
  })

  it('shows the analytic set or the no-analytics text', () => {
    const a = trialBalanceRow(row({is_analytic: true, analytic_set: {id: '3', code: 'C~1', name: 'Acme'}}), fmt)
    expect([a.key, a.label, a.isAnalytic]).toEqual(['7:USD:a3', 'C:1 Acme', true])
    expect(trialBalanceRow(row({is_analytic: true, analytic_set: {id: '0', code: '', name: ''}}), fmt).label).toBe('No analytics')
  })
})

describe('trialBalanceTotalRow', () => {
  it('formats the totals by the currency denom', () => {
    expect(trialBalanceTotalRow({currency: usd, opening_debit: '100', opening_credit: '0', debit: '2000', credit: '50', closing_debit: '1850', closing_credit: '200'}, ','))
      .toEqual({currency: 'USD', openingDebit: '1,00', openingCredit: '', debit: '20,00', credit: '0,50', closingDebit: '18,50', closingCredit: '2,00'})
  })
})

describe('visibleTrialBalanceRows', () => {
  // 1 (корень) -> 11 (с аналитикой) -> 111; 1 в двух валютах; 2 - корень-лист
  const rows = [view('1', 0, false), view('1', 0, false, true), view('1', 0, false), view('11', 1, false), view('11', 1, false, true), view('111', 2), view('2', 0)]
  const keys = (r: TrialBalanceViewRow[]) => r.map((x) => x.key)

  it('shows all rows without collapse and level limit', () => {
    expect(visibleTrialBalanceRows(rows, new Set(), 0)).toEqual(rows)
  })

  it('collapsing an account hides its subaccounts and its analytics in every currency', () => {
    expect(keys(visibleTrialBalanceRows(rows, new Set(['1']), 0))).toEqual(['1', '1', '2'])
    expect(keys(visibleTrialBalanceRows(rows, new Set(['11']), 0))).toEqual(['1', '1a', '1', '11', '2'])
  })

  it('the level limit hides deeper accounts with their analytics', () => {
    expect(keys(visibleTrialBalanceRows(rows, new Set(), 1))).toEqual(['1', '1a', '1', '2'])
    expect(keys(visibleTrialBalanceRows(rows, new Set(), 2))).toEqual(['1', '1a', '1', '11', '11a', '2'])
  })

  it('only-turnover filter keeps rows with debit or credit turnover', () => {
    const r = [{...view('1', 0, false), debit: '5.00'}, view('1', 0, false, true), {...view('11', 1), credit: '1.00'}, {...view('2', 0), openingDebit: '3.00', closingDebit: '3.00'}]
    expect(keys(trialBalanceRowsWithTurnover(r))).toEqual(['1', '11'])
  })

  it('depth, indent and collapse toggle', () => {
    expect(trialBalanceDepth(rows)).toBe(3)
    expect(trialBalanceDepth([])).toBe(0)
    expect(rowIndent(view('111', 2), 1)).toBe(1)
    expect(rowIndent(view('11', 1, false, true), 0)).toBe(2)
    expect([canCollapse(view('1', 0, false)), canCollapse(view('111', 2)), canCollapse(view('1', 0, false, true))]).toEqual([true, false, false])
  })
})
