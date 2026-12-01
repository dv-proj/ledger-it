import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {nextTick} from 'vue'
import type {Account} from '@/api/gen/account'
import type {AccountActivityLine, AccountActivityReport} from '@/api/gen/account_activity'
import {PostedFilter} from '@/api/gen/batch'
import {accountActivityService, accountService, batchService, reportParamsService} from '@/api/rpc'
import {saveHtmlReport} from '@/api/shell'
import {BATCH_LINK_MESSAGE} from './activityHtml'
import {choose} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import AccountActivityTab from './AccountActivityTab.vue'
import {useShell} from '@/shell/store'
import {disposeAccountActivity, presetActivityAccount} from './accountActivity'
import {REPORT_PARAMS_SAVE_DELAY_MS} from './reportParams'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  accountActivityService: {getAccountActivity: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  batchService: {listBatches: vi.fn()},
  reportParamsService: {getReportParams: vi.fn(), saveReportParams: vi.fn()},
}))

const usd = {id: 'USD', symbol: '$', name: 'US dollar', denom: 100}

const line = (over: Partial<AccountActivityLine> = {}): AccountActivityLine => ({
  trans_id: '11', batch_id: '5', date_time: '20261103101500', operation: {id: 'general', label: 'General', is_auto: false}, posted: true,
  batch_notes: 'Rent', account: {id: '7', full_code: '10', name: 'Cash'}, currency: usd, amount: '1500',
  analytic_set: {id: '0', code: '', name: ''}, note: '', location: undefined, item: undefined, qty: '0', balance_before: '0', balance_after: '0', ...over,
})

const report = (over: Partial<AccountActivityReport> = {}): AccountActivityReport => ({
  account: {id: '7', full_code: '10', name: 'Cash'},
  lines: [line(), line({trans_id: '12', batch_id: '6', amount: '-250', posted: false, note: 'fee'})],
  totals: [{currency: usd, opening: '1000', debit: '1500', credit: '250', closing: '2250', line_count: 2}],
  violations: [],
  ...over,
})

const srcdoc = (w: VueWrapper): string => (w.find('iframe[data-test=report]').element as HTMLIFrameElement).getAttribute('srcdoc') ?? ''
const parse = (html: string): Document => new DOMParser().parseFromString(html, 'text/html')

// Экземпляр отчета теста: у каждого теста свой
let seq = 0
let instance = ''
const mounted: VueWrapper[] = []
const mountTab = async () => {
  const w = mount(AccountActivityTab, {attachTo: document.body, props: {instanceId: instance}})
  mounted.push(w)
  await flushPromises()
  return w
}
const press = async (key: string) => {
  window.dispatchEvent(new KeyboardEvent('keydown', {key, bubbles: true, cancelable: true}))
  await flushPromises()
}

