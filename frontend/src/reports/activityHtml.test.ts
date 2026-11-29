import {describe, expect, it} from 'vitest'
import en from '../../../internal/i18n/locales/en_US.json'
import type {MessageKey} from '@/i18n'
import type {ActivityRow, ActivityTotalRow} from './accountActivity'
import {activityFileName, activityHtml, escapeHtml, type ActivityDocInput} from './activityHtml'

const t = (key: MessageKey): string => (en as Record<string, string>)[key] ?? key

const row = (over: Partial<ActivityRow> = {}): ActivityRow => ({
  key: '11', batchId: '5', dateTime: '03.11.2026 10:15', operation: 'General', posted: true, batchNotes: 'Rent', batchHead: true, transId: '11',
  account: '10', balanceBefore: '10.00', debit: '15.00', credit: '', balanceAfter: '25.00', currency: 'USD', counterparty: '', location: '', item: '',
  qty: '', unit: '', note: '', ...over,
})
const totals: ActivityTotalRow[] = [{currency: 'USD', opening: '10.00', debit: '15.00', credit: '1.00', closing: '24.00'}]

const input = (over: Partial<ActivityDocInput> = {}): ActivityDocInput => ({
  t, account: '10 Cash', period: '01.11.2026 – 30.11.2026', settings: 'Including subaccounts · Posted: Yes',
  rows: [row(), row({key: '12', transId: '12', batchHead: false, debit: '', credit: '1.00', note: 'tip'})], totals, ...over,
})
const parse = (html: string): Document => new DOMParser().parseFromString(html, 'text/html')
const cells = (d: Document): string[][] => [...d.querySelectorAll('.lines tbody tr')].map((r) => [...r.querySelectorAll('td')].map((c) => c.textContent ?? ''))

describe('activityHtml', () => {
  it('is a standalone document with sections in statement order', () => {
    const html = activityHtml(input())
    expect(html.startsWith('<!doctype html>')).toBe(true)
    expect(html).toContain('<meta charset="utf-8">')
    expect(html).not.toMatch(/<script|<link|src=/i)
    const d = parse(html)
    expect(d.title).toBe('Account activity — 10 Cash')
    expect(d.querySelector('h1')!.textContent).toBe('Account activity')
    expect(d.querySelector('header')!.textContent).toContain('01.11.2026 – 30.11.2026')
    expect([...d.querySelectorAll('[data-section]')].map((e) => e.getAttribute('data-section'))).toEqual(['opening', 'lines', 'turnover', 'closing'])
    expect(d.querySelectorAll('.lines thead th')).toHaveLength(18)
  })

  it('does not repeat batch fields within a batch', () => {
    const [first, second] = cells(parse(activityHtml(input())))
    expect(first!.slice(0, 5)).toEqual(['03.11.2026 10:15', '5', 'General', '✓', '11'])
    expect(first![16]).toBe('Rent')
    expect(second!.slice(0, 5)).toEqual(['', '', '', '', '12'])
    expect([second![16], second![17]]).toEqual(['', 'tip'])
  })

  it('escapes all data text', () => {
    const html = activityHtml(input({account: 'A&B <i>', rows: [row({note: '<script>alert(1)</script> & co', counterparty: '"Q" <b>'})]}))
    expect(html).not.toContain('<script>')
    expect(html).not.toContain('<i>')
    const d = parse(html)
    expect(d.querySelector('script')).toBeNull()
    const [r] = cells(d)
    expect(r![17]).toBe('<script>alert(1)</script> & co')
    expect(r![11]).toBe('"Q" <b>')
    expect(escapeHtml(`<a href="x">'&'</a>`)).toBe('&lt;a href=&quot;x&quot;&gt;&#39;&amp;&#39;&lt;/a&gt;')
  })

  it('makes batch numbers links only when asked and picks the theme', () => {
    expect(parse(activityHtml(input())).querySelector('a')).toBeNull()
    const screen = activityHtml(input(), {links: true, theme: 'dark'})
    expect(parse(screen).querySelector('a[data-batch="5"]')!.textContent).toBe('5')
    expect(screen).toContain('color-scheme:dark')
    expect(activityHtml(input())).toContain('color-scheme:light')
  })

  it('shows the empty text and dashes for missing balances', () => {
    const d = parse(activityHtml(input({rows: [], totals: []})))
    expect(d.querySelector('tr.empty')!.textContent).toBe('No entries for the period.')
    expect(d.querySelector('[data-section=turnover]')).toBeNull()
    expect(d.querySelector('[data-section=opening] td')!.textContent).toBe('—')
  })
})

describe('activityFileName', () => {
  it('joins non-empty parts and replaces unsafe characters', () => {
    expect(activityFileName('10:2', '01.11.2026', '30.11.2026 23:59')).toBe('account-activity_10_2_01.11.2026_30.11.2026_23_59.html')
    expect(activityFileName('', '', '')).toBe('account-activity.html')
  })
})
