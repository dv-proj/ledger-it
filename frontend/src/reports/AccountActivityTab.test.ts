import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import type {Account} from '@/api/gen/account'
import type {AccountActivityLine, AccountActivityReport} from '@/api/gen/account_activity'
import {accountActivityService, accountService, batchService} from '@/api/rpc'
import {choose} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import AccountActivityTab from './AccountActivityTab.vue'
import {presetActivityAccount, resetAccountActivity} from './accountActivity'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  accountActivityService: {getAccountActivity: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  batchService: {listBatches: vi.fn()},
}))

const usd = {id: 'USD', symbol: '$', name: 'US dollar', denom: 100}

const line = (over: Partial<AccountActivityLine> = {}): AccountActivityLine => ({
  trans_id: '11', batch_id: '5', date_time: '20261103101500', operation: {id: 'general', label: 'General', is_auto: false}, posted: true,
  batch_notes: 'Rent', account: {id: '7', full_code: '10', name: 'Cash'}, currency: usd, amount: '1500',
  counterparty: {id: '0', full_code: '', name: ''}, note: '', location: undefined, item: undefined, qty: '0', ...over,
})

const report = (over: Partial<AccountActivityReport> = {}): AccountActivityReport => ({
  account: {id: '7', full_code: '10', name: 'Cash'},
  lines: [line(), line({trans_id: '12', batch_id: '6', amount: '-250', posted: false, note: 'fee'})],
  totals: [{currency: usd, opening: '1000', debit: '1500', credit: '250', closing: '2250', line_count: 2}],
  violations: [],
  ...over,
})

const mounted: VueWrapper[] = []
const mountTab = async () => {
  const w = mount(AccountActivityTab, {attachTo: document.body})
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
    vi.resetAllMocks()
    resetAccountActivity()
    useDialogs().closeMessage()
    setLanguage('en_US')
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: [{id: '7', parent_id: '0', code: '10', name: 'Cash'} as Account]})
    vi.mocked(accountActivityService.getAccountActivity).mockResolvedValue(report())
  })

  it('defaults to the current month and does not run until asked', async () => {
    const w = await mountTab()
    expect(accountActivityService.getAccountActivity).not.toHaveBeenCalled()
    const now = new Date()
    const month = String(now.getMonth() + 1).padStart(2, '0')
    const dates = w.findAll('input[type=text]').map((i) => (i.element as HTMLInputElement).value)
    expect(dates).toContain(`${now.getFullYear()}-${month}-01`)
    expect(w.find('[data-test=include-unposted]').element).toHaveProperty('checked', false)
  })

  it('runs with the chosen parameters and shows lines and totals', async () => {
    const w = await mountTab()
    await choose(w.find('[data-test=account-filter]'), '7')
    await w.find('[data-test=exclude-subaccounts]').setValue(true)
    await w.find('[data-test=include-unposted]').setValue(true)
    await w.find('[data-test=run]').trigger('click')
    await flushPromises()
    const req = vi.mocked(accountActivityService.getAccountActivity).mock.calls[0]![0]
    expect([req.account_id, req.exclude_subaccounts, req.include_unposted]).toEqual(['7', true, true])
    expect(req.date_from).not.toBe('0')
    expect(Number(req.date_to)).toBeGreaterThan(Number(req.date_from))

    const rows = w.findAll('.table-wrap tbody tr')
    expect(rows.map((r) => r.findAll('td').slice(1).map((c) => c.text()))).toEqual([
      ['5', 'General', '10 Cash', '', 'Rent', '15.00', '', 'USD'],
      ['6', 'General', '10 Cash', '', 'Rent / fee', '', '2.50', 'USD'],
    ])
    expect(rows[1]!.classes()).toContain('unposted')
    expect(rows[0]!.classes()).not.toContain('unposted')
    expect(w.findAll('[data-test=totals] tbody td').map((c) => c.text())).toEqual(['USD', '10.00', '15.00', '2.50', '22.50'])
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
    expect(w.find('[data-test=totals]').exists()).toBe(false)
  })

  it('runs at once for an account preset from the accounts window', async () => {
    presetActivityAccount('7')
    await mountTab()
    expect(vi.mocked(accountActivityService.getAccountActivity).mock.calls[0]![0].account_id).toBe('7')
  })

  it('runs again when an account is preset while the tab is shown', async () => {
    await mountTab()
    presetActivityAccount('7')
    await flushPromises()
    expect(accountActivityService.getAccountActivity).toHaveBeenCalledTimes(1)
  })

  it('opens the batch of a row by double click and by Enter', async () => {
    vi.mocked(batchService.listBatches).mockResolvedValue({batches: []})
    const w = await mountTab()
    await w.find('[data-test=run]').trigger('click')
    await flushPromises()
    await w.findAll('.table-wrap tbody tr')[1]!.trigger('dblclick')
    await flushPromises()
    expect(vi.mocked(batchService.listBatches).mock.calls[0]![0].number).toBe('6')
    w.findComponent({name: 'BatchViewDialog'}).vm.$emit('close')
    await flushPromises()
    await w.find('.table-wrap').trigger('keydown', {key: 'ArrowUp'})
    await w.find('.table-wrap').trigger('keydown', {key: 'Enter'})
    await flushPromises()
    expect(vi.mocked(batchService.listBatches).mock.calls[1]![0].number).toBe('5')
  })
})