describe('AccountActivityTab', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(() => {
    disposeAccountActivity(instance)
    instance = `account-activity:${++seq}`
    useShell().dbPath.value = '/x.ledger'
    vi.resetAllMocks()
    useDialogs().closeMessage()
    setLanguage('en_US')
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: [{id: '7', parent_id: '0', code: '10', name: 'Cash'} as Account]})
    vi.mocked(accountActivityService.getAccountActivity).mockResolvedValue(report())
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'account_activity', params: {}})
    vi.mocked(reportParamsService.saveReportParams).mockResolvedValue({})
  })

  it('fills the parameters with saved codes over the defaults', async () => {
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'account_activity',
      params: {account_id: 7, date_from: 20260105, date_to: null, exclude_subaccounts: true, posted: 'any'}})
    const w = await mountTab()
    expect(reportParamsService.getReportParams).toHaveBeenCalledWith({report: 'account_activity'})
    const dates = w.findAll('input[type=text]').map((i) => (i.element as HTMLInputElement).value)
    expect(dates).toContain('2026-01-05')
    expect((w.find('[data-test=posted-filter]').element as HTMLSelectElement).value).toBe(String(PostedFilter.POSTED_FILTER_UNSPECIFIED))
    await press('F5')
    expect(accountActivityService.getAccountActivity).toHaveBeenCalledWith(expect.objectContaining({account_id: '7', date_to: '0', exclude_subaccounts: true}))
    expect(reportParamsService.saveReportParams).not.toHaveBeenCalled()
  })

  it('saves changed parameters as codes', async () => {
    vi.useFakeTimers({toFake: ['setTimeout', 'clearTimeout']})
    try {
      const w = await mountTab()
      await w.find('[data-test=posted-filter]').setValue(String(PostedFilter.POSTED_FILTER_NO))
      await vi.advanceTimersByTimeAsync(REPORT_PARAMS_SAVE_DELAY_MS)
      expect(reportParamsService.saveReportParams).toHaveBeenCalledWith({report: 'account_activity',
        params: expect.objectContaining({account_id: null, date_from: expect.any(Number), exclude_subaccounts: false, posted: 'no'})})
    } finally {
      vi.useRealTimers()
    }
  })

  it('defaults to the current month and does not run until asked', async () => {
    const w = await mountTab()
    expect(accountActivityService.getAccountActivity).not.toHaveBeenCalled()
    const now = new Date()
    const month = String(now.getMonth() + 1).padStart(2, '0')
    const dates = w.findAll('input[type=text]').map((i) => (i.element as HTMLInputElement).value)
    expect(dates).toContain(`${now.getFullYear()}-${month}-01`)
    expect((w.find('[data-test=posted-filter]').element as HTMLSelectElement).value).toBe(String(PostedFilter.POSTED_FILTER_YES))
    expect(w.find('[data-test=report]').exists()).toBe(false)
  })

  it('runs with the chosen parameters and shows the statement: opening above the lines, turnover and closing below', async () => {
    vi.mocked(accountActivityService.getAccountActivity).mockResolvedValue(report({
      lines: [
        line({balance_before: '1000', balance_after: '2500'}),
        line({trans_id: '13', amount: '-100', note: 'tip', balance_before: '2500', balance_after: '2400'}),
        line({trans_id: '12', batch_id: '6', amount: '-250', posted: false, note: 'fee', balance_before: '2400', balance_after: '2150'}),
      ],
    }))
    const w = await mountTab()
    await choose(w.find('[data-test=account-filter]'), '7')
    await w.find('[data-test=exclude-subaccounts]').setValue(true)
    await w.find('[data-test=posted-filter]').setValue(String(PostedFilter.POSTED_FILTER_UNSPECIFIED))
    await w.find('[data-test=run]').trigger('click')
    await flushPromises()
    const req = vi.mocked(accountActivityService.getAccountActivity).mock.calls[0]![0]
    expect([req.account_id, req.exclude_subaccounts, req.posted]).toEqual(['7', true, PostedFilter.POSTED_FILTER_UNSPECIFIED])
    expect(req.date_from).not.toBe('0')
    expect(Number(req.date_to)).toBeGreaterThan(Number(req.date_from))

    // тело отчета - HTML-документ в iframe (экранный вариант со ссылками на операции)
    const html = srcdoc(w)
    expect(html.startsWith('<!doctype html>')).toBe(true)
    const d = parse(html)
    expect(d.querySelector('header')!.textContent).toContain('10 Cash')
    expect(d.querySelector('header .muted')!.textContent).toBe('Excluding subaccounts · Posted: All')
    expect([...d.querySelectorAll('[data-section]')].map((e) => e.getAttribute('data-section'))).toEqual(['opening', 'lines', 'turnover', 'closing'])
    expect([...d.querySelectorAll('.lines thead th')].map((h) => h.textContent).slice(4, 10)).toEqual(['Entry ID', 'Account', 'Balance before', 'Debit', 'Credit', 'Balance after'])
    const rows = [...d.querySelectorAll('.lines tbody tr')]
    expect(rows.map((r) => [...r.querySelectorAll('td')].slice(1).map((c) => c.textContent))).toEqual([
      ['5', 'General', '✓', '11', '10', '10.00', '15.00', '', '25.00', 'USD', '', '', '', '', '', 'Rent', ''],
      ['', '', '', '13', '10', '25.00', '', '1.00', '24.00', 'USD', '', '', '', '', '', '', 'tip'],
      ['6', 'General', '', '12', '10', '24.00', '', '2.50', '21.50', 'USD', '', '', '', '', '', 'Rent', 'fee'],
    ])
    expect(rows[2]!.classList.contains('unposted')).toBe(true)
    expect(d.querySelector('a[data-batch="6"]')).not.toBeNull()
    expect([...d.querySelectorAll('[data-section=opening] td')].map((c) => c.textContent)).toEqual(['10.00', 'USD'])
    expect([...d.querySelectorAll('[data-section=turnover] tbody td')].map((c) => c.textContent)).toEqual(['15.00', '2.50', 'USD'])
    expect([...d.querySelectorAll('[data-section=closing] td')].map((c) => c.textContent)).toEqual(['22.50', 'USD'])
  })

  it('shows the header, balances and an empty line when there are no entries', async () => {
    vi.mocked(accountActivityService.getAccountActivity).mockResolvedValue(report({
      lines: [], totals: [{currency: usd, opening: '1000', debit: '0', credit: '0', closing: '1000', line_count: 0}],
    }))
    const w = await mountTab()
    await w.find('[data-test=run]').trigger('click')
    await flushPromises()
    const d = parse(srcdoc(w))
    expect(d.querySelector('tr.empty')!.textContent).toBe('No entries for the period.')
    expect([...d.querySelectorAll('[data-section=opening] td')].map((c) => c.textContent)).toEqual(['10.00', 'USD'])
    expect([...d.querySelectorAll('[data-section=closing] td')].map((c) => c.textContent)).toEqual(['10.00', 'USD'])
  })

  it('disables save and print without a report; save sends the light document without links', async () => {
    vi.mocked(saveHtmlReport).mockResolvedValue('/tmp/r.html')
    presetActivityAccount(instance, '7')
    const w = await mountTab()
    expect(w.find('[data-test=print]').attributes('disabled')).toBeUndefined()
    await w.find('[data-test=save-html]').trigger('click')
    await flushPromises()
    const [name, content] = vi.mocked(saveHtmlReport).mock.calls[0]!
    const now = new Date()
    const month = String(now.getMonth() + 1).padStart(2, '0')
    expect(name.startsWith(`account-activity_10_${now.getFullYear()}-${month}-01_`)).toBe(true)
    expect(name.endsWith('.html')).toBe(true)
    expect(content).toContain('<!doctype html>')
    expect(content).toContain('color-scheme:light')
    expect(parse(content).querySelector('a[data-batch]')).toBeNull()
    expect(content).not.toContain('<script>')

    // Смена БД сбрасывает отчет
    useShell().dbPath.value = '/other.ledger'
    await flushPromises()
    expect(w.find('[data-test=print]').attributes('disabled')).toBeDefined()
    expect(w.find('[data-test=save-html]').attributes('disabled')).toBeDefined()
  })

  it('shows save errors in the message dialog', async () => {
    vi.mocked(saveHtmlReport).mockRejectedValue(new Error('disk full'))
    presetActivityAccount(instance, '7')
    const w = await mountTab()
    await w.find('[data-test=save-html]').trigger('click')
    await flushPromises()
    expect(useDialogs().message.value?.text ?? '').toContain('disk full')
  })

  it('F5 runs the report; violations are shown and mark the account', async () => {
    vi.mocked(accountActivityService.getAccountActivity).mockResolvedValue(report({
      lines: [], totals: [], violations: [{field: 'account_id', key: 'report.account_activity.error.account_required', message: 'account required', params: {}}],
    }))
    const w = await mountTab()
    await press('F5')
    expect(accountActivityService.getAccountActivity).toHaveBeenCalledTimes(1)
    expect(w.find('[data-test=violation]').text()).toBe('Select an account')
    expect(w.find('tr.empty').exists()).toBe(false)
    expect(w.find('[data-test=report]').exists()).toBe(false)
  })

  it('runs at once for an account preset from the accounts window', async () => {
    presetActivityAccount(instance, '7')
    await mountTab()
    expect(vi.mocked(accountActivityService.getAccountActivity).mock.calls[0]![0].account_id).toBe('7')
  })

  it('a preset period and posted filter win over the saved parameters', async () => {
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'account_activity',
      params: {account_id: 3, date_from: 20260105, date_to: 20260110, exclude_subaccounts: true, posted: 'no'}})
    presetActivityAccount(instance, '7', {dateFrom: '2026-02-01', dateTo: '2026-02-28', posted: PostedFilter.POSTED_FILTER_UNSPECIFIED, excludeSubaccounts: false})
    const w = await mountTab()
    const dates = w.findAll('input[type=text]').map((i) => (i.element as HTMLInputElement).value)
    expect(dates).toEqual(expect.arrayContaining(['2026-02-01', '2026-02-28']))
    const req = vi.mocked(accountActivityService.getAccountActivity).mock.calls[0]![0]
    expect([req.account_id, req.exclude_subaccounts, req.posted]).toEqual(['7', false, PostedFilter.POSTED_FILTER_UNSPECIFIED])
  })

  it('opens the batch by a click on its number in the document', async () => {
    vi.mocked(batchService.listBatches).mockResolvedValue({batches: []})
    const w = await mountTab()
    await w.find('[data-test=run]').trigger('click')
    await flushPromises()
    // jsdom не исполняет srcdoc: проверяем скрипт в документе и сообщение, которое он отправляет
    expect(srcdoc(w)).toContain(BATCH_LINK_MESSAGE)
    const frame = w.find('iframe').element as HTMLIFrameElement
    expect(frame.getAttribute('sandbox')).toBe('allow-scripts')
    // Сообщение не от iframe отчета игнорируется
    window.dispatchEvent(new MessageEvent('message', {data: {type: BATCH_LINK_MESSAGE, batch: '7'}}))
    window.dispatchEvent(new MessageEvent('message', {data: {type: BATCH_LINK_MESSAGE, batch: '6'}, source: frame.contentWindow}))
    await flushPromises()
    expect(vi.mocked(batchService.listBatches).mock.calls[0]![0].number).toBe('6')
  })

  it('keeps the formed document when settings change until the report is run again', async () => {
    const shell = useShell()
    const saved = {dec: shell.decimalSeparator.value, code: shell.codeSeparator.value, date: shell.dateFormat.value}
    try {
      vi.mocked(accountActivityService.getAccountActivity).mockResolvedValue(report({account: {id: '7', full_code: '10~1', name: 'Till'}}))
      presetActivityAccount(instance, '7')
      const w = await mountTab()
      const formed = srcdoc(w)
      const firstRow = (html: string): string[] => [...parse(html).querySelector('.lines tbody tr')!.querySelectorAll('td')].map((c) => c.textContent ?? '')
      // момент показывается в местном времени: проверяется только вид даты
      expect(firstRow(formed)[0]).toMatch(/^2026-11-0\d /)
      expect(firstRow(formed)).toContain('15.00')
      expect(parse(formed).querySelector('header')!.textContent).toContain('10:1 Till')

      shell.decimalSeparator.value = ','
      shell.codeSeparator.value = '.'
      shell.dateFormat.value = 'DD.MM.YYYY'
      setLanguage('ru_RU')
      await nextTick()
      expect(srcdoc(w)).toBe(formed)

      await press('F5')
      const rerun = srcdoc(w)
      expect(rerun).not.toBe(formed)
      expect(firstRow(rerun)[0]).toMatch(/^0\d\.11\.2026 /)
      expect(firstRow(rerun)).toContain('15,00')
      expect(parse(rerun).querySelector('header')!.textContent).toContain('10.1 Till')
    } finally {
      shell.decimalSeparator.value = saved.dec
      shell.codeSeparator.value = saved.code
      shell.dateFormat.value = saved.date
    }
  })
})
