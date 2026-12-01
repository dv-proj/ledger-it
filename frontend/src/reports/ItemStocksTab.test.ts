import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import type {Account} from '@/api/gen/account'
import type {ItemStock} from '@/api/gen/itemstock'
import {accountService, databaseService, itemGroupService, itemStockService, locationService, reportParamsService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {choose, openPicker, pickerLabel, pickerOptions, pressBrowse} from '@/components/pickerTest'
import {setLanguage} from '@/i18n'
import {bumpRevision} from '@/catalog/revisions'
import {groupTree} from '@/items/testData'
import ItemStocksTab from './ItemStocksTab.vue'
import {disposeStocksList, STOCK_SEARCH_DEBOUNCE_MS} from './stocksList'
import {REPORT_PARAMS_SAVE_DELAY_MS} from './reportParams'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  itemStockService: {listItemStocks: vi.fn()},
  locationService: {listLocations: vi.fn()},
  itemGroupService: {listItemGroups: vi.fn()},
  databaseService: {listDatabaseCurrencies: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  reportParamsService: {getReportParams: vi.fn(), saveReportParams: vi.fn()},
}))

const stock = (over: Partial<ItemStock> = {}): ItemStock => ({
  item: {id: '5', sku: 'S5', name: 'Flour', group_full_code: '1~2'},
  type: {id: 'item', label: 'item'},
  location: {id: '3', code: 'W1', name: 'Warehouse'},
  account: {id: '7', full_code: '10', name: 'Inventory'},
  currency: {id: 'USD', denom: 100, symbol: '$'},
  unit: {id: '2', code: 'kg', name: 'Kilograms', denom: 1000},
  qty: '12500',
  amount: '123456',
  lot: undefined,
  ...over,
})

const emptyRequest = {location_id: '0', item_group_id: '0', item_id: '0', currency_id: '', account_id: '0', search: '', hide_zero: false, by_lots: false}

const mounted: VueWrapper[] = []
let instanceSeq = 0
// Каждый тест - свой экземпляр отчета; размонтирование вкладки здесь = закрытие (освобождение экземпляра)
const mountTab = async () => {
  const instanceId = `test:${++instanceSeq}`
  const w = mount(ItemStocksTab, {props: {instanceId}, attachTo: document.body})
  const unmount = w.unmount.bind(w)
  w.unmount = () => {
    unmount()
    disposeStocksList(instanceId)
  }
  mounted.push(w)
  await flushPromises()
  return w
}

