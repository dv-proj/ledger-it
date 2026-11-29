import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, contractSalaryAccountService, contractService, analyticService, databaseService} from '@/api/rpc'
import {choose, openPicker, pickerLabel, pickerValues} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {parseMoment} from '@/format/datetime'
import PayoutEditDialog from './PayoutEditDialog.vue'
import {contract, analyticSets, exchangeAccounts, payout, payoutLine, salaryAccounts, settings, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  analyticService: {listAnalyticSets: vi.fn().mockResolvedValue({sets: []})},
  contractSalaryAccountService: {listSalaryAccounts: vi.fn()},
  contractService: {createPayout: vi.fn(), updatePayout: vi.fn(), postContractBatch: vi.fn(), unpostContractBatch: vi.fn()},
}))

const mounted: VueWrapper[] = []
const mountDialog = async (b?: ReturnType<typeof payout>) => {
  const w = mount(PayoutEditDialog, {props: {contract: contract('1'), batch: b}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const save = async (w: VueWrapper) => {
  await w.find('footer button[type=submit]').trigger('click')
  await flushPromises()
}
const saveAndPost = async (w: VueWrapper) => {
  await w.find('[data-test=save-and-post]').trigger('click')
  await flushPromises()
}
const lineRow = (w: VueWrapper, i = 0) => w.findAll('[data-test=line]')[i]!
const cell = (w: VueWrapper, name: string, i = 0) => lineRow(w, i).find(`[data-test=${name}]`)
const ok = (b = payout('9')) => ({batch: b, violations: []})

describe('PayoutEditDialog', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(analyticService.listAnalyticSets).mockResolvedValue({sets: analyticSets})
    vi.mocked(contractSalaryAccountService.listSalaryAccounts).mockResolvedValue({salary_accounts: salaryAccounts})
    await useShell().refreshSettings()
  })

  it('starts with one empty line and offers only real accounts of the contract currency', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('New payout')
    expect(w.findAll('[data-test=line]')).toHaveLength(1)
    expect(pickerLabel(w.find('[data-test=account]'))).toBe('— not set —')
    // USD: 10, 10:01 и 20; счет в UZS, торговый и виртуальный не предлагаются
    await openPicker(w.find('[data-test=account]'))
    expect(pickerValues()).toEqual(['', '1', '2', '4'])
    expect(w.find('[data-test=net]').text()).toBe('0,00')
  })

  it('offers the salary kinds with their direction and fills the line account from the reference', async () => {
    const w = await mountDialog()
    await openPicker(cell(w, 'salary'))
    expect(pickerValues()).toEqual(['', '1', '2'])
    await choose(cell(w, 'salary'), '1')
    expect(pickerLabel(cell(w, 'line-account'))).toBe('10:01')
    expect(cell(w, 'line-direction').text()).toBe('Accrual')
    await choose(cell(w, 'salary'), '2')
    expect(pickerLabel(cell(w, 'line-account'))).toBe('20')
    expect(cell(w, 'line-direction').text()).toBe('Deduction')
  })

  it('fills an accrual line with the contract income account, a deduction with its own account, and keeps a manual account', async () => {
    const c = contract('1', {work: {salary: '0', income_account: {id: '4', full_code: '20', name: 'Bank'}}})
    const w = mount(PayoutEditDialog, {props: {contract: c}, attachTo: document.body})
    mounted.push(w)
    await flushPromises()
    // начисление: счет доходов договора вместо счета вида (10:01)
    await choose(cell(w, 'salary'), '1')
    expect(pickerLabel(cell(w, 'line-account'))).toBe('20')
    // удержание: счет вида
    await choose(cell(w, 'salary', 1), '2')
    expect(pickerLabel(cell(w, 'line-account', 1))).toBe('20')
    // явно выбранный счет строки не заменяется
    await choose(cell(w, 'line-account', 1), '2')
    await choose(cell(w, 'salary', 1), '1')
    expect(pickerLabel(cell(w, 'line-account', 1))).toBe('10:01')
    // без счета доходов договора - счет вида
    const plain = await mountDialog()
    await choose(cell(plain, 'salary'), '1')
    expect(pickerLabel(cell(plain, 'line-account'))).toBe('10:01')
  })

  it('prefills the line analytic set from the salary kind, leaves it empty without one and keeps a manual choice', async () => {
    const w = await mountDialog()
    expect(w.findAll('th').map((h) => h.text())).toContain('Analytics')
    expect(pickerLabel(cell(w, 'line-analytic-set'))).toBe('— contract analytics —')
    await choose(cell(w, 'salary'), '2')
    expect(pickerLabel(cell(w, 'line-analytic-set'))).toBe('B')
    await choose(cell(w, 'salary'), '1')
    expect(pickerLabel(cell(w, 'line-analytic-set'))).toBe('— contract analytics —')
    await choose(cell(w, 'line-analytic-set'), '1')
    await choose(cell(w, 'salary'), '2')
    expect(pickerLabel(cell(w, 'line-analytic-set'))).toBe('A')
  })

  it('shows the backend violation of the line analytic set at the field', async () => {
    vi.mocked(contractService.createPayout).mockResolvedValue({batch: undefined, violations: [violation('lines[0].analytic_set_id', 'error.contract_analytic_set_unknown', {id: '9'})]})
    const w = await mountDialog()
    await choose(cell(w, 'salary'), '1')
    await cell(w, 'amount').setValue('5')
    await save(w)
    expect(lineRow(w).findAll('.cell-error')).toHaveLength(1)
    await choose(cell(w, 'line-analytic-set'), '1')
    expect(lineRow(w).findAll('.cell-error')).toHaveLength(0)
  })

  it('edits the date and time in one combined text field in the DB formats, the new payout starts with now', async () => {
    const w = await mountDialog()
    expect(w.findAll('input.date-input, .datetime-field')).toHaveLength(1)
    const input = w.find('[data-test=date-time] input')
    expect(input.exists()).toBe(true)
    const shown = (input.element as HTMLInputElement).value
    expect(parseMoment(shown, useShell().dateFormat.value, useShell().timeFormat.value)?.hasTime).toBe(true)
    // сохраненная выплата показывает свое время теми же форматтерами, что список
    const w2 = await mountDialog(payout('4'))
    expect((w2.find('[data-test=date-time] input').element as HTMLInputElement).value).toBe(useShell().formatDateTime('20261105103000'))
  })

  it('sends the typed date and time as a UTC stamp and an empty text as now', async () => {
    vi.mocked(contractService.createPayout).mockResolvedValue(ok())
    vi.mocked(contractService.updatePayout).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(cell(w, 'salary'), '1')
    await cell(w, 'amount').setValue('10')
    const shell = useShell()
    const input = w.find('[data-test=date-time] input')
    await input.setValue(shell.formatDateTime('20261105103000'))
    await save(w)
    expect(vi.mocked(contractService.createPayout).mock.calls[0]![0].payout!.date_time).toBe('20261105103000')
    await w.find('[data-test=date-time] input').setValue('')
    await save(w)
    // после первого сохранения диалог редактирует созданную выплату
    expect(vi.mocked(contractService.updatePayout).mock.calls[0]![0].payout!.date_time).toBe('0')
  })

  it('marks an unreadable date invalid with the format hint and blocks the saving', async () => {
    vi.mocked(contractService.createPayout).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(cell(w, 'salary'), '1')
    await cell(w, 'amount').setValue('10')
    await w.find('[data-test=date-time] input').setValue('not a date')
    await flushPromises()
    expect(w.find('.datetime-field').classes()).toContain('invalid')
    expect(w.find('.error').text()).toMatch(/^Enter the date and time as /)
    await save(w)
    await saveAndPost(w)
    expect(contractService.createPayout).not.toHaveBeenCalled()
    expect(w.emitted('close')).toBeUndefined()
    await w.find('[data-test=date-time] input').setValue('')
    await flushPromises()
    expect(w.find('.datetime-field').classes()).not.toContain('invalid')
  })

  it('shows the currency symbol of the selected account next to the amount, the payout account and the net', async () => {
    const w = await mountDialog()
    // счет не выбран: символа нет, нетто - в валюте договора
    expect(cell(w, 'amount-mark').text()).toBe('')
    expect(w.find('[data-test=account-mark]').text()).toBe('')
    expect(w.find('[data-test=net-mark]').text()).toBe('$')
    await choose(cell(w, 'salary'), '1')
    expect(cell(w, 'amount-mark').text()).toBe('$')
    await choose(w.find('[data-test=account]'), '4')
    expect(w.find('[data-test=account-mark]').text()).toBe('$')
    expect(w.find('[data-test=net-mark]').text()).toBe('$')
  })

  it('takes the symbol from the currency of each line account, falling back to the currency code', async () => {
    const mixed = payout('5', {lines: [payoutLine('1'), payoutLine('2', {account: {id: '5', full_code: '30', name: 'Dinar'}})]})
    const w = await mountDialog(mixed)
    expect([0, 1].map((i) => cell(w, 'amount-mark', i).text())).toEqual(['$', 'KWD'])
    const posted = await mountDialog({...mixed, posted: true})
    expect(posted.findAll('[data-test=amount-mark]').map((m) => m.text()).slice(0, 2)).toEqual(['$', 'KWD'])
  })

  it('keeps an account chosen by the user when the salary kind changes', async () => {
    const w = await mountDialog()
    await choose(cell(w, 'salary'), '1')
    await choose(cell(w, 'line-account'), '4')
    await choose(cell(w, 'salary'), '2')
    expect(pickerLabel(cell(w, 'line-account'))).toBe('20')
    await choose(cell(w, 'line-account'), '2')
    await choose(cell(w, 'salary'), '1')
    expect(pickerLabel(cell(w, 'line-account'))).toBe('10:01')
  })

  it('appends an empty trailing line when the last one is filled and removes a line with the button', async () => {
    const w = await mountDialog()
    await choose(cell(w, 'salary'), '1')
    expect(w.findAll('[data-test=line]')).toHaveLength(2)
    await cell(w, 'amount', 1).setValue('5')
    expect(w.findAll('[data-test=line]')).toHaveLength(3)
    await lineRow(w, 0).find('[data-test=remove-line]').trigger('click')
    expect(w.findAll('[data-test=line]')).toHaveLength(2)
  })

  it('computes the net as accruals minus deductions', async () => {
    const w = await mountDialog()
    await choose(cell(w, 'salary'), '1')
    await cell(w, 'amount').setValue('1000')
    await choose(cell(w, 'salary', 1), '2')
    await cell(w, 'amount', 1).setValue('130,5')
    expect(w.find('[data-test=net]').text()).toBe('869,50')
    expect(w.find('[data-test=net-mark]').text()).toBe('$')
  })

  it('sends positive amounts in minimal units, the empty line is not sent and the account 0 stands for the reference', async () => {
    vi.mocked(contractService.createPayout).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(w.find('[data-test=account]'), '4')
    await choose(cell(w, 'salary'), '1')
    await cell(w, 'amount').setValue('1000')
    await choose(cell(w, 'line-account'), '')
    await choose(cell(w, 'salary', 1), '2')
    await cell(w, 'amount', 1).setValue('130,5')
    await w.find('[data-test=note]').setValue('hello')
    await save(w)
    const call = vi.mocked(contractService.createPayout).mock.calls[0]![0]
    expect(call.contract_id).toBe('1')
    expect(call.payout).toMatchObject({
      note: 'hello', account_id: '4',
      lines: [{salary_account_id: '1', account_id: '0', analytic_set_id: '0', amount: '100000'}, {salary_account_id: '2', account_id: '4', analytic_set_id: '3', amount: '13050'}],
    })
    expect(call.payout!.lines).toHaveLength(2)
    expect(call.payout!.date_time).toMatch(/^\d{14}$/)
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('shows the amounts of a saved payout as magnitudes with the direction labels', async () => {
    const w = await mountDialog(payout('4'))
    expect(w.find('.dialog-title-text').text()).toBe('Payout')
    expect(w.findAll('[data-test=line]')).toHaveLength(3)
    expect((cell(w, 'amount').element as HTMLInputElement).value).toBe('1000,00')
    expect((cell(w, 'amount', 1).element as HTMLInputElement).value).toBe('130,00')
    expect([0, 1].map((i) => cell(w, 'line-direction', i).text())).toEqual(['Accrual', 'Deduction'])
    expect(pickerLabel(w.find('[data-test=account]'))).toBe('20')
    expect(w.find('[data-test=net]').text()).toBe('870,00')
    vi.mocked(contractService.updatePayout).mockResolvedValue(ok(payout('4')))
    await save(w)
    const call = vi.mocked(contractService.updatePayout).mock.calls[0]![0]
    expect(call.id).toBe('4')
    expect(call.payout!.lines).toEqual([{salary_account_id: '1', account_id: '2', analytic_set_id: '0', amount: '100000'}, {salary_account_id: '2', account_id: '4', analytic_set_id: '3', amount: '13000'}])
  })

  it('shows the backend violations at the header and line fields and in the general list', async () => {
    vi.mocked(contractService.createPayout).mockResolvedValue({batch: undefined, violations: [
      violation('account_id', 'error.contract_account_required'),
      violation('lines[0].salary_account_id', 'error.contract_line_salary_account_required'),
      violation('lines[0].amount', 'error.contract_line_amount_invalid'),
      violation('lines', 'error.contract_accrual_required'),
    ]})
    const w = await mountDialog()
    await cell(w, 'amount').setValue('5')
    await save(w)
    expect(w.findAll('.error').map((e) => e.text())).toEqual(['Select the payout account.'])
    expect(lineRow(w).findAll('.cell-error').map((e) => e.text())).toEqual(['Select the accrual or deduction kind.', 'The line amount must be greater than zero.'])
    expect(w.find('[data-test=general-errors]').text()).toBe('Add at least one accrual line.')
    expect(w.emitted('close')).toBeUndefined()
    await choose(cell(w, 'salary'), '1')
    expect(lineRow(w).findAll('.cell-error').map((e) => e.text())).toEqual(['The line amount must be greater than zero.'])
  })

  it('saves and posts, closing the dialog on success', async () => {
    vi.mocked(contractService.createPayout).mockResolvedValue(ok())
    vi.mocked(contractService.postContractBatch).mockResolvedValue(ok(payout('9', {posted: true, ledger_batch_id: '5'})))
    const w = await mountDialog()
    await choose(cell(w, 'salary'), '1')
    await cell(w, 'amount').setValue('10')
    await saveAndPost(w)
    expect(contractService.postContractBatch).toHaveBeenCalledWith({id: '9'})
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('stays open as an editor of the saved payout when posting is refused and binds the violation to the field', async () => {
    vi.mocked(contractService.createPayout).mockResolvedValue(ok())
    vi.mocked(contractService.postContractBatch).mockResolvedValue({batch: undefined, violations: [violation('lines[0].account_id', 'error.contract_account_invalid', {contract_field: 'account_id'})]})
    const w = await mountDialog()
    await choose(cell(w, 'salary'), '1')
    await cell(w, 'amount').setValue('10')
    await saveAndPost(w)
    expect(w.emitted('close')).toBeUndefined()
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.find('.dialog-title-text').text()).toBe('Payout')
    expect(w.find('.error').text()).toBe('A virtual or trading account cannot be used in a contract.')
  })

  it('opens a posted payout read-only and unposts it', async () => {
    vi.mocked(contractService.unpostContractBatch).mockResolvedValue(ok(payout('4')))
    const w = await mountDialog(payout('4', {posted: true, ledger_batch_id: '7'}))
    expect(w.find('.dialog-title-text').text()).toBe('Payout (posted)')
    expect(w.find('[data-test=view-notice]').exists()).toBe(true)
    expect(w.find('footer button[type=submit]').exists()).toBe(false)
    expect(w.find('[data-test=add-line]').exists()).toBe(false)
    expect(w.findAll('[data-test=line]')).toHaveLength(2)
    expect(lineRow(w).findAll('td').map((c) => c.text()).slice(0, 5)).toEqual(['Wage', 'Accrual', '10:01 Cash', '', '1000,00 $'])
    expect(lineRow(w, 1).find('[data-test=line-analytic-set]').text()).toBe('B Beta')
    expect((w.find('[data-test=note]').element as HTMLInputElement).readOnly).toBe(true)
    await w.find('[data-test=unpost]').trigger('click')
    await flushPromises()
    expect(contractService.unpostContractBatch).toHaveBeenCalledWith({id: '4'})
    expect(w.emitted('saved')![0]).toEqual(['4'])
    expect(w.find('.dialog-title-text').text()).toBe('Payout')
  })

  it('picks the salary kind and the line account in the catalog windows with "..."', async () => {
    const dialogs = useDialogs()
    const w = await mountDialog()
    await openPicker(cell(w, 'salary'))
    document.body.querySelector<HTMLButtonElement>('.picker-popup .picker-browse')?.click()
    await flushPromises()
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['salaryAccounts'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '2')
    await flushPromises()
    expect(cell(w, 'line-direction').text()).toBe('Deduction')
  })
})
