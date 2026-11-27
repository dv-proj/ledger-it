import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, contractService, databaseService} from '@/api/rpc'
import {choose, openPicker, pickerLabel, pickerValues} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {useEnums} from '@/enums/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import DepositOperationEditDialog from './DepositOperationEditDialog.vue'
import type {DepositOperationId} from './operationRows'
import {depositContract, depositOp, exchangeAccounts, operations, settings, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  contractService: {createDepositOperation: vi.fn(), updateDepositOperation: vi.fn(), postContractBatch: vi.fn(), unpostContractBatch: vi.fn()},
}))

const mounted: VueWrapper[] = []
const mountDialog = async (operation: DepositOperationId, b?: ReturnType<typeof depositOp>) => {
  const w = mount(DepositOperationEditDialog, {props: {contract: depositContract('1'), operation, batch: b}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const field = (w: VueWrapper, name: string) => w.find(`[data-test=${name}]`)
const labels = (w: VueWrapper) => w.findAll('.field > label').map((l) => l.text())
const save = async (w: VueWrapper) => {
  await w.find('footer button[type=submit]').trigger('click')
  await flushPromises()
}
const ok = (b = depositOp('9')) => ({batch: b, violations: []})

describe('DepositOperationEditDialog', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    // Названия операций - из кэша перечислений открытой БД
    useEnums().contractOperations.value = operations('')
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    await useShell().refreshSettings()
  })

  it('names the operation in the title and the account by the operation', async () => {
    const topup = await mountDialog('topup')
    expect(topup.find('.dialog-title-text').text()).toBe('New operation: Top-up')
    expect(labels(topup)).toEqual(['Date and time', 'Amount', 'Debit from account', 'Note'])
    expect(field(topup, 'amount-mark').text()).toBe('$')
    // у пополнения счета по умолчанию нет
    expect(pickerLabel(field(topup, 'account'))).toBe('— not set —')
    const withdraw = await mountDialog('withdraw')
    expect(labels(withdraw)[2]).toBe('Credit to account')
    expect(pickerLabel(field(withdraw, 'account'))).toBe('— by the deposit terms: 20 Bank —')
    const interest = await mountDialog('interest')
    expect(labels(interest)[2]).toBe('Interest income account')
    expect(pickerLabel(field(interest, 'account'))).toBe('— by the deposit terms: 20 Bank —')
  })

  it('creates the operation with the amount in minor units, the account and the note', async () => {
    vi.mocked(contractService.createDepositOperation).mockResolvedValue(ok())
    const w = await mountDialog('topup')
    await field(w, 'date-time').find('input').setValue(useShell().formatDateTime('20261105103000'))
    await field(w, 'amount').setValue('500,5')
    await openPicker(field(w, 'account'))
    // счета - всех валют (согласованность проверяет backend), без виртуальных и торговых
    expect(pickerValues()).toContain('3')
    expect(pickerValues()).toContain('5')
    expect(pickerValues()).not.toContain('6')
    await choose(field(w, 'account'), '4')
    await field(w, 'note').setValue('salary')
    await save(w)
    expect(contractService.createDepositOperation).toHaveBeenCalledWith({
      contract_id: '1', operation_id: 'topup', deposit_operation: {date_time: '20261105103000', note: 'salary', account_id: '4', amount: '50050'},
    })
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('sends an empty account as the default one', async () => {
    vi.mocked(contractService.createDepositOperation).mockResolvedValue(ok())
    const w = await mountDialog('interest')
    await field(w, 'amount').setValue('12,34')
    await save(w)
    expect(vi.mocked(contractService.createDepositOperation).mock.calls[0]![0]).toMatchObject({operation_id: 'interest', deposit_operation: {account_id: '0', amount: '1234'}})
  })

  it('fills the form from an unposted operation and updates it', async () => {
    vi.mocked(contractService.updateDepositOperation).mockResolvedValue(ok(depositOp('5')))
    const w = await mountDialog('topup', depositOp('5'))
    expect(w.find('.dialog-title-text').text()).toBe('Operation: Top-up')
    expect((field(w, 'amount').element as HTMLInputElement).value).toBe('500,00')
    expect(pickerLabel(field(w, 'account'))).toBe('20')
    await field(w, 'amount').setValue('600')
    await save(w)
    expect(contractService.updateDepositOperation).toHaveBeenCalledWith({id: '5', deposit_operation: expect.objectContaining({account_id: '4', amount: '60000', note: 'note5'})})
  })

  it('shows the backend violations at the fields and the general ones below', async () => {
    vi.mocked(contractService.createDepositOperation).mockResolvedValue({batch: undefined, violations: [
      violation('amount', 'error.contract_amount_invalid'), violation('account_id', 'error.contract_account_required'), violation('date_time', 'error.contract_date_out_of_range'),
      violation('id', 'error.contract_not_open'),
    ]})
    const w = await mountDialog('topup')
    await save(w)
    expect(w.findAll('.error').map((e) => e.text())).toEqual([
      'The operation date is outside the contract period.', 'The amount must be greater than zero.', 'Select the payout account.',
    ])
    expect(field(w, 'general-errors').text()).toContain('The contract is not open')
    expect(w.emitted('close')).toBeUndefined()
    await field(w, 'amount').setValue('1')
    expect(w.findAll('.error')).toHaveLength(2)
  })

  it('saves and posts; a posting violation keeps the dialog open on the saved operation', async () => {
    vi.mocked(contractService.createDepositOperation).mockResolvedValue(ok())
    vi.mocked(contractService.postContractBatch).mockResolvedValueOnce({batch: undefined, violations: [violation('id', 'error.contract_deposit_balance_negative')]})
    const w = await mountDialog('withdraw')
    await field(w, 'amount').setValue('1')
    await w.find('[data-test=save-and-post]').trigger('click')
    await flushPromises()
    expect(contractService.postContractBatch).toHaveBeenCalledWith({id: '9'})
    expect(w.text()).toContain('The deposit balance cannot become negative.')
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toBeUndefined()
    vi.mocked(contractService.updateDepositOperation).mockResolvedValue(ok())
    vi.mocked(contractService.postContractBatch).mockResolvedValue(ok(depositOp('9', {posted: true})))
    await w.find('[data-test=save-and-post]').trigger('click')
    await flushPromises()
    expect(contractService.updateDepositOperation).toHaveBeenCalled()
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('shows a posted operation read-only and cancels its posting', async () => {
    vi.mocked(contractService.unpostContractBatch).mockResolvedValue(ok(depositOp('5')))
    const w = await mountDialog('topup', depositOp('5', {posted: true}))
    expect(w.find('.dialog-title-text').text()).toBe('Operation: Top-up (posted)')
    expect(field(w, 'view-notice').exists()).toBe(true)
    expect(field(w, 'amount').text()).toBe('500,00')
    expect(field(w, 'account').text()).toBe('20 Bank')
    expect(w.find('footer button[type=submit]').exists()).toBe(false)
    await field(w, 'unpost').trigger('click')
    await flushPromises()
    expect(contractService.unpostContractBatch).toHaveBeenCalledWith({id: '5'})
    expect(w.emitted('saved')![0]).toEqual(['5'])
    expect(w.find('footer button[type=submit]').exists()).toBe(true)
  })
})
