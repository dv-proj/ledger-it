import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {useEnums} from '@/enums/store'
import {PostedFilter} from '@/api/gen/ledger'
import {accountService, batchService, counterpartyService, databaseService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import BatchesTab from './BatchesTab.vue'
import {BATCH_FILTER_DEBOUNCE_MS, resetBatchFilter} from './batchesList'
import {useBatchCollapse} from './collapse'
import {accounts, batch, counterparties, line, settings} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  accountService: {listKinds: vi.fn(), listAccounts: vi.fn()},
  counterpartyService: {listCounterparties: vi.fn()},
  databaseService: {getSettings: vi.fn()},
  batchService: {listBatches: vi.fn(), postBatch: vi.fn(), unpostBatch: vi.fn(), deleteBatch: vi.fn(), listOperations: vi.fn(), saveBatch: vi.fn()},
}))

const mounted: VueWrapper[] = []
const mountTab = async () => {
  const w = mount(BatchesTab, {attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const press = async (key: string, init: KeyboardEventInit = {}) => {
  window.dispatchEvent(new KeyboardEvent('keydown', {key, bubbles: true, ...init}))
  await flushPromises()
}
const wait = (ms: number) => new Promise((r) => setTimeout(r, ms))

const posted = batch('2', {posted: true})
const rateConflict = {
  field: 'lines', key: 'error.batch_rate_conflict', message: 'conflict',
  params: {from: 'USD', to: 'UZS', date_time: '20261105103000', existing_from_amount: '100', existing_to_amount: '1000', new_from_amount: '100', new_to_amount: '2000'},
}

describe('BatchesTab', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    vi.mocked(accountService.listKinds).mockResolvedValue({kinds: [{id: 'assets', name: 'Assets', invert_sign: false}, {id: 'equity', name: 'Equity', invert_sign: true}, {id: 'income', name: 'Revenue', invert_sign: true}]})
    vi.mocked(batchService.listOperations).mockResolvedValue({operations: [{id: 'other', label: 'Other'}, {id: 'money_move', label: 'Money movement'}]})
    await useEnums().load()
    setLanguage('en_US')
    resetBatchFilter()
    useBatchCollapse().reset()
    const dialogs = useDialogs()
    dialogs.closeMessage()
    dialogs.answerConfirm(false)
    dialogs.closeRates()
    dialogs.closeCurrencies()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts})
    vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties})
    vi.mocked(batchService.listBatches).mockResolvedValue({batches: [batch('1'), posted]})
    await useShell().refreshSettings()
  })

  it('renders operations with nested lines in server order and requests the default year range', async () => {
    const w = await mountTab()
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Date and time', 'Operation / account', 'Notes / currency', 'Counterparty', 'Debit', 'Credit', 'Posted'])
    const rows = w.findAll('tbody tr')
    expect(rows).toHaveLength(6)
    expect(rows[0]!.classes()).toContain('batch')
    expect(rows[0]!.findAll('td')[0]!.text()).toMatch(/^▾\s*05\.11\.2026 \d{2}:\d{2}$/)
    expect(rows[0]!.findAll('td').slice(1, 6).map((c) => c.text())).toEqual(['Money movement', 'note1', '', '10,50 $', '10,50 $'])
    expect(rows[1]!.findAll('td').map((c) => c.text())).toEqual(['', '10:01 n2', 'USD', '', '10,50 $', '', ''])
    expect(rows[2]!.findAll('td').map((c) => c.text())).toEqual(['', '20 n4', 'USD', '', '', '10,50 $', ''])
    expect(rows[3]!.findAll('td')[6]!.text()).toBe('✓')
    const req = vi.mocked(batchService.listBatches).mock.calls[0]![0]
    expect(req.account_id).toBe('0')
    expect(req.counterparty_id).toBe('0')
    expect(req.date_from).toMatch(/^\d{14}$/)
    expect(req.date_to).toMatch(/^\d{14}$/)
    expect(Number(req.date_to)).toBeGreaterThan(Number(req.date_from))
  })

  it('requests the filter from the backend with a debounce', async () => {
    const w = await mountTab()
    vi.mocked(batchService.listBatches).mockClear()
    await w.find('input[role=combobox]').setValue('10:01')
    expect(batchService.listBatches).not.toHaveBeenCalled()
    await wait(BATCH_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    expect(batchService.listBatches).toHaveBeenCalledTimes(1)
    expect(vi.mocked(batchService.listBatches).mock.calls[0]![0].account_id).toBe('2')
  })

  it('shows the counterparty of a line next to its currency', async () => {
    vi.mocked(batchService.listBatches).mockResolvedValue({batches: [batch('1', {lines: [
      {...line('1', '2', '10~01', '1050'), counterparty: {id: '2', full_code: 'A:1', name: 'Alpha one'}},
      line('2', '4', '20', '-1050'),
    ]})]})
    const w = await mountTab()
    const rows = w.findAll('tbody tr')
    expect(rows[1]!.findAll('td')[3]!.text()).toBe('A:1 Alpha one')
    expect(rows[2]!.findAll('td')[3]!.text()).toBe('')
  })

  it('requests the counterparty filter by its id and rejects an unknown one', async () => {
    const w = await mountTab()
    vi.mocked(batchService.listBatches).mockClear()
    const input = w.find('[data-test=counterparty-filter] input')
    await input.setValue('a:1')
    await wait(BATCH_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    expect(batchService.listBatches).toHaveBeenCalledTimes(1)
    expect(vi.mocked(batchService.listBatches).mock.calls[0]![0].counterparty_id).toBe('2')
    vi.mocked(batchService.listBatches).mockClear()
    await input.setValue('nope')
    await wait(BATCH_FILTER_DEBOUNCE_MS + 60)
    expect(batchService.listBatches).not.toHaveBeenCalled()
    expect(w.find('.filter-error').text()).toBe('Choose a counterparty from the list.')
  })

  it('requests the posted filter from the backend and resets it on DB change', async () => {
    const w = await mountTab()
    expect(vi.mocked(batchService.listBatches).mock.calls[0]![0].posted).toBe(PostedFilter.POSTED_FILTER_UNSPECIFIED)
    vi.mocked(batchService.listBatches).mockClear()
    await w.find('[data-test=posted-filter]').setValue(String(PostedFilter.POSTED_FILTER_NO))
    await wait(BATCH_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    expect(batchService.listBatches).toHaveBeenCalledTimes(1)
    expect(vi.mocked(batchService.listBatches).mock.calls[0]![0].posted).toBe(PostedFilter.POSTED_FILTER_NO)
    resetBatchFilter()
    await flushPromises()
    expect((w.find('[data-test=posted-filter]').element as HTMLSelectElement).value).toBe(String(PostedFilter.POSTED_FILTER_UNSPECIFIED))
  })

  it('does not request an unknown account', async () => {
    const w = await mountTab()
    vi.mocked(batchService.listBatches).mockClear()
    await w.find('input[role=combobox]').setValue('nope')
    await wait(BATCH_FILTER_DEBOUNCE_MS + 60)
    expect(batchService.listBatches).not.toHaveBeenCalled()
    expect(w.find('.filter-error').text()).toBe('Choose an account from the list.')
  })

  it('collapses and expands by keyboard and keeps the state across reload', async () => {
    const w = await mountTab()
    await w.findAll('tbody tr')[0]!.trigger('click')
    await w.find('.table-wrap').trigger('keydown', {key: 'ArrowLeft'})
    expect(w.findAll('tbody tr')).toHaveLength(4)
    await press('F5')
    expect(w.findAll('tbody tr')).toHaveLength(4)
    expect(w.find('tbody tr').classes()).toContain('selected')
    await w.find('.table-wrap').trigger('keydown', {key: 'ArrowRight'})
    expect(w.findAll('tbody tr')).toHaveLength(6)
    await w.find('.table-wrap').trigger('keydown', {key: 'ArrowDown'})
    await w.find('.table-wrap').trigger('keydown', {key: 'ArrowLeft'})
    expect(w.findAll('tbody tr')[0]!.classes()).toContain('selected')
    await w.find('.table-wrap').trigger('keydown', {key: ' '})
    expect(w.findAll('tbody tr')).toHaveLength(4)
  })

  it('opens the editor with Insert, F2 and Enter; a posted operation opens in view mode', async () => {
    const w = await mountTab()
    await press('Insert')
    expect(w.find('[role=dialog]').exists()).toBe(true)
    expect(w.find('.dialog-title, header').text()).toBe('New GL entry')
    await w.find('.batch-form').trigger('keydown', {key: 'Escape'})
    await flushPromises()
    expect(w.find('[role=dialog]').exists()).toBe(false)
    await w.findAll('tbody tr')[0]!.trigger('click')
    await press('F2')
    expect(w.find('header').text()).toBe('GL entry')
    await w.find('.batch-form').trigger('keydown', {key: 'Escape'})
    await flushPromises()
    await w.findAll('tbody tr')[3]!.trigger('click')
    await w.find('.table-wrap').trigger('keydown', {key: 'Enter'})
    await flushPromises()
    expect(w.find('header').text()).toBe('GL entry (posted)')
  })

  it('posts the selected operation with F9 without opening the dialog and reloads keeping the selection', async () => {
    const w = await mountTab()
    await w.findAll('tbody tr')[0]!.trigger('click')
    vi.mocked(batchService.postBatch).mockResolvedValue({batch: batch('1', {posted: true}), violations: []})
    vi.mocked(batchService.listBatches).mockClear()
    await press('F9')
    expect(batchService.postBatch).toHaveBeenCalledWith({id: '1'})
    expect(batchService.listBatches).toHaveBeenCalledTimes(1)
    expect(w.find('[role=dialog]').exists()).toBe(false)
    expect(w.find('tbody tr').classes()).toContain('selected')
  })

  it('shows translated violations when posting fails; a rate conflict adds two buttons', async () => {
    const w = await mountTab()
    await w.findAll('tbody tr')[0]!.trigger('click')
    vi.mocked(batchService.postBatch).mockResolvedValue({batch: undefined, violations: [{field: 'lines', key: 'error.batch_lines_required', params: {}, message: 'x'}]})
    await press('F9')
    expect(w.find('[role=dialog]').text()).toContain('Add at least one entry line.')
    expect(w.findAll('[role=dialog] .btn').map((b) => b.text())).toEqual(['Close'])
    await w.find('[role=dialog] .btn').trigger('click')
    expect(w.find('[role=dialog]').exists()).toBe(false)

    vi.mocked(batchService.postBatch).mockResolvedValue({batch: undefined, violations: [rateConflict]})
    await press('F9')
    expect(w.find('[role=dialog]').text()).toContain('An exchange rate USD / UZS already exists')
    const buttons = w.findAll('[role=dialog] .btn')
    expect(buttons.map((b) => b.text())).toEqual(['Open exchange rates', 'Edit operation', 'Close'])
    await buttons[0]!.trigger('click')
    expect(useDialogs().ratesOpen.value).toBe(true)
    expect(w.find('[role=dialog]').exists()).toBe(false)
    useDialogs().closeRates()

    await press('F9')
    await w.findAll('[role=dialog] .btn')[1]!.trigger('click')
    await flushPromises()
    expect(w.find('header').text()).toBe('GL entry')
    expect(w.find('.batch-form').exists()).toBe(true)
  })

  it('unposts with Shift+F9 only a posted operation', async () => {
    const w = await mountTab()
    vi.mocked(batchService.unpostBatch).mockResolvedValue({batch: batch('2'), violations: []})
    await w.findAll('tbody tr')[0]!.trigger('click')
    await press('F9', {shiftKey: true})
    expect(batchService.unpostBatch).not.toHaveBeenCalled()
    await w.findAll('tbody tr')[3]!.trigger('click')
    await press('F9', {shiftKey: true})
    expect(batchService.unpostBatch).toHaveBeenCalledWith({id: '2'})
    expect(batchService.postBatch).not.toHaveBeenCalled()
  })

  it('deletes only unposted operations after confirmation', async () => {
    const w = await mountTab()
    vi.mocked(batchService.deleteBatch).mockResolvedValue({})
    await w.findAll('tbody tr')[3]!.trigger('click')
    await press('Delete')
    expect(useDialogs().confirm.value).toBeNull()
    await w.findAll('tbody tr')[0]!.trigger('click')
    const pending = press('Delete')
    await flushPromises()
    expect(useDialogs().confirm.value?.text).toContain('Money movement')
    useDialogs().answerConfirm(true)
    await pending
    await flushPromises()
    expect(batchService.deleteBatch).toHaveBeenCalledWith({id: '1'})
    expect(w.findAll('tbody tr').map((r) => r.classes().includes('selected')).some(Boolean)).toBe(true)
  })

  it('ignores hotkeys while a dialog is open and Delete inside text fields', async () => {
    const w = await mountTab()
    await w.findAll('tbody tr')[0]!.trigger('click')
    useDialogs().openRates()
    await press('F9')
    await press('Insert')
    expect(batchService.postBatch).not.toHaveBeenCalled()
    expect(w.find('.batch-form').exists()).toBe(false)
    useDialogs().closeRates()
    await flushPromises()
    const input = w.find('.filter input')
    input.element.dispatchEvent(new KeyboardEvent('keydown', {key: 'Delete', bubbles: true}))
    await flushPromises()
    expect(useDialogs().confirm.value).toBeNull()
  })

  it('reloads after the rates window closes', async () => {
    await mountTab()
    useDialogs().openRates()
    await flushPromises()
    vi.mocked(batchService.listBatches).mockClear()
    useDialogs().closeRates()
    await flushPromises()
    expect(batchService.listBatches).toHaveBeenCalledTimes(1)
  })

  it('button states follow the selection', async () => {
    const w = await mountTab()
    const state = () => w.findAll('.bar .btn').map((b) => b.attributes('disabled') !== undefined)
    await w.findAll('tbody tr')[0]!.trigger('click')
    // New, Open, Delete, Post, Unpost, Refresh
    expect(state()).toEqual([false, false, false, false, true, false])
    await w.findAll('tbody tr')[3]!.trigger('click')
    expect(state()).toEqual([false, false, true, true, false, false])
    expect(w.findAll('.bar .btn').map((b) => b.text())).toEqual(['New (Insert)', 'Open (F2)', 'Delete (Del)', 'Post (F9)', 'Unpost (Shift+F9)', 'Refresh (F5)'])
  })
})
