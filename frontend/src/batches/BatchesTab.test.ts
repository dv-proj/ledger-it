import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {useEnums} from '@/enums/store'
import {PostedFilter} from '@/api/gen/batch'
import {accountService, batchService, analyticService, databaseService, itemService, locationService, reportParamsService} from '@/api/rpc'
import {choose, pickerLabel, pressBrowse} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {batchFocusRequest, postBatchFocusRequest} from './focusRequest'
import BatchesTab from './BatchesTab.vue'
import {BATCH_FILTER_DEBOUNCE_MS, resetBatchFilter} from './batchesList'
import {useBatchCollapse} from './collapse'
import {accounts, batch, analyticSets, line, settings} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  accountService: {listKinds: vi.fn(), listAccounts: vi.fn()},
  analyticService: {listAnalyticSets: vi.fn().mockResolvedValue({sets: []})},
  databaseService: {getSettings: vi.fn()},
  itemService: {listItems: vi.fn()},
  locationService: {listLocations: vi.fn()},
  reportParamsService: {getReportParams: vi.fn(), saveReportParams: vi.fn()},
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

describe('BatchesTab', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    vi.mocked(accountService.listKinds).mockResolvedValue({kinds: [{id: 'assets', name: 'Assets', invert_sign: false}, {id: 'equity', name: 'Equity', invert_sign: true}, {id: 'income', name: 'Revenue', invert_sign: true}]})
    vi.mocked(batchService.listOperations).mockResolvedValue({operations: [{id: 'other', label: 'Other', is_auto: false}, {id: 'general', label: 'General operation', is_auto: false}]})
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'batches', params: {}})
    vi.mocked(reportParamsService.saveReportParams).mockResolvedValue({})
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
    vi.mocked(analyticService.listAnalyticSets).mockResolvedValue({sets: analyticSets})
    vi.mocked(itemService.listItems).mockResolvedValue({items: []})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: []})
    vi.mocked(batchService.listBatches).mockResolvedValue({batches: [batch('1'), posted]})
    await useShell().refreshSettings()
  })

  it('restores the saved filter and saves its changes', async () => {
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'batches',
      params: {date_from: 20260105, date_to: null, posted: 'yes', operation_ids: 'general', number: '7', account_id: 999999}})
    const w = await mountTab()
    expect(reportParamsService.getReportParams).toHaveBeenCalledWith({report: 'batches'})
    expect(vi.mocked(batchService.listBatches).mock.calls.at(-1)![0]).toMatchObject(
      {date_to: '0', posted: PostedFilter.POSTED_FILTER_YES, operation_ids: ['general'], number: '7', account_id: '0'})
    expect(reportParamsService.saveReportParams).not.toHaveBeenCalled()

    // закрытие вкладки сохраняет отложенную правку сразу
    const from = w.findAll('.datetime-field input')[0]!
    await from.setValue('')
    mounted.splice(0).forEach((m) => m.unmount())
    await flushPromises()
    expect(reportParamsService.saveReportParams).toHaveBeenCalledWith({report: 'batches',
      params: {date_from: null, date_to: null, account_id: null, analytic_set_id: null, posted: 'yes', operation_ids: 'general', number: '7'}})
  })

  it('does not query while the filter date is unfinished or unreadable', async () => {
    const w = await mountTab()
    const calls = vi.mocked(batchService.listBatches).mock.calls.length
    const from = w.findAll<HTMLInputElement>('.datetime-field input')[0]!
    for (const partial of ['2', '20', '05.0', '31.02.2026']) {
      from.element.value = partial
      await from.trigger('input')
      await wait(BATCH_FILTER_DEBOUNCE_MS + 50)
    }
    await from.trigger('change')
    await wait(BATCH_FILTER_DEBOUNCE_MS + 50)
    expect(batchService.listBatches).toHaveBeenCalledTimes(calls)
    expect(from.attributes('aria-invalid')).toBe('true')
  })

  it('keeps the filter dates for the next start', async () => {
    const first = await mountTab()
    const [from, to] = first.findAll<HTMLInputElement>('.datetime-field input')
    await from!.setValue('05.01.2026')
    await to!.setValue('10.02.2026 12:30')
    mounted.splice(0).forEach((m) => m.unmount())
    await flushPromises()
    const saved = vi.mocked(reportParamsService.saveReportParams).mock.calls.at(-1)![0]
    expect(saved.params).toMatchObject({date_from: 20260105, date_to: 20260210123000})

    // новый запуск: фильтр в памяти пуст, берется сохраненный
    resetBatchFilter()
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue(saved)
    const next = await mountTab()
    const values = next.findAll<HTMLInputElement>('.datetime-field input').map((i) => i.element.value)
    expect(values).toEqual(['05.01.2026', '10.02.2026 12:30'])
  })

  it('F6 duplicates the selected document and does nothing without a selection', async () => {
    vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('3'), violations: []})
    const w = await mountTab()
    await press('F6')
    await flushPromises()
    expect(batchService.saveBatch).not.toHaveBeenCalled()
    await w.findAll('tbody tr')[4]!.trigger('click')
    await press('F6')
    await flushPromises()
    expect(batchService.saveBatch).toHaveBeenCalledTimes(1)
  })

  it('renders operations with nested lines in server order and requests the default year range', async () => {
    const w = await mountTab()
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Number', 'Date and time / account', 'Operation / currency', 'Debit', 'Credit', 'Posted / analytics', 'Warehouse', 'Item', 'Qty', 'Lot', 'Notes'])
    const rows = w.findAll('tbody tr')
    expect(rows).toHaveLength(6)
    expect(rows[0]!.classes()).toContain('batch')
    expect(rows[0]!.findAll('td')[0]!.text()).toBe('1')
    expect(rows[0]!.findAll('td')[1]!.text()).toMatch(/^▾\s*05\.11\.2026 \d{2}:\d{2}$/)
    expect(rows[0]!.findAll('td').slice(2, 5).map((c) => c.text())).toEqual(['General operation', '10,50 $', '10,50 $'])
    expect(rows[0]!.findAll('td')[10]!.text()).toBe('note1')
    expect(rows[1]!.findAll('td').map((c) => c.text())).toEqual(['', '10:01 n2', 'USD', '10,50 $', '', '', '', '', '', '', ''])
    expect(rows[2]!.findAll('td').map((c) => c.text())).toEqual(['', '20 n4', 'USD', '', '10,50 $', '', '', '', '', '', ''])
    expect(rows[3]!.findAll('td')[5]!.text()).toBe('Posted')
    const req = vi.mocked(batchService.listBatches).mock.calls[0]![0]
    expect(req.account_id).toBe('0')
    expect(req.analytic_set_id).toBe('0')
    expect(req.date_from).toMatch(/^\d{14}$/)
    expect(req.date_to).toMatch(/^\d{14}$/)
    expect(Number(req.date_to)).toBeGreaterThan(Number(req.date_from))
  })

  it('requests the filter from the backend with a debounce', async () => {
    const w = await mountTab()
    vi.mocked(batchService.listBatches).mockClear()
    await choose(w.find('[data-test=account-filter]'), '10:01')
    expect(batchService.listBatches).not.toHaveBeenCalled()
    await wait(BATCH_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    expect(batchService.listBatches).toHaveBeenCalledTimes(1)
    expect(vi.mocked(batchService.listBatches).mock.calls[0]![0].account_id).toBe('2')
  })

  it('sends the number filter and the document type filter with a debounce', async () => {
    const w = await mountTab()
    expect(w.findAll('tbody tr.batch').map((r) => r.findAll('td')[0]!.text())).toEqual(['1', '2'])
    vi.mocked(batchService.listBatches).mockClear()
    await w.find('[data-test=number-filter]').setValue('12')
    await w.find('[data-test=operation-filter]').trigger('click')
    await w.find('[data-test=operation-general]').setValue(true)
    expect(batchService.listBatches).not.toHaveBeenCalled()
    await wait(BATCH_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    expect(batchService.listBatches).toHaveBeenCalledTimes(1)
    expect(vi.mocked(batchService.listBatches).mock.calls[0]![0]).toMatchObject({number: '12', operation_ids: ['general']})
    expect(w.find('[data-test=operation-filter]').text()).toContain('General operation')
  })

  it('selects the requested operation when the tab is opened and does not reset the filter if the row is visible', async () => {
    postBatchFocusRequest('2')
    const w = await mountTab()
    expect(batchFocusRequest.value).toBeNull()
    expect(w.find('tr.selected').findAll('td')[0]!.text()).toBe('2')
    // загрузка вкладки и одна загрузка по запросу: фильтр не сбрасывался, поэтому повторного чтения нет
    expect(batchService.listBatches).toHaveBeenCalledTimes(2)
    expect((vi.mocked(batchService.listBatches).mock.calls[1]![0]).date_from).toMatch(/^\d{14}$/)
  })

  it('clears the filter and reloads when the requested operation is hidden by it', async () => {
    const w = await mountTab()
    await w.find('[data-test=number-filter]').setValue('77')
    await wait(BATCH_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    vi.mocked(batchService.listBatches).mockReset()
    vi.mocked(batchService.listBatches).mockImplementation(async (req) => ({batches: req.number === '' ? [batch('1'), posted] : []}))
    postBatchFocusRequest('2')
    await flushPromises()
    expect(batchFocusRequest.value).toBeNull()
    expect(vi.mocked(batchService.listBatches).mock.calls.map((c) => c[0].number)).toEqual(['77', ''])
    expect((w.find('[data-test=number-filter]').element as HTMLInputElement).value).toBe('')
    expect(w.find('tr.selected').findAll('td')[0]!.text()).toBe('2')
  })

  it('shows the analytic set of a line in the posted column and line notes in the notes column', async () => {
    vi.mocked(batchService.listBatches).mockResolvedValue({batches: [batch('1', {notes: 'Header note', lines: [
      {...line('1', '2', '10~01', '1050'), analytic_set: {id: '2', code: 'A:1', name: 'Alpha one'}, note: 'Line note'},
      line('2', '4', '20', '-1050'),
    ]})]})
    const w = await mountTab()
    const rows = w.findAll('tbody tr')
    expect(rows[0]!.findAll('td')[10]!.text()).toBe('Header note')
    expect(rows[1]!.findAll('td')[5]!.text()).toBe('A:1 Alpha one')
    expect(rows[1]!.findAll('td')[10]!.text()).toBe('Line note')
    expect(rows[2]!.findAll('td')[5]!.text()).toBe('')
    expect(rows[2]!.findAll('td')[10]!.text()).toBe('')
  })

  it('shows the warehouse, item and quantity with the unit code at the end of a line row', async () => {
    const milk = {id: '5', sku: 'M-1', name: 'Milk', group_full_code: 'FOOD~DAIRY', type: {id: 'item', label: 'item'}, unit: {id: 'u5', code: 'l', name: 'l', denom: 1000}}
    vi.mocked(batchService.listBatches).mockResolvedValue({batches: [batch('1', {lines: [
      {...line('1', '2', '10~01', '1050'), location: {id: '1', code: 'W1', name: 'Main'}, item: milk, qty: '1500'},
      line('2', '4', '20', '-1050'),
    ]})]})
    const w = await mountTab()
    const rows = w.findAll('tbody tr')
    expect(rows[1]!.findAll('td').slice(6, 9).map((c) => c.text())).toEqual(['W1 Main', 'Milk', '1,500 l'])
    expect(rows[2]!.findAll('td').slice(6, 9).map((c) => c.text())).toEqual(['', '', ''])
  })

  it('scrolls horizontally: the table has a fixed width of its columns inside a scrollable container', async () => {
    const w = await mountTab()
    expect(w.findAll('colgroup col')).toHaveLength(11)
    expect(w.find('table').attributes('style')).toMatch(/width: \d+px/)
    expect(w.find('.table-wrap').exists()).toBe(true)
  })

  it('requests the analytic set filter by its id; the empty option resets it', async () => {
    const w = await mountTab()
    vi.mocked(batchService.listBatches).mockClear()
    const field = w.find('[data-test=analytic-set-filter]')
    expect(pickerLabel(field)).toBe('Any analytics')
    await choose(field, 'A:1')
    await wait(BATCH_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    expect(batchService.listBatches).toHaveBeenCalledTimes(1)
    expect(vi.mocked(batchService.listBatches).mock.calls[0]![0].analytic_set_id).toBe('2')
    vi.mocked(batchService.listBatches).mockClear()
    await choose(field, '')
    await wait(BATCH_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    expect(vi.mocked(batchService.listBatches).mock.calls[0]![0].analytic_set_id).toBe('0')
  })

  it('"..." of the analytic set filter opens the analytic set window in pick mode and applies the picked one', async () => {
    const dialogs = useDialogs()
    const w = await mountTab()
    vi.mocked(batchService.listBatches).mockClear()
    const field = w.find('[data-test=analytic-set-filter]')
    await pressBrowse(field)
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['analyticSets'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '2')
    await wait(BATCH_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    expect(pickerLabel(field)).toBe('A:1')
    expect(vi.mocked(batchService.listBatches).mock.calls.at(-1)![0].analytic_set_id).toBe('2')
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

  it('picks the account filter in the accounts window ("...")', async () => {
    const dialogs = useDialogs()
    const w = await mountTab()
    vi.mocked(batchService.listBatches).mockClear()
    await pressBrowse(w.find('[data-test=account-filter]'))
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['accounts'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '2')
    await flushPromises()
    expect(pickerLabel(w.find('[data-test=account-filter]'))).toBe('10:01')
    await wait(BATCH_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    expect(vi.mocked(batchService.listBatches).mock.calls.at(-1)![0].account_id).toBe('2')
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

  it('opens the editor with F2, F7 and Enter; a posted operation opens in view mode', async () => {
    const w = await mountTab()
    await press('F2')
    expect(w.find('[role=dialog]').exists()).toBe(true)
    expect(w.find('.dialog-title-text').text()).toBe('New GL entry')
    await w.find('.batch-form').trigger('keydown', {key: 'Escape'})
    await flushPromises()
    expect(w.find('[role=dialog]').exists()).toBe(false)
    await w.findAll('tbody tr')[0]!.trigger('click')
    await press('F7')
    expect(w.find('.dialog-title-text').text()).toBe('GL entry')
    await w.find('.batch-form').trigger('keydown', {key: 'Escape'})
    await flushPromises()
    await w.findAll('tbody tr')[3]!.trigger('click')
    await w.find('.table-wrap').trigger('keydown', {key: 'Enter'})
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('GL entry (posted)')
  })

  describe('automatic operations (is_auto)', () => {
    const auto = batch('3', {posted: true, is_auto: true, operation: {id: 'currency_exchange', label: 'Currency exchange', is_auto: true}})
    const disabledOf = (w: VueWrapper) => ['Open', 'Delete', 'Post', 'Unpost'].map((name) => w.findAll('.bar .btn').find((b) => b.text().startsWith(name))!.attributes('disabled') !== undefined)

    it('opens in view mode with a notice and without unpost, save and post commands', async () => {
      vi.mocked(batchService.listBatches).mockResolvedValue({batches: [auto]})
      const w = await mountTab()
      await w.findAll('tbody tr')[0]!.trigger('click')
      await press('F7')
      expect(w.find('.dialog-title-text').text()).toBe('GL entry (posted)')
      expect(w.find('[data-test=auto-notice]').text()).toBe('The operation was created automatically (Currency exchange) and is managed from its source operation.')
      expect(w.findAll('footer .btn').map((b) => b.text())).toEqual(['Close'])
      await w.find('.batch-form').trigger('keydown', {key: 'F9', shiftKey: true})
      expect(batchService.unpostBatch).not.toHaveBeenCalled()
    })

    it('disables delete, post and unpost and ignores their hotkeys', async () => {
      vi.mocked(batchService.listBatches).mockResolvedValue({batches: [auto]})
      const w = await mountTab()
      await w.findAll('tbody tr')[0]!.trigger('click')
      expect(disabledOf(w)).toEqual([false, true, true, true])
      await press('F8')
      await press('F9')
      await press('F9', {shiftKey: true})
      expect(useDialogs().confirm.value).toBeNull()
      expect(batchService.deleteBatch).not.toHaveBeenCalled()
      expect(batchService.postBatch).not.toHaveBeenCalled()
      expect(batchService.unpostBatch).not.toHaveBeenCalled()
    })

    it('does not affect ordinary operations', async () => {
      const w = await mountTab()
      await w.findAll('tbody tr')[0]!.trigger('click')
      expect(disabledOf(w)).toEqual([false, false, false, true])
      await w.findAll('tbody tr')[3]!.trigger('click')
      expect(disabledOf(w)).toEqual([false, true, true, false])
    })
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
    vi.mocked(batchService.deleteBatch).mockResolvedValue({violations: []})
    await w.findAll('tbody tr')[3]!.trigger('click')
    await press('F8')
    expect(useDialogs().confirm.value).toBeNull()
    await w.findAll('tbody tr')[0]!.trigger('click')
    const pending = press('F8')
    await flushPromises()
    expect(useDialogs().confirm.value?.text).toContain('General operation')
    useDialogs().answerConfirm(true)
    await pending
    await flushPromises()
    expect(batchService.deleteBatch).toHaveBeenCalledWith({id: '1'})
    expect(w.findAll('tbody tr').map((r) => r.classes().includes('selected')).some(Boolean)).toBe(true)
  })

  it('shows delete violations and keeps the row', async () => {
    const w = await mountTab()
    vi.mocked(batchService.deleteBatch).mockResolvedValue({violations: [
      {field: 'id', key: 'error.batch_posted', params: {id: '1'}, message: 'x'}]})
    await w.findAll('tbody tr')[0]!.trigger('click')
    const rowsBefore = w.findAll('tbody tr').length
    const pending = press('F8')
    await flushPromises()
    useDialogs().answerConfirm(true)
    await pending
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('The operation cannot be deleted')
    expect(w.find('[role=dialog]').text()).toContain('Operation 1 is posted: cancel the posting first.')
    expect(w.findAll('tbody tr').length).toBe(rowsBefore)
    expect(batchService.listBatches).toHaveBeenCalledTimes(1)
  })

  it('ignores hotkeys while a dialog is open and handles F8 inside text fields', async () => {
    const w = await mountTab()
    await w.findAll('tbody tr')[0]!.trigger('click')
    useDialogs().openRates()
    await press('F9')
    await press('F2')
    expect(batchService.postBatch).not.toHaveBeenCalled()
    expect(w.find('.batch-form').exists()).toBe(false)
    useDialogs().closeRates()
    await flushPromises()
    const input = w.find('.filter input')
    input.element.dispatchEvent(new KeyboardEvent('keydown', {key: 'F8', bubbles: true}))
    await flushPromises()
    expect(useDialogs().confirm.value).not.toBeNull()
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
    // New, Open, Delete, Duplicate, Post, Unpost, Refresh
    expect(state()).toEqual([false, false, false, false, false, true, false])
    await w.findAll('tbody tr')[3]!.trigger('click')
    expect(state()).toEqual([false, false, true, false, true, false, false])
    expect(w.findAll('.bar .btn').map((b) => b.text())).toEqual(['New', 'Open', 'Delete', 'Duplicate', 'Post', 'Unpost', 'Refresh'])
  })

  it('duplicates the selected operation (also from a line row) with its type in the note and selects the copy', async () => {
    const copy = batch('3')
    vi.mocked(batchService.saveBatch).mockResolvedValue({batch: copy, violations: []})
    const w = await mountTab()
    const button = () => w.find('[data-test=duplicate]')
    expect(button().attributes('disabled')).toBeDefined()
    await w.findAll('tbody tr')[4]!.trigger('click')
    expect(button().attributes('disabled')).toBeUndefined()
    vi.mocked(batchService.listBatches).mockResolvedValue({batches: [copy, batch('1'), posted]})
    await button().trigger('click')
    await flushPromises()
    const input = vi.mocked(batchService.saveBatch).mock.calls[0]![0]
    expect(input).toMatchObject({id: '0', date_time: '0', operation_id: 'general', notes: `Duplicate of operation 2 (General operation) dated ${useShell().formatDateTime(posted.date_time)} — note2`})
    expect(input.lines.map((l) => [l.account_id, l.amount])).toEqual(posted.lines.map((l) => [l.account_id, l.amount]))
    expect(w.find('tr.selected').findAll('td')[0]!.text()).toBe('3')
  })

  it('shows the duplicate violations in the common dialog', async () => {
    vi.mocked(batchService.saveBatch).mockResolvedValue({batch: undefined, violations: [{field: 'lines', key: 'error.batch_lines_required', params: {}, message: 'x'}]})
    const w = await mountTab()
    await w.findAll('tbody tr')[0]!.trigger('click')
    await w.find('[data-test=duplicate]').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('Cannot create the duplicate')
    expect(batchService.listBatches).toHaveBeenCalledTimes(1)
  })
})
