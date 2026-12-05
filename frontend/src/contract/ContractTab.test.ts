import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import * as shellApi from '@/api/shell'
import {accountService, batchService, contractSalaryAccountService, contractService, analyticService, databaseService, itemService, locationService} from '@/api/rpc'
import {batchFocusRequest} from '@/batches/focusRequest'
import {batch as glBatch, itemList, locationList} from '@/batches/testData'
import {choose} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {useEnums} from '@/enums/store'
import {setLanguage} from '@/i18n'
import {VSPLIT_KEY, VSPLIT_MIN_PANE, VSPLIT_TABLE} from '@/items/useSplit'
import {useShell} from '@/shell/store'
import {useTabs} from '@/tabs/store'
import {CONTRACT_FILTER_DEBOUNCE_MS, resetContractFilter} from './contractList'
import ContractTab from './ContractTab.vue'
import {postContractNewRequest} from './newRequest'
import {
  amendOp, contract, analyticSets, depositContract, depositOp, exchangeAccounts, history, kinds, loanContract, loanPayment, operations, otherPayment, payout, repaymentKinds, revolvingContract,
  salaryAccounts, settings, states, vendorContract, vendorKind, vendorPayment, delivery, violation,
} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  enumService: {listEnumItems: vi.fn(async () => ({items: []}))},
  databaseService: {getSettings: vi.fn(), listDatabaseCurrencies: vi.fn()},
  accountService: {listAccounts: vi.fn(), listKinds: vi.fn()},
  batchService: {listBatches: vi.fn(), listOperations: vi.fn()},
  analyticService: {listAnalyticSets: vi.fn().mockResolvedValue({sets: []})},
  contractSalaryAccountService: {listSalaryAccounts: vi.fn()},
  locationService: {listLocations: vi.fn()},
  itemService: {listItems: vi.fn()},
  contractService: {
    listContracts: vi.fn(), listContractKinds: vi.fn(), listContractStates: vi.fn(), listContractBatches: vi.fn(), createContract: vi.fn(), updateContract: vi.fn(),
    deleteContract: vi.fn(), createStateOperation: vi.fn(), updateStateOperation: vi.fn(), createPayout: vi.fn(), updatePayout: vi.fn(),
    postContractBatch: vi.fn(), unpostContractBatch: vi.fn(), deleteContractBatch: vi.fn(), listContractOperations: vi.fn(), createDepositOperation: vi.fn(),
    updateDepositOperation: vi.fn(), replaceContractRemindRules: vi.fn(), createRemindDrafts: vi.fn(), listContractRepaymentKinds: vi.fn(),
    createLoanDrawdown: vi.fn(), updateLoanDrawdown: vi.fn(), createLoanPayment: vi.fn(), updateLoanPayment: vi.fn(), createOtherPayment: vi.fn(), updateOtherPayment: vi.fn(),
    createContractAmend: vi.fn(), updateContractAmend: vi.fn(), previewLoanPayments: vi.fn(), createLoanPayments: vi.fn(),
    createVendorDelivery: vi.fn(), updateVendorDelivery: vi.fn(), createVendorPayment: vi.fn(), updateVendorPayment: vi.fn(), getVendorDefaults: vi.fn(),
  },
}))

