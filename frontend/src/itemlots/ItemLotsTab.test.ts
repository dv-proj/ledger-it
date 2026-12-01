import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {PostedFilter} from '@/api/gen/batch'
import type {ItemLot, ItemLotEntry} from '@/api/gen/itemlot'
import {batchService, databaseService, itemLotService, itemService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {batchFocusRequest} from '@/batches/focusRequest'
import {batch, itemList, settings} from '@/batches/testData'
import {choose, openPicker, pickerOptions} from '@/components/pickerTest'
import {useEnums} from '@/enums/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {useTabs} from '@/tabs/store'
import ItemLotsTab from './ItemLotsTab.vue'
import {ITEM_LOTS_FILTER_DEBOUNCE_MS, resetItemLotFilter} from './itemLotsList'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  itemService: {listItems: vi.fn()},
  itemLotService: {listItemLots: vi.fn(), listItemLotEntries: vi.fn(), createItemLot: vi.fn(), deleteItemLot: vi.fn()},
  batchService: {listBatches: vi.fn()},
}))

const usd = {id: 'USD', denom: 100, symbol: '$'}
const lot = (id: string, over: Partial<ItemLot> = {}): ItemLot => ({
  id, item: {id: '5', sku: 'M-1', name: 'Milk', group_full_code: 'FOOD~DAIRY'}, unit: {id: 'u5', code: 'l', name: 'l', denom: 1000},
  date_time: '20260301120000', batch_id: `1${id}`, batch_date_time: '20260301120000', operation: {id: 'purch', label: 'server label', is_auto: true},
  batch_notes: `notes ${id}`, posted: true, qty: '1500', amount: '12345', currency: usd, ...over,
})
const entry = (id: string, batchId: string, qty: string, amount: string): ItemLotEntry => ({
  id, batch_id: batchId, batch_date_time: '20260302130000', operation: {id: 'general', label: 'General', is_auto: false},
  account: {id: '2', full_code: '10~01', name: 'Stock'}, currency: usd, location: {id: '1', code: 'W1', name: 'Main'}, qty, amount, note: `n${id}`,
})

// Кофе - номенклатура с действующим способом FIFO: партии создаются только для такой
const fifoItem = {...itemList[0]!, id: '9', name: 'Coffee', cost_method_effective_id: 'fifo'}

