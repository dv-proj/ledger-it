import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import type {AccountUsage} from '@/api/gen/account'
import {accountService} from '@/api/rpc'
import {resetRevisions, revisionOf} from '@/catalog/revisions'
import {choose, openPicker, pickerValues} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import AccountDeleteDialog from './AccountDeleteDialog.vue'
import {acc, uzs} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  accountService: {deleteAccount: vi.fn()},
}))

// Удаляемый счет 2 (с субсчетом 3); кандидаты: 1 (родитель), 4 (виртуальный), 5 (торговый), 6 (другой вид), 7 (другая валюта)
const accounts = [
  acc('1', '0', 0, {has_children: true}),
  acc('2', '1', 1, {has_children: true, full_code: '1~2'}),
  acc('3', '2', 2, {full_code: '1~2~3'}),
  acc('4', '0', 0, {is_virtual: true}),
  acc('5', '0', 0, {is_trading: true}),
  acc('6', '0', 0, {kind_id: '2'}),
  acc('7', '0', 0, {currency: uzs}),
]

const usage = (over: Partial<AccountUsage> = {}): AccountUsage => ({
  needs_target: true, needs_postable_target: true,
  items: [{label_key: 'account_usage.ledger_posted', count: '12'}, {label_key: 'account_usage.subaccounts', count: '1'}],
  warnings: [], ...over,
})
const closedWarning = {field: 'id', key: 'error.account_delete_closed_period', params: {date: '31.10.2026', count: '3'}, message: ''}

const mounted: VueWrapper[] = []
const mountDialog = async (u = usage()) => {
  const w = mount(AccountDeleteDialog, {props: {account: accounts[1]!, usage: u, accounts}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const target = (w: VueWrapper) => w.find('[data-test=target]')
const clickDelete = async (w: VueWrapper) => {
  await w.find('[data-test=delete]').trigger('click')
  await flushPromises()
}

describe('AccountDeleteDialog', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(() => {
    vi.resetAllMocks()
    setLanguage('en_US')
    resetRevisions()
    useDialogs().closeMessage()
    useDialogs().answerConfirm(false)
  })

  it('shows the title, usage summary, warnings and the transfer text', async () => {
    const w = await mountDialog(usage({warnings: [closedWarning]}))
    expect(w.find('.dialog-title-text').text()).toContain('Delete account 1:2 n2')
    expect(w.findAll('[data-test=usage-item]').map((r) => r.findAll('td').map((c) => c.text()))).toEqual([['Posted lines', '12'], ['Subaccounts', '1']])
    expect(w.find('[data-test=warnings]').text()).toBe('Lines in the closed period (through 31.10.2026): 3. They will be moved.')
    expect(w.find('[data-test=transfer-text]').text()).toContain('cannot be undone')
    expect(w.find('[data-test=delete]').attributes('title')).toContain('(Ctrl+Shift+Enter)')
  })

  it('offers accounts of the same kind and currency outside the subtree, without virtual and trading ones', async () => {
    const w = await mountDialog()
    await openPicker(target(w))
    expect(pickerValues()).toEqual(['1'])
  })

  it('offers virtual and trading accounts when only subaccounts are moved', async () => {
    const w = await mountDialog(usage({needs_postable_target: false}))
    await openPicker(target(w))
    expect(pickerValues()).toEqual(['1', '4', '5'])
  })

  it('without a target sends the request and shows the required-field violation at the field and in the summary', async () => {
    vi.mocked(accountService.deleteAccount).mockResolvedValue({violations: [{field: 'target_account_id', key: 'error.account_delete_target_required', params: {}, message: ''}]})
    const w = await mountDialog()
    await clickDelete(w)
    expect(useDialogs().confirm.value).toBeNull()
    expect(accountService.deleteAccount).toHaveBeenCalledWith({id: '2', target_account_id: '0'})
    expect(w.find('.field.invalid [role=alert]').text()).toContain('choose an account')
    expect(document.body.querySelector('[data-test=violations-list]')?.textContent).toContain('Move to account: The account is used')
    expect(w.emitted('deleted')).toBeUndefined()
  })

  it('shows general violations in the form', async () => {
    vi.mocked(accountService.deleteAccount).mockResolvedValue({violations: [{field: 'id', key: 'error.account_delete_trading', params: {}, message: ''}]})
    const w = await mountDialog()
    await choose(target(w), '1')
    await clickDelete(w)
    useDialogs().answerConfirm(true)
    await flushPromises()
    expect(w.find('[data-test=general-errors]').text()).toContain('trading account')
  })

  it('does not delete when the confirmation is declined', async () => {
    const w = await mountDialog()
    await choose(target(w), '1')
    await clickDelete(w)
    useDialogs().answerConfirm(false)
    await flushPromises()
    expect(accountService.deleteAccount).not.toHaveBeenCalled()
  })

  it('confirms with the target and warnings, deletes, bumps revisions and reports the target', async () => {
    vi.mocked(accountService.deleteAccount).mockResolvedValue({violations: []})
    const w = await mountDialog(usage({warnings: [closedWarning]}))
    await choose(target(w), '1')
    await clickDelete(w)
    const text = useDialogs().confirm.value?.text ?? ''
    expect(text).toContain('Delete the account 1:2 n2?')
    expect(text).toContain('to the account 1 n1')
    expect(text).toContain('• Lines in the closed period')
    useDialogs().answerConfirm(true)
    await flushPromises()
    expect(accountService.deleteAccount).toHaveBeenCalledWith({id: '2', target_account_id: '1'})
    expect(w.emitted('deleted')).toEqual([['1']])
    expect(revisionOf('accounts')).toBe(1)
    expect(revisionOf('counterparties')).toBe(1)
    expect(revisionOf('itemGroups')).toBe(1)
  })
})