const mounted: VueWrapper[] = []
const mountTab = async () => {
  const w = mount(ContractTab, {attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const press = async (key: string, init: KeyboardEventInit = {}) => {
  window.dispatchEvent(new KeyboardEvent('keydown', {key, bubbles: true, ...init}))
  await flushPromises()
}
const wait = (ms: number) => new Promise((r) => setTimeout(r, ms))
const rowsOf = (w: VueWrapper) => w.findAll('tbody tr.contract-row')
const btn = (w: VueWrapper, name: string) => w.find(`[data-test=${name}]`)
const isDisabled = (w: VueWrapper, names: string[]) => names.map((n) => btn(w, n).attributes('disabled') !== undefined)
const closeDialog = async (w: VueWrapper) => {
  await w.find('footer .btn:last-child').trigger('click')
  await flushPromises()
}
const afterFilter = async () => {
  await wait(CONTRACT_FILTER_DEBOUNCE_MS + 60)
  await flushPromises()
}
const confirmDialog = async (ok: boolean) => {
  useDialogs().answerConfirm(ok)
  await flushPromises()
}

const draft = contract('1', {state: states[0]})
const open = contract('2')
const closed = contract('3', {state: states[2], has_operations: true})

// Операции договора: проведенное открытие, непроведенная и проведенная выплаты, непроведенное открытие
// Время в списках локальное: ожидаемый текст берется из тех же форматтеров
const stamp = () => useShell().formatDateTime('20261105103000')
const openOp = history('1', {posted: true})
const plain = payout('2')
const postedPayout = payout('3', {posted: true, ledger_batch_id: '9'})
const draftOp = history('4')
const opRowsOf = (w: VueWrapper) => w.findAll('tbody tr.operation-row')
const titles = () => [...document.body.querySelectorAll('.dialog-title-text')].map((e) => e.textContent)
const dialogValue = (name: string) => document.body.querySelector<HTMLInputElement>(`.dialog [data-test=${name}] input, .dialog input[data-test=${name}]`)?.value
const submitDialog = async () => {
  document.body.querySelector<HTMLButtonElement>('.dialog footer button[type=submit]')!.click()
  await flushPromises()
}
// Текст даты-времени, который диалог операции предлагает для текущего момента (с точностью до минуты)
const nowText = () => useShell().formatDate(new Date())
const closeTopDialog = async () => {
  const buttons = document.body.querySelectorAll<HTMLButtonElement>('footer .btn')
  buttons[buttons.length - 1]!.click()
  await flushPromises()
}
const pressOps = async (w: VueWrapper, key: string, init: KeyboardEventInit = {}) => {
  w.find('[data-test=lines] .table-wrap').element.dispatchEvent(new KeyboardEvent('keydown', {key, bubbles: true, ...init}))
  await flushPromises()
}
// Выбирает договор и ждет загрузки его операций
const selectContract = async (w: VueWrapper, index: number) => {
  await rowsOf(w)[index]!.trigger('click')
  await flushPromises()
}

describe('ContractTab', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    resetContractFilter()
    const dialogs = useDialogs()
    dialogs.closeMessage()
    dialogs.answerConfirm(false)
    useTabs().clear()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(databaseService.listDatabaseCurrencies).mockResolvedValue({currencies: []} as never)
    vi.mocked(analyticService.listAnalyticSets).mockResolvedValue({sets: analyticSets})
    // Перечисления договоров берутся из кэша useEnums: вкладка догружает его, если он пуст
    useEnums().clear()
    vi.mocked(accountService.listKinds).mockResolvedValue({kinds: []})
    vi.mocked(batchService.listOperations).mockResolvedValue({operations: []})
    vi.mocked(contractService.listContractKinds).mockResolvedValue({kinds})
    vi.mocked(contractService.listContractStates).mockResolvedValue({states})
    vi.mocked(contractService.listContractRepaymentKinds).mockResolvedValue({kinds: repaymentKinds})
    vi.mocked(contractService.listContracts).mockResolvedValue({contracts: [draft, open, closed]})
    vi.mocked(contractService.listContractBatches).mockResolvedValue({batches: [openOp, plain, postedPayout, draftOp]})
    vi.mocked(contractService.listContractOperations).mockImplementation(async (req) => ({operations: operations(req.kind_id)}))
    vi.mocked(contractService.replaceContractRemindRules).mockResolvedValue({rules: [], violations: []})
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(contractSalaryAccountService.listSalaryAccounts).mockResolvedValue({salary_accounts: salaryAccounts})
    batchFocusRequest.value = null
    await useShell().refreshSettings()
    vi.mocked(shellApi.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(shellApi.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as shellApi.ShellStateDto)
    await useShell().openDatabase()
    await flushPromises()
  })

  it('renders the columns with the number first and the note last, and the rows in server order', async () => {
    const w = await mountTab()
    expect(w.findAll('.top th').map((h) => h.text())).toEqual(['Number', 'Kind', 'State', 'Analytics', 'Currency', 'Start date', 'End date', 'Nearest operation', 'Balance', 'Available', 'Rate', 'Note'])
    expect(rowsOf(w).map((r) => r.findAll('td').map((c) => c.text()))).toEqual([
      ['1', 'Work', 'Draft', 'A Alpha', 'USD', '01.11.2026', '31.12.2026', '', '', '', '', 'note1'],
      ['2', 'Work', 'Open', 'A Alpha', 'USD', '01.11.2026', '31.12.2026', '', '', '', '', 'note2'],
      ['3', 'Work', 'Closed', 'A Alpha', 'USD', '01.11.2026', '31.12.2026', '', '', '', '', 'note3'],
    ])
    expect(contractService.listContracts).toHaveBeenCalledWith({number: '', kind_id: '', state_id: '', analytic_set_id: '0'})
    expect(w.find('.table-wrap').exists()).toBe(true)
  })

  it('requests the number, kind, state and analytic set filters from the backend with a debounce', async () => {
    const w = await mountTab()
    vi.mocked(contractService.listContracts).mockClear()
    await w.find('[data-test=number-filter]').setValue('12')
    await w.find('[data-test=kind-filter]').setValue('work')
    await w.find('[data-test=state-filter]').setValue('open')
    await choose(w.find('[data-test=analytic-set-filter]'), '3')
    expect(contractService.listContracts).not.toHaveBeenCalled()
    await afterFilter()
    expect(contractService.listContracts).toHaveBeenCalledTimes(1)
    expect(contractService.listContracts).toHaveBeenCalledWith({number: '12', kind_id: 'work', state_id: 'open', analytic_set_id: '3'})
    await choose(w.find('[data-test=analytic-set-filter]'), '')
    await afterFilter()
    expect(vi.mocked(contractService.listContracts).mock.calls.at(-1)![0].analytic_set_id).toBe('0')
  })

  it('offers the kinds and states of the backend in the filters', async () => {
    const w = await mountTab()
    expect(w.findAll('[data-test=kind-filter] option').map((o) => o.text())).toEqual(['All kinds', 'Work', 'Deposit', 'Loan'])
    expect(w.findAll('[data-test=state-filter] option').map((o) => o.text())).toEqual(['All states', 'Draft', 'Open', 'Closed'])
  })

  it('enables Open only for a draft and Close only for an open contract', async () => {
    const w = await mountTab()
    const names = ['edit', 'delete', 'open', 'close']
    // первый договор (черновик) выделен сразу
    expect(isDisabled(w, names)).toEqual([false, false, false, true])
    await rowsOf(w)[1]!.trigger('click')
    expect(isDisabled(w, names)).toEqual([false, false, true, false])
    await rowsOf(w)[2]!.trigger('click')
    expect(isDisabled(w, names)).toEqual([false, false, true, true])
  })

  it('opens a draft contract after the confirmation: creates the opening operation and posts it at once, keeping the selection', async () => {
    vi.mocked(contractService.createStateOperation).mockResolvedValue({batch: draftOp, violations: []})
    vi.mocked(contractService.postContractBatch).mockResolvedValue({batch: {...draftOp, posted: true}, violations: []})
    const w = await mountTab()
    await selectContract(w, 0)
    vi.mocked(contractService.listContracts).mockClear()
    vi.mocked(contractService.listContractBatches).mockClear()
    await btn(w, 'open').trigger('click')
    await flushPromises()
    expect(contractService.createStateOperation).not.toHaveBeenCalled()
    await confirmDialog(true)
    expect(contractService.createStateOperation).toHaveBeenCalledWith({contract_id: '1', operation_id: 'open', date_time: '0', note: ''})
    expect(contractService.postContractBatch).toHaveBeenCalledWith({id: '4'})
    // состояние договора и список операций перечитываются
    expect(contractService.listContracts).toHaveBeenCalledTimes(1)
    expect(contractService.listContractBatches).toHaveBeenCalledWith({contract_id: '1', number: ''})
    expect(rowsOf(w)[0]!.classes()).toContain('selected')
  })

  it('closes an open contract the same way with the closing operation', async () => {
    vi.mocked(contractService.createStateOperation).mockResolvedValue({batch: draftOp, violations: []})
    vi.mocked(contractService.postContractBatch).mockResolvedValue({batch: {...draftOp, posted: true}, violations: []})
    const w = await mountTab()
    await rowsOf(w)[1]!.trigger('click')
    await btn(w, 'close').trigger('click')
    await flushPromises()
    await confirmDialog(true)
    expect(contractService.createStateOperation).toHaveBeenCalledWith({contract_id: '2', operation_id: 'close', date_time: '0', note: ''})
    expect(contractService.postContractBatch).toHaveBeenCalledWith({id: '4'})
  })

  it('shows the backend violations of the creation in the common dialog and does not post', async () => {
    vi.mocked(contractService.createStateOperation).mockResolvedValue({batch: undefined, violations: [violation('operation_id', 'error.contract_operation_unsupported', {kind_id: 'work', operation_id: 'close'})]})
    const w = await mountTab()
    await rowsOf(w)[1]!.trigger('click')
    await btn(w, 'close').trigger('click')
    await flushPromises()
    await confirmDialog(true)
    expect(w.find('.dialog-title-text').text()).toBe('The contract cannot be closed')
    expect(w.find('.line').text()).toContain('does not allow the operation close')
    expect(contractService.postContractBatch).not.toHaveBeenCalled()
  })

  it('deletes the created operation when posting is refused and shows the violations', async () => {
    vi.mocked(contractService.createStateOperation).mockResolvedValue({batch: draftOp, violations: []})
    vi.mocked(contractService.postContractBatch).mockResolvedValue({batch: undefined, violations: [violation('id', 'error.contract_not_open', {id: '2'})]})
    vi.mocked(contractService.deleteContractBatch).mockResolvedValue({violations: []})
    const w = await mountTab()
    await selectContract(w, 1)
    vi.mocked(contractService.listContractBatches).mockClear()
    await btn(w, 'close').trigger('click')
    await flushPromises()
    await confirmDialog(true)
    expect(w.find('.dialog-title-text').text()).toBe('The contract cannot be closed')
    expect(w.find('.line').text()).toContain('The contract is not open')
    // непроведенная операция быстрого пути удалена, список операций не перечитывается
    expect(contractService.deleteContractBatch).toHaveBeenCalledWith({id: draftOp.id})
    expect(contractService.listContractBatches).not.toHaveBeenCalled()
  })

  it('does not open the contract when the confirmation is declined', async () => {
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await btn(w, 'open').trigger('click')
    await flushPromises()
    await confirmDialog(false)
    expect(contractService.createStateOperation).not.toHaveBeenCalled()
  })

  it('deletes the selected contract after the confirmation and selects the neighbour', async () => {
    vi.mocked(contractService.deleteContract).mockResolvedValue({violations: []})
    const w = await mountTab()
    await rowsOf(w)[1]!.trigger('click')
    vi.mocked(contractService.listContracts).mockResolvedValue({contracts: [draft, closed]})
    await press('F8')
    await confirmDialog(true)
    expect(contractService.deleteContract).toHaveBeenCalledWith({id: '2'})
    expect(rowsOf(w).map((r) => r.findAll('td')[0]!.text())).toEqual(['1', '3'])
    expect(rowsOf(w)[1]!.classes()).toContain('selected')
  })

  it('shows the violation when a contract with operations cannot be deleted', async () => {
    vi.mocked(contractService.deleteContract).mockResolvedValue({violations: [violation('id', 'error.contract_has_operations', {id: '3'})]})
    const w = await mountTab()
    await rowsOf(w)[2]!.trigger('click')
    await btn(w, 'delete').trigger('click')
    await flushPromises()
    await confirmDialog(true)
    expect(w.find('.dialog-title-text').text()).toBe('The contract cannot be deleted')
    expect(w.find('.line').text()).toBe('Contract 3 has operations: it cannot be deleted, and its kind and currency cannot be changed.')
    expect(rowsOf(w)).toHaveLength(3)
  })

  it('offers the contract kinds under New: the button, F2 and a request posted while the tab is open open the list', async () => {
    const w = await mountTab()
    const menu = () => w.findAll('.top .dropdown-panel button').map((b) => b.text())
    await btn(w, 'new').trigger('click')
    expect(menu()).toEqual(['Work', 'Deposit', 'Loan'])
    await btn(w, 'new-deposit').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('New contract: Deposit')
    expect(w.find('[data-test=deposit-block]').exists()).toBe(true)
    await closeDialog(w)
    await press('F2')
    expect(menu()).toEqual(['Work', 'Deposit', 'Loan'])
    expect(document.activeElement?.textContent).toBe('Work')
    await btn(w, 'new-work').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('New contract: Work')
    expect(w.find('[data-test=deposit-block]').exists()).toBe(false)
    await closeDialog(w)
    postContractNewRequest()
    await flushPromises()
    expect(menu()).toEqual(['Work', 'Deposit', 'Loan'])
  })

  it('opens the editor with F7, Enter and double click, then reloads the list selecting the saved contract', async () => {
    vi.mocked(contractService.updateContract).mockResolvedValue({contract: draft, violations: [], warnings: []})
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await press('F7')
    expect(w.find('.dialog-title-text').text()).toBe('Contract: Work')
    await closeDialog(w)
    await w.find('.table-wrap').trigger('keydown', {key: 'Enter'})
    await flushPromises()
    expect(w.find('.dialog-title-text').exists()).toBe(true)
    await closeDialog(w)
    await rowsOf(w)[0]!.trigger('dblclick')
    await flushPromises()
    vi.mocked(contractService.listContracts).mockClear()
    await w.find('footer button[type=submit]').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').exists()).toBe(false)
    expect(contractService.listContracts).toHaveBeenCalledTimes(1)
    expect(rowsOf(w)[0]!.classes()).toContain('selected')
  })

  it('selects the first contract on show and loads its operations; selection of another contract reloads them', async () => {
    const w = await mountTab()
    expect(w.find('[data-test=lines-hint]').exists()).toBe(false)
    expect(w.find('[data-test=lines-title]').text()).toBe('Operations of contract 1')
    expect(contractService.listContractBatches).toHaveBeenCalledWith({contract_id: '1', number: ''})
    await selectContract(w, 1)
    expect(w.find('[data-test=lines-title]').text()).toBe('Operations of contract 2')
    expect(contractService.listContractBatches).toHaveBeenLastCalledWith({contract_id: '2', number: ''})
    expect(w.find('[data-test=lines] [data-test=number-filter]').exists()).toBe(false)
  })

  it('shows a hint instead of the operations while there are no contracts', async () => {
    vi.mocked(contractService.listContracts).mockResolvedValue({contracts: []})
    const w = await mountTab()
    expect(w.find('[data-test=lines-hint]').text()).toBe('Select a contract to see its operations.')
    expect(w.find('[data-test=lines] .table-wrap').exists()).toBe(false)
    expect(contractService.listContractBatches).not.toHaveBeenCalled()
  })

  it('renders the operations with the number first, the note last and the net amount of payouts only', async () => {
    const w = await mountTab()
    await selectContract(w, 0)
    expect(w.findAll('[data-test=lines] th').map((h) => h.text())).toEqual(['Number', 'Date and time', 'Operation', 'Status', 'Amount', 'Note'])
    expect(opRowsOf(w).map((r) => r.findAll('td').map((c) => c.text()))).toEqual([
      ['1', stamp(), 'Open', 'Posted', '', ''],
      ['2', stamp(), 'Payout', 'Not posted', '870,00 $', 'note2'],
      ['3', stamp(), 'Payout', 'Posted', '870,00 $', 'note3'],
      ['4', stamp(), 'Open', 'Not posted', '', ''],
    ])
  })

  it('enables the operation actions by the state of the selected operation', async () => {
    const w = await mountTab()
    await selectContract(w, 0)
    const names = ['op-edit', 'op-delete', 'op-post', 'op-unpost', 'op-duplicate', 'op-entries']
    // первая строка (проведенное открытие) выделена сразу: можно смотреть и отменять проведение
    expect(opRowsOf(w)[0]!.classes()).toContain('selected')
    expect(isDisabled(w, names)).toEqual([false, true, true, false, true, true])
    // непроведенная выплата
    await opRowsOf(w)[1]!.trigger('click')
    expect(isDisabled(w, names)).toEqual([false, false, false, true, false, true])
    // проведенная выплата: дублирование и проводки ГК доступны
    await opRowsOf(w)[2]!.trigger('click')
    expect(isDisabled(w, names)).toEqual([false, true, true, false, false, false])
    // непроведенное открытие: изменение, удаление и проведение, но не дублирование
    await opRowsOf(w)[3]!.trigger('click')
    expect(isDisabled(w, names)).toEqual([false, false, false, true, true, true])
  })

  it('offers a new payout, opening or closing and opens the matching editor', async () => {
    const w = await mountTab()
    await selectContract(w, 0)
    await btn(w, 'op-new').trigger('click')
    expect(w.findAll('.dropdown-panel button').map((b) => b.text())).toEqual(['Payout', 'Open', 'Close'])
    await btn(w, 'op-new-payout').trigger('click')
    await flushPromises()
    expect(titles()).toEqual(['New payout'])
    await closeTopDialog()
    await btn(w, 'op-new').trigger('click')
    await btn(w, 'op-new-open').trigger('click')
    await flushPromises()
    expect(titles()).toEqual(['New operation: Open'])
    await closeTopDialog()
    await btn(w, 'op-new').trigger('click')
    await btn(w, 'op-new-close').trigger('click')
    await flushPromises()
    expect(titles()).toEqual(['New operation: Close'])
    await closeTopDialog()
    expect(titles()).toEqual([])
  })

  it('opens the list of new operations with Ctrl+F2', async () => {
    const w = await mountTab()
    await selectContract(w, 0)
    expect(w.find('.dropdown-panel').exists()).toBe(false)
    await pressOps(w, 'F2', {ctrlKey: true})
    await flushPromises()
    expect(w.findAll('.dropdown-panel button').map((b) => b.text())).toEqual(['Payout', 'Open', 'Close'])
    expect(titles()).toEqual([])
    // фокус на первом пункте, стрелки переходят между пунктами
    expect(document.activeElement?.textContent).toBe('Payout')
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', {key: 'ArrowDown', bubbles: true}))
    await flushPromises()
    expect(document.activeElement?.textContent).toBe('Open')
  })

  it('opens the editor of a payout, of an unposted state operation and read-only of posted operations', async () => {
    const w = await mountTab()
    await selectContract(w, 0)
    await opRowsOf(w)[1]!.trigger('click')
    await btn(w, 'op-edit').trigger('click')
    await flushPromises()
    expect(titles()).toEqual(['Payout'])
    await closeTopDialog()
    await opRowsOf(w)[3]!.trigger('dblclick')
    await flushPromises()
    expect(titles()).toEqual(['Operation: Open'])
    await closeTopDialog()
    await opRowsOf(w)[0]!.trigger('dblclick')
    await flushPromises()
    expect(titles()).toEqual(['Operation: Open (posted)'])
    expect(document.body.querySelector('[data-test=view-notice]')).not.toBeNull()
    await closeTopDialog()
    await opRowsOf(w)[2]!.trigger('dblclick')
    await flushPromises()
    expect(titles()).toEqual(['Payout (posted)'])
    await closeTopDialog()
  })

  it('reloads the operations and the contracts after a state operation is saved and posted in its editor', async () => {
    vi.mocked(contractService.createStateOperation).mockResolvedValue({batch: draftOp, violations: []})
    vi.mocked(contractService.postContractBatch).mockResolvedValue({batch: {...draftOp, posted: true}, violations: []})
    const w = await mountTab()
    await selectContract(w, 0)
    await btn(w, 'op-new').trigger('click')
    await btn(w, 'op-new-open').trigger('click')
    await flushPromises()
    vi.mocked(contractService.listContracts).mockClear()
    vi.mocked(contractService.listContractBatches).mockClear()
    document.body.querySelector<HTMLButtonElement>('[data-test=save-and-post]')!.click()
    await flushPromises()
    expect(contractService.createStateOperation).toHaveBeenCalledWith(expect.objectContaining({contract_id: '1', operation_id: 'open'}))
    expect(contractService.postContractBatch).toHaveBeenCalledWith({id: '4'})
    expect(titles()).toEqual([])
    expect(contractService.listContracts).toHaveBeenCalledTimes(1)
    expect(contractService.listContractBatches).toHaveBeenCalledTimes(1)
    expect(opRowsOf(w)[3]!.classes()).toContain('selected')
  })

  it('posts any selected operation with the button and F9, reloading the operations and the contracts', async () => {
    vi.mocked(contractService.postContractBatch).mockResolvedValue({batch: {...draftOp, posted: true}, violations: []})
    const w = await mountTab()
    await selectContract(w, 0)
    await opRowsOf(w)[3]!.trigger('click')
    vi.mocked(contractService.listContracts).mockClear()
    vi.mocked(contractService.listContractBatches).mockClear()
    await btn(w, 'op-post').trigger('click')
    await flushPromises()
    expect(contractService.postContractBatch).toHaveBeenCalledWith({id: '4'})
    expect(contractService.listContractBatches).toHaveBeenCalledTimes(1)
    // состояние договора могло измениться
    expect(contractService.listContracts).toHaveBeenCalledTimes(1)
    expect(opRowsOf(w)[3]!.classes()).toContain('selected')
    await opRowsOf(w)[1]!.trigger('click')
    await pressOps(w, 'F9')
    expect(contractService.postContractBatch).toHaveBeenLastCalledWith({id: '2'})
  })

  it('unposts with the button and Shift+F9 and shows violations in the common dialog without reloading', async () => {
    vi.mocked(contractService.unpostContractBatch).mockResolvedValue({batch: undefined, violations: [violation('id', 'error.contract_has_posted_operations')]})
    const w = await mountTab()
    await selectContract(w, 0)
    await opRowsOf(w)[0]!.trigger('click')
    vi.mocked(contractService.listContractBatches).mockClear()
    await btn(w, 'op-unpost').trigger('click')
    await flushPromises()
    expect(contractService.unpostContractBatch).toHaveBeenCalledWith({id: '1'})
    expect(document.body.textContent).toContain('The posting cannot be cancelled')
    expect(document.body.textContent).toContain('The contract has posted operations')
    expect(contractService.listContractBatches).not.toHaveBeenCalled()
    document.body.querySelector<HTMLButtonElement>('footer .btn')!.click()
    await flushPromises()
    await opRowsOf(w)[2]!.trigger('click')
    await pressOps(w, 'F9', {shiftKey: true})
    expect(contractService.unpostContractBatch).toHaveBeenLastCalledWith({id: '3'})
  })

  it('deletes the selected operation of any kind after the confirmation and selects the neighbour', async () => {
    vi.mocked(contractService.deleteContractBatch).mockResolvedValue({violations: []})
    const w = await mountTab()
    await selectContract(w, 0)
    await opRowsOf(w)[3]!.trigger('click')
    vi.mocked(contractService.listContractBatches).mockResolvedValue({batches: [openOp, plain, postedPayout]})
    await btn(w, 'op-delete').trigger('click')
    await flushPromises()
    expect(contractService.deleteContractBatch).not.toHaveBeenCalled()
    await confirmDialog(true)
    expect(contractService.deleteContractBatch).toHaveBeenCalledWith({id: '4'})
    expect(opRowsOf(w).map((r) => r.findAll('td')[0]!.text())).toEqual(['1', '2', '3'])
    expect(opRowsOf(w)[2]!.classes()).toContain('selected')
  })

  it('shows the violations of the operation deletion', async () => {
    vi.mocked(contractService.deleteContractBatch).mockResolvedValue({violations: [violation('id', 'error.contract_posted')]})
    const w = await mountTab()
    await selectContract(w, 0)
    await opRowsOf(w)[1]!.trigger('click')
    await btn(w, 'op-delete').trigger('click')
    await flushPromises()
    await confirmDialog(true)
    expect(document.body.textContent).toContain('The operation cannot be deleted')
    expect(document.body.textContent).toContain('The operation is posted')
    expect(opRowsOf(w)).toHaveLength(4)
  })

  it('handles F8 on the operations part for the operation, not for the contract', async () => {
    const w = await mountTab()
    await selectContract(w, 0)
    await opRowsOf(w)[1]!.trigger('click')
    await pressOps(w, 'F8', {ctrlKey: true})
    expect(useDialogs().confirm.value?.text).toContain('Delete the operation 2')
    expect(contractService.deleteContract).not.toHaveBeenCalled()
    await confirmDialog(false)
  })

  it('duplicates a payout through the prefilled creation dialog with the current moment and the duplicate note', async () => {
    vi.mocked(contractService.createPayout).mockResolvedValue({batch: payout('7'), violations: []})
    vi.mocked(contractSalaryAccountService.listSalaryAccounts).mockResolvedValue({salary_accounts: salaryAccounts})
    const w = await mountTab()
    await selectContract(w, 0)
    await opRowsOf(w)[2]!.trigger('click')
    vi.mocked(contractService.listContractBatches).mockResolvedValue({batches: [openOp, plain, postedPayout, draftOp, payout('7')]})
    await btn(w, 'op-duplicate').trigger('click')
    await flushPromises()
    // ничего не создано до сохранения: открыт диалог новой выплаты с полями образца
    expect(contractService.createPayout).not.toHaveBeenCalled()
    expect(titles()).toEqual(['New payout'])
    expect(dialogValue('date-time')).toContain(nowText())
    expect(dialogValue('date-time')).not.toBe(stamp())
    expect(dialogValue('note')).toBe(`Duplicate of operation 3 dated ${stamp()} — note3`)
    await submitDialog()
    const req = vi.mocked(contractService.createPayout).mock.calls[0]![0]
    expect(req).toMatchObject({
      contract_id: '1',
      payout: {
        note: `Duplicate of operation 3 dated ${stamp()} — note3`, account_id: '4',
        lines: [{salary_account_id: '1', account_id: '2', analytic_set_id: '0', amount: '100000'}, {salary_account_id: '2', account_id: '4', analytic_set_id: '3', amount: '13000'}],
      },
    })
    expect(req.payout!.date_time).toMatch(/^\d{14}$/)
    expect(req.payout!.date_time).not.toBe('20261105103000')
    expect(opRowsOf(w)[4]!.classes()).toContain('selected')
  })

  it('F6 on the operations part opens the duplicate of the selected payout', async () => {
    const w = await mountTab()
    await selectContract(w, 0)
    await pressOps(w, 'F6', {ctrlKey: true})
    expect(titles()).toEqual([])
    await opRowsOf(w)[2]!.trigger('click')
    await pressOps(w, 'F6', {ctrlKey: true})
    expect(titles()).toEqual(['New payout'])
    expect(contractService.createPayout).not.toHaveBeenCalled()
    await closeTopDialog()
  })

  it('highlights the end date of an unclosed contract that has ended', async () => {
    vi.mocked(contractService.listContracts).mockResolvedValue({contracts: [
      contract('1', {date_end: '20200101'}), contract('2', {date_end: '20200101', state: states[2]}), contract('3'), contract('4', {date_end: '0'}),
    ]})
    const w = await mountTab()
    expect(rowsOf(w).map((r) => r.find('[data-test=date-end]').classes('negative'))).toEqual([true, false, false, false])
  })

  it('shows the nearest operation date and name: accent for an upcoming one, danger for an overdue one', async () => {
    vi.mocked(contractService.listContracts).mockResolvedValue({contracts: [
      contract('1', {notify_date: '20261130', notify_operation_id: 'payment'}),
      contract('2', {notify_date: '20261120', notify_overdue: true, notify_operation_id: 'topup'}), contract('3'),
    ]})
    const w = await mountTab()
    const cells = rowsOf(w).map((r) => r.find('[data-test=notify-date]'))
    expect(cells.map((c) => c.text())).toEqual(['30.11.2026 Payment', '20.11.2026 Top-up', ''])
    expect(cells.map((c) => [c.classes('date-notify'), c.classes('overdue')])).toEqual([[true, false], [true, true], [false, false]])
  })

  it('goes to the linked GL entry from the entries dropdown of a posted payout', async () => {
    const w = await mountTab()
    await selectContract(w, 0)
    await opRowsOf(w)[2]!.trigger('click')
    await btn(w, 'op-entries').trigger('click')
    await w.find('[data-test=entries-go]').trigger('click')
    expect(useTabs().activeId.value).toBe('batches')
    expect(batchFocusRequest.value?.id).toBe('9')
    useTabs().clear()
    batchFocusRequest.value = null
  })

  it('shows the linked GL entry in a dialog from the entries dropdown', async () => {
    vi.mocked(batchService.listBatches).mockResolvedValue({batches: [glBatch('9', {posted: true})]})
    const w = await mountTab()
    await selectContract(w, 0)
    await opRowsOf(w)[2]!.trigger('click')
    await btn(w, 'op-entries').trigger('click')
    await w.find('[data-test=entries-show]').trigger('click')
    await flushPromises()
    expect(document.body.textContent).toContain('GL entry #9')
    expect(vi.mocked(batchService.listBatches).mock.calls[0]![0]).toMatchObject({number: '9'})
  })

  it('moves the operation selection with the arrow keys and refreshes with the button and F5', async () => {
    const w = await mountTab()
    await selectContract(w, 0)
    expect(opRowsOf(w)[0]!.classes()).toContain('selected')
    await pressOps(w, 'ArrowDown')
    expect(opRowsOf(w)[1]!.classes()).toContain('selected')
    await pressOps(w, 'End')
    expect(opRowsOf(w)[3]!.classes()).toContain('selected')
    vi.mocked(contractService.listContractBatches).mockClear()
    vi.mocked(contractService.listContracts).mockClear()
    await btn(w, 'op-refresh').trigger('click')
    expect(contractService.listContractBatches).toHaveBeenCalledTimes(1)
    await pressOps(w, 'F5', {ctrlKey: true})
    expect(contractService.listContractBatches).toHaveBeenCalledTimes(2)
    // F5 в нижней части не перечитывает договоры
    expect(contractService.listContracts).not.toHaveBeenCalled()
    expect(opRowsOf(w)[3]!.classes()).toContain('selected')
  })

  it('restores the height of the top part saved under its own key and exposes the splitter to the keyboard', async () => {
    vi.mocked(shellApi.getColumnWidths).mockImplementation(async (table: string): Promise<Record<string, number>> => (table === VSPLIT_TABLE ? {[VSPLIT_KEY]: 300} : {}))
    const w = await mountTab()
    expect(shellApi.getColumnWidths).toHaveBeenCalledWith(VSPLIT_TABLE)
    expect(w.find('section.top').attributes('style')).toContain('flex: 0 0 300px')
    const splitter = w.find('[data-test=splitter]')
    expect(splitter.attributes('role')).toBe('separator')
    expect(splitter.attributes('aria-orientation')).toBe('horizontal')
    expect(splitter.attributes('aria-valuenow')).toBe('300')
    expect(splitter.attributes('aria-label')).toBe('Resize the contracts and operations parts')
    await splitter.trigger('keydown', {key: 'ArrowDown'})
    expect(shellApi.saveColumnWidths).toHaveBeenLastCalledWith(VSPLIT_TABLE, {[VSPLIT_KEY]: 316})
    await splitter.trigger('keydown', {key: 'ArrowUp'})
    await splitter.trigger('keydown', {key: 'ArrowUp'})
    expect(shellApi.saveColumnWidths).toHaveBeenLastCalledWith(VSPLIT_TABLE, {[VSPLIT_KEY]: 284})
    expect(w.find('section.top').attributes('style')).toContain('284px')
  })

  it('keeps the minimum height of the top part when the splitter is pushed up', async () => {
    vi.mocked(shellApi.getColumnWidths).mockResolvedValue({[VSPLIT_KEY]: VSPLIT_MIN_PANE + 4})
    const w = await mountTab()
    await w.find('[data-test=splitter]').trigger('keydown', {key: 'ArrowUp'})
    expect(shellApi.saveColumnWidths).toHaveBeenLastCalledWith(VSPLIT_TABLE, {[VSPLIT_KEY]: VSPLIT_MIN_PANE})
  })

  it('refreshes with F5 and shows the empty text for an empty list', async () => {
    vi.mocked(contractService.listContracts).mockResolvedValue({contracts: []})
    const w = await mountTab()
    expect(w.find('tr.empty').text()).toBe('No contracts.')
    await press('F5')
    expect(contractService.listContracts).toHaveBeenCalledTimes(2)
  })

  it('picks the filter analytic set in the catalog window with "..."', async () => {
    const dialogs = useDialogs()
    const w = await mountTab()
    await w.find('[data-test=analytic-set-filter]').trigger('click')
    await flushPromises()
    document.body.querySelector<HTMLButtonElement>('.picker-browse')?.click()
    await flushPromises()
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['analyticSets'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '3')
    await flushPromises()
    await afterFilter()
    expect(vi.mocked(contractService.listContracts).mock.calls.at(-1)![0].analytic_set_id).toBe('3')
  })

  describe('deposit', () => {
    const dep = depositContract('5', {remind_rules: [{id: '1', operation_id: 'topup', period_kind: 'month', day_no: '5'}]})
    const topup = depositOp('11')
    const interest = depositOp('12', {operation: {id: 'interest', label: 'Interest'}, amount: '1234', posted: true, ledger_batch_id: '8'})
    const opening = history('10', {kind_id: 'deposit', posted: true})
    beforeEach(() => {
      vi.mocked(contractService.listContracts).mockResolvedValue({contracts: [dep, open]})
      vi.mocked(contractService.listContractBatches).mockResolvedValue({batches: [opening, topup, interest]})
    })

    it('shows the balance and the rate of a deposit in the list and the amounts of its operations', async () => {
      const w = await mountTab()
      expect(rowsOf(w)[0]!.findAll('td').map((c) => c.text())).toEqual(['5', 'Deposit', 'Open', 'A Alpha', 'USD', '01.11.2026', '31.12.2026', '', '1\u00A0500,00 $', '', '10,25 %', 'note5'])
      expect(opRowsOf(w).map((r) => r.findAll('td').map((c) => c.text())[4])).toEqual(['', '+500,00 $', '+12,34 $'])
    })

    it('offers the operations of the deposit kind under New operation and opens the deposit operation editor', async () => {
      const w = await mountTab()
      expect(contractService.listContractOperations).toHaveBeenCalledWith({kind_id: 'deposit'})
      await btn(w, 'op-new').trigger('click')
      expect(w.findAll('[data-test=lines] .dropdown-panel button').map((b) => b.text())).toEqual(['Open', 'Top-up', 'Withdraw', 'Interest', 'Close'])
      await btn(w, 'op-new-withdraw').trigger('click')
      await flushPromises()
      expect(titles()).toEqual(['New operation: Withdraw'])
      await closeTopDialog()
      await opRowsOf(w)[1]!.trigger('dblclick')
      await flushPromises()
      expect(titles()).toEqual(['Operation: Top-up'])
      await closeTopDialog()
      await opRowsOf(w)[2]!.trigger('dblclick')
      await flushPromises()
      expect(titles()).toEqual(['Operation: Interest (posted)'])
      await closeTopDialog()
      await opRowsOf(w)[0]!.trigger('dblclick')
      await flushPromises()
      expect(titles()).toEqual(['Operation: Open (posted)'])
      await closeTopDialog()
    })

    it('duplicates a deposit operation and offers its GL entries', async () => {
      vi.mocked(contractService.createDepositOperation).mockResolvedValue({batch: depositOp('13'), violations: []})
      const w = await mountTab()
      await opRowsOf(w)[2]!.trigger('click')
      expect(isDisabled(w, ['op-duplicate', 'op-entries'])).toEqual([false, false])
      await opRowsOf(w)[0]!.trigger('click')
      expect(isDisabled(w, ['op-duplicate', 'op-entries'])).toEqual([true, true])
      await opRowsOf(w)[1]!.trigger('click')
      await pressOps(w, 'F6', {ctrlKey: true})
      expect(titles()).toEqual(['New operation: Top-up'])
      expect(dialogValue('date-time')).toContain(nowText())
      expect(dialogValue('amount')).toBe('500,00')
      await submitDialog()
      expect(contractService.createDepositOperation).toHaveBeenCalledWith({
        contract_id: '5', operation_id: 'topup',
        deposit_operation: {date_time: expect.stringMatching(/^\d{14}$/), note: `Duplicate of operation 11 dated ${stamp()} — note11`, account_id: '4', amount: '50000'},
      })
    })

    it('enables Create drafts for a deposit with reminder rules whatever row is selected', async () => {
      vi.mocked(contractService.createRemindDrafts).mockResolvedValue({created_ids: ['20'], skipped: [], violations: []})
      const w = await mountTab()
      // ничего не выбрано или выбрана операция без правил: образец - последняя операция с правилом (пополнение 11)
      expect(isDisabled(w, ['op-drafts'])).toEqual([false])
      await opRowsOf(w)[2]!.trigger('click')
      expect(isDisabled(w, ['op-drafts'])).toEqual([false])
      await btn(w, 'op-drafts').trigger('click')
      await flushPromises()
      expect(titles()).toEqual(['Create drafts: Top-up'])
      document.body.querySelector<HTMLButtonElement>('[data-test=create]')!.click()
      await flushPromises()
      expect(contractService.createRemindDrafts).toHaveBeenCalledWith(expect.objectContaining({contract_id: '5', operation_id: 'topup', sample_id: '11'}))
      await closeTopDialog()
      // правила есть, но операций этого вида нет - образца нет
      vi.mocked(contractService.listContractBatches).mockResolvedValue({batches: [opening, interest]})
      await btn(w, 'op-refresh').trigger('click')
      await flushPromises()
      expect(isDisabled(w, ['op-drafts'])).toEqual([true])
    })

    it('enables Create drafts for an operation with reminder rules and reloads the operations after the drafts are created', async () => {
      vi.mocked(contractService.createRemindDrafts).mockResolvedValue({created_ids: ['20'], skipped: [], violations: []})
      const w = await mountTab()
      await opRowsOf(w)[1]!.trigger('click')
      expect(isDisabled(w, ['op-drafts'])).toEqual([false])
      await btn(w, 'op-drafts').trigger('click')
      await flushPromises()
      expect(titles()).toEqual(['Create drafts: Top-up'])
      document.body.querySelector<HTMLButtonElement>('[data-test=create]')!.click()
      await flushPromises()
      expect(contractService.createRemindDrafts).toHaveBeenCalledWith(expect.objectContaining({contract_id: '5', operation_id: 'topup', sample_id: '11'}))
      vi.mocked(contractService.listContractBatches).mockClear()
      document.body.querySelector<HTMLButtonElement>('footer [data-test=close]')!.click()
      await flushPromises()
      expect(titles()).toEqual([])
      expect(contractService.listContractBatches).toHaveBeenCalledWith({contract_id: '5', number: ''})
    })

    it('opens the deposit contract in its editor with the deposit block', async () => {
      const w = await mountTab()
      await press('F7')
      expect(w.find('[data-test=deposit-block]').exists()).toBe(true)
      expect((w.find('[data-test=rate]').element as HTMLInputElement).value).toBe('10,25')
      await closeDialog(w)
    })
  })
  describe('loan', () => {
    const loan = loanContract('6')
    const opening = history('10', {kind_id: 'loan', posted: true})
    const drawdown = depositOp('11', {kind_id: 'loan', operation: {id: 'drawdown', label: 'Drawdown'}, amount: '1000000', posted: true, ledger_batch_id: '7'})
    const pay = loanPayment('12')
    const fine = otherPayment('13')
    const amend = amendOp('14', loan)
    const postedAmend = amendOp('15', loan, {posted: true, note: 'cut'})
    beforeEach(() => {
      vi.mocked(contractService.listContracts).mockResolvedValue({contracts: [loan, open]})
      vi.mocked(contractService.listContractBatches).mockResolvedValue({batches: [opening, drawdown, pay, fine, amend, postedAmend]})
    })

    it('shows the loan debt and rate in the list, the operation amounts and the changed terms of amendments', async () => {
      const w = await mountTab()
      expect(rowsOf(w)[0]!.findAll('td').map((c) => c.text())).toEqual(['6', 'Loan', 'Open', 'A Alpha', 'USD', '01.11.2026', '31.12.2026', '', '8\u00A0000,00 $', '', '12,00 %', 'note6'])
      const cells = opRowsOf(w).map((r) => r.findAll('td').map((c) => c.text()))
      expect(cells.map((c) => c[4])).toEqual(['', '+10\u00A0000,00 $', '-800,00 $', '50,00 $', '', ''])
      // уменьшающие долг суммы сдвинуты в отдельный визуальный столбец
      expect(opRowsOf(w).map((r) => r.find('[data-test=op-amount]').classes('amount-minus'))).toEqual([false, false, true, false, false, false])
      expect(cells[4]![5]).toBe('Changed: Annual rate, Number of payments')
      expect(cells[5]![5]).toBe('Changed: Annual rate, Number of payments — cut')
      expect(opRowsOf(w)[4]!.findAll('td')[5]!.attributes('title')).toBe('Changed: Annual rate, Number of payments')
    })

    it('shows the available amount of a revolving line and highlights it when the debt is over the limit', async () => {
      vi.mocked(contractService.listContracts).mockResolvedValue({contracts: [
        revolvingContract('7'), revolvingContract('8', {balance: '1050000', available: '-50000'}), loan,
      ]})
      const w = await mountTab()
      const cells = rowsOf(w).map((r) => r.find('[data-test=available]'))
      expect(cells.map((c) => c.text())).toEqual(['2\u00A0000,00 $', '-500,00 $', ''])
      expect(cells.map((c) => c.classes('negative'))).toEqual([false, true, false])
      expect(w.findAll('.top th')[9]!.attributes('title')).toBe('Revolving loan: limit minus debt')
    })

    it('routes each loan operation to its editor', async () => {
      const w = await mountTab()
      await btn(w, 'op-new').trigger('click')
      expect(w.findAll('[data-test=lines] .dropdown-panel button').map((b) => b.text())).toEqual(['Open', 'Drawdown', 'Payment', 'Other payment', 'Amend', 'Close'])
      await btn(w, 'op-new').trigger('click')
      const cases: [string, string][] = [
        ['drawdown', 'New operation: Drawdown'], ['payment', 'New operation: Payment'], ['other_payment', 'New operation: Other payment'], ['amend', 'New operation: Amend'],
      ]
      for (const [id, title] of cases) {
        await btn(w, 'op-new').trigger('click')
        await btn(w, `op-new-${id}`).trigger('click')
        await flushPromises()
        expect(titles()).toEqual([title])
        await closeTopDialog()
      }
      const edits = ['Operation: Open (posted)', 'Operation: Drawdown (posted)', 'Operation: Payment', 'Operation: Other payment', 'Operation: Amend',
        'Operation: Amend (posted)']
      for (const [i, title] of edits.entries()) {
        await opRowsOf(w)[i]!.trigger('dblclick')
        await flushPromises()
        expect(titles()).toEqual([title])
        expect(document.body.querySelector('[data-test=terms]') !== null).toBe(title.includes('Amend'))
        await closeTopDialog()
      }
    })

    it('duplicates payments and other payments, but not amendments, and offers their GL entries', async () => {
      vi.mocked(contractService.createLoanPayment).mockResolvedValue({batch: loanPayment('20'), violations: []})
      vi.mocked(contractService.createOtherPayment).mockResolvedValue({batch: otherPayment('21'), violations: []})
      vi.mocked(contractService.createLoanDrawdown).mockResolvedValue({batch: drawdown, violations: []})
      const w = await mountTab()
      await opRowsOf(w)[4]!.trigger('click')
      expect(isDisabled(w, ['op-duplicate', 'op-entries'])).toEqual([true, true])
      const nowStamp = expect.stringMatching(/^\d{14}$/)
      await opRowsOf(w)[2]!.trigger('click')
      expect(isDisabled(w, ['op-duplicate'])).toEqual([false])
      await pressOps(w, 'F6', {ctrlKey: true})
      expect(titles()).toEqual(['New operation: Payment'])
      await submitDialog()
      expect(contractService.createLoanPayment).toHaveBeenCalledWith({
        contract_id: '6', payment: {date_time: nowStamp, note: `Duplicate of operation 12 dated ${stamp()} — note12`, account_id: '4', body: '70000', interest: '10000'},
      })
      await opRowsOf(w)[3]!.trigger('click')
      await pressOps(w, 'F6', {ctrlKey: true})
      expect(titles()).toEqual(['New operation: Other payment'])
      await submitDialog()
      expect(contractService.createOtherPayment).toHaveBeenCalledWith({
        contract_id: '6', other_payment: {date_time: nowStamp, note: `Duplicate of operation 13 dated ${stamp()} — note13`, expense_account_id: '2', account_id: '4', amount: '5000'},
      })
      await opRowsOf(w)[1]!.trigger('click')
      expect(isDisabled(w, ['op-entries'])).toEqual([false])
      await pressOps(w, 'F6', {ctrlKey: true})
      expect(titles()).toEqual(['New operation: Drawdown'])
      await submitDialog()
      expect(contractService.createLoanDrawdown).toHaveBeenCalledWith({
        contract_id: '6', drawdown: {date_time: nowStamp, note: `Duplicate of operation 11 dated ${stamp()} — note11`, account_id: '4', amount: '1000000'},
      })
    })

    it('calculates payments instead of drafts for the loan payment and reloads the operations after creating them', async () => {
      vi.mocked(contractService.createLoanPayments).mockResolvedValue({
        start_date: '20261115', debt: '800000', remaining: '10', computed_value: '84000', value: '84000', rows: [], skipped: [], created_ids: ['30'], violations: [],
      })
      vi.mocked(contractService.previewLoanPayments).mockResolvedValue({
        start_date: '20261115', debt: '800000', remaining: '10', computed_value: '84000', value: '84000', rows: [], skipped: [], created_ids: [], violations: [],
      })
      const w = await mountTab()
      await opRowsOf(w)[2]!.trigger('click')
      expect(isDisabled(w, ['op-drafts', 'op-calc-payments'])).toEqual([true, false])
      await btn(w, 'op-calc-payments').trigger('click')
      await flushPromises()
      expect(titles()).toEqual(['Calculate payments'])
      document.body.querySelector<HTMLButtonElement>('footer [data-test=calculate]')!.click()
      await flushPromises()
      document.body.querySelector<HTMLButtonElement>('footer [data-test=create]')!.click()
      await flushPromises()
      expect(contractService.createLoanPayments).toHaveBeenCalledWith(expect.objectContaining({contract_id: '6', periods: '12', include_drafts: true}))
      vi.mocked(contractService.listContractBatches).mockClear()
      document.body.querySelector<HTMLButtonElement>('footer [data-test=close]')!.click()
      await flushPromises()
      expect(contractService.listContractBatches).toHaveBeenCalledWith({contract_id: '6', number: ''})
      // у договора другого вида кнопки расчета нет
      await rowsOf(w)[1]!.trigger('click')
      await flushPromises()
      expect(btn(w, 'op-calc-payments').exists()).toBe(false)
    })

    it('opens a new amendment from the contract editor of an open contract', async () => {
      const w = await mountTab()
      await press('F7')
      expect(w.find('[data-test=loan-block]').exists()).toBe(true)
      await w.find('[data-test=amend]').trigger('click')
      await flushPromises()
      expect(titles()).toEqual(['New operation: Amend'])
      await closeTopDialog()
    })
  })

  describe('vendor', () => {
    const vendor = vendorContract('6')
    const opening = history('10', {kind_id: 'vendor', posted: true})
    const supply = delivery('11', {amount: '0', vendor_lines: [{...delivery('11').vendor_lines[0]!, amount: '2000'}]})
    const pay = vendorPayment('12')
    const refund = vendorPayment('13', {operation: {id: 'refund', label: 'Refund'}, amount: '500'})
    beforeEach(() => {
      vi.mocked(contractService.listContractKinds).mockResolvedValue({kinds: [...kinds, vendorKind]})
      vi.mocked(contractService.listContracts).mockResolvedValue({contracts: [vendor, vendorContract('7', {balance: '5000'})]})
      vi.mocked(contractService.listContractBatches).mockResolvedValue({batches: [opening, supply, pay, refund]})
      vi.mocked(contractService.getVendorDefaults).mockResolvedValue({payment_account: undefined, debt: '10000', advance: '0'})
      vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
      vi.mocked(itemService.listItems).mockResolvedValue({items: itemList})
    })

    it('shows the vendor balance in the list highlighting a debt and the signed operation amounts', async () => {
      const w = await mountTab()
      const cells = rowsOf(w).map((r) => r.find('[data-test=balance]'))
      expect(cells.map((c) => c.text())).toEqual(['-100,00 $', '50,00 $'])
      expect(cells.map((c) => c.classes('negative'))).toEqual([true, false])
      expect(opRowsOf(w).map((r) => r.findAll('td')[4]!.text())).toEqual(['', '20,00 $', '+100,00 $', '-5,00 $'])
    })

    it('routes each vendor operation to its editor', async () => {
      const w = await mountTab()
      await btn(w, 'op-new').trigger('click')
      expect(w.findAll('[data-test=lines] .dropdown-panel button').map((b) => b.text())).toEqual(['Open', 'Delivery', 'Payment', 'Refund', 'Other payment', 'Amend', 'Close'])
      await btn(w, 'op-new').trigger('click')
      const cases: [string, string, string][] = [
        ['delivery', 'New operation: Delivery', 'lines-sum'], ['payment', 'New operation: Payment', 'amount-mark'], ['refund', 'New operation: Refund', 'amount-mark'],
        ['other_payment', 'New operation: Other payment', 'expense-account'], ['amend', 'New operation: Amend', 'vendor-template'],
      ]
      for (const [id, title, marker] of cases) {
        await btn(w, 'op-new').trigger('click')
        await btn(w, `op-new-${id}`).trigger('click')
        await flushPromises()
        expect(titles()).toEqual([title])
        expect(document.body.querySelector(`.dialog [data-test=${marker}]`)).not.toBeNull()
        await closeTopDialog()
      }
      // платеж договора с поставщиком открывается своим диалогом, а не платежом по кредиту
      await opRowsOf(w)[2]!.trigger('dblclick')
      await flushPromises()
      expect(titles()).toEqual(['Operation: Payment'])
      expect(document.body.querySelector('.dialog [data-test=body]')).toBeNull()
      expect(dialogValue('amount')).toBe('100,00')
      await closeTopDialog()
      await opRowsOf(w)[1]!.trigger('dblclick')
      await flushPromises()
      expect(titles()).toEqual(['Operation: Delivery'])
      await closeTopDialog()
    })

    it('duplicates a delivery and a refund', async () => {
      vi.mocked(contractService.createVendorPayment).mockResolvedValue({batch: vendorPayment('20'), violations: []})
      const w = await mountTab()
      await opRowsOf(w)[3]!.trigger('click')
      expect(isDisabled(w, ['op-duplicate'])).toEqual([false])
      await pressOps(w, 'F6', {ctrlKey: true})
      expect(titles()).toEqual(['New operation: Refund'])
      expect(contractService.getVendorDefaults).not.toHaveBeenCalled()
      await submitDialog()
      expect(contractService.createVendorPayment).toHaveBeenCalledWith({
        contract_id: '6', operation_id: 'refund', payment: expect.objectContaining({account_id: '4', amount: '500'}),
      })
      await opRowsOf(w)[1]!.trigger('click')
      expect(isDisabled(w, ['op-duplicate'])).toEqual([false])
    })
  })

  // Вкладка создается заново при каждой активации
  it('returns to the selected contract and operation when the tab is created again', async () => {
    vi.mocked(contractService.listContracts).mockResolvedValue({contracts: [draft, open, closed]})
    vi.mocked(contractService.listContractBatches).mockResolvedValue({batches: [openOp, plain, postedPayout, draftOp]})
    const w = await mountTab()
    await rowsOf(w)[1]!.trigger('click')
    await flushPromises()
    await opRowsOf(w)[2]!.trigger('click')
    w.unmount()
    mounted.pop()
    const again = await mountTab()
    expect(rowsOf(again)[1]!.classes()).toContain('selected')
    expect(opRowsOf(again)[2]!.classes()).toContain('selected')
    // Другая БД сбрасывает позицию
    again.unmount()
    mounted.pop()
    resetContractFilter()
    const fresh = await mountTab()
    expect(rowsOf(fresh)[0]!.classes()).toContain('selected')
    expect(opRowsOf(fresh)[0]!.classes()).toContain('selected')
  })
})
