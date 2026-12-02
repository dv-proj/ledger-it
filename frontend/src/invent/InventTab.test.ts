import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {PostedFilter} from '@/api/gen/batch'
import * as shellApi from '@/api/shell'
import {accountService, batchService, analyticService, databaseService, inventService, itemService, locationService} from '@/api/rpc'
import {batchFocusRequest} from '@/batches/focusRequest'
import {batch as glBatch} from '@/batches/testData'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {useTabs} from '@/tabs/store'
import {INVENT_FILTER_DEBOUNCE_MS, resetInventFilter} from './inventList'
import {postInventNewRequest} from './newRequest'
import InventTab from './InventTab.vue'
import {correctionJournal, analyticSets, exchangeAccounts, itemList, journal, locationList, settings, transferJournal, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  batchService: {listBatches: vi.fn()},
  analyticService: {listAnalyticSets: vi.fn().mockResolvedValue({sets: []})},
  locationService: {listLocations: vi.fn()},
  itemService: {listItems: vi.fn()},
  inventService: {
    listInventJournals: vi.fn(), listInventOperations: vi.fn(), createInventJournal: vi.fn(), updateInventJournal: vi.fn(),
    deleteInventJournal: vi.fn(), postInventJournal: vi.fn(), unpostInventJournal: vi.fn(),
  },
}))

