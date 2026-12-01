import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {defineComponent, nextTick} from 'vue'
import type {Account} from '@/api/gen/account'
import {PostedFilter} from '@/api/gen/batch'
import type {TrialBalanceReport, TrialBalanceRow} from '@/api/gen/trial_balance'
import {accountService, reportParamsService, trialBalanceService} from '@/api/rpc'
import {saveHtmlReport} from '@/api/shell'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import TrialBalanceTab from './TrialBalanceTab.vue'
import TabPanel from '@/tabs/TabPanel.vue'
import {useTabs} from '@/tabs/store'
import {openAccountActivityTab} from './openTab'
import {REPORT_PARAMS_SAVE_DELAY_MS} from './reportParams'
import {useShell} from '@/shell/store'
import {disposeTrialBalance, presetTrialBalance} from './trialBalance'

vi.mock('@/api/shell')
vi.mock('./openTab', async (importOriginal) => ({...await importOriginal<typeof import('./openTab')>(), openAccountActivityTab: vi.fn()}))
vi.mock('@/api/rpc', () => ({
  trialBalanceService: {getTrialBalance: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  reportParamsService: {getReportParams: vi.fn(), saveReportParams: vi.fn()},
}))

const usd = {id: 'USD', symbol: '$', name: 'US dollar', denom: 100}

const row = (over: Partial<TrialBalanceRow> = {}): TrialBalanceRow => ({
  account: {id: '1', full_code: '10', name: 'Cash'}, level: 0, is_leaf: false, currency: usd, is_analytic: false, analytic_set: undefined,
  opening: '1000', debit: '500', credit: '0', closing: '1500', ...over,
})

const report = (over: Partial<TrialBalanceReport> = {}): TrialBalanceReport => ({
  rows: [
    row(),
    row({account: {id: '2', full_code: '10~1', name: 'Till'}, level: 1, is_leaf: true, opening: '-200', closing: '300'}),
    row({account: {id: '2', full_code: '10~1', name: 'Till'}, level: 1, is_analytic: true, analytic_set: {id: '0', code: '', name: ''}, opening: '-200', closing: '300'}),
  ],
  totals: [{currency: usd, opening_debit: '1000', opening_credit: '0', debit: '500', credit: '0', closing_debit: '1500', closing_credit: '0'}],
  violations: [],
  ...over,
})

// Экземпляр отчета теста: у каждого теста свой
let seq = 0
let instance = ''
const mounted: VueWrapper[] = []
const mountTab = async () => {
  const w = mount(TrialBalanceTab, {attachTo: document.body, props: {instanceId: instance}})
  mounted.push(w)
  await flushPromises()
  return w
}
const press = async (key: string) => {
  window.dispatchEvent(new KeyboardEvent('keydown', {key, bubbles: true, cancelable: true}))
  await flushPromises()
}
const labels = (w: VueWrapper): string[] => w.findAll('[data-test=row] td:first-child').map((c) => c.text().replace(/^[▸▾]\s*/, ''))

describe('TrialBalanceTab', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(() => {
    disposeTrialBalance(instance)
    instance = `trial-balance:${++seq}`
    useShell().dbPath.value = '/x.ledger'
    vi.resetAllMocks()
    useDialogs().closeMessage()
    setLanguage('en_US')
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: [{id: '1', parent_id: '0', code: '10', name: 'Cash'} as Account]})
    vi.mocked(trialBalanceService.getTrialBalance).mockResolvedValue(report())
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'trial_balance', params: {}})
    vi.mocked(reportParamsService.saveReportParams).mockResolvedValue({})
  })

  it('fills saved parameters over the defaults and sends them on F5', async () => {
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'trial_balance',
      params: {account_id: 1, date_from: 20260105, date_to: null, posted: 'any', by_analytics: true, include_zero: true, level: 2}})
    const w = await mountTab()
    expect(reportParamsService.getReportParams).toHaveBeenCalledWith({report: 'trial_balance'})
    expect(trialBalanceService.getTrialBalance).not.toHaveBeenCalled()
    expect((w.find('[data-test=by-analytics]').element as HTMLInputElement).checked).toBe(true)
    expect((w.find('[data-test=level]').element as HTMLSelectElement).value).toBe('2')
    await press('F5')
    expect(trialBalanceService.getTrialBalance).toHaveBeenCalledWith(expect.objectContaining({
      account_id: '1', date_to: '0', posted: PostedFilter.POSTED_FILTER_UNSPECIFIED, by_analytics: true, include_zero: true,
    }))
    expect(reportParamsService.saveReportParams).not.toHaveBeenCalled()
  })

  it('a preset period wins over the saved one and the report is built at once', async () => {
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'trial_balance',
      params: {account_id: 1, date_from: 20260105, date_to: 20260131}})
    presetTrialBalance(instance, {dateFrom: '', dateTo: ''})
    await mountTab()
    expect(trialBalanceService.getTrialBalance).toHaveBeenCalledTimes(1)
    expect(trialBalanceService.getTrialBalance).toHaveBeenLastCalledWith(expect.objectContaining({account_id: '1', date_from: '0', date_to: '0'}))
  })

  it('saves changed parameters as codes', async () => {
    vi.useFakeTimers({toFake: ['setTimeout', 'clearTimeout']})
    try {
      const w = await mountTab()
      await w.find('[data-test=include-zero]').setValue(true)
      await vi.advanceTimersByTimeAsync(REPORT_PARAMS_SAVE_DELAY_MS)
      expect(reportParamsService.saveReportParams).toHaveBeenCalledWith({report: 'trial_balance',
        params: expect.objectContaining({account_id: null, date_from: expect.any(Number), posted: 'yes', by_analytics: false, include_zero: true, level: null})})
    } finally {
      vi.useRealTimers()
    }
  })

  it('shows the tree with Dt/Kt split, collapses it and filters by level', async () => {
    const w = await mountTab()
    await w.find('[data-test=run]').trigger('click')
    await flushPromises()
    expect(labels(w)).toEqual(['10 Cash', '10:1 Till', 'No analytics'])
    const till = w.findAll('[data-test=row]')[1]!.findAll('td').map((c) => c.text())
    expect(till.slice(1)).toEqual(['USD', '', '2.00', '5.00', '', '3.00', ''])
    expect(w.find('[data-test=total]').findAll('td').map((c) => c.text())).toEqual(['Total', 'USD', '10.00', '', '5.00', '', '15.00', ''])

    await w.find('[data-test=toggle]').trigger('click')
    expect(labels(w)).toEqual(['10 Cash'])
    await w.find('[data-test=toggle]').trigger('click')
    await w.find('[data-test=level]').setValue('1')
    expect(labels(w)).toEqual(['10 Cash'])
  })

  it('double click or Enter on an account row opens its activity for the shown period', async () => {
    const w = await mountTab()
    await press('F5')
    await w.find('[data-test=posted-filter]').setValue(String(PostedFilter.POSTED_FILTER_NO))
    const rows = w.findAll('[data-test=row]')
    await rows[1]!.trigger('dblclick')
    const [id, preset] = vi.mocked(openAccountActivityTab).mock.calls[0]!
    expect(id).toBe('2')
    expect(preset).toMatchObject({posted: PostedFilter.POSTED_FILTER_YES, excludeSubaccounts: false})
    expect(preset!.dateFrom).not.toBe('')
    await rows[0]!.trigger('keydown', {key: 'Enter'})
    expect(vi.mocked(openAccountActivityTab).mock.calls[1]![0]).toBe('1')
    await rows[2]!.trigger('dblclick')
    expect(openAccountActivityTab).toHaveBeenCalledTimes(2)
  })

  it('shows violations at the fields without the table', async () => {
    vi.mocked(trialBalanceService.getTrialBalance).mockResolvedValue(report({rows: [], totals: [], violations: [
      {field: 'date_to', key: 'report.trial_balance.error.period_invalid', message: 'period', params: {}},
      {field: 'account_id', key: 'report.trial_balance.error.account_not_found', message: 'account', params: {}},
    ]}))
    const w = await mountTab()
    await press('F5')
    expect(w.findAll('[data-test=violation]').map((v) => v.text())).toEqual(['Period start is after its end', 'Account not found'])
    expect(w.find('[data-test=report]').exists()).toBe(false)
    expect(w.find('[data-test=save-html]').attributes('disabled')).toBeDefined()
  })

  it('saves the visible rows to a light HTML file', async () => {
    vi.mocked(saveHtmlReport).mockResolvedValue('/tmp/r.html')
    const w = await mountTab()
    await press('F5')
    await w.find('[data-test=toggle]').trigger('click')
    await w.find('[data-test=save-html]').trigger('click')
    await flushPromises()
    const [name, content] = vi.mocked(saveHtmlReport).mock.calls[0]!
    expect(name.startsWith('trial-balance_')).toBe(true)
    const d = new DOMParser().parseFromString(content, 'text/html')
    expect(d.querySelectorAll('tbody tr')).toHaveLength(1)
  })

  it('keeps the formed rows, totals and header when settings change until the report is run again', async () => {
    const shell = useShell()
    const saved = {dec: shell.decimalSeparator.value, code: shell.codeSeparator.value}
    try {
      const w = await mountTab()
      await press('F5')
      const caption = w.find('.caption').text()
      const till = (): string[] => w.findAll('[data-test=row]')[1]!.findAll('td').map((c) => c.text()).slice(1)
      expect(till()).toEqual(['USD', '', '2.00', '5.00', '', '3.00', ''])

      shell.decimalSeparator.value = ','
      shell.codeSeparator.value = '.'
      setLanguage('ru_RU')
      await nextTick()
      expect(labels(w)).toEqual(['10 Cash', '10:1 Till', 'No analytics'])
      expect(till()).toEqual(['USD', '', '2.00', '5.00', '', '3.00', ''])
      expect(w.find('[data-test=total]').findAll('td').map((c) => c.text()).slice(1)).toEqual(['USD', '10.00', '', '5.00', '', '15.00', ''])
      expect(w.find('.caption').text()).toBe(caption)

      await press('F5')
      expect(labels(w).slice(0, 2)).toEqual(['10 Cash', '10.1 Till'])
      expect(labels(w)[2]).not.toBe('No analytics')
      expect(till()).toEqual(['USD', '', '2,00', '5,00', '', '3,00', ''])
    } finally {
      shell.decimalSeparator.value = saved.dec
      shell.codeSeparator.value = saved.code
    }
  })

  it('F5 runs the report only while its tab is shown', async () => {
    const tabs = useTabs()
    tabs.open({id: instance, title: 'Trial balance', component: TrialBalanceTab, props: {instanceId: instance}, keepAlive: true})
    tabs.open({id: 'other', title: 'Other', component: defineComponent({template: '<p>other</p>'})})
    const w = mount(TabPanel)
    try {
      await flushPromises()
      await press('F5')
      expect(trialBalanceService.getTrialBalance).not.toHaveBeenCalled()
      tabs.activate(instance)
      await nextTick()
      await press('F5')
      expect(trialBalanceService.getTrialBalance).toHaveBeenCalledTimes(1)
    } finally {
      w.unmount()
      tabs.clear()
    }
  })
})
