import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, batchService, contractService, analyticService, databaseService} from '@/api/rpc'
import {choose, openPicker, pickerLabel, pickerValues} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {useEnums} from '@/enums/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import ContractEditDialog from './ContractEditDialog.vue'
import {contract, analyticSets, depositContract, exchangeAccounts, kinds, loanContract, operations, repaymentKinds, revolvingContract, settings, states, usd, uzs, vendorContract, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  enumService: {listEnumItems: vi.fn(async () => ({items: []}))},
  databaseService: {getSettings: vi.fn(), listDatabaseCurrencies: vi.fn()},
  analyticService: {listAnalyticSets: vi.fn().mockResolvedValue({sets: []})},
  accountService: {listAccounts: vi.fn(), listKinds: vi.fn()},
  batchService: {listOperations: vi.fn()},
  contractService: {listContractKinds: vi.fn(), listContractStates: vi.fn(), createContract: vi.fn(), updateContract: vi.fn(), listContractOperations: vi.fn(), replaceContractRemindRules: vi.fn(),
    listContractRepaymentKinds: vi.fn()},
}))

const mounted: VueWrapper[] = []
// Новый договор без явного вида открывается как трудовой (вид задается при открытии, в диалоге не меняется)
const mountDialog = async (c?: ReturnType<typeof contract>, kind = 'work') => {
  const w = mount(ContractEditDialog, {props: {contract: c, kind: c ? '' : kind}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const save = async (w: VueWrapper) => {
  await w.find('footer button[type=submit]').trigger('click')
  await flushPromises()
}
const field = (w: VueWrapper, name: string) => w.find(`[data-test=${name}]`)

describe('ContractEditDialog', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(databaseService.listDatabaseCurrencies).mockResolvedValue({currencies: [usd, uzs]})
    vi.mocked(analyticService.listAnalyticSets).mockResolvedValue({sets: analyticSets})
    // Перечисления договоров берутся из кэша useEnums: диалог догружает его, если он пуст
    useEnums().clear()
    vi.mocked(accountService.listKinds).mockResolvedValue({kinds: []})
    vi.mocked(batchService.listOperations).mockResolvedValue({operations: []})
    vi.mocked(contractService.listContractKinds).mockResolvedValue({kinds})
    vi.mocked(contractService.listContractStates).mockResolvedValue({states})
    vi.mocked(contractService.listContractRepaymentKinds).mockResolvedValue({kinds: repaymentKinds})
    vi.mocked(contractService.listContractOperations).mockImplementation(async (req) => ({operations: operations(req.kind_id)}))
    vi.mocked(contractService.replaceContractRemindRules).mockImplementation(async (req) => ({
      rules: req.rules.map((r, i) => ({id: String(i + 1), ...r})), violations: [],
    }))
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    await useShell().refreshSettings()
  })

  it('starts a new contract with the first kind, the draft state and empty dates', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('New contract: Work')
    expect(field(w, 'kind').exists()).toBe(false)
    expect(field(w, 'state').text()).toBe('Draft')
    expect(pickerLabel(field(w, 'analyticSet'))).toBe('— not set —')
    expect(pickerLabel(field(w, 'currency'))).toBe('— not set —')
    await openPicker(field(w, 'currency'))
    expect(pickerValues()).toEqual(['', 'USD', 'UZS'])
  })

  it('sends the chosen values with the dates as YYYYMMDD and closes with the saved id', async () => {
    vi.mocked(contractService.createContract).mockResolvedValue({contract: contract('9'), violations: [], warnings: []})
    const w = await mountDialog()
    await choose(field(w, 'analyticSet'), '3')
    await choose(field(w, 'currency'), 'USD')
    await w.find('[data-test=date-start] input').setValue('01.11.2026')
    await w.find('[data-test=note]').setValue('hello')
    await save(w)
    expect(contractService.createContract).toHaveBeenCalledWith({
      contract: {analytic_set_id: '3', kind_id: 'work', currency_id: 'USD', date_start: '20261101', date_end: '0', note: 'hello', work: {salary: '0', income_account_id: '0'}},
      confirm_warnings: false,
    })
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('fills the form from an existing contract and updates it', async () => {
    vi.mocked(contractService.updateContract).mockResolvedValue({contract: contract('4'), violations: [], warnings: []})
    const w = await mountDialog(contract('4'))
    expect(w.find('.dialog-title-text').text()).toBe('Contract: Work')
    expect(pickerLabel(field(w, 'analyticSet'))).toBe('A')
    expect(pickerLabel(field(w, 'currency'))).toBe('USD')
    expect(field(w, 'state').text()).toBe('Open')
    expect((w.find('[data-test=date-end] input').element as HTMLInputElement).value).toBe('31.12.2026')
    expect((field(w, 'note').element as HTMLInputElement).value).toBe('note4')
    await save(w)
    expect(contractService.updateContract).toHaveBeenCalledWith({
      id: '4', contract: {
        analytic_set_id: '1', kind_id: 'work', currency_id: 'USD', date_start: '20261101', date_end: '20261231', note: 'note4', work: {salary: '0', income_account_id: '0'},
      },
      confirm_warnings: false,
    })
  })

  it('locks the currency of a contract with operations', async () => {
    const w = await mountDialog(contract('4', {has_operations: true, state: states[0]}))
    expect(field(w, 'currency').attributes('disabled')).toBeDefined()
    expect(w.text()).toContain('The contract has operations')
    const free = await mountDialog(contract('5', {state: states[0]}))
    expect(free.find('[data-test=currency]').attributes('disabled')).toBeUndefined()
  })

  it('shows the backend violations at the fields and keeps the dialog open until the field is edited', async () => {
    vi.mocked(contractService.createContract).mockResolvedValue({contract: undefined, violations: [
      violation('analytic_set_id', 'error.contract_analytic_set_required'),
      violation('currency_id', 'error.contract_currency_required'),
      violation('date_end', 'error.contract_dates_order'),
    ], warnings: []})
    const w = await mountDialog()
    await save(w)
    expect(w.findAll('.error').map((e) => e.text())).toEqual([
      'Select an analytic set.', 'Select the contract currency.', 'The contract end date must not be earlier than the start date.',
    ])
    expect(w.emitted('close')).toBeUndefined()
    await choose(field(w, 'analyticSet'), '1')
    expect(w.findAll('.error')).toHaveLength(2)
  })

  it('asks to confirm the backend warnings and saves the contract with them only after the confirmation', async () => {
    const warning = violation('date_end', 'error.contract_dates_order')
    vi.mocked(contractService.createContract).mockImplementation(async (req) => (req.confirm_warnings
      ? {contract: contract('9'), violations: [], warnings: [warning]}
      : {contract: undefined, violations: [], warnings: [warning]}))
    const dialogs = useDialogs()
    const w = await mountDialog()
    await save(w)
    const text = 'The contract end date must not be earlier than the start date.'
    expect(dialogs.confirm.value?.title).toBe('Contract with errors')
    expect(dialogs.confirm.value?.text).toContain('• ' + text)
    expect(w.find('.error').text()).toBe(text)
    // Отказ: договор не сохранен, диалог открыт, предупреждение у поля
    dialogs.answerConfirm(false)
    await flushPromises()
    expect(contractService.createContract).toHaveBeenCalledTimes(1)
    expect(w.emitted('close')).toBeUndefined()
    expect(w.find('.error').text()).toBe(text)
    // Согласие: повторная отправка с confirm_warnings
    await save(w)
    dialogs.answerConfirm(true)
    await flushPromises()
    expect(contractService.createContract).toHaveBeenCalledTimes(3)
    expect(vi.mocked(contractService.createContract).mock.calls[2]![0].confirm_warnings).toBe(true)
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('offers the accounts of any currency, without virtual and trading ones, for the contract requisites', async () => {
    const w = await mountDialog(undefined, 'work')
    await choose(field(w, 'currency'), 'USD')
    await openPicker(field(w, 'income-account'))
    expect(pickerValues()).toEqual(['', ...exchangeAccounts.filter((a) => !a.is_virtual && !a.is_trading).map((a) => a.id)])
  })

  it('sends a value the backend rejects for an unrecognised date', async () => {
    vi.mocked(contractService.createContract).mockResolvedValue({contract: undefined, violations: [violation('date_start', 'error.contract_date_invalid')], warnings: []})
    const w = await mountDialog()
    await w.find('[data-test=date-start] input').setValue('31.02.2026')
    await save(w)
    expect(vi.mocked(contractService.createContract).mock.calls[0]![0].contract!.date_start).toBe('1')
    expect(w.find('.error').text()).toBe('Invalid date or time.')
  })
})

describe('ContractEditDialog: deposit and reminders', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(databaseService.listDatabaseCurrencies).mockResolvedValue({currencies: [usd, uzs]})
    vi.mocked(analyticService.listAnalyticSets).mockResolvedValue({sets: analyticSets})
    // Перечисления договоров берутся из кэша useEnums: диалог догружает его, если он пуст
    useEnums().clear()
    vi.mocked(accountService.listKinds).mockResolvedValue({kinds: []})
    vi.mocked(batchService.listOperations).mockResolvedValue({operations: []})
    vi.mocked(contractService.listContractKinds).mockResolvedValue({kinds})
    vi.mocked(contractService.listContractStates).mockResolvedValue({states})
    vi.mocked(contractService.listContractRepaymentKinds).mockResolvedValue({kinds: repaymentKinds})
    vi.mocked(contractService.listContractOperations).mockImplementation(async (req) => ({operations: operations(req.kind_id)}))
    vi.mocked(contractService.replaceContractRemindRules).mockImplementation(async (req) => ({
      rules: req.rules.map((r, i) => ({id: String(i + 1), ...r})), violations: [],
    }))
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    await useShell().refreshSettings()
  })

  const rules = (w: VueWrapper) => w.findAll('[data-test=rule]')
  const setRule = async (w: VueWrapper, index: number, operation: string, period: string, day: string) => {
    const row = rules(w)[index]!
    await row.find('[data-test=rule-operation]').setValue(operation)
    await row.find('[data-test=rule-period]').setValue(period)
    await row.find('[data-test=rule-day]').setValue(day)
  }

  it('shows the deposit block only for the deposit kind and sends the rate in hundredths of a percent with the accounts', async () => {
    vi.mocked(contractService.createContract).mockResolvedValue({contract: depositContract('9'), violations: [], warnings: []})
    const w = await mountDialog(undefined, 'deposit')
    expect(w.find('.dialog-title-text').text()).toBe('New contract: Deposit')
    expect(field(w, 'deposit-block').exists()).toBe(true)
    await choose(field(w, 'analyticSet'), '3')
    await choose(field(w, 'currency'), 'USD')
    // счета любой валюты (другая валюта - запрещающее нарушение backend), без виртуальных и торговых
    await openPicker(field(w, 'deposit-account'))
    expect(pickerValues()).toContain('3')
    expect(pickerValues()).toContain('5')
    expect(pickerValues()).not.toContain('6')
    expect(pickerValues()).not.toContain('7')
    expect(pickerValues()).toContain('2')
    await choose(field(w, 'deposit-account'), '2')
    await choose(field(w, 'interest-account'), '4')
    await choose(field(w, 'payout-account'), '4')
    await field(w, 'rate').setValue('10,25')
    await field(w, 'capitalization').setValue(true)
    await save(w)
    expect(vi.mocked(contractService.createContract).mock.calls[0]![0].contract!.deposit).toEqual({
      rate: '1025', capitalization: true, deposit_account_id: '2', interest_account_id: '4', payout_account_id: '4',
    })
    expect(contractService.replaceContractRemindRules).toHaveBeenCalledWith({contract_id: '9', rules: []})
    expect(w.emitted('close')).toHaveLength(1)
    // у вида «Работа» блока вклада нет, параметры не отправляются
    const work = await mountDialog()
    expect(work.find('[data-test=deposit-block]').exists()).toBe(false)
  })

  it('fills the deposit block from the contract and locks the deposit account of a contract with operations', async () => {
    vi.mocked(contractService.updateContract).mockResolvedValue({contract: depositContract('4'), violations: [], warnings: []})
    const w = await mountDialog(depositContract('4', {has_operations: true, state: states[0]}))
    expect((field(w, 'rate').element as HTMLInputElement).value).toBe('10,25')
    expect((field(w, 'capitalization').element as HTMLInputElement).checked).toBe(true)
    expect(pickerLabel(field(w, 'deposit-account'))).toBe('10:01')
    expect(field(w, 'deposit-account').attributes('disabled')).toBeDefined()
    expect(field(w, 'interest-account').attributes('disabled')).toBeUndefined()
    expect(w.text()).toContain('the deposit account cannot be changed')
    await field(w, 'rate').setValue('9,5')
    await save(w)
    expect(vi.mocked(contractService.updateContract).mock.calls[0]![0].contract!.deposit).toMatchObject({rate: '950', deposit_account_id: '2'})
  })

  it('shows the deposit violations at the deposit fields', async () => {
    vi.mocked(contractService.createContract).mockResolvedValue({contract: undefined, violations: [
      violation('deposit.rate', 'error.contract_deposit_rate_invalid'), violation('deposit.payout_account_id', 'error.contract_deposit_account_required'),
    ], warnings: []})
    const w = await mountDialog(undefined, 'deposit')
    await save(w)
    expect(w.findAll('[data-test=deposit-block] .error').map((e) => e.text())).toEqual(['The rate cannot be negative.', 'Select an account.'])
    expect(contractService.replaceContractRemindRules).not.toHaveBeenCalled()
    expect(w.emitted('close')).toBeUndefined()
  })

  // Новый вклад: набор аналитик, валюта USD и три счета выбраны
  const fillDeposit = async (w: VueWrapper) => {
    await choose(field(w, 'analyticSet'), '3')
    await choose(field(w, 'currency'), 'USD')
    await choose(field(w, 'deposit-account'), '2')
    await choose(field(w, 'interest-account'), '4')
    await choose(field(w, 'payout-account'), '4')
  }

  it('offers the initial amount only when creating a deposit', async () => {
    const w = await mountDialog(undefined, 'deposit')
    expect(field(w, 'start-amount').exists()).toBe(true)
    expect(field(w, 'start-account').exists()).toBe(true)
    expect(field(w, 'start-open').exists()).toBe(true)
    await openPicker(field(w, 'start-account'))
    expect(pickerValues()).toContain('3')
    expect(pickerValues()).not.toContain('6')
    const edited = await mountDialog(depositContract('4', {state: states[0]}))
    expect(edited.find('[data-test=start-amount]').exists()).toBe(false)
    const work = await mountDialog(undefined, 'work')
    expect(work.find('[data-test=start-open]').exists()).toBe(false)
  })

  it('opens and tops up the new deposit with the contract when the checkbox is ticked', async () => {
    vi.mocked(contractService.createContract).mockResolvedValue({contract: depositContract('9'), violations: [], warnings: []})
    const w = await mountDialog(undefined, 'deposit')
    await fillDeposit(w)
    await w.find('[data-test=note]').setValue('hello')
    expect(field(w, 'start-amount-mark').text()).toBe('$')
    await field(w, 'start-amount').setValue('1\u00A0500,5')
    await choose(field(w, 'start-account'), '3')
    await field(w, 'start-open').setValue(true)
    await save(w)
    const req = vi.mocked(contractService.createContract).mock.calls[0]![0]
    expect(req.deposit_start).toEqual({amount: '150050', account_id: '3', note: ''})
    expect(req.contract!.note).toBe('hello')
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('sends a ticked initial deposit without an amount for the backend to reject', async () => {
    vi.mocked(contractService.createContract).mockResolvedValue({contract: undefined, violations: [
      violation('deposit_start.amount', 'error.contract_amount_invalid'), violation('deposit_start.account_id', 'error.contract_account_required'),
    ], warnings: []})
    const w = await mountDialog(undefined, 'deposit')
    await field(w, 'start-open').setValue(true)
    await save(w)
    expect(vi.mocked(contractService.createContract).mock.calls[0]![0].deposit_start).toEqual({amount: '0', account_id: '0', note: ''})
    expect(w.findAll('[data-test=deposit-block] .error').map((e) => e.text())).toEqual(['The amount must be greater than zero.', 'Select the payout account.'])
    expect(w.emitted('close')).toBeUndefined()
    // правка поля снимает его нарушение
    await field(w, 'start-amount').setValue('10')
    expect(w.findAll('[data-test=deposit-block] .error')).toHaveLength(1)
  })

  it('appends the initial amount to the note instead of sending it when the checkbox is not ticked', async () => {
    vi.mocked(contractService.createContract).mockResolvedValue({contract: depositContract('9'), violations: [], warnings: []})
    const w = await mountDialog(undefined, 'deposit')
    await fillDeposit(w)
    await w.find('[data-test=note]').setValue('hello')
    await field(w, 'start-amount').setValue('1500')
    await choose(field(w, 'start-account'), '3')
    await save(w)
    const req = vi.mocked(contractService.createContract).mock.calls[0]![0]
    expect(req.deposit_start).toBeUndefined()
    expect(req.contract!.note).toBe('hello; Initial amount: 1\u00A0500,00 $')
    // без примечания - только текст суммы; без суммы примечание не меняется
    mounted.splice(0).forEach((x) => x.unmount())
    const bare = await mountDialog(undefined, 'deposit')
    await bare.find('[data-test=start-amount]').setValue('7')
    await save(bare)
    expect(vi.mocked(contractService.createContract).mock.calls[1]![0].contract!.note).toBe('Initial amount: 7')
    mounted.splice(0).forEach((x) => x.unmount())
    const empty = await mountDialog(undefined, 'deposit')
    await empty.find('[data-test=note]').setValue('plain')
    await save(empty)
    expect(vi.mocked(contractService.createContract).mock.calls[2]![0].contract!.note).toBe('plain')
  })

  it('shows the warnings at the fields without a confirmation when the deposit is opened with the contract', async () => {
    vi.mocked(contractService.createContract).mockResolvedValue({contract: undefined, violations: [],
      warnings: [violation('date_end', 'error.contract_dates_order')]})
    const dialogs = useDialogs()
    const w = await mountDialog(undefined, 'deposit')
    await field(w, 'start-amount').setValue('10')
    await field(w, 'start-open').setValue(true)
    await save(w)
    expect(dialogs.confirm.value).toBeNull()
    expect(contractService.createContract).toHaveBeenCalledTimes(1)
    expect(w.findAll('.error').map((e) => e.text())).toEqual(['The contract end date must not be earlier than the start date.'])
    expect(w.emitted('close')).toBeUndefined()
  })

  it('shows the initial deposit kind violation as a general error', async () => {
    vi.mocked(contractService.createContract).mockResolvedValue({contract: undefined, violations: [
      violation('deposit_start', 'error.contract_deposit_start_kind'),
    ], warnings: []})
    const w = await mountDialog(undefined, 'deposit')
    await field(w, 'start-open').setValue(true)
    await save(w)
    expect(field(w, 'general-errors').text()).toBe('An initial deposit can be made only for a deposit contract.')
  })

  it('edits the reminder rules with a trailing empty row and offers the kind operations except opening and closing', async () => {
    vi.mocked(contractService.updateContract).mockResolvedValue({contract: contract('4'), violations: [], warnings: []})
    const w = await mountDialog(contract('4', {remind_rules: [{id: '1', operation_id: 'payout', period_kind: 'month', day_no: '5'}]}))
    expect(rules(w)).toHaveLength(2)
    expect(rules(w)[0]!.findAll('[data-test=rule-operation] option').map((o) => o.text())).toEqual(['— not set —', 'Payout'])
    expect((rules(w)[0]!.find('[data-test=rule-day]').element as HTMLInputElement).value).toBe('5')
    await setRule(w, 1, 'payout', 'month', '20')
    expect(rules(w)).toHaveLength(3)
    await save(w)
    expect(contractService.replaceContractRemindRules).toHaveBeenCalledWith({contract_id: '4', rules: [
      {operation_id: 'payout', period_kind: 'month', day_no: '5'}, {operation_id: 'payout', period_kind: 'month', day_no: '20', notify_days: '3'},
    ]})
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('edits the notify days: a new rule defaults to 3, digits only, empty is not sent, the violation is shown on the field', async () => {
    vi.mocked(contractService.updateContract).mockResolvedValue({contract: contract('4'), violations: [], warnings: []})
    vi.mocked(contractService.replaceContractRemindRules).mockResolvedValueOnce({rules: [], violations: [
      violation('rules[1].notify_days', 'error.contract_remind_notify_days_invalid'),
    ]})
    const w = await mountDialog(contract('4', {remind_rules: [{id: '1', operation_id: 'payout', period_kind: 'month', day_no: '5', notify_days: '10'}]}))
    const notify = (i: number) => rules(w)[i]!.find('[data-test=rule-notify]')
    expect((notify(0).element as HTMLInputElement).value).toBe('10')
    expect((notify(1).element as HTMLInputElement).value).toBe('3')
    await setRule(w, 1, 'payout', 'week', '1')
    await notify(1).setValue('4x00')
    expect((notify(1).element as HTMLInputElement).value).toBe('400')
    await notify(0).setValue('')
    await save(w)
    expect(contractService.replaceContractRemindRules).toHaveBeenLastCalledWith({contract_id: '4', rules: [
      {operation_id: 'payout', period_kind: 'month', day_no: '5'}, {operation_id: 'payout', period_kind: 'week', day_no: '1', notify_days: '400'},
    ]})
    expect(vi.mocked(contractService.replaceContractRemindRules).mock.lastCall![0].rules[0]).not.toHaveProperty('notify_days')
    expect(rules(w)[1]!.find('.cell-error').text()).toBe('Notify days must be between 0 and 366.')
    await notify(1).setValue('30')
    expect(rules(w)[1]!.find('.cell-error').exists()).toBe(false)
  })

  it('offers the deposit operations for the reminders of a deposit', async () => {
    const w = await mountDialog(undefined, 'deposit')
    expect(rules(w)[0]!.findAll('[data-test=rule-operation] option').map((o) => o.text())).toEqual(['— not set —', 'Top-up', 'Withdraw', 'Interest'])
  })

  it('deletes a rule row with the button and Ctrl+F8', async () => {
    const w = await mountDialog(contract('4', {remind_rules: [
      {id: '1', operation_id: 'payout', period_kind: 'month', day_no: '5'}, {id: '2', operation_id: 'payout', period_kind: 'month', day_no: '20'},
    ]}))
    expect(rules(w)).toHaveLength(3)
    await rules(w)[0]!.find('[data-test=remove-rule]').trigger('click')
    expect(rules(w)).toHaveLength(2)
    const day = rules(w)[0]!.find('[data-test=rule-day]')
    await day.trigger('focusin')
    await day.trigger('keydown', {key: 'F8', ctrlKey: true})
    expect(rules(w)).toHaveLength(1)
    expect((rules(w)[0]!.find('[data-test=rule-day]').element as HTMLInputElement).value).toBe('')
  })

  it('shows the rule violations on the rows and keeps the dialog open after the contract is saved', async () => {
    vi.mocked(contractService.createContract).mockResolvedValue({contract: contract('9'), violations: [], warnings: []})
    vi.mocked(contractService.updateContract).mockResolvedValue({contract: contract('9'), violations: [], warnings: []})
    vi.mocked(contractService.replaceContractRemindRules).mockResolvedValueOnce({rules: [], violations: [
      violation('rules[1].day_no', 'error.contract_remind_day_invalid'), violation('rules[0].operation_id', 'error.contract_remind_duplicate'),
    ]})
    const w = await mountDialog()
    await setRule(w, 0, 'payout', 'month', '5')
    await setRule(w, 1, 'payout', 'week', '9')
    await save(w)
    expect(rules(w)[0]!.find('.cell-error').text()).toBe('This rule already exists.')
    expect(rules(w)[1]!.find('.cell-error').text()).toBe('The number is out of range for this period kind.')
    // договор уже сохранен: список выберет его, диалог остается открытым
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toBeUndefined()
    // правка поля снимает его нарушение; повторное сохранение изменяет сохраненный договор
    await rules(w)[1]!.find('[data-test=rule-day]').setValue('3')
    expect(rules(w)[1]!.find('.cell-error').exists()).toBe(false)
    await save(w)
    expect(contractService.createContract).toHaveBeenCalledTimes(1)
    expect(contractService.updateContract).toHaveBeenCalledWith(expect.objectContaining({id: '9'}))
    expect(w.emitted('close')).toHaveLength(1)
  })
})

describe('ContractEditDialog: work, loan and locked terms', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(databaseService.listDatabaseCurrencies).mockResolvedValue({currencies: [usd, uzs]})
    vi.mocked(analyticService.listAnalyticSets).mockResolvedValue({sets: analyticSets})
    useEnums().clear()
    vi.mocked(accountService.listKinds).mockResolvedValue({kinds: []})
    vi.mocked(batchService.listOperations).mockResolvedValue({operations: []})
    vi.mocked(contractService.listContractKinds).mockResolvedValue({kinds})
    vi.mocked(contractService.listContractStates).mockResolvedValue({states})
    vi.mocked(contractService.listContractRepaymentKinds).mockResolvedValue({kinds: repaymentKinds})
    vi.mocked(contractService.listContractOperations).mockImplementation(async (req) => ({operations: operations(req.kind_id)}))
    vi.mocked(contractService.replaceContractRemindRules).mockImplementation(async (req) => ({
      rules: req.rules.map((r, i) => ({id: String(i + 1), ...r})), violations: [],
    }))
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    await useShell().refreshSettings()
  })

  const rules = (w: VueWrapper) => w.findAll('[data-test=rule]')

  it('sends the salary and the income account of a work contract', async () => {
    vi.mocked(contractService.createContract).mockResolvedValue({contract: contract('9'), violations: [], warnings: []})
    const w = await mountDialog(undefined, 'work')
    expect(field(w, 'work-block').exists()).toBe(true)
    expect(field(w, 'loan-block').exists()).toBe(false)
    await choose(field(w, 'analyticSet'), '3')
    await choose(field(w, 'currency'), 'USD')
    expect(field(w, 'salary-mark').text()).toBe('$')
    await field(w, 'salary').setValue('1\u00A0500,50')
    await choose(field(w, 'income-account'), '2')
    await save(w)
    const input = vi.mocked(contractService.createContract).mock.calls[0]![0].contract!
    expect(input.work).toEqual({salary: '150050', income_account_id: '2'})
    expect(input.deposit).toBeUndefined()
    expect(input.loan).toBeUndefined()
  })

  it('sends the loan requisites with the repayment kind from the enum cache and shows the loan violations', async () => {
    vi.mocked(contractService.createContract).mockResolvedValueOnce({contract: undefined, violations: [
      violation('loan.payments_count', 'error.contract_loan_payments_count_invalid'), violation('loan.loan_account_id', 'error.contract_loan_account_kind'),
    ], warnings: []})
    const w = await mountDialog(undefined, 'loan')
    expect(field(w, 'loan-block').exists()).toBe(true)
    expect(field(w, 'deposit-block').exists()).toBe(false)
    expect(field(w, 'repayment-kind').findAll('option').map((o) => o.text())).toEqual(['— not set —', 'Equal', 'Annuity'])
    expect(rules(w)[0]!.findAll('[data-test=rule-operation] option').map((o) => o.text())).toEqual(['— not set —', 'Drawdown', 'Payment', 'Other payment'])
    await choose(field(w, 'currency'), 'USD')
    await field(w, 'loan-rate').setValue('12,5')
    await field(w, 'loan-amount').setValue('10000')
    await field(w, 'payments-count').setValue('12')
    await field(w, 'repayment-kind').setValue('annuity')
    await choose(field(w, 'loan-account'), '2')
    await choose(field(w, 'loan-interest-account'), '4')
    await choose(field(w, 'payment-account'), '4')
    await save(w)
    expect(vi.mocked(contractService.createContract).mock.calls[0]![0].contract!.loan).toEqual({
      rate: '1250', amount: '1000000', payments_count: '12', repayment_kind_id: 'annuity', loan_account_id: '2', interest_account_id: '4', payment_account_id: '4',
      revolving: false,
    })
    expect(w.findAll('[data-test=loan-block] .error').map((e) => e.text())).toEqual([
      'The number of payments must be greater than zero.', 'The loan account must be a liabilities account.',
    ])
  })

  it('shows the terms of an open contract read-only, keeps the note and offers to change the terms', async () => {
    vi.mocked(contractService.updateContract).mockResolvedValue({contract: loanContract('4'), violations: [], warnings: []})
    const w = await mountDialog(loanContract('4', {has_operations: true}))
    expect(field(w, 'terms-locked').exists()).toBe(true)
    for (const name of ['analyticSet', 'currency', 'loan-revolving', 'loan-rate', 'loan-amount', 'payments-count', 'repayment-kind', 'loan-account', 'loan-interest-account',
      'payment-account']) {
      expect(field(w, name).attributes('disabled'), name).toBeDefined()
    }
    expect(w.find('[data-test=date-end] input').attributes('disabled')).toBeDefined()
    expect(field(w, 'note').attributes('disabled')).toBeUndefined()
    // правило «Платежа» - условие кредита: только для чтения и без удаления; новые правила - без «Платежа»
    expect(rules(w)[0]!.find('[data-test=rule-operation]').attributes('disabled')).toBeDefined()
    expect(rules(w)[0]!.find('[data-test=remove-rule]').exists()).toBe(false)
    expect(rules(w)[1]!.findAll('[data-test=rule-operation] option').map((o) => o.text())).not.toContain('Payment')
    // диапазон уведомления - не условие договора: редактируется и у закрытого правила
    expect(rules(w)[0]!.find('[data-test=rule-notify]').attributes('disabled')).toBeUndefined()
    await rules(w)[0]!.find('[data-test=rule-notify]').setValue('7')
    await field(w, 'note').setValue('new note')
    await save(w)
    expect(vi.mocked(contractService.updateContract).mock.calls[0]![0].contract).toMatchObject({
      note: 'new note', loan: {rate: '1200', amount: '1000000', payments_count: '12', repayment_kind_id: 'annuity', loan_account_id: '2'},
    })
    expect(vi.mocked(contractService.replaceContractRemindRules).mock.calls[0]![0].rules[0]).toMatchObject({operation_id: 'payment', notify_days: '7'})
    await field(w, 'amend').trigger('click')
    expect(w.emitted('amend')).toHaveLength(1)
  })

  it('keeps everything editable in a draft and offers no amendment for a closed contract', async () => {
    const draft = await mountDialog(loanContract('4', {state: states[0]}))
    expect(field(draft, 'terms-locked').exists()).toBe(false)
    expect(field(draft, 'loan-rate').attributes('disabled')).toBeUndefined()
    expect(rules(draft)[0]!.find('[data-test=rule-operation]').attributes('disabled')).toBeUndefined()
    const closed = await mountDialog(loanContract('5', {state: states[2]}))
    expect(field(closed, 'terms-locked').exists()).toBe(true)
    expect(field(closed, 'amend').exists()).toBe(false)
  })

  it('switches the amount to a limit for a revolving line, sends the flag and locks it after opening', async () => {
    const label = (w: VueWrapper, name: string) => w.find(`label[for="${field(w, name).attributes('id')}"]`).text()
    vi.mocked(contractService.updateContract).mockResolvedValue({contract: loanContract('4'), violations: [], warnings: []})
    const draft = await mountDialog(loanContract('4', {state: states[0]}))
    const box = field(draft, 'loan-revolving')
    expect([label(draft, 'loan-revolving'), (box.element as HTMLInputElement).checked, box.attributes('disabled')]).toEqual(['Revolving line', false, undefined])
    expect(label(draft, 'loan-amount')).toBe('Loan amount')
    await box.setValue(true)
    expect(label(draft, 'loan-amount')).toBe('Limit')
    await save(draft)
    expect(vi.mocked(contractService.updateContract).mock.calls[0]![0].contract?.loan).toMatchObject({amount: '1000000', revolving: true})
    const open = await mountDialog(revolvingContract('5'))
    expect(field(open, 'loan-revolving').attributes('disabled')).toBeDefined()
    expect((field(open, 'loan-revolving').element as HTMLInputElement).checked).toBe(true)
    expect(label(open, 'loan-amount')).toBe('Limit')
  })

  it('locks the vendor balance account only when the backend says so', async () => {
    const free = vendorContract('6')
    const locked = vendorContract('7', {vendor: {...free.vendor!, balance_account_locked: true}})
    for (const [c, disabled] of [[free, false], [locked, true]] as const) {
      const w = await mountDialog(c, 'vendor')
      expect(field(w, 'balance-account').attributes('disabled') !== undefined).toBe(disabled)
      expect(field(w, 'expense-account').attributes('disabled')).toBeDefined()
    }
  })
})