const mounted: VueWrapper[] = []
const mountTab = async () => {
  const w = mount(InventTab, {attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const press = async (key: string, init: KeyboardEventInit = {}) => {
  window.dispatchEvent(new KeyboardEvent('keydown', {key, bubbles: true, ...init}))
  await flushPromises()
}
const wait = (ms: number) => new Promise((r) => setTimeout(r, ms))
const rowsOf = (w: VueWrapper) => w.findAll('tbody tr.journal')
const btn = (w: VueWrapper, name: string) => w.find(`[data-test=${name}]`)
const disabled = (w: VueWrapper) => ['new', 'edit', 'delete', 'post', 'unpost'].map((n) => btn(w, n).attributes('disabled') !== undefined)
const closeDialog = async (w: VueWrapper) => {
  await w.find('footer .btn:last-child').trigger('click')
  await flushPromises()
}

const plain = journal('1')
const posted = journal('2', {posted: true, ledger_batch_id: '9'})

describe('InventTab', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    resetInventFilter()
    const dialogs = useDialogs()
    dialogs.closeMessage()
    dialogs.answerConfirm(false)
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(analyticService.listAnalyticSets).mockResolvedValue({sets: analyticSets})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
    vi.mocked(itemService.listItems).mockResolvedValue({items: itemList})
    vi.mocked(inventService.listInventOperations).mockResolvedValue({operations: [{id: 'income', label: 'Receipt'}, {id: 'transfer', label: 'Transfer'}, {id: 'writeoff', label: 'Writeoff'}, {id: 'correction', label: 'Correction'}]})
    vi.mocked(inventService.listInventJournals).mockResolvedValue({journals: [plain, posted]})
    await useShell().refreshSettings()
  })

  it('F6 duplicates the selected document and does nothing without a selection', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue({journal: undefined, violations: [violation('lines', 'error.invent_lines_required')]})
    const w = await mountTab()
    await press('F6')
    await flushPromises()
    expect(inventService.createInventJournal).not.toHaveBeenCalled()
    await rowsOf(w)[0]!.trigger('click')
    await press('F6')
    await flushPromises()
    expect(inventService.createInventJournal).toHaveBeenCalledTimes(1)
  })

  it('renders the columns in server order and requests the default year range', async () => {
    const w = await mountTab()
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Number', 'Date and time', 'Operation', 'Analytics', 'Location', 'Paired entries account', 'Amount', 'GL entry', 'Note'])
    const rows = rowsOf(w)
    expect(rows).toHaveLength(2)
    expect(rows[0]!.findAll('td').map((c) => c.text()).slice(2)).toEqual(['Receipt', 'A Alpha', 'W1 Main warehouse', '20 Bank', '10,50 $', 'Not posted', 'note1'])
    expect(rows[1]!.findAll('td')[7]!.text()).toBe('Posted')
    // строки выбранного документа - в нижней части
    expect(w.findAll('tbody tr.line')).toHaveLength(0)
    await rows[0]!.trigger('click')
    const lineRows = w.findAll('tbody tr.line')
    expect(lineRows).toHaveLength(1)
    expect(lineRows[0]!.findAll('td').map((c) => c.text())).toEqual(['Milk', '2,500 l', '10:01 Cash', '10,50 $'])
    const req = vi.mocked(inventService.listInventJournals).mock.calls[0]![0]
    expect(req.date_from).toMatch(/^\d{14}$/)
    expect(req.posted).toBe(PostedFilter.POSTED_FILTER_UNSPECIFIED)
  })

  it('requests the date and posted filters from the backend with a debounce', async () => {
    const w = await mountTab()
    vi.mocked(inventService.listInventJournals).mockClear()
    await w.findAll('.filter input')[1]!.setValue('')
    await w.find('[data-test=posted-filter]').setValue(PostedFilter.POSTED_FILTER_YES)
    expect(inventService.listInventJournals).not.toHaveBeenCalled()
    await wait(INVENT_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    expect(inventService.listInventJournals).toHaveBeenCalledTimes(1)
    expect(vi.mocked(inventService.listInventJournals).mock.calls[0]![0]).toMatchObject({date_from: '0', posted: PostedFilter.POSTED_FILTER_YES})
  })

  it('enables the commands by the state of the selected row', async () => {
    const w = await mountTab()
    expect(disabled(w)).toEqual([false, true, true, true, true])
    await rowsOf(w)[0]!.trigger('click')
    expect(disabled(w)).toEqual([false, false, false, false, true])
    await rowsOf(w)[1]!.trigger('click')
    expect(disabled(w)).toEqual([false, false, true, true, false])
  })

  it('shows the lines of the selected journal in the bottom part and moves between journals with the arrow keys', async () => {
    const w = await mountTab()
    expect(w.find('[data-test=lines-hint]').exists()).toBe(true)
    await w.find('.table-wrap').trigger('keydown', {key: 'ArrowDown'})
    expect(rowsOf(w)[0]!.classes()).toContain('selected')
    expect(w.find('[data-test=lines-title]').text()).toBe('Lines of document 1')
    expect(w.findAll('tbody tr.line')).toHaveLength(1)
    await w.find('.table-wrap').trigger('keydown', {key: 'ArrowDown'})
    expect(w.find('[data-test=lines-title]').text()).toBe('Lines of document 2')
    // все кнопки - в верхней части
    expect(w.find('[data-test=lines]').findAll('button')).toHaveLength(0)
  })

  it('offers the three create commands from the registry in a dropdown opened by the button and F2', async () => {
    const w = await mountTab()
    expect(w.find('[data-test="invent.new.income"]').exists()).toBe(false)
    await btn(w, 'new').trigger('click')
    expect(w.findAll('[role=menuitem]').map((b) => b.text())).toEqual(['Item receipt', 'Item transfer', 'Item writeoff', 'Stock correction'])
    await btn(w, 'new').trigger('click')
    expect(w.find('[role=menu]').exists()).toBe(false)
    await press('F2')
    expect(w.find('[role=menu]').exists()).toBe(true)
    await w.find('[role=menu]').trigger('keydown', {key: 'Escape'})
    expect(w.find('[role=menu]').exists()).toBe(false)
  })

  it('creates a receipt, transfer or writeoff journal through the commands (the menu items need an open database)', async () => {
    const w = await mountTab()
    await btn(w, 'new').trigger('click')
    expect(w.find('[data-test="invent.new.income"]').attributes('disabled')).toBeDefined()
    vi.mocked(shellApi.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(shellApi.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as shellApi.ShellStateDto)
    await useShell().openDatabase()
    await flushPromises()
    await w.find('[data-test="invent.new.writeoff"]').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('New item writeoff journal')
    await closeDialog(w)
    await btn(w, 'new').trigger('click')
    await w.find('[data-test="invent.new.transfer"]').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('New item transfer journal')
    await closeDialog(w)
    await btn(w, 'new').trigger('click')
    await w.find('[data-test="invent.new.income"]').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('New item receipt journal')
    await closeDialog(w)
    // запрос от команды при закрытой вкладке забирается при ее открытии
    postInventNewRequest('writeoff')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('New item writeoff journal')
    await closeDialog(w)
    postInventNewRequest('transfer')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('New item transfer journal')
    await closeDialog(w)
    postInventNewRequest('correction')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('New stock correction journal')
    await closeDialog(w)
    await btn(w, 'new').trigger('click')
    await w.find('[data-test="invent.new.correction"]').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('New stock correction journal')
    await closeDialog(w)
  })

  it('shows the header id in the first column and filters by number', async () => {
    const w = await mountTab()
    expect(rowsOf(w).map((r) => r.findAll('td')[0]!.text())).toEqual(['1', '2'])
    vi.mocked(inventService.listInventJournals).mockClear()
    await w.find('[data-test=number-filter]').setValue('12')
    expect(inventService.listInventJournals).not.toHaveBeenCalled()
    await wait(INVENT_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    expect(vi.mocked(inventService.listInventJournals).mock.calls[0]![0]).toMatchObject({number: '12'})
  })

  it('enables the GL entries dropdown only for a posted journal and goes to or shows the linked entry', async () => {
    vi.mocked(batchService.listBatches).mockResolvedValue({batches: [glBatch('9', {posted: true})]})
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    expect(btn(w, 'entries').attributes('disabled')).toBeDefined()
    await rowsOf(w)[1]!.trigger('click')
    expect(btn(w, 'entries').attributes('disabled')).toBeUndefined()
    await btn(w, 'entries').trigger('click')
    await w.find('[data-test=entries-show]').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('GL entry #9')
    await closeDialog(w)
    await btn(w, 'entries').trigger('click')
    await w.find('[data-test=entries-go]').trigger('click')
    expect(useTabs().activeId.value).toBe('batches')
    expect(batchFocusRequest.value?.id).toBe('9')
    useTabs().clear()
    batchFocusRequest.value = null
  })

  it('opens the dialog of the journal operation: receipt, writeoff or transfer', async () => {
    vi.mocked(inventService.listInventJournals).mockResolvedValue({journals: [transferJournal('7'), plain]})
    const t = await mountTab()
    expect(rowsOf(t)[0]!.findAll('td').map((c) => c.text()).slice(2, 7)).toEqual(['Transfer', '', 'W1 Main warehouse → W2 Shop',
      '10:01 Cash → 10:02 Shop stock', '10,50 $'])
    await rowsOf(t)[0]!.trigger('dblclick')
    await flushPromises()
    expect(t.find('.dialog-title-text').text()).toBe('Item transfer journal')
    expect(t.find('[data-test=to-location]').exists()).toBe(true)
    await closeDialog(t)
    t.unmount()
    const writeoff = journal('3', {operation: {id: 'writeoff', label: 'Writeoff'}})
    vi.mocked(inventService.listInventJournals).mockResolvedValue({journals: [writeoff, plain]})
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('dblclick')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('Item writeoff journal')
    await closeDialog(w)
    await rowsOf(w)[1]!.trigger('dblclick')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('Item receipt journal')
  })

  it('shows a correction row with the location, the paired accounts and the signed lines and opens its dialog', async () => {
    const c = correctionJournal('6', {to_account: {id: '2', full_code: '10~01', name: 'Cash'}, to_currency: undefined})
    vi.mocked(inventService.listInventJournals).mockResolvedValue({journals: [c, plain]})
    const w = await mountTab()
    expect(rowsOf(w)[0]!.findAll('td').map((x) => x.text()).slice(2, 7)).toEqual(['Correction', '', 'W1 Main warehouse', '20 Bank / 10:01 Cash', '-10,50 $'])
    await rowsOf(w)[0]!.trigger('click')
    expect(w.findAll('tbody tr.line')[0]!.findAll('td').map((x) => x.text())).toEqual(['Milk', '-2,500 l', '10:01 Cash', '-10,50 $'])
    await rowsOf(w)[0]!.trigger('dblclick')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('Stock correction journal')
    expect(w.find('[data-test=surplus-account]').exists()).toBe(true)
    await closeDialog(w)
  })

  it('filters by document types with checkboxes and sends operation_ids', async () => {
    const w = await mountTab()
    expect(vi.mocked(inventService.listInventJournals).mock.calls[0]![0].operation_ids).toEqual([])
    expect(btn(w, 'operation-filter').text()).toContain('Any')
    vi.mocked(inventService.listInventJournals).mockClear()
    await btn(w, 'operation-filter').trigger('click')
    await w.find('[data-test=operation-writeoff]').setValue(true)
    expect(btn(w, 'operation-filter').text()).toContain('Writeoff')
    await wait(INVENT_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    expect(vi.mocked(inventService.listInventJournals).mock.calls[0]![0].operation_ids).toEqual(['writeoff'])
    await w.find('[data-test=operation-transfer]').setValue(true)
    await wait(INVENT_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    expect(vi.mocked(inventService.listInventJournals).mock.calls[1]![0].operation_ids).toEqual(['writeoff', 'transfer'])
    expect(btn(w, 'operation-filter').text()).toContain('Transfer')
    await w.find('[data-test=operation-income]').setValue(true)
    await wait(INVENT_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    expect(vi.mocked(inventService.listInventJournals).mock.calls[2]![0].operation_ids).toEqual(['writeoff', 'transfer', 'income'])
    await w.find('[data-test=operation-correction]').setValue(true)
    await wait(INVENT_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    expect(vi.mocked(inventService.listInventJournals).mock.calls[3]![0].operation_ids).toEqual(['writeoff', 'transfer', 'income', 'correction'])
  })

  it('opens the editor with F7, Enter and double click; a posted journal opens read-only', async () => {
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await press('F7')
    expect(w.find('.dialog-title-text').text()).toBe('Item receipt journal')
    await closeDialog(w)
    await w.find('.table-wrap').trigger('keydown', {key: 'Enter'})
    await flushPromises()
    expect(w.find('.dialog-title-text').exists()).toBe(true)
    await closeDialog(w)
    await rowsOf(w)[1]!.trigger('dblclick')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('Item receipt journal (posted)')
    expect(w.find('[data-test=view-notice]').exists()).toBe(true)
  })

  it('reloads the list and selects the saved journal after the editor closes', async () => {
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await press('F7')
    vi.mocked(inventService.updateInventJournal).mockResolvedValue({journal: plain, violations: []})
    await w.find('footer button[type=submit]').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').exists()).toBe(false)
    expect(inventService.listInventJournals).toHaveBeenCalledTimes(2)
    expect(rowsOf(w)[0]!.classes()).toContain('selected')
  })

  it('posts the selected journal with F9, reloads the list and keeps the selection', async () => {
    vi.mocked(inventService.postInventJournal).mockResolvedValue({journal: {...plain, posted: true}, violations: []})
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    vi.mocked(inventService.listInventJournals).mockResolvedValue({journals: [{...plain, posted: true, ledger_batch_id: '5'}, posted]})
    await press('F9')
    expect(inventService.postInventJournal).toHaveBeenCalledWith({id: '1'})
    expect(inventService.listInventJournals).toHaveBeenCalledTimes(2)
    expect(rowsOf(w)[0]!.classes()).toContain('selected')
    expect(rowsOf(w)[0]!.findAll('td')[7]!.text()).toBe('Posted')
  })

  it('unposts only a posted journal with Shift+F9', async () => {
    vi.mocked(inventService.unpostInventJournal).mockResolvedValue({journal: {...posted, posted: false}, violations: []})
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await press('F9', {shiftKey: true})
    expect(inventService.unpostInventJournal).not.toHaveBeenCalled()
    await rowsOf(w)[1]!.trigger('click')
    await btn(w, 'unpost').trigger('click')
    await flushPromises()
    expect(inventService.unpostInventJournal).toHaveBeenCalledWith({id: '2'})
    expect(rowsOf(w)[1]!.classes()).toContain('selected')
  })

  it('shows the posting violations in the common dialog and does not reload', async () => {
    vi.mocked(inventService.postInventJournal).mockResolvedValue({journal: undefined, violations: [
      violation('from_account_id', 'error.invent_trading_account_missing', {currency_id: 'UZS'}),
      violation('lines', 'error.invent_lines_required'),
    ]})
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await btn(w, 'post').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('The journal cannot be posted')
    expect(w.findAll('.dialog .line').map((l) => l.text())).toEqual(['Currency UZS has no trading account.', 'Add at least one line.'])
    expect(inventService.listInventJournals).toHaveBeenCalledTimes(1)
  })

  it('shows the unpost violations in the common dialog', async () => {
    vi.mocked(inventService.unpostInventJournal).mockResolvedValue({journal: undefined, violations: [violation('lines', 'error.stock_unpost_insufficient')]})
    const w = await mountTab()
    await rowsOf(w)[1]!.trigger('click')
    await btn(w, 'unpost').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('The posting cannot be cancelled')
  })

  it('shows an RPC error in the error dialog', async () => {
    vi.mocked(inventService.postInventJournal).mockRejectedValue(new Error('journal not found'))
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await press('F9')
    expect(useDialogs().message.value?.text).toContain('journal not found')
  })

  it('deletes only an unposted journal after confirmation and selects the neighbour', async () => {
    vi.mocked(inventService.deleteInventJournal).mockResolvedValue({violations: []})
    const w = await mountTab()
    await rowsOf(w)[1]!.trigger('click')
    await press('F8')
    expect(useDialogs().confirm.value).toBeNull()
    await rowsOf(w)[0]!.trigger('click')
    vi.mocked(inventService.listInventJournals).mockResolvedValue({journals: [posted]})
    const done = press('F8')
    await flushPromises()
    expect(useDialogs().confirm.value?.title).toBe('Delete inventory journal')
    expect(inventService.deleteInventJournal).not.toHaveBeenCalled()
    useDialogs().answerConfirm(true)
    await done
    await flushPromises()
    expect(inventService.deleteInventJournal).toHaveBeenCalledWith({id: '1'})
    expect(rowsOf(w)).toHaveLength(1)
    expect(rowsOf(w)[0]!.classes()).toContain('selected')
  })

  it('shows the delete violations and keeps the row; does not delete when declined', async () => {
    vi.mocked(inventService.deleteInventJournal).mockResolvedValue({violations: [violation('id', 'error.invent_posted')]})
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    let done = press('F8')
    await flushPromises()
    useDialogs().answerConfirm(false)
    await done
    expect(inventService.deleteInventJournal).not.toHaveBeenCalled()
    done = press('F8')
    await flushPromises()
    useDialogs().answerConfirm(true)
    await done
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('The journal cannot be deleted')
    expect(rowsOf(w)).toHaveLength(2)
  })

  it('refreshes with F5', async () => {
    await mountTab()
    await press('F5')
    expect(inventService.listInventJournals).toHaveBeenCalledTimes(2)
  })

  it('duplicates a transfer keeping its operation type and selects the copy', async () => {
    const original = transferJournal('4', {posted: true, ledger_batch_id: '9'})
    const copy = transferJournal('5')
    vi.mocked(inventService.listInventJournals).mockResolvedValue({journals: [original]})
    vi.mocked(inventService.createInventJournal).mockResolvedValue({journal: copy, violations: []})
    const w = await mountTab()
    expect(btn(w, 'duplicate').attributes('disabled')).toBeDefined()
    await rowsOf(w)[0]!.trigger('click')
    vi.mocked(inventService.listInventJournals).mockResolvedValue({journals: [copy, original]})
    await btn(w, 'duplicate').trigger('click')
    await flushPromises()
    const input = vi.mocked(inventService.createInventJournal).mock.calls[0]![0]
    expect(input).toMatchObject({
      date_time: '0', note: `Duplicate of operation 4 dated ${useShell().formatDateTime(original.date_time)} — ${original.note}`, operation_id: 'transfer',
      from_location_id: original.from_location!.id, to_location_id: original.to_location!.id, from_account_id: '0', to_account_id: '0', currency_id: 'USD',
    })
    expect(rowsOf(w)[0]!.classes()).toContain('selected')
    expect(rowsOf(w)[0]!.findAll('td')[0]!.text()).toBe('5')
  })

  it('shows the duplicate violations in the common dialog', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue({journal: undefined, violations: [violation('lines', 'error.invent_lines_required')]})
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await btn(w, 'duplicate').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('Cannot create the duplicate')
  })
})