const mounted: VueWrapper[] = []
const mountTab = async () => {
  const w = mount(ItemLotsTab, {attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const wait = (ms: number) => new Promise((r) => setTimeout(r, ms))
// Даты показываются в местном времени по формату БД
const d1 = (): string => useShell().formatDateTime('20260301120000')
const d2 = (): string => useShell().formatDateTime('20260302130000')
const cells = (w: VueWrapper) => w.findAll('tbody tr').map((r) => r.findAll('td').map((c) => c.text()))

describe('ItemLotsTab', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    resetItemLotFilter()
    batchFocusRequest.value = null
    useTabs().clear()
    useEnums().operations.value = [{id: 'general', label: 'General operation', is_auto: false}, {id: 'purch', label: 'Purchase', is_auto: true}]
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(itemService.listItems).mockResolvedValue({items: [...itemList, fifoItem]})
    vi.mocked(itemLotService.listItemLots).mockResolvedValue({item_lots: [lot('1'), lot('2', {posted: false, currency: {id: '', denom: 0, symbol: ''}, amount: '0'})]})
    vi.mocked(itemLotService.listItemLotEntries).mockResolvedValue({entries: [entry('7', '11', '1500', '12345'), entry('8', '30', '-500', '-4115')]})
    await useShell().refreshSettings()
  })

  it('renders lots in server order with operation labels from the enum store and the remaining stock', async () => {
    const w = await mountTab()
    expect(itemLotService.listItemLots).toHaveBeenCalledWith({item_ids: [], operation_ids: [], newest_first: false, location_id: '0'})
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Lot', 'Lot date', 'Item', 'Operation type', 'Batch', 'Batch date', 'Batch notes', 'Posted', 'Remaining qty', 'Remaining amount'])
    expect(cells(w)).toEqual([
      ['1', d1(), 'FOOD:DAIRY / Milk', 'Purchase', '11', d1(), 'notes 1', 'Posted', '1,500 l', '123,45 $'],
      ['2', d1(), 'FOOD:DAIRY / Milk', 'Purchase', '12', d1(), 'notes 2', 'Not posted', '1,500 l', ''],
    ])
    // первая строка выбрана: кнопки доступны
    expect(w.find('tr.selected').findAll('td')[0]!.text()).toBe('1')
    expect(w.find('[data-test=entries]').attributes('disabled')).toBeUndefined()
  })

  it('shows the empty state and disables the row buttons without lots', async () => {
    vi.mocked(itemLotService.listItemLots).mockResolvedValue({item_lots: []})
    const w = await mountTab()
    expect(w.find('tr.empty').text()).toBe('No lots.')
    expect(w.find('[data-test=entries]').attributes('disabled')).toBeDefined()
    expect(w.find('[data-test=source]').attributes('disabled')).toBeDefined()
  })

  it('sends the item and operation type filters with a debounce', async () => {
    const w = await mountTab()
    vi.mocked(itemLotService.listItemLots).mockClear()
    await choose(w.find('[data-test=item-filter]'), '5')
    await w.find('[data-test=operation-filter]').trigger('click')
    await w.find('[data-test=operation-purch]').setValue(true)
    expect(itemLotService.listItemLots).not.toHaveBeenCalled()
    await wait(ITEM_LOTS_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    expect(itemLotService.listItemLots).toHaveBeenCalledTimes(1)
    expect(itemLotService.listItemLots).toHaveBeenCalledWith({item_ids: ['5'], operation_ids: ['purch'], newest_first: false, location_id: '0'})
  })

  it('GL entries button opens the entries of the selected lot; double click on an entry opens its batch', async () => {
    const w = await mountTab()
    await w.findAll('tbody tr')[1]!.trigger('click')
    await w.find('[data-test=entries]').trigger('click')
    await flushPromises()
    expect(itemLotService.listItemLotEntries).toHaveBeenCalledWith({lot_id: '2'})
    expect(w.find('.dialog-title').text()).toContain('Entries of lot 2')
    const rows = w.find('[data-test=entries-grid]').findAll('tbody tr')
    expect(rows.map((r) => r.findAll('td').map((c) => c.text()))).toEqual([
      ['11', d2(), 'General operation', '10:01 Stock', 'W1 Main', '1,500 l', '123,45 $', 'n7'],
      ['30', d2(), 'General operation', '10:01 Stock', 'W1 Main', '-0,500 l', '-41,15 $', 'n8'],
    ])
    await rows[1]!.trigger('dblclick')
    await flushPromises()
    expect(batchFocusRequest.value?.id).toBe('30')
    expect(useTabs().activeId.value).toBe('batches')
    expect(w.find('[role=dialog]').exists()).toBe(false)
  })

  it('Enter on the table opens the entries dialog, Enter in the dialog opens the selected batch', async () => {
    const w = await mountTab()
    await w.find('.table-wrap').trigger('keydown', {key: 'ArrowDown'})
    expect(w.find('tr.selected').findAll('td')[0]!.text()).toBe('2')
    await w.find('.table-wrap').trigger('keydown', {key: 'Enter'})
    await flushPromises()
    expect(itemLotService.listItemLotEntries).toHaveBeenCalledWith({lot_id: '2'})
    await w.find('[data-test=entries-grid]').trigger('keydown', {key: 'Enter'})
    expect(batchFocusRequest.value?.id).toBe('11')
  })

  describe('create and delete', () => {
    const draftBatch = batch('21', {notes: 'draft note'})
    const created = (): ItemLot => lot('9', {batch_id: '21', posted: false, qty: '0', amount: '0', currency: {id: '', denom: 0, symbol: ''}})
    const openCreate = async (w: VueWrapper) => {
      await w.find('[data-test=create]').trigger('click')
      await flushPromises()
    }

    it('create lot dialog offers unposted general batches and FIFO items only and creates the lot', async () => {
      vi.mocked(batchService.listBatches).mockResolvedValue({batches: [draftBatch]})
      vi.mocked(itemLotService.createItemLot).mockResolvedValue({item_lot: created(), violations: []})
      const w = await mountTab()
      await openCreate(w)
      expect(batchService.listBatches).toHaveBeenCalledWith({date_from: '0', date_to: '0', account_id: '0', analytic_set_id: '0', posted: PostedFilter.POSTED_FILTER_NO, operation_ids: ['general'], number: ''})
      expect(w.find('.dialog-title-text').text()).toBe('Create lot')
      const create = () => w.find('[data-test=create].btn[type=submit]')
      expect(create().attributes('disabled')).toBeDefined()
      await openPicker(w.find('[data-test=batch]'))
      expect(pickerOptions()).toEqual(['— not set —', `№21 ${useShell().formatDateTime(draftBatch.date_time)}draft note`])
      await choose(w.find('[data-test=batch]'), '21')
      await openPicker(w.find('[data-test=item]'))
      expect(pickerOptions().map((o) => o.replace(/^.*Coffee.*$/, 'Coffee'))).toEqual(['— not set —', 'Coffee'])
      await choose(w.find('[data-test=item]'), '9')
      vi.mocked(itemLotService.listItemLots).mockClear()
      await create().trigger('click')
      await flushPromises()
      expect(itemLotService.createItemLot).toHaveBeenCalledWith({batch_id: '21', item_id: '9'})
      // окно закрыто, список перечитан
      expect(w.find('[role=dialog]').exists()).toBe(false)
      expect(itemLotService.listItemLots).toHaveBeenCalled()
    })

    it('shows the violations of the create request in the dialog and keeps it open', async () => {
      vi.mocked(batchService.listBatches).mockResolvedValue({batches: [draftBatch]})
      vi.mocked(itemLotService.createItemLot).mockResolvedValue({item_lot: undefined, violations: [{field: 'item_id', key: 'error.item_lot_item_not_fifo', params: {item: 'Coffee'}, message: 'm'}]})
      const w = await mountTab()
      await openCreate(w)
      await choose(w.find('[data-test=batch]'), '21')
      await choose(w.find('[data-test=item]'), '9')
      await w.find('[data-test=create].btn[type=submit]').trigger('click')
      await flushPromises()
      expect(w.find('[data-test=error]').text()).toContain('Coffee')
      expect(w.find('[role=dialog]').exists()).toBe(true)
    })

    it('delete is enabled for a lot of an unposted batch only, asks for confirmation and refreshes', async () => {
      vi.mocked(itemLotService.deleteItemLot).mockResolvedValue({violations: []})
      const w = await mountTab()
      const del = () => w.find('[data-test=delete]')
      expect(del().attributes('disabled')).toBeDefined()
      await w.findAll('tbody tr')[1]!.trigger('click')
      expect(del().attributes('disabled')).toBeUndefined()
      vi.mocked(itemLotService.listItemLots).mockClear()
      const dialogs = useDialogs()
      const pending = del().trigger('click')
      await flushPromises()
      expect(dialogs.confirm.value?.title).toBe('Delete lot')
      dialogs.answerConfirm(false)
      await pending
      await flushPromises()
      expect(itemLotService.deleteItemLot).not.toHaveBeenCalled()
      await del().trigger('click')
      await flushPromises()
      dialogs.answerConfirm(true)
      await flushPromises()
      expect(itemLotService.deleteItemLot).toHaveBeenCalledWith({id: '2'})
      expect(itemLotService.listItemLots).toHaveBeenCalledTimes(1)
    })

    it('shows the violations of a rejected delete and does not refresh', async () => {
      vi.mocked(itemLotService.deleteItemLot).mockResolvedValue({violations: [{field: 'lines', key: 'error.item_lot_used', params: {lot: '2', batch: '30'}, message: 'm'}]})
      const w = await mountTab()
      await w.findAll('tbody tr')[1]!.trigger('click')
      vi.mocked(itemLotService.listItemLots).mockClear()
      const dialogs = useDialogs()
      await w.find('[data-test=delete]').trigger('click')
      await flushPromises()
      dialogs.answerConfirm(true)
      await flushPromises()
      expect(dialogs.message.value?.title).toBe('The lot cannot be deleted')
      expect(dialogs.message.value?.text).toContain('30')
      expect(itemLotService.listItemLots).not.toHaveBeenCalled()
      dialogs.closeMessage()
    })
  })

  it('source batch button opens the batch that created the selected lot', async () => {
    const w = await mountTab()
    await w.find('[data-test=source]').trigger('click')
    expect(batchFocusRequest.value?.id).toBe('11')
    expect(useTabs().activeId.value).toBe('batches')
  })
})
