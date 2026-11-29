import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {SalaryDirection, type SalaryAccount} from '@/api/gen/contract_salary_account'
import {accountService, contractSalaryAccountService, analyticService, databaseService} from '@/api/rpc'
import {choose, pickerLabel, pickerValues, openPicker} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {analyticSets, exchangeAccounts, settings, usd} from '@/exchanges/testData'
import {useShell} from '@/shell/store'
import SalaryAccountsDialog from './SalaryAccountsDialog.vue'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  analyticService: {listAnalyticSets: vi.fn().mockResolvedValue({sets: []})},
  contractSalaryAccountService: {listSalaryAccounts: vi.fn(), createSalaryAccount: vi.fn(), updateSalaryAccount: vi.fn(), deleteSalaryAccount: vi.fn()},
}))

const salary = (id: string, over: Partial<SalaryAccount> = {}): SalaryAccount => ({
  id, name: `Kind ${id}`, account: {id: '2', full_code: '10~01', name: 'Cash'}, currency: usd, direction: SalaryDirection.SALARY_DIRECTION_ACCRUAL, in_use: false, analytic_set: undefined, ...over,
})
const data = [salary('1'), salary('2', {direction: SalaryDirection.SALARY_DIRECTION_DEDUCTION, in_use: true, analytic_set: {id: '3', code: 'B', name: 'Beta'}})]
const violation = (field: string, key: string, params: Record<string, string> = {}) => ({field, key, params, message: key})

