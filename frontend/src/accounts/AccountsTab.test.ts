import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import AccountsTab from './AccountsTab.vue'
import {useCollapse} from './collapse'
import {acc} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({accountService: {listAccounts: vi.fn()}, databaseService: {getSettings: vi.fn()}}))

const data = [
  acc('1', '0', 0, {has_children: true, balance: '100', total_balance: '250', code: 'A'}),
  acc('2', '1', 1, {code: 'B', missing_rates: [{from_currency_id: 'EUR', to_currency_id: 'USD'}], has_children: true}),
  acc('3', '2', 2, {code: 'C', balance: '-50'}),
]

const mounted: VueWrapper[] = []
const mountTab = async () => {
  const w = mount(AccountsTab)
  mounted.push(w)
  await flushPromises()
  return w
}

describe('AccountsTab', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(() => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useCollapse().reset()
    useDialogs().closeRates()
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: data})
  })

  it('renders balances and the missing-rate text with a tooltip', async () => {
    const w = await mountTab()
    const rows = w.findAll('tbody tr')
    expect(rows).toHaveLength(3)
    expect(rows[0]!.findAll('td')[4]!.text()).toBe('1.00 $')
    expect(rows[0]!.findAll('td')[5]!.text()).toBe('2.50 $')
    const missing = rows[1]!.findAll('td')[5]!
    expect(missing.text()).toBe('add an exchange rate')
    expect(missing.attributes('title')).toContain('EUR → USD')
    expect(rows[2]!.findAll('td')[4]!.classes()).toContain('negative')
  })

  it('collapses by keyboard and keeps the state across reload', async () => {
    const w = await mountTab()
    await w.findAll('tbody tr')[0]!.trigger('click')
    await w.find('.table-wrap').trigger('keydown', {key: 'ArrowLeft'})
    expect(w.findAll('tbody tr')).toHaveLength(1)
    await w.find('.accounts .btn').trigger('click')
    await flushPromises()
    expect(w.findAll('tbody tr')).toHaveLength(1)
    expect(w.find('tbody tr').classes()).toContain('selected')
    await w.find('.table-wrap').trigger('keydown', {key: 'ArrowRight'})
    expect(w.findAll('tbody tr')).toHaveLength(3)
  })

  it('resets the collapse state when the database changes', async () => {
    useCollapse().setCollapsed('1', true)
    useShell().dbPath.value = '/tmp/other.db'
    await flushPromises()
    expect(useCollapse().isCollapsed('1')).toBe(false)
    useShell().dbPath.value = ''
  })

  it('reloads after the rates dialog closes', async () => {
    await mountTab()
    expect(accountService.listAccounts).toHaveBeenCalledTimes(1)
    useDialogs().openRates()
    await flushPromises()
    useDialogs().closeRates()
    await flushPromises()
    expect(accountService.listAccounts).toHaveBeenCalledTimes(2)
  })

  it('shows the empty text', async () => {
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: []})
    const w = await mountTab()
    expect(w.find('tr.empty').text()).toBe('No accounts.')
  })
})