describe('ItemStocksTab', () => {
  afterEach(() => {
    mounted.splice(0).forEach((w) => w.unmount())
    vi.useRealTimers()
  })

  beforeEach(() => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    setLanguage('en_US')
    vi.mocked(itemStockService.listItemStocks).mockResolvedValue({item_stocks: [stock(), stock({item: {id: '6', sku: '', name: 'Haircut', group_full_code: '4'}, type: {id: 'service', label: 'service'}, qty: '2', amount: '-500', unit: {id: '1', code: 'pcs', name: 'Pieces', denom: 1}})]})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: [{id: '3', code: 'W1', name: 'Warehouse', has_stocks: true, has_operations: false, account: undefined, currency: undefined}]})
    vi.mocked(itemGroupService.listItemGroups).mockResolvedValue({item_groups: groupTree})
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: [{id: '7', parent_id: '0', code: '10', name: 'Inventory'} as Account]})
    vi.mocked(databaseService.listDatabaseCurrencies).mockResolvedValue({currencies: [{id: 'USD', symbol: '$', name: 'US dollar', denom: 100}]})
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'item_stocks', params: {}})
    vi.mocked(reportParamsService.saveReportParams).mockResolvedValue({})
  })

  it('fills the filter with saved params over the defaults and reads the table once', async () => {
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'item_stocks', params: {location_id: 3, currency_id: 'USD', hide_zero: true, unknown: 1}})
    const w = await mountTab()
    expect(reportParamsService.getReportParams).toHaveBeenCalledWith({report: 'item_stocks'})
    expect(itemStockService.listItemStocks).toHaveBeenCalledTimes(1)
    expect(itemStockService.listItemStocks).toHaveBeenCalledWith({...emptyRequest, location_id: '3', currency_id: 'USD', hide_zero: true})
    expect(reportParamsService.saveReportParams).not.toHaveBeenCalled()
    w.unmount()
  })

  it('saves changed filters as codes', async () => {
    vi.useFakeTimers()
    const w = await mountTab()
    await w.find('input[type=checkbox]').setValue(true)
    await vi.advanceTimersByTimeAsync(REPORT_PARAMS_SAVE_DELAY_MS)
    expect(reportParamsService.saveReportParams).toHaveBeenCalledWith({report: 'item_stocks',
      params: {location_id: null, item_group_id: null, currency_id: null, account_id: null, search: '', hide_zero: true, by_lots: false}})
    w.unmount()
  })

  it('renders a read-only table with formatted quantity and amount', async () => {
    const w = await mountTab()
    expect(w.findAll('th').map((h) => h.text())).toEqual(['SKU', 'Item', 'Group', 'Type', 'Warehouse', 'Location account', 'Currency', 'Quantity', 'Amount'])
    expect(w.findAll('tbody tr').map((r) => r.findAll('td').map((c) => c.text()))).toEqual([
      ['S5', 'Flour', '1:2', 'item', 'W1 Warehouse', '10 Inventory', 'USD', '12.500 kg', '1\u00A0234.56 $'],
      ['', 'Haircut', '4', 'service', 'W1 Warehouse', '10 Inventory', 'USD', '2 pcs', '-5.00 $'],
    ])
    expect(w.find('tbody input, tbody button').exists()).toBe(false)
    expect(itemStockService.listItemStocks).toHaveBeenCalledWith(emptyRequest)
    w.unmount()
  })

  it('by lots: saves the flag, reloads by lots and shows the lot date and the source document', async () => {
    vi.useFakeTimers()
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'item_stocks', params: {by_lots: 'bad'}})
    const w = await mountTab()
    expect((w.find('[data-test=by-lots]').element as HTMLInputElement).checked).toBe(false)
    expect(w.findAll('th')).toHaveLength(9)
    const purch = {id: 'purch', label: 'Purchase', is_auto: true}
    const general = {id: 'general', label: 'Manual', is_auto: false}
    vi.mocked(itemStockService.listItemStocks).mockResolvedValue({item_stocks: [
      stock(),
      stock({qty: '1000', lot: {id: '8', date_time: '20260102030405', batch_id: '11', operation: purch, doc_id: '4'}}),
      stock({qty: '2000', lot: {id: '9', date_time: '20260103000000', batch_id: '12', operation: general, doc_id: '0'}}),
    ]})
    await w.find('[data-test=by-lots]').setValue(true)
    await vi.advanceTimersByTimeAsync(REPORT_PARAMS_SAVE_DELAY_MS)
    expect(itemStockService.listItemStocks).toHaveBeenLastCalledWith({...emptyRequest, by_lots: true})
    expect(reportParamsService.saveReportParams).toHaveBeenCalledWith({report: 'item_stocks', params: expect.objectContaining({by_lots: true})})
    expect(w.findAll('th').map((h) => h.text()).slice(9)).toEqual(['Lot date', 'Document'])
    expect(w.findAll('col')).toHaveLength(11)
    expect(w.findAll('[data-test=document]').map((c) => c.text())).toEqual(['', 'Purchase No. 4', 'Manual, operation No. 12'])
    const dates = w.findAll('[data-test=lot-date]').map((c) => c.text())
    expect(dates[0]).toBe('')
    expect(dates[1]).toMatch(/2026/)
    expect(dates[1]).not.toBe(dates[2])
    w.unmount()
  })

  it('restores the saved lots flag', async () => {
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'item_stocks', params: {by_lots: true}})
    const w = await mountTab()
    expect((w.find('[data-test=by-lots]').element as HTMLInputElement).checked).toBe(true)
    expect(itemStockService.listItemStocks).toHaveBeenCalledWith({...emptyRequest, by_lots: true})
    expect(w.findAll('th')).toHaveLength(11)
    w.unmount()
  })

  it('keeps the table on tab re-activation without reading anything again', async () => {
    const first = mount(ItemStocksTab, {props: {instanceId: 'reactivate'}, attachTo: document.body})
    await flushPromises()
    first.unmount()
    const again = mount(ItemStocksTab, {props: {instanceId: 'reactivate'}, attachTo: document.body})
    await flushPromises()
    expect(again.findAll('tbody tr')).toHaveLength(2)
    expect(itemStockService.listItemStocks).toHaveBeenCalledTimes(1)
    expect(locationService.listLocations).toHaveBeenCalledTimes(1)
    expect(reportParamsService.getReportParams).toHaveBeenCalledTimes(1)
    again.unmount()
    disposeStocksList('reactivate')
  })

  it('does not reload the table or the filter lists when a catalog changes', async () => {
    const w = await mountTab()
    bumpRevision('locations', 'itemGroups', 'currencies', 'accounts', 'items')
    await flushPromises()
    expect(itemStockService.listItemStocks).toHaveBeenCalledTimes(1)
    expect(locationService.listLocations).toHaveBeenCalledTimes(1)
    w.unmount()
  })

  it('shows the empty text', async () => {
    vi.mocked(itemStockService.listItemStocks).mockResolvedValue({item_stocks: []})
    const w = await mountTab()
    expect(w.find('tr.empty').text()).toBe('No stock balances.')
    w.unmount()
  })

  const filterOf = (w: Awaited<ReturnType<typeof mountTab>>, name: string) => w.find(`[data-test=${name}-filter]`)

  it('fills the filters with "all" and the database lists', async () => {
    const w = await mountTab()
    expect(['location', 'group', 'currency', 'account'].map((n) => pickerLabel(filterOf(w, n)))).toEqual(['All warehouses', 'All groups', 'All currencies', 'All accounts'])
    await openPicker(filterOf(w, 'account'))
    expect(pickerOptions()).toEqual(['All accounts', '10Inventory'])
    await filterOf(w, 'account').trigger('keydown', {key: 'Escape'})
    await openPicker(filterOf(w, 'location'))
    expect(pickerOptions()).toEqual(['All warehouses', 'W1Warehouse'])
    await filterOf(w, 'location').trigger('keydown', {key: 'Escape'})
    await openPicker(filterOf(w, 'currency'))
    expect(pickerOptions()).toEqual(['All currencies', 'USDUS dollar'])
    await filterOf(w, 'currency').trigger('keydown', {key: 'Escape'})
    await openPicker(filterOf(w, 'group'))
    expect(pickerOptions()).toEqual(['All groups', '1Group 1', '1:2Group 2', '1:3Group 3', '4Group 4'])
    await filterOf(w, 'group').trigger('keydown', {key: 'Escape'})
    w.unmount()
  })

  it('reloads with the chosen location, group, currency and the hide-zero flag', async () => {
    const w = await mountTab()
    await choose(filterOf(w, 'location'), '3')
    await flushPromises()
    expect(itemStockService.listItemStocks).toHaveBeenLastCalledWith({...emptyRequest, location_id: '3'})
    await choose(filterOf(w, 'group'), '1')
    await choose(filterOf(w, 'currency'), 'USD')
    await w.find('[data-test=hide-zero]').setValue(true)
    await flushPromises()
    expect(itemStockService.listItemStocks).toHaveBeenLastCalledWith({location_id: '3', item_group_id: '1', item_id: '0', currency_id: 'USD', account_id: '0', search: '', hide_zero: true, by_lots: false})
    await choose(filterOf(w, 'account'), '7')
    await flushPromises()
    expect(itemStockService.listItemStocks).toHaveBeenLastCalledWith(expect.objectContaining({account_id: '7'}))
    // пункт «все» сбрасывает фильтр
    await choose(filterOf(w, 'location'), '')
    await flushPromises()
    expect(itemStockService.listItemStocks).toHaveBeenLastCalledWith(expect.objectContaining({location_id: '0'}))
    w.unmount()
  })

  describe('"..." buttons open the catalog windows in pick mode', () => {
    const dialogs = useDialogs()
    afterEach(() => dialogs.pickers.value.slice().forEach((p) => dialogs.finishPick(p.key, null)))

    it.each([
      ['location', 'locations', '3', {location_id: '3'}],
      ['group', 'itemGroups', '1', {item_group_id: '1'}],
      ['currency', 'currencies', 'USD', {currency_id: 'USD'}],
      ['account', 'accounts', '7', {account_id: '7'}],
    ])('%s filter: picks in the %s window, reloads the lists and applies the filter', async (name, kind, id, request) => {
      const w = await mountTab()
      await pressBrowse(filterOf(w, name))
      expect(dialogs.pickers.value.map((p) => p.kind)).toEqual([kind])
      vi.mocked(locationService.listLocations).mockClear()
      dialogs.finishPick(dialogs.pickers.value[0]!.key, id)
      await flushPromises()
      expect(locationService.listLocations).toHaveBeenCalledTimes(1)
      expect(itemStockService.listItemStocks).toHaveBeenLastCalledWith({...emptyRequest, ...request})
      w.unmount()
    })

    it('keeps the filter when the window is closed without a choice', async () => {
      const w = await mountTab()
      await pressBrowse(filterOf(w, 'location'))
      const calls = vi.mocked(itemStockService.listItemStocks).mock.calls.length
      dialogs.finishPick(dialogs.pickers.value[0]!.key, null)
      await flushPromises()
      expect(pickerLabel(filterOf(w, 'location'))).toBe('All warehouses')
      expect(vi.mocked(itemStockService.listItemStocks).mock.calls.length).toBe(calls)
      w.unmount()
    })
  })

  it('searches after a pause while typing', async () => {
    const w = await mountTab()
    vi.useFakeTimers()
    await w.find('[data-test=search]').setValue('flo')
    expect(itemStockService.listItemStocks).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(STOCK_SEARCH_DEBOUNCE_MS)
    expect(itemStockService.listItemStocks).toHaveBeenCalledTimes(2)
    expect(itemStockService.listItemStocks).toHaveBeenLastCalledWith({...emptyRequest, search: 'flo'})
    w.unmount()
  })

  it('F5 refreshes the table and the filter lists, but not while a dialog is open', async () => {
    const w = await mountTab()
    window.dispatchEvent(new KeyboardEvent('keydown', {key: 'F5'}))
    await flushPromises()
    expect(itemStockService.listItemStocks).toHaveBeenCalledTimes(2)
    expect(locationService.listLocations).toHaveBeenCalledTimes(2)
    useDialogs().openAbout()
    window.dispatchEvent(new KeyboardEvent('keydown', {key: 'F5'}))
    await flushPromises()
    expect(itemStockService.listItemStocks).toHaveBeenCalledTimes(2)
    useDialogs().closeAbout()
    w.unmount()
  })

  it('reports a load error through the common message dialog', async () => {
    vi.mocked(itemStockService.listItemStocks).mockRejectedValue(new Error('boom'))
    const w = await mountTab()
    expect(useDialogs().message.value?.text).toBe('boom')
    w.unmount()
  })
})
