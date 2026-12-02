import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {PostedFilter} from '@/api/gen/batch'
import * as shellApi from '@/api/shell'
import {accountService, batchService, analyticService, databaseService, itemService, locationService, salesService} from '@/api/rpc'
import {batchFocusRequest} from '@/batches/focusRequest'
import {batch as glBatch} from '@/batches/testData'
import {choose} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {useTabs} from '@/tabs/store'
import {postSalesNewRequest} from './newRequest'
import {SALES_FILTER_DEBOUNCE_MS, resetSalesFilter} from './salesList'
import SalesTab from './SalesTab.vue'
import {analyticSets, exchangeAccounts, itemList, locationList, sales, settings, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  batchService: {listBatches: vi.fn()},
  analyticService: {listAnalyticSets: vi.fn().mockResolvedValue({sets: []})},
  locationService: {listLocations: vi.fn()},
  itemService: {listItems: vi.fn()},
  salesService: {
    listSalesTables: vi.fn(), createSalesTable: vi.fn(), updateSalesTable: vi.fn(),
    deleteSalesTable: vi.fn(), postSalesTable: vi.fn(), unpostSalesTable: vi.fn(),
  },
}))

const mounted: VueWrapper[] = []
const mountTab = async () => {
  const w = mount(SalesTab, {attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const press = async (key: string, init: KeyboardEventInit = {}) => {
  window.dispatchEvent(new KeyboardEvent('keydown', {key, bubbles: true, ...init}))
  await flushPromises()
}
const wait = (ms: number) => new Promise((r) => setTimeout(r, ms))
const rowsOf = (w: VueWrapper) => w.findAll('tbody tr.sales-row')
const btn = (w: VueWrapper, name: string) => w.find(`[data-test=${name}]`)
const disabled = (w: VueWrapper) => ['new', 'edit', 'delete', 'post', 'unpost', 'entries'].map((n) => btn(w, n).attributes('disabled') !== undefined)
const closeDialog = async (w: VueWrapper) => {
  await w.find('footer .btn:last-child').trigger('click')
  await flushPromises()
}
const afterFilter = async () => {
  await wait(SALES_FILTER_DEBOUNCE_MS + 60)
  await flushPromises()
}

const plain = sales('1')
const posted = sales('2', {posted: true, ledger_batch_id: '9'})

describe('SalesTab', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    resetSalesFilter()
    const dialogs = useDialogs()
    dialogs.closeMessage()
    dialogs.answerConfirm(false)
    useTabs().clear()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(analyticService.listAnalyticSets).mockResolvedValue({sets: analyticSets})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
    vi.mocked(itemService.listItems).mockResolvedValue({items: itemList})
    vi.mocked(salesService.listSalesTables).mockResolvedValue({sales_tables: [plain, posted]})
    await useShell().refreshSettings()
    vi.mocked(shellApi.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(shellApi.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as shellApi.ShellStateDto)
    await useShell().openDatabase()
    await flushPromises()
  })

  it('renders the columns in server order and requests the default year range', async () => {
    const w = await mountTab()
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Number', 'Date and time', 'Analytics', 'Warehouse', 'Settlement account', 'Amount', 'GL entry', 'Note'])
    const rows = rowsOf(w)
    expect(rows).toHaveLength(2)
    expect(rows[0]!.findAll('td').map((c) => c.text()).slice(2)).toEqual(['A Alpha', 'W1 Main warehouse', '20 Bank', '10,50 $', 'Not posted', 'note1'])
    expect(rows[1]!.findAll('td')[6]!.text()).toBe('Posted')
    // строки выбранного документа - в нижней части
    expect(w.findAll('tbody tr.line')).toHaveLength(0)
    await rows[0]!.trigger('click')
    const lineRows = w.findAll('tbody tr.line')
    expect(lineRows).toHaveLength(1)
    expect(lineRows[0]!.findAll('td').map((c) => c.text())).toEqual(['Milk', '2,500 l', '10,50 $'])
    const req = vi.mocked(salesService.listSalesTables).mock.calls[0]![0]
    expect(req.date_from).toMatch(/^\d{14}$/)
    expect(req).toMatchObject({analytic_set_id: '0', location_id: '0', posted: PostedFilter.POSTED_FILTER_UNSPECIFIED})
  })

  it('requests the date, analytic set, warehouse and posted filters from the backend with a debounce', async () => {
    const w = await mountTab()
    vi.mocked(salesService.listSalesTables).mockClear()
    await w.findAll('.filter input')[1]!.setValue('')
    await w.find('[data-test=posted-filter]').setValue(PostedFilter.POSTED_FILTER_YES)
    await choose(w.find('[data-test=analytic-set-filter]'), '3')
    await choose(w.find('[data-test=location-filter]'), '2')
    expect(salesService.listSalesTables).not.toHaveBeenCalled()
    await afterFilter()
    expect(salesService.listSalesTables).toHaveBeenCalledTimes(1)
    expect(vi.mocked(salesService.listSalesTables).mock.calls[0]![0]).toMatchObject({date_from: '0', analytic_set_id: '3', location_id: '2', posted: PostedFilter.POSTED_FILTER_YES})
    await choose(w.find('[data-test=analytic-set-filter]'), '')
    await afterFilter()
    expect(vi.mocked(salesService.listSalesTables).mock.calls[1]![0].analytic_set_id).toBe('0')
  })

  it('picks the filter analytic set and warehouse in the catalog windows with "..."', async () => {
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
    expect(vi.mocked(salesService.listSalesTables).mock.calls.at(-1)![0].analytic_set_id).toBe('3')
  })

  it('enables the commands by the state of the selected row', async () => {
    const w = await mountTab()
    expect(disabled(w)).toEqual([false, true, true, true, true, true])
    await rowsOf(w)[0]!.trigger('click')
    expect(disabled(w)).toEqual([false, false, false, false, true, true])
    await rowsOf(w)[1]!.trigger('click')
    expect(disabled(w)).toEqual([false, false, true, true, false, false])
  })

  it('shows the header id in the first column and filters by number', async () => {
    const w = await mountTab()
    expect(rowsOf(w).map((r) => r.findAll('td')[0]!.text())).toEqual(['1', '2'])
    vi.mocked(salesService.listSalesTables).mockClear()
    await w.find('[data-test=number-filter]').setValue('12')
    expect(salesService.listSalesTables).not.toHaveBeenCalled()
    await afterFilter()
    expect(vi.mocked(salesService.listSalesTables).mock.calls[0]![0]).toMatchObject({number: '12'})
  })

  it('goes to the linked GL entry from the entries dropdown of a posted sale', async () => {
    const w = await mountTab()
    await rowsOf(w)[1]!.trigger('click')
    await btn(w, 'entries').trigger('click')
    await w.find('[data-test=entries-go]').trigger('click')
    expect(useTabs().activeId.value).toBe('batches')
    expect(batchFocusRequest.value?.id).toBe('9')
    useTabs().clear()
    batchFocusRequest.value = null
  })

  it('shows the linked GL entry in a dialog from the entries dropdown', async () => {
    vi.mocked(batchService.listBatches).mockResolvedValue({batches: [glBatch('9', {posted: true})]})
    const w = await mountTab()
    await rowsOf(w)[1]!.trigger('click')
    await btn(w, 'entries').trigger('click')
    await w.find('[data-test=entries-show]').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('GL entry #9')
    expect(vi.mocked(batchService.listBatches).mock.calls[0]![0]).toMatchObject({number: '9'})
    expect(useTabs().activeId.value).toBe('')
  })

  it('shows the lines of the selected sale in the bottom part and moves between sales with the arrow keys', async () => {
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

  it('creates a sale through the sales.new command with the button, F2 and a request posted while the tab is open', async () => {
    const w = await mountTab()
    await btn(w, 'new').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('New sale')
    await closeDialog(w)
    await press('F2')
    expect(w.find('.dialog-title-text').text()).toBe('New sale')
    await closeDialog(w)
    postSalesNewRequest()
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('New sale')
    await closeDialog(w)
  })

  it('opens the editor with F7, Enter and double click; a posted sale opens read-only', async () => {
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await press('F7')
    expect(w.find('.dialog-title-text').text()).toBe('Sale')
    await closeDialog(w)
    await w.find('.table-wrap').trigger('keydown', {key: 'Enter'})
    await flushPromises()
    expect(w.find('.dialog-title-text').exists()).toBe(true)
    await closeDialog(w)
    await rowsOf(w)[1]!.trigger('dblclick')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('Sale (posted)')
    expect(w.find('[data-test=view-notice]').exists()).toBe(true)
  })

  it('reloads the list and selects the saved sale after the editor closes', async () => {
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await press('F7')
    vi.mocked(salesService.updateSalesTable).mockResolvedValue({sales_table: plain, violations: []})
    await w.find('footer button[type=submit]').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').exists()).toBe(false)
    expect(salesService.listSalesTables).toHaveBeenCalledTimes(2)
    expect(rowsOf(w)[0]!.classes()).toContain('selected')
  })

  it('posts the selected sale with F9, reloads the list and keeps the selection', async () => {
    vi.mocked(salesService.postSalesTable).mockResolvedValue({sales_table: {...plain, posted: true}, violations: []})
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    vi.mocked(salesService.listSalesTables).mockResolvedValue({sales_tables: [{...plain, posted: true, ledger_batch_id: '5'}, posted]})
    await press('F9')
    expect(salesService.postSalesTable).toHaveBeenCalledWith({id: '1'})
    expect(salesService.listSalesTables).toHaveBeenCalledTimes(2)
    expect(rowsOf(w)[0]!.classes()).toContain('selected')
    expect(rowsOf(w)[0]!.findAll('td')[6]!.text()).toBe('Posted')
  })

  it('unposts only a posted sale with Shift+F9', async () => {
    vi.mocked(salesService.unpostSalesTable).mockResolvedValue({sales_table: {...posted, posted: false}, violations: []})
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await press('F9', {shiftKey: true})
    expect(salesService.unpostSalesTable).not.toHaveBeenCalled()
    await rowsOf(w)[1]!.trigger('click')
    await btn(w, 'unpost').trigger('click')
    await flushPromises()
    expect(salesService.unpostSalesTable).toHaveBeenCalledWith({id: '2'})
    expect(rowsOf(w)[1]!.classes()).toContain('selected')
  })

  it('shows the posting violations in the common dialog and does not reload', async () => {
    vi.mocked(salesService.postSalesTable).mockResolvedValue({sales_table: undefined, violations: [
      violation('account_id', 'error.sales_account_required'),
      violation('lines', 'error.sales_lines_required'),
    ]})
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await btn(w, 'post').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('The sale cannot be posted')
    expect(w.findAll('.dialog .line').map((l) => l.text())).toEqual(['Select the settlement account.', 'Add at least one line.'])
    expect(salesService.listSalesTables).toHaveBeenCalledTimes(1)
  })

  it('shows the unpost violations in the common dialog', async () => {
    vi.mocked(salesService.unpostSalesTable).mockResolvedValue({sales_table: undefined, violations: [violation('lines', 'error.stock_unpost_insufficient')]})
    const w = await mountTab()
    await rowsOf(w)[1]!.trigger('click')
    await btn(w, 'unpost').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('The posting cannot be cancelled')
  })

  it('shows an RPC error in the error dialog', async () => {
    vi.mocked(salesService.postSalesTable).mockRejectedValue(new Error('sale not found'))
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await press('F9')
    expect(useDialogs().message.value?.text).toContain('sale not found')
  })

  it('deletes only an unposted sale after confirmation and selects the neighbour', async () => {
    vi.mocked(salesService.deleteSalesTable).mockResolvedValue({violations: []})
    const w = await mountTab()
    await rowsOf(w)[1]!.trigger('click')
    await press('F8')
    expect(useDialogs().confirm.value).toBeNull()
    await rowsOf(w)[0]!.trigger('click')
    vi.mocked(salesService.listSalesTables).mockResolvedValue({sales_tables: [posted]})
    const done = press('F8')
    await flushPromises()
    expect(useDialogs().confirm.value?.title).toBe('Delete sale')
    expect(salesService.deleteSalesTable).not.toHaveBeenCalled()
    useDialogs().answerConfirm(true)
    await done
    await flushPromises()
    expect(salesService.deleteSalesTable).toHaveBeenCalledWith({id: '1'})
    expect(rowsOf(w)).toHaveLength(1)
    expect(rowsOf(w)[0]!.classes()).toContain('selected')
  })

  it('shows the delete violations and keeps the row; does not delete when declined', async () => {
    vi.mocked(salesService.deleteSalesTable).mockResolvedValue({violations: [violation('id', 'error.sales_posted')]})
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    let done = press('F8')
    await flushPromises()
    useDialogs().answerConfirm(false)
    await done
    expect(salesService.deleteSalesTable).not.toHaveBeenCalled()
    done = press('F8')
    await flushPromises()
    useDialogs().answerConfirm(true)
    await done
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('The sale cannot be deleted')
    expect(rowsOf(w)).toHaveLength(2)
  })

  it('refreshes with F5 and shows the empty hint', async () => {
    const w = await mountTab()
    await press('F5')
    expect(salesService.listSalesTables).toHaveBeenCalledTimes(2)
    vi.mocked(salesService.listSalesTables).mockResolvedValue({sales_tables: []})
    await press('F5')
    expect(w.find('tr.empty').text()).toBe('No sales.')
  })

  it('duplicates the selected sale as a new unposted one and selects the copy', async () => {
    const copy = sales('3')
    vi.mocked(salesService.createSalesTable).mockResolvedValue({sales_table: copy, violations: []})
    const w = await mountTab()
    await rowsOf(w)[1]!.trigger('click')
    vi.mocked(salesService.listSalesTables).mockResolvedValue({sales_tables: [copy, plain, posted]})
    await btn(w, 'duplicate').trigger('click')
    await flushPromises()
    const input = vi.mocked(salesService.createSalesTable).mock.calls[0]![0]
    expect(input).toMatchObject({date_time: '0', note: `Duplicate of operation 2 dated ${useShell().formatDateTime(posted.date_time)} — note2`, location_id: '1', account_id: '4'})
    expect(input.lines).toHaveLength(posted.lines.length)
    expect(rowsOf(w)[0]!.classes()).toContain('selected')
  })

  it('F6 duplicates the selected document and does nothing without a selection', async () => {
    vi.mocked(salesService.createSalesTable).mockResolvedValue({sales_table: sales('3'), violations: []})
    const w = await mountTab()
    await press('F6')
    await flushPromises()
    expect(salesService.createSalesTable).not.toHaveBeenCalled()
    await rowsOf(w)[1]!.trigger('click')
    await press('F6')
    await flushPromises()
    expect(salesService.createSalesTable).toHaveBeenCalledTimes(1)
  })
})