const mounted: VueWrapper[] = []
const mountDialog = async (props: Record<string, unknown> = {}) => {
  const w = mount(SalaryAccountsDialog, {props, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const root = (w: VueWrapper) => w.find('.salary-accounts')
const answer = async (ok: boolean) => {
  await flushPromises()
  useDialogs().answerConfirm(ok)
  await flushPromises()
}

describe('SalaryAccountsDialog', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    useDialogs().answerConfirm(false)
    setLanguage('en_US')
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(analyticService.listAnalyticSets).mockResolvedValue({sets: analyticSets})
    vi.mocked(contractSalaryAccountService.listSalaryAccounts).mockResolvedValue({salary_accounts: data})
    await useShell().refreshSettings()
  })

  it('renders name, direction, account, currency and the used mark', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('Salary accruals and deductions')
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Name', 'Direction', 'Account', 'Default analytics', 'Currency', 'Used'])
    expect(w.findAll('tbody tr').map((r) => r.findAll('td').map((c) => c.text()))).toEqual([
      ['Kind 1', 'Accrual', '10:01 Cash', '', 'USD', ''],
      ['Kind 2', 'Deduction', '10:01 Cash', 'B Beta', 'USD', '✓'],
    ])
  })

  it('shows the empty text', async () => {
    vi.mocked(contractSalaryAccountService.listSalaryAccounts).mockResolvedValue({salary_accounts: []})
    const w = await mountDialog()
    expect(w.find('tr.empty').text()).toBe('No accruals or deductions.')
  })

  it('creates a kind: account through PickerSelect, direction from the short enumeration, new row selected', async () => {
    vi.mocked(contractSalaryAccountService.createSalaryAccount).mockResolvedValue({salary_account: salary('3'), violations: []})
    const w = await mountDialog()
    await root(w).trigger('keydown', {key: 'F2'})
    const editor = w.findComponent({name: 'SalaryAccountEditDialog'})
    expect(editor.find('.dialog-title-text').text()).toBe('New accrual or deduction')
    expect((editor.find('[data-test=direction]').element as HTMLSelectElement).value).toBe(String(SalaryDirection.SALARY_DIRECTION_ACCRUAL))
    expect(pickerLabel(editor.find('[data-test=account]'))).toBe('— not set —')
    await openPicker(editor.find('[data-test=account]'))
    expect(pickerValues()).toEqual(['', '1', '2', '3', '4', '5'])
    await choose(editor.find('[data-test=account]'), '4')
    expect(pickerLabel(editor.find('[data-test=analyticSet]'))).toBe('— not set —')
    await choose(editor.find('[data-test=analyticSet]'), '3')
    await editor.find('[data-test=name]').setValue('Bonus')
    await editor.find('[data-test=direction]').setValue(SalaryDirection.SALARY_DIRECTION_DEDUCTION)
    vi.mocked(contractSalaryAccountService.listSalaryAccounts).mockResolvedValue({salary_accounts: [...data, salary('3')]})
    await editor.find('form').trigger('submit')
    await flushPromises()
    expect(contractSalaryAccountService.createSalaryAccount).toHaveBeenCalledWith({name: 'Bonus', account_id: '4', direction: SalaryDirection.SALARY_DIRECTION_DEDUCTION, analytic_set_id: '3'})
    expect(w.findComponent({name: 'SalaryAccountEditDialog'}).exists()).toBe(false)
    expect(w.findAll('tbody tr')[2]!.classes()).toContain('selected')
  })

  it('shows the backend violations at the fields and keeps the editor open', async () => {
    vi.mocked(contractSalaryAccountService.createSalaryAccount).mockResolvedValue({salary_account: undefined, violations: [
      violation('name', 'error.contract_salary_account_name_required'),
      violation('account_id', 'error.contract_salary_account_account_required'),
      violation('analytic_set_id', 'error.contract_salary_account_analytic_set_unknown', {id: '9'}),
    ]})
    const w = await mountDialog()
    await root(w).trigger('keydown', {key: 'F2'})
    const editor = w.findComponent({name: 'SalaryAccountEditDialog'})
    await editor.find('form').trigger('submit')
    await flushPromises()
    expect(editor.findAll('.error').map((e) => e.text())).toHaveLength(3)
    expect(contractSalaryAccountService.createSalaryAccount).toHaveBeenCalledWith({name: '', account_id: '0', direction: SalaryDirection.SALARY_DIRECTION_ACCRUAL, analytic_set_id: '0'})
    await editor.find('[data-test=name]').setValue('X')
    expect(editor.findAll('.error')).toHaveLength(2)
  })

  it('edits the selected kind with F7 and the row double click', async () => {
    vi.mocked(contractSalaryAccountService.updateSalaryAccount).mockResolvedValue({salary_account: salary('2'), violations: []})
    const w = await mountDialog()
    await w.findAll('tbody tr')[1]!.trigger('click')
    await root(w).trigger('keydown', {key: 'F7'})
    const editor = w.findComponent({name: 'SalaryAccountEditDialog'})
    expect(editor.find('.dialog-title-text').text()).toBe('Accrual or deduction')
    expect((editor.find('[data-test=name]').element as HTMLInputElement).value).toBe('Kind 2')
    expect(pickerLabel(editor.find('[data-test=account]'))).toBe('10:01')
    expect(pickerLabel(editor.find('[data-test=analyticSet]'))).toBe('B')
    await editor.find('form').trigger('submit')
    await flushPromises()
    expect(contractSalaryAccountService.updateSalaryAccount).toHaveBeenCalledWith({
      id: '2', salary_account: {name: 'Kind 2', account_id: '2', direction: SalaryDirection.SALARY_DIRECTION_DEDUCTION, analytic_set_id: '3'},
    })
    await w.findAll('tbody tr')[0]!.trigger('dblclick')
    await flushPromises()
    expect(w.findComponent({name: 'SalaryAccountEditDialog'}).exists()).toBe(true)
  })

  it('deletes after the confirmation and shows the violation for a kind in use', async () => {
    vi.mocked(contractSalaryAccountService.deleteSalaryAccount).mockResolvedValueOnce({violations: [violation('id', 'error.contract_salary_account_in_use')]})
    const w = await mountDialog()
    await w.findAll('tbody tr')[1]!.trigger('click')
    await root(w).trigger('keydown', {key: 'F8'})
    await answer(true)
    expect(contractSalaryAccountService.deleteSalaryAccount).toHaveBeenCalledWith({id: '2'})
    expect(useDialogs().message.value).toEqual({title: 'Cannot delete the accrual or deduction', text: 'The kind is used in payouts: it cannot be deleted.'})
    useDialogs().closeMessage()
    vi.mocked(contractSalaryAccountService.deleteSalaryAccount).mockResolvedValueOnce({violations: []})
    vi.mocked(contractSalaryAccountService.listSalaryAccounts).mockResolvedValue({salary_accounts: [data[0]!]})
    await w.findAll('tbody tr')[0]!.trigger('click')
    await w.find('[data-test=delete]').trigger('click')
    await answer(true)
    expect(contractSalaryAccountService.deleteSalaryAccount).toHaveBeenLastCalledWith({id: '1'})
    expect(w.findAll('tbody tr')).toHaveLength(1)
  })

  it('in pick mode selects a row by double click, Enter or the Select button', async () => {
    const w = await mountDialog({pickMode: true})
    await w.findAll('tbody tr')[1]!.trigger('click')
    await w.find('[data-test=pick]').trigger('click')
    expect(w.emitted('pick')![0]).toEqual(['2'])
    await w.findAll('tbody tr')[0]!.trigger('dblclick')
    expect(w.emitted('pick')![1]).toEqual(['1'])
    await w.find('.table-wrap').trigger('keydown', {key: 'Enter'})
    expect(w.emitted('pick')![2]).toEqual(['1'])
    expect(w.findComponent({name: 'SalaryAccountEditDialog'}).exists()).toBe(false)
  })

  it('opens as a pickable catalog from the dialog host', async () => {
    const dialogs = useDialogs()
    const result = dialogs.pick('salaryAccounts')
    const host = mount((await import('@/dialogs/DialogHost.vue')).default, {attachTo: document.body})
    mounted.push(host)
    await flushPromises()
    await host.findAll('tbody tr')[0]!.trigger('dblclick')
    expect(await result).toBe('1')
  })

  it('pick mode: focuses the filter, hides non-matching rows and picks with Enter from the filter', async () => {
    const w = mount(SalaryAccountsDialog, {props: {pickMode: true}, attachTo: document.body})
    await flushPromises()
    const filter = w.find('[data-test=filter]')
    expect(document.activeElement).toBe(filter.element)
    await filter.setValue('kind 2')
    expect(w.findAll('tbody tr').map((r) => r.findAll('td')[0]!.text())).toEqual(['Kind 2'])
    expect(w.findAll('tbody tr')[0]!.classes()).toContain('selected')
    await filter.trigger('keydown', {key: 'Enter'})
    expect(w.emitted('pick')).toEqual([['2']])
    await filter.setValue('')
    await filter.trigger('keydown', {key: 'ArrowDown'})
    expect(w.findAll('tbody tr')).toHaveLength(2)
    w.unmount()
  })
})
