import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import * as shellApi from '@/api/shell'
import {accountService, batchService, contractSalaryAccountService, contractService, counterpartyService, databaseService} from '@/api/rpc'
import {batchFocusRequest} from '@/batches/focusRequest'
import {batch as glBatch} from '@/batches/testData'
import {choose} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {VSPLIT_KEY, VSPLIT_MIN_PANE, VSPLIT_TABLE} from '@/items/useSplit'
import {useShell} from '@/shell/store'
import {useTabs} from '@/tabs/store'
import {CONTRACT_FILTER_DEBOUNCE_MS, resetContractFilter} from './contractList'
import ContractTab from './ContractTab.vue'
import {postContractNewRequest} from './newRequest'
import {contract, counterparties, exchangeAccounts, history, kinds, payout, salaryAccounts, settings, states, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn(), listDatabaseCurrencies: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  batchService: {listBatches: vi.fn()},
  counterpartyService: {listCounterparties: vi.fn()},
  contractSalaryAccountService: {listSalaryAccounts: vi.fn()},
  contractService: {
    listContracts: vi.fn(), listContractKinds: vi.fn(), listContractStates: vi.fn(), listContractBatches: vi.fn(), createContract: vi.fn(), updateContract: vi.fn(),
    deleteContract: vi.fn(), createStateOperation: vi.fn(), updateStateOperation: vi.fn(), createPayout: vi.fn(), updatePayout: vi.fn(),
    postContractBatch: vi.fn(), unpostContractBatch: vi.fn(), deleteContractBatch: vi.fn(),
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
const closeTopDialog = async () => {
  const buttons = document.body.querySelectorAll<HTMLButtonElement>('footer .btn')
  buttons[buttons.length - 1]!.click()
  await flushPromises()
}
const pressOps = async (w: VueWrapper, key: string, init: KeyboardEventInit = {}) => {
  w.find('[data-test=operations] .table-wrap').element.dispatchEvent(new KeyboardEvent('keydown', {key, bubbles: true, ...init}))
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
    vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties})
    vi.mocked(contractService.listContractKinds).mockResolvedValue({kinds})
    vi.mocked(contractService.listContractStates).mockResolvedValue({states})
    vi.mocked(contractService.listContracts).mockResolvedValue({contracts: [draft, open, closed]})
    vi.mocked(contractService.listContractBatches).mockResolvedValue({batches: [openOp, plain, postedPayout, draftOp]})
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
    expect(w.findAll('.top th').map((h) => h.text())).toEqual(['Number', 'Kind', 'State', 'Counterparty', 'Currency', 'Start date', 'End date', 'Note'])
    expect(rowsOf(w).map((r) => r.findAll('td').map((c) => c.text()))).toEqual([
      ['1', 'Work', 'Draft', 'A Alpha', 'USD', '01.11.2026', '31.12.2026', 'note1'],
      ['2', 'Work', 'Open', 'A Alpha', 'USD', '01.11.2026', '31.12.2026', 'note2'],
      ['3', 'Work', 'Closed', 'A Alpha', 'USD', '01.11.2026', '31.12.2026', 'note3'],
    ])
    expect(contractService.listContracts).toHaveBeenCalledWith({number: '', kind_id: '', state_id: '', counterparty_id: '0'})
    expect(w.find('.table-wrap').exists()).toBe(true)
  })

  it('requests the number, kind, state and counterparty filters from the backend with a debounce', async () => {
    const w = await mountTab()
    vi.mocked(contractService.listContracts).mockClear()
    await w.find('[data-test=number-filter]').setValue('12')
    await w.find('[data-test=kind-filter]').setValue('work')
    await w.find('[data-test=state-filter]').setValue('open')
    await choose(w.find('[data-test=counterparty-filter]'), '3')
    expect(contractService.listContracts).not.toHaveBeenCalled()
    await afterFilter()
    expect(contractService.listContracts).toHaveBeenCalledTimes(1)
    expect(contractService.listContracts).toHaveBeenCalledWith({number: '12', kind_id: 'work', state_id: 'open', counterparty_id: '3'})
    await choose(w.find('[data-test=counterparty-filter]'), '')
    await afterFilter()
    expect(vi.mocked(contractService.listContracts).mock.calls.at(-1)![0].counterparty_id).toBe('0')
  })

  it('offers the kinds and states of the backend in the filters', async () => {
    const w = await mountTab()
    expect(w.findAll('[data-test=kind-filter] option').map((o) => o.text())).toEqual(['Any', 'Work'])
    expect(w.findAll('[data-test=state-filter] option').map((o) => o.text())).toEqual(['Any', 'Draft', 'Open', 'Closed'])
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

  it('leaves the created unposted operation when posting is refused and shows the violations', async () => {
    vi.mocked(contractService.createStateOperation).mockResolvedValue({batch: draftOp, violations: []})
    vi.mocked(contractService.postContractBatch).mockResolvedValue({batch: undefined, violations: [violation('id', 'error.contract_not_open', {id: '2'})]})
    const w = await mountTab()
    await selectContract(w, 1)
    vi.mocked(contractService.listContractBatches).mockClear()
    await btn(w, 'close').trigger('click')
    await flushPromises()
    await confirmDialog(true)
    expect(w.find('.dialog-title-text').text()).toBe('The contract cannot be closed')
    expect(w.find('.line').text()).toContain('The contract is not open')
    // созданная операция видна в списке операций
    expect(contractService.listContractBatches).toHaveBeenCalledWith({contract_id: '2', number: ''})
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

  it('creates a contract with the button, F2 and a request posted while the tab is open', async () => {
    const w = await mountTab()
    await btn(w, 'new').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('New contract')
    await closeDialog(w)
    await press('F2')
    expect(w.find('.dialog-title-text').text()).toBe('New contract')
    await closeDialog(w)
    postContractNewRequest()
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('New contract')
    await closeDialog(w)
  })

  it('opens the editor with F7, Enter and double click, then reloads the list selecting the saved contract', async () => {
    vi.mocked(contractService.updateContract).mockResolvedValue({contract: draft, violations: []})
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await press('F7')
    expect(w.find('.dialog-title-text').text()).toBe('Contract')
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
    expect(w.find('[data-test=operations-hint]').exists()).toBe(false)
    expect(w.find('[data-test=operations-title]').text()).toBe('Operations of contract 1')
    expect(contractService.listContractBatches).toHaveBeenCalledWith({contract_id: '1', number: ''})
    await selectContract(w, 1)
    expect(w.find('[data-test=operations-title]').text()).toBe('Operations of contract 2')
    expect(contractService.listContractBatches).toHaveBeenLastCalledWith({contract_id: '2', number: ''})
    expect(w.find('[data-test=operations] [data-test=number-filter]').exists()).toBe(false)
  })

  it('shows a hint instead of the operations while there are no contracts', async () => {
    vi.mocked(contractService.listContracts).mockResolvedValue({contracts: []})
    const w = await mountTab()
    expect(w.find('[data-test=operations-hint]').text()).toBe('Select a contract to see its operations.')
    expect(w.find('[data-test=operations] .table-wrap').exists()).toBe(false)
    expect(contractService.listContractBatches).not.toHaveBeenCalled()
  })

  it('renders the operations with the number first, the note last and the net amount of payouts only', async () => {
    const w = await mountTab()
    await selectContract(w, 0)
    expect(w.findAll('[data-test=operations] th').map((h) => h.text())).toEqual(['Number', 'Date and time', 'Operation', 'Status', 'Net amount', 'Note'])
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
    vi.mocked(contractService.unpostContractBatch).mockResolvedValue({batch: undefined, violations: [violation('id', 'error.contract_has_posted_payouts')]})
    const w = await mountTab()
    await selectContract(w, 0)
    await opRowsOf(w)[0]!.trigger('click')
    vi.mocked(contractService.listContractBatches).mockClear()
    await btn(w, 'op-unpost').trigger('click')
    await flushPromises()
    expect(contractService.unpostContractBatch).toHaveBeenCalledWith({id: '1'})
    expect(document.body.textContent).toContain('The posting cannot be cancelled')
    expect(document.body.textContent).toContain('The contract has posted payouts')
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

  it('duplicates a payout as an unposted copy with the current moment and the duplicate note', async () => {
    vi.mocked(contractService.createPayout).mockResolvedValue({batch: payout('7'), violations: []})
    const w = await mountTab()
    await selectContract(w, 0)
    await opRowsOf(w)[2]!.trigger('click')
    vi.mocked(contractService.listContractBatches).mockResolvedValue({batches: [openOp, plain, postedPayout, draftOp, payout('7')]})
    await btn(w, 'op-duplicate').trigger('click')
    await flushPromises()
    expect(contractService.createPayout).toHaveBeenCalledWith({
      contract_id: '1',
      payout: {
        date_time: '0', note: `Duplicate of operation 3 dated ${stamp()} — note3`, account_id: '4',
        lines: [{salary_account_id: '1', account_id: '2', counterparty_id: '0', amount: '100000'}, {salary_account_id: '2', account_id: '4', counterparty_id: '3', amount: '13000'}],
      },
    })
    expect(opRowsOf(w)[4]!.classes()).toContain('selected')
  })

  it('F6 on the operations part duplicates the selected payout', async () => {
    vi.mocked(contractService.createPayout).mockResolvedValue({batch: payout('7'), violations: []})
    const w = await mountTab()
    await selectContract(w, 0)
    await pressOps(w, 'F6', {ctrlKey: true})
    expect(contractService.createPayout).not.toHaveBeenCalled()
    await opRowsOf(w)[2]!.trigger('click')
    await pressOps(w, 'F6', {ctrlKey: true})
    expect(contractService.createPayout).toHaveBeenCalledTimes(1)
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

  it('picks the filter counterparty in the catalog window with "..."', async () => {
    const dialogs = useDialogs()
    const w = await mountTab()
    await w.find('[data-test=counterparty-filter]').trigger('click')
    await flushPromises()
    document.body.querySelector<HTMLButtonElement>('.picker-browse')?.click()
    await flushPromises()
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['counterparties'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '3')
    await flushPromises()
    await afterFilter()
    expect(vi.mocked(contractService.listContracts).mock.calls.at(-1)![0].counterparty_id).toBe('3')
  })
})
