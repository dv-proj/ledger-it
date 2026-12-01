import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, batchService, contractService, databaseService} from '@/api/rpc'
import {choose} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {useEnums} from '@/enums/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import AmendEditDialog from './AmendEditDialog.vue'
import {amendOp, contract, depositContract, exchangeAccounts, kinds, loanContract, operations, repaymentKinds, revolvingContract, settings, states, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  enumService: {listEnumItems: vi.fn(async () => ({items: []}))},
  databaseService: {getSettings: vi.fn()},
  accountService: {listAccounts: vi.fn(), listKinds: vi.fn()},
  batchService: {listOperations: vi.fn()},
  contractService: {
    listContractKinds: vi.fn(), listContractStates: vi.fn(), listContractOperations: vi.fn(), listContractRepaymentKinds: vi.fn(),
    createContractAmend: vi.fn(), updateContractAmend: vi.fn(), postContractBatch: vi.fn(), unpostContractBatch: vi.fn(),
  },
}))

const mounted: VueWrapper[] = []
const mountDialog = async (c: ReturnType<typeof contract>, b?: ReturnType<typeof amendOp>) => {
  const w = mount(AmendEditDialog, {props: {contract: c, batch: b}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const term = (w: VueWrapper, key: string) => w.find(`[data-test=term-${key}]`)
const input = (w: VueWrapper, key: string) => term(w, key).find('[data-test=input]')
const labels = (w: VueWrapper) => w.findAll('tr.term td.label').map((c) => c.text())
const changed = (w: VueWrapper) => w.findAll('tr.term.changed td.label').map((c) => c.text())
const save = async (w: VueWrapper) => {
  await w.find('footer button[type=submit]').trigger('click')
  await flushPromises()
}

describe('AmendEditDialog', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    useEnums().clear()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(accountService.listKinds).mockResolvedValue({kinds: []})
    vi.mocked(batchService.listOperations).mockResolvedValue({operations: []})
    vi.mocked(contractService.listContractKinds).mockResolvedValue({kinds})
    vi.mocked(contractService.listContractStates).mockResolvedValue({states})
    vi.mocked(contractService.listContractOperations).mockImplementation(async (req) => ({operations: operations(req.kind_id)}))
    vi.mocked(contractService.listContractRepaymentKinds).mockResolvedValue({kinds: repaymentKinds})
    await useShell().refreshSettings()
  })

  it('shows the loan terms with the current values, highlights the changed ones and sends all terms of the kind', async () => {
    const amend = amendOp('9', loanContract('1'))
    vi.mocked(contractService.createContractAmend).mockResolvedValue({batch: amend, violations: []})
    const w = await mountDialog(loanContract('1'))
    expect(w.find('.dialog-title-text').text()).toBe('New operation: Amend')
    expect(labels(w)).toEqual([
      'End date', 'Annual rate', 'Loan amount', 'Number of payments', 'Repayment type', 'Interest expense account', 'Payment account', 'Payment schedule', 'Payment day',
    ])
    expect(w.findAll('tr.term td.shown').map((c) => c.text())).toEqual([
      '31.12.2026', '12,00 %', '10\u00A0000,00 $', '12', 'Annuity', '20 Bank', '20 Bank', 'Day of the month', '15',
    ])
    expect(changed(w)).toEqual([])
    expect((input(w, 'rate').element as HTMLInputElement).value).toBe('12,00')
    await input(w, 'rate').setValue('11')
    await input(w, 'payments_count').setValue('10')
    await input(w, 'period_kind').setValue('days')
    expect(changed(w)).toEqual(['Annual rate', 'Number of payments', 'Payment schedule'])
    await input(w, 'rate').setValue('12')
    expect(changed(w)).toEqual(['Number of payments', 'Payment schedule'])
    await w.find('[data-test=note]').setValue('shorter')
    await save(w)
    expect(contractService.createContractAmend).toHaveBeenCalledWith({contract_id: '1', amend: expect.objectContaining({
      note: 'shorter',
      terms: {
        date_end: '20261231', deposit: undefined, work: undefined,
        loan: {
          rate: '1200', amount: '1000000', payments_count: '10', repayment_kind_id: 'annuity', interest_account_id: '4', payment_account_id: '4',
          payment_period_kind: 'days', payment_day_no: '15',
        },
      },
    })})
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('shows the violations at the terms and the general ones below', async () => {
    vi.mocked(contractService.updateContractAmend).mockResolvedValue({batch: undefined, violations: [
      violation('loan.payments_count', 'error.contract_loan_payments_below_made', {count: '3'}), violation('id', 'error.contract_amend_no_changes'),
    ]})
    const w = await mountDialog(loanContract('1'), amendOp('5', loanContract('1')))
    expect(w.find('.dialog-title-text').text()).toBe('Operation: Amend')
    // новые значения операции: ставка 11 % и 10 платежей
    expect(changed(w)).toEqual(['Annual rate', 'Number of payments'])
    await save(w)
    expect(contractService.updateContractAmend).toHaveBeenCalledWith({id: '5', amend: expect.objectContaining({terms: expect.objectContaining({loan: expect.objectContaining({rate: '1100'})})})})
    expect(term(w, 'payments_count').find('[data-test=term-error]').text()).toBe('The number of payments cannot be less than the posted payments (3).')
    expect(w.find('[data-test=general-errors]').text()).toBe('The new terms do not differ from the current ones.')
    await input(w, 'payments_count').setValue('11')
    expect(term(w, 'payments_count').find('[data-test=term-error]').exists()).toBe(false)
  })

  it('shows a posted amendment read-only as previous and new values and cancels its posting', async () => {
    vi.mocked(contractService.unpostContractBatch).mockResolvedValue({batch: amendOp('5', loanContract('1')), violations: []})
    const w = await mountDialog(loanContract('1'), amendOp('5', loanContract('1'), {posted: true}))
    expect(w.find('.dialog-title-text').text()).toBe('Operation: Amend (posted)')
    expect(w.findAll('[data-test=terms] th').map((c) => c.text())).toEqual(['Term', 'Previous value', 'New value'])
    expect(w.findAll('[data-test=input]')).toHaveLength(0)
    expect(term(w, 'rate').find('[data-test=shown]').text()).toBe('12,00 %')
    expect(term(w, 'rate').find('[data-test=new]').text()).toBe('11,00 %')
    expect(changed(w)).toEqual(['Annual rate', 'Number of payments'])
    await w.find('[data-test=unpost]').trigger('click')
    await flushPromises()
    expect(contractService.unpostContractBatch).toHaveBeenCalledWith({id: '5'})
    expect(w.findAll('[data-test=input]').length).toBeGreaterThan(0)
  })

  it('offers only the terms of the contract kind: work and deposit', async () => {
    vi.mocked(contractService.createContractAmend).mockResolvedValue({batch: undefined, violations: []})
    const work = await mountDialog(contract('1', {work: {salary: '150000', income_account: undefined}}))
    expect(labels(work)).toEqual(['End date', 'Salary', 'Contract income account'])
    expect(work.findAll('tr.term td.shown').map((c) => c.text())).toEqual(['31.12.2026', '1\u00A0500,00 $', ''])
    await choose(input(work, 'income_account'), '4')
    expect(changed(work)).toEqual(['Contract income account'])
    await save(work)
    expect(vi.mocked(contractService.createContractAmend).mock.calls[0]![0].amend!.terms).toEqual({
      date_end: '20261231', deposit: undefined, work: {salary: '150000', income_account_id: '4'}, loan: undefined,
    })
    const dep = await mountDialog(depositContract('2'))
    expect(labels(dep)).toEqual(['End date', 'Annual rate', 'Capitalization', 'Interest income account', 'Payout account'])
    await input(dep, 'capitalization').setValue(false)
    expect(changed(dep)).toEqual(['Capitalization'])
  })

  it('labels the loan amount as the limit for a revolving credit line', async () => {
    const w = await mountDialog(revolvingContract('1'))
    expect(labels(w)[2]).toBe('Limit')
  })
})
