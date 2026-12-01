import {describe, expect, it} from 'vitest'
import {IncomeExpenseSplit} from '@/api/gen/income_expense'
import {
  applyIncomeExpenseCodes, changeIncomeExpenseView, dateOfYmd, defaultIncomeExpensePeriod, defaultSplit, emptyIncomeExpenseParams, INCOME_EXPENSE_VIEWS,
  type IncomeExpenseParams, toIncomeExpenseCodes, toIncomeExpenseRequest, withDisplayDate,
} from './incomeExpense'

const F = 'YYYY-MM-DD'

describe('income expense params', () => {
  it('defaults: sunburst view without split', () => {
    expect(emptyIncomeExpenseParams()).toEqual({dateFrom: '', dateTo: '', view: 'sunburst', split: 'none'})
  })

  it('view change always resets the split to the view default', () => {
    const expected = {donut: 'none', bars: 'none', stacked: 'month', versus: 'month', treemap: 'none', sunburst: 'none', sankey: 'none'}
    for (const v of INCOME_EXPENSE_VIEWS) expect(defaultSplit(v)).toBe(expected[v])
    const p: IncomeExpenseParams = {...emptyIncomeExpenseParams(), split: 'day'}
    changeIncomeExpenseView(p, 'stacked')
    expect(p).toMatchObject({view: 'stacked', split: 'month'})
    p.split = 'week'
    changeIncomeExpenseView(p, 'stacked')
    expect(p.split).toBe('month')
    changeIncomeExpenseView(p, 'treemap')
    expect(p.split).toBe('none')
  })

  it('default period: from the day after the last close, else from Jan 1; to today', () => {
    const now = new Date(2026, 11, 1, 15, 30)
    expect(defaultIncomeExpensePeriod(now, '20261031', F)).toEqual({dateFrom: '2026-11-01', dateTo: '2026-12-01'})
    expect(defaultIncomeExpensePeriod(now, '20251231', F)).toEqual({dateFrom: '2026-01-01', dateTo: '2026-12-01'})
    expect(defaultIncomeExpensePeriod(now, '0', F)).toEqual({dateFrom: '2026-01-01', dateTo: '2026-12-01'})
  })

  it('saves codes: dates as YYYYMMDD numbers, view and split as string codes', () => {
    expect(toIncomeExpenseCodes({dateFrom: '2026-01-05', dateTo: '2026-12-01', view: 'stacked', split: 'week'}, F))
      .toEqual({date_from: 20260105, date_to: 20261201, view: 'stacked', split: 'week'})
    expect(toIncomeExpenseCodes({...emptyIncomeExpenseParams(), dateFrom: '2026-01-05'}, F)).toEqual({date_from: 20260105, date_to: null, view: 'sunburst', split: 'none'})
    expect(toIncomeExpenseCodes({...emptyIncomeExpenseParams(), dateTo: 'abc'}, F)).toBeUndefined()
  })

  it('restores saved codes over the defaults; the split is not reset by the saved view', () => {
    const p = {...emptyIncomeExpenseParams(), dateFrom: '2026-01-01', dateTo: '2026-12-01'}
    applyIncomeExpenseCodes(p, {date_from: 20260301, date_to: 20260331, view: 'versus', split: 'day', extra: 1}, F)
    expect(p).toEqual({dateFrom: '2026-03-01', dateTo: '2026-03-31', view: 'versus', split: 'day'})
  })

  it('skips unknown, empty and invalid saved values', () => {
    const base = {...emptyIncomeExpenseParams(), dateFrom: '2026-01-01', dateTo: '2026-12-01'}
    const p = {...base}
    applyIncomeExpenseCodes(p, {date_from: null, date_to: 20261340, view: 'pie', split: 'year'}, F)
    expect(p).toEqual(base)
    applyIncomeExpenseCodes(p, {date_from: '20260301', date_to: 20260301120000, view: 1, split: null}, F)
    expect(p).toEqual(base)
  })

  it('builds the request only with both dates readable', () => {
    expect(toIncomeExpenseRequest({dateFrom: '2026-01-01', dateTo: '2026-12-01', view: 'stacked', split: 'month'}, F))
      .toEqual({date_from: '20260101', date_to: '20261201', split: IncomeExpenseSplit.INCOME_EXPENSE_SPLIT_MONTH})
    expect(toIncomeExpenseRequest({...emptyIncomeExpenseParams(), dateFrom: '2026-01-01'}, F)).toBeUndefined()
    expect(toIncomeExpenseRequest({...emptyIncomeExpenseParams(), dateFrom: 'x', dateTo: '2026-01-01'}, F)).toBeUndefined()
    expect(toIncomeExpenseRequest({...emptyIncomeExpenseParams(), dateFrom: '2026-01-01', dateTo: '2026-01-31'}, F)?.split).toBe(IncomeExpenseSplit.INCOME_EXPENSE_SPLIT_UNSPECIFIED)
  })

  it('formats the violation date param with the user date format', () => {
    const v = {field: 'date_to', key: 'k', message: 'm', params: {from: 'EUR', to: 'USD', date: '20260305'}}
    expect(withDisplayDate(v, 'DD.MM.YYYY').params).toEqual({from: 'EUR', to: 'USD', date: '05.03.2026'})
    expect(withDisplayDate({...v, params: {}}, F).params).toEqual({})
  })

  it('reads YYYYMMDD codes', () => {
    expect(dateOfYmd('20260229')).toBeUndefined()
    expect(dateOfYmd(0)).toBeUndefined()
    expect(dateOfYmd('20240229')).toEqual(new Date(2024, 1, 29))
  })
})
