import {describe, expect, it} from 'vitest'
import en from '../../../internal/i18n/locales/en_US.json'
import type {MessageKey} from '@/i18n'
import type {TrialBalanceTotalRow, TrialBalanceViewRow} from './trialBalance'
import {trialBalanceFileName, trialBalanceHtml, type TrialBalanceDocInput} from './trialBalanceHtml'

const t = (key: MessageKey): string => (en as Record<string, string>)[key] ?? key

const row = (over: Partial<TrialBalanceViewRow> = {}): TrialBalanceViewRow => ({
  key: '1:USD', accountId: '1', level: 0, isLeaf: false, isAnalytic: false, label: '10 Cash', currency: 'USD',
  openingDebit: '10.00', openingCredit: '', debit: '5.00', credit: '1.00', closingDebit: '14.00', closingCredit: '', ...over,
})
const totals: TrialBalanceTotalRow[] = [{currency: 'USD', openingDebit: '10.00', openingCredit: '', debit: '5.00', credit: '1.00', closingDebit: '14.00', closingCredit: ''}]

const input = (over: Partial<TrialBalanceDocInput> = {}): TrialBalanceDocInput => ({
  t, account: '', period: '01.11.2026 – 30.11.2026', settings: 'Posted: Yes',
  rows: [row(), row({key: '2:USD', accountId: '2', level: 1, isLeaf: true, label: '10:1 Till'}), row({key: '2:USD:a0', accountId: '2', level: 1, isAnalytic: true, label: 'No analytics'})],
  totals, ...over,
})
const parse = (html: string): Document => new DOMParser().parseFromString(html, 'text/html')
const cells = (d: Document, sel: string): string[][] => [...d.querySelectorAll(sel)].map((r) => [...r.querySelectorAll('td')].map((c) => c.textContent ?? ''))

describe('trialBalanceHtml', () => {
  it('is a standalone light document with grouped Dt/Kt columns', () => {
    const html = trialBalanceHtml(input())
    expect(html.startsWith('<!doctype html>')).toBe(true)
    expect(html).not.toMatch(/<script|<link|src=/i)
    expect(html).toContain('color-scheme:light')
    const d = parse(html)
    expect(d.title).toBe('Trial balance')
    expect(d.querySelector('header')!.textContent).toContain('01.11.2026 – 30.11.2026')
    expect([...d.querySelectorAll('thead tr:first-child th')].map((h) => h.textContent)).toEqual(['Account', 'Currency', 'Opening balance', 'Turnover for the period', 'Closing balance'])
    expect([...d.querySelectorAll('thead tr:nth-child(2) th')].map((h) => h.textContent)).toEqual(['Debit', 'Credit', 'Debit', 'Credit', 'Debit', 'Credit'])
  })

  it('writes rows with indent by level and the totals per currency', () => {
    const d = parse(trialBalanceHtml(input()))
    expect(cells(d, 'tbody tr')).toEqual([
      ['10 Cash', 'USD', '10.00', '', '5.00', '1.00', '14.00', ''],
      ['10:1 Till', 'USD', '10.00', '', '5.00', '1.00', '14.00', ''],
      ['No analytics', 'USD', '10.00', '', '5.00', '1.00', '14.00', ''],
    ])
    const pads = [...d.querySelectorAll('tbody tr td:first-child')].map((c) => (c as HTMLElement).style.paddingLeft)
    expect(pads).toEqual(['6px', '22px', '38px'])
    expect(d.querySelector('tbody tr')!.classList.contains('top')).toBe(true)
    expect(d.querySelectorAll('tbody tr.analytic')).toHaveLength(1)
    expect(cells(d, 'tfoot tr')).toEqual([['Total', 'USD', '10.00', '', '5.00', '1.00', '14.00', '']])
  })

  it('escapes data text and shows the account in the title when set', () => {
    const html = trialBalanceHtml(input({account: 'A&B <i>', rows: [row({label: '<script>x</script>'})]}))
    expect(html).not.toContain('<script>')
    expect(html).not.toContain('<i>')
    const d = parse(html)
    expect(d.title).toBe('Trial balance — A&B <i>')
    expect(cells(d, 'tbody tr')[0]![0]).toBe('<script>x</script>')
  })

  it('shows the empty text without totals', () => {
    const d = parse(trialBalanceHtml(input({rows: [], totals: []})))
    expect(d.querySelector('tr.empty')!.textContent).toBe('No data for the period.')
    expect(d.querySelector('tfoot')).toBeNull()
  })
})

describe('trialBalanceFileName', () => {
  it('joins non-empty parts and replaces unsafe characters', () => {
    expect(trialBalanceFileName('10:2', '01.11.2026', '30.11.2026 23:59')).toBe('trial-balance_10_2_01.11.2026_30.11.2026_23_59.html')
    expect(trialBalanceFileName('', '', '')).toBe('trial-balance.html')
  })
})
