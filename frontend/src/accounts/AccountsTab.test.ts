import {pickerLabel} from '@/components/pickerTest'
import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {useEnums} from '@/enums/store'
import {accountService, batchService, databaseService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import AccountsTab from './AccountsTab.vue'
import {useCollapse} from './collapse'
import {acc} from './testData'
import {openAccountActivityTab} from '@/reports/openTab'

vi.mock('@/api/shell')
vi.mock('@/reports/openTab', () => ({openAccountActivityTab: vi.fn()}))
vi.mock('@/api/rpc', () => ({
  // Перечисления договоров грузятся вместе с остальными (useEnums().load)
  contractService: {listContractKinds: vi.fn(async () => ({kinds: []})), listContractStates: vi.fn(async () => ({states: []})), listContractOperations: vi.fn(async () => ({operations: []})), listContractRepaymentKinds: vi.fn(async () => ({kinds: []}))},
  batchService: {listOperations: vi.fn()},
  accountService: {listKinds: vi.fn(), listAccounts: vi.fn(), createAccount: vi.fn(), updateAccount: vi.fn(), deleteAccount: vi.fn(), getAccountUsage: vi.fn()},
  databaseService: {getSettings: vi.fn(), listDatabaseCurrencies: vi.fn()},
  counterpartyService: {listCounterparties: vi.fn().mockResolvedValue({counterparties: []})},
}))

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

  beforeEach(async () => {
    vi.resetAllMocks()
    vi.mocked(accountService.listKinds).mockResolvedValue({kinds: [{id: 'assets', name: 'Assets', invert_sign: false}, {id: 'equity', name: 'Equity', invert_sign: true}, {id: 'income', name: 'Revenue', invert_sign: true}]})
    vi.mocked(batchService.listOperations).mockResolvedValue({operations: [{id: 'other', label: 'Other', is_auto: false}, {id: 'general', label: 'General operation', is_auto: false}]})
    await useEnums().load()
    setLanguage('en_US')
    useCollapse().reset()
    useDialogs().closeRates()
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: data})
    vi.mocked(databaseService.listDatabaseCurrencies).mockResolvedValue({currencies: []})
    vi.mocked(accountService.getAccountUsage).mockResolvedValue({needs_target: false, needs_postable_target: false, items: [], warnings: []})
    useDialogs().closeMessage()
    useDialogs().answerConfirm(false)
  })

  it('renders balances and the missing-rate text with a tooltip', async () => {
    const w = await mountTab()
    const rows = w.findAll('tbody tr')
    expect(rows).toHaveLength(3)
    expect(rows[0]!.findAll('td')[5]!.text()).toBe('1.00 $')
    expect(rows[0]!.findAll('td')[6]!.text()).toBe('2.50 $')
    const missing = rows[1]!.findAll('td')[6]!
    expect(missing.text()).toBe('add an exchange rate')
    expect(missing.attributes('title')).toContain('EUR → USD')
    expect(rows[2]!.findAll('td')[5]!.classes()).toContain('negative')
  })

  it('shows the effective counterparty flag in its own column', async () => {
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: [
      acc('1', '0', 0, {has_children: true, counterparty_required: 1, counterparty_required_effective: true}),
      acc('2', '1', 1, {counterparty_required_effective: true}),
      acc('3', '0', 0),
    ]})
    const w = await mountTab()
    expect(w.findAll('th').map((h) => h.text())).toContain('Counterparty required')
    expect(w.findAll('tbody tr').map((r) => r.findAll('td')[4]!.text())).toEqual(['Yes', 'Yes', 'No'])
    expect(w.findAll('tbody tr')[1]!.findAll('td')[4]!.attributes('title')).toBe('Inherit')
    expect(w.findAll('tbody tr')[0]!.findAll('td')[4]!.attributes('title')).toBeUndefined()
  })

  it('shows inverted kinds with the opposite sign and normal kinds as is', async () => {
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: [
      acc('1', '0', 0, {kind_id: 'equity', balance: '-5000', total_balance: '-7500'}),
      acc('2', '0', 0, {kind_id: 'assets', balance: '-5000', total_balance: '0'}),
    ]})
    const w = await mountTab()
    const rows = w.findAll('tbody tr')
    expect(rows[0]!.findAll('td')[5]!.text()).toBe('50.00 $')
    expect(rows[0]!.findAll('td')[5]!.classes()).not.toContain('negative')
    expect(rows[0]!.findAll('td')[6]!.text()).toBe('75.00 $')
    expect(rows[1]!.findAll('td')[5]!.text()).toBe('-50.00 $')
    expect(rows[1]!.findAll('td')[5]!.classes()).toContain('negative')
  })

  it('collapses by keyboard and keeps the state across reload', async () => {
    const w = await mountTab()
    await w.findAll('tbody tr')[0]!.trigger('click')
    await w.find('.table-wrap').trigger('keydown', {key: 'ArrowLeft'})
    expect(w.findAll('tbody tr')).toHaveLength(1)
    await w.findAll('.accounts .btn')[3]!.trigger('click')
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

  it('reloads the accounts when another database is opened while the tab is mounted', async () => {
    await mountTab()
    const before = vi.mocked(accountService.listAccounts).mock.calls.length
    useShell().dbPath.value = '/tmp/created.db'
    await flushPromises()
    expect(vi.mocked(accountService.listAccounts).mock.calls.length).toBe(before + 1)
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

  const press = async (key: string, init: KeyboardEventInit = {}, target: EventTarget = window) => {
    target.dispatchEvent(new KeyboardEvent('keydown', {key, bubbles: true, cancelable: true, ...init}))
    await flushPromises()
  }
  const selectRow = async (w: VueWrapper, i: number) => {
    await w.findAll('tbody tr')[i]!.trigger('click')
  }

  it('labels the buttons without hotkeys', async () => {
    const w = await mountTab()
    expect(w.findAll('.accounts .btn').map((b) => b.text())).toEqual(['New', 'Edit', 'Delete', 'Refresh', 'Account activity'])
  })

  it('F2 opens a new account next to the selected one', async () => {
    const w = await mountTab()
    await selectRow(w, 1)
    await press('F2')
    expect(w.findComponent({name: 'AccountEditDialog'}).exists()).toBe(true)
    expect(pickerLabel(w.find('form .picker-field'))).toBe('A')
  })

  it('F2 without selection opens a top-level account', async () => {
    const w = await mountTab()
    await press('F2')
    expect(pickerLabel(w.find('form .picker-field'))).toBe('— top level —')
  })

  it('F7 edits the selected account; hotkeys are ignored while a dialog is open', async () => {
    const w = await mountTab()
    await selectRow(w, 0)
    await press('F7')
    const dlg = w.findComponent({name: 'AccountEditDialog'})
    expect(dlg.exists()).toBe(true)
    await press('F8')
    expect(useDialogs().confirm.value).toBeNull()
    await press('F5')
    expect(accountService.listAccounts).toHaveBeenCalledTimes(1)
    await dlg.vm.$emit('close')
    await flushPromises()
    expect(w.findComponent({name: 'AccountEditDialog'}).exists()).toBe(false)
  })

  it('ignores F8 while another window (a pick window) is open over the tab', async () => {
    const w = await mountTab()
    await selectRow(w, 1)
    const dialogs = useDialogs()
    void dialogs.pick('units')
    await press('F8')
    expect(dialogs.confirm.value).toBeNull()
    dialogs.finishPick(dialogs.pickers.value[0]!.key, null)
    dialogs.openUnits()
    await press('F8')
    expect(dialogs.confirm.value).toBeNull()
    dialogs.closeUnits()
  })

  it('Enter and double click open the editor; Space toggles the branch', async () => {
    const w = await mountTab()
    await selectRow(w, 0)
    await w.find('.table-wrap').trigger('keydown', {key: 'Enter'})
    expect(w.findComponent({name: 'AccountEditDialog'}).props('account')).toMatchObject({id: '1'})
    expect(w.findAll('tbody tr')).toHaveLength(3)
    w.findComponent({name: 'AccountEditDialog'}).vm.$emit('close')
    await flushPromises()
    await w.findAll('tbody tr')[1]!.trigger('dblclick')
    expect(w.findComponent({name: 'AccountEditDialog'}).props('account')).toMatchObject({id: '2'})
    expect(w.findAll('tbody tr')).toHaveLength(3)
    w.findComponent({name: 'AccountEditDialog'}).vm.$emit('close')
    await flushPromises()
    await selectRow(w, 0)
    await w.find('.table-wrap').trigger('keydown', {key: ' '})
    expect(w.findAll('tbody tr')).toHaveLength(1)
  })

  it('F8 deletes also while the focus is in an input', async () => {
    const w = await mountTab()
    await selectRow(w, 1)
    const input = document.createElement('input')
    document.body.appendChild(input)
    void press('F8', {}, input)
    await flushPromises()
    expect(useDialogs().confirm.value).not.toBeNull()
    useDialogs().answerConfirm(false)
    input.remove()
  })

  it('reloads after saving, selects the saved account and expands its parents', async () => {
    const w = await mountTab()
    await selectRow(w, 0)
    useCollapse().setCollapsed('1', true)
    useCollapse().setCollapsed('2', true)
    await flushPromises()
    expect(w.findAll('tbody tr')).toHaveLength(1)
    await selectRow(w, 0)
    await press('F2')
    vi.mocked(accountService.createAccount).mockResolvedValue({account: data[2], violations: []})
    const inputs = w.findAll('form input')
    await inputs[0]!.setValue('x')
    await inputs[1]!.setValue('Name')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.findAll('tbody tr')).toHaveLength(3)
    expect(w.find('tr.selected').text()).toContain('C')
    expect(w.findComponent({name: 'AccountEditDialog'}).exists()).toBe(false)
  })

  it('Delete asks for confirmation with the full code and name, then selects the next row', async () => {
    const w = await mountTab()
    await selectRow(w, 1)
    vi.mocked(accountService.deleteAccount).mockResolvedValue({violations: []})
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: [data[0]!, data[2]!]})
    void press('F8')
    await flushPromises()
    expect(useDialogs().confirm.value?.text).toBe('Delete the account?\n2 n2')
    useDialogs().answerConfirm(true)
    await flushPromises()
    expect(accountService.getAccountUsage).toHaveBeenCalledWith({id: '2'})
    expect(accountService.deleteAccount).toHaveBeenCalledWith({id: '2', target_account_id: '0'})
    expect(w.find('tr.selected').text()).toContain('C')
  })

  it('shows translated violations when deleting is refused', async () => {
    const w = await mountTab()
    await selectRow(w, 0)
    vi.mocked(accountService.deleteAccount).mockResolvedValue({violations: [{field: 'id', key: 'error.account_delete_trading', params: {}, message: ''}]})
    await w.findAll('.accounts .btn')[2]!.trigger('click')
    await flushPromises()
    useDialogs().answerConfirm(true)
    await flushPromises()
    expect(useDialogs().message.value).toEqual({title: 'Cannot delete the account', text: 'A currency trading account and the trading accounts group cannot be deleted.'})
    expect(accountService.listAccounts).toHaveBeenCalledTimes(2)
  })

  it('does not delete when the confirmation is declined', async () => {
    const w = await mountTab()
    await selectRow(w, 0)
    await w.findAll('.accounts .btn')[2]!.trigger('click')
    await flushPromises()
    useDialogs().answerConfirm(false)
    await flushPromises()
    expect(accountService.deleteAccount).not.toHaveBeenCalled()
  })

  it('opens the transfer dialog for a used account, deletes it and selects the target', async () => {
    const w = await mountTab()
    await selectRow(w, 2)
    vi.mocked(accountService.getAccountUsage).mockResolvedValue({needs_target: true, needs_postable_target: true, items: [{label_key: 'account_usage.ledger_posted', count: '5'}], warnings: []})
    await press('F8')
    await flushPromises()
    expect(useDialogs().confirm.value).toBeNull()
    const dialog = w.findComponent({name: 'AccountDeleteDialog'})
    expect(dialog.exists()).toBe(true)
    expect(dialog.find('[data-test=usage-item]').text()).toContain('Posted lines')
    vi.mocked(accountService.deleteAccount).mockResolvedValue({violations: []})
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: [data[0]!, data[1]!]})
    dialog.vm.$emit('deleted', '1')
    await flushPromises()
    expect(w.findComponent({name: 'AccountDeleteDialog'}).exists()).toBe(false)
    expect(accountService.listAccounts).toHaveBeenCalledTimes(2)
    expect(w.find('tr.selected').text()).toContain('A')
  })

  it('opens the account activity report for the selected account', async () => {
    const w = await mountTab()
    const button = w.find('[data-test=activity]')
    expect(button.text()).toBe('Account activity')
    expect(button.attributes('disabled')).toBeDefined()
    await selectRow(w, 2)
    expect(button.attributes('disabled')).toBeUndefined()
    await button.trigger('click')
    expect(openAccountActivityTab).toHaveBeenCalledWith('3')
  })
})
