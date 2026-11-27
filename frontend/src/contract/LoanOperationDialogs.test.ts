import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, contractService, databaseService} from '@/api/rpc'
import {choose, pickerLabel} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {useEnums} from '@/enums/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import DepositOperationEditDialog from './DepositOperationEditDialog.vue'
import LoanPaymentEditDialog from './LoanPaymentEditDialog.vue'
import OtherPaymentEditDialog from './OtherPaymentEditDialog.vue'
import {depositContract, depositOp, exchangeAccounts, loanContract, loanPayment, operations, otherPayment, settings, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  contractService: {
    createLoanDrawdown: vi.fn(), updateLoanDrawdown: vi.fn(), createLoanPayment: vi.fn(), updateLoanPayment: vi.fn(), createOtherPayment: vi.fn(), updateOtherPayment: vi.fn(),
    postContractBatch: vi.fn(), unpostContractBatch: vi.fn(),
  },
}))

const mounted: VueWrapper[] = []
const track = async (w: VueWrapper) => {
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

describe('loan operation dialogs', () => {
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

  it('creates a loan drawdown with the payment account of the loan as the default', async () => {
    const drawdown = depositOp('9', {kind_id: 'loan', operation: {id: 'drawdown', label: 'Drawdown'}})
    vi.mocked(contractService.createLoanDrawdown).mockResolvedValue({batch: drawdown, violations: []})
    const w = await track(mount(DepositOperationEditDialog, {props: {contract: loanContract('1'), operation: 'drawdown'}, attachTo: document.body}))
    expect(w.find('.dialog-title-text').text()).toBe('New operation: Drawdown')
    expect(labels(w)).toEqual(['Date and time', 'Amount', 'Credit to account', 'Note'])
    expect(pickerLabel(field(w, 'account'))).toBe('— by the loan terms: 20 Bank —')
    await field(w, 'amount').setValue('10000')
    await save(w)
    expect(contractService.createLoanDrawdown).toHaveBeenCalledWith({contract_id: '1', drawdown: expect.objectContaining({account_id: '0', amount: '1000000'})})
    expect(w.emitted('saved')![0]).toEqual(['9'])
  })

  it('updates an unposted drawdown', async () => {
    const drawdown = depositOp('5', {kind_id: 'loan', operation: {id: 'drawdown', label: 'Drawdown'}})
    vi.mocked(contractService.updateLoanDrawdown).mockResolvedValue({batch: drawdown, violations: []})
    const w = await track(mount(DepositOperationEditDialog, {props: {contract: loanContract('1'), operation: 'drawdown', batch: drawdown}, attachTo: document.body}))
    await save(w)
    expect(contractService.updateLoanDrawdown).toHaveBeenCalledWith({id: '5', drawdown: expect.objectContaining({account_id: '4', amount: '50000', note: 'note5'})})
  })

  it('creates a loan payment with the body and the interest, showing the total', async () => {
    vi.mocked(contractService.createLoanPayment).mockResolvedValue({batch: loanPayment('9'), violations: []})
    const w = await track(mount(LoanPaymentEditDialog, {props: {contract: loanContract('1')}, attachTo: document.body}))
    expect(w.find('.dialog-title-text').text()).toBe('New operation: Payment')
    expect(labels(w)).toEqual(['Date and time', 'Principal', 'Interest', 'Total', 'Payment account', 'Note'])
    expect(pickerLabel(field(w, 'account'))).toBe('— by the loan terms: 20 Bank —')
    await field(w, 'body').setValue('700')
    await field(w, 'interest').setValue('100,5')
    expect(field(w, 'total').text()).toBe('800,50 $')
    await save(w)
    expect(contractService.createLoanPayment).toHaveBeenCalledWith({contract_id: '1', payment: expect.objectContaining({account_id: '0', body: '70000', interest: '10050'})})
  })

  it('shows the payment violations at the fields and a posted payment read-only', async () => {
    vi.mocked(contractService.updateLoanPayment).mockResolvedValue({batch: undefined, violations: [
      violation('body', 'error.contract_loan_body_exceeds_debt'), violation('id', 'error.contract_loan_payment_invalid'),
    ]})
    const w = await track(mount(LoanPaymentEditDialog, {props: {contract: loanContract('1'), batch: loanPayment('5')}, attachTo: document.body}))
    expect((field(w, 'body').element as HTMLInputElement).value).toBe('700,00')
    expect(field(w, 'total').text()).toBe('800,00 $')
    await save(w)
    expect(w.findAll('.error').map((e) => e.text())).toEqual(['The principal repayment cannot exceed the outstanding debt.'])
    expect(field(w, 'general-errors').text()).toContain('The principal and interest cannot be negative')
    const posted = await track(mount(LoanPaymentEditDialog, {props: {contract: loanContract('1'), batch: loanPayment('6', {posted: true})}, attachTo: document.body}))
    expect(posted.find('.dialog-title-text').text()).toBe('Operation: Payment (posted)')
    expect(field(posted, 'body').text()).toBe('700,00')
    expect(field(posted, 'account').text()).toBe('20 Bank')
    expect(posted.find('footer button[type=submit]').exists()).toBe(false)
  })

  it('creates an other payment with the expense account and the default payment account of a loan or a deposit', async () => {
    vi.mocked(contractService.createOtherPayment).mockResolvedValue({batch: otherPayment('9'), violations: []})
    const w = await track(mount(OtherPaymentEditDialog, {props: {contract: loanContract('1')}, attachTo: document.body}))
    expect(w.find('.dialog-title-text').text()).toBe('New operation: Other payment')
    expect(labels(w)).toEqual(['Date and time', 'Amount', 'Expense account', 'Payment account', 'Note'])
    expect(pickerLabel(field(w, 'account'))).toBe('— by the contract terms: 20 Bank —')
    expect(w.text()).toContain('Empty - the payment account from the contract terms')
    await field(w, 'amount').setValue('50')
    await choose(field(w, 'expense-account'), '2')
    await save(w)
    expect(contractService.createOtherPayment).toHaveBeenCalledWith({contract_id: '1', other_payment: expect.objectContaining({expense_account_id: '2', account_id: '0', amount: '5000'})})
    const dep = await track(mount(OtherPaymentEditDialog, {props: {contract: depositContract('2')}, attachTo: document.body}))
    expect(pickerLabel(field(dep, 'account'))).toBe('— by the contract terms: 20 Bank —')
  })

  it('shows the expense account violation and a posted other payment read-only', async () => {
    vi.mocked(contractService.createOtherPayment).mockResolvedValue({batch: undefined, violations: [violation('expense_account_id', 'error.contract_expense_account_required')]})
    const w = await track(mount(OtherPaymentEditDialog, {props: {contract: loanContract('1')}, attachTo: document.body}))
    await save(w)
    expect(w.findAll('.error').map((e) => e.text())).toEqual(['Select an expense account.'])
    await choose(field(w, 'expense-account'), '2')
    expect(w.findAll('.error')).toHaveLength(0)
    const posted = await track(mount(OtherPaymentEditDialog, {props: {contract: loanContract('1'), batch: otherPayment('6', {posted: true})}, attachTo: document.body}))
    expect(field(posted, 'expense-account').text()).toBe('10:01 Cash')
    expect(field(posted, 'account').text()).toBe('20 Bank')
    expect(field(posted, 'amount').text()).toBe('50,00')
    expect(field(posted, 'unpost').exists()).toBe(true)
  })
})
