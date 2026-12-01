import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import type {ItemLot} from '@/api/gen/itemlot'
import {databaseService, itemLotService} from '@/api/rpc'
import {settings} from '@/batches/testData'
import {useEnums} from '@/enums/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import ItemLotPickDialog from './ItemLotPickDialog.vue'
import {encodeLotPickContext} from './itemLotsList'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  itemLotService: {listItemLots: vi.fn(), createItemLot: vi.fn()},
}))

const lot = (id: string, date: string): ItemLot => ({
  id, item: {id: '9', sku: '', name: 'Coffee', group_full_code: 'FOOD'}, unit: {id: 'u9', code: 'kg', name: 'kg', denom: 1000},
  date_time: date, batch_id: `7${id}`, batch_date_time: date, operation: {id: 'purch', label: 'server', is_auto: true},
  batch_notes: `notes ${id}`, posted: true, qty: '2500', amount: '1500', currency: {id: 'USD', denom: 100, symbol: '$'},
})

const mounted: VueWrapper[] = []
const mountDialog = async (context = {itemId: '9', locationId: '4', batchId: '15'}) => {
  const w = mount(ItemLotPickDialog, {props: {context: encodeLotPickContext(context)}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}

describe('ItemLotPickDialog', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useEnums().operations.value = [{id: 'purch', label: 'Purchase', is_auto: true}]
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    await useShell().refreshSettings()
    vi.mocked(itemLotService.listItemLots).mockResolvedValue({item_lots: [lot('31', '20261102100000'), lot('12', '20261101100000')]})
  })

  it('lists the lots of the item newest first with stock and source operation', async () => {
    const w = await mountDialog()
    // остаток партий - по складу строки
    expect(itemLotService.listItemLots).toHaveBeenCalledWith({item_ids: ['9'], operation_ids: [], newest_first: true, location_id: '4'})
    expect(w.find('[data-test=no-location]').exists()).toBe(false)
    const rows = w.findAll('tbody tr').map((r) => r.findAll('td').map((c) => c.text()))
    expect(rows.map((r) => [r[0], r[2], r[3], r[4], r[5], r[7]])).toEqual([
      ['31', '2,500 kg', '15,00 $', 'Purchase', '731', 'notes 31'],
      ['12', '2,500 kg', '15,00 $', 'Purchase', '712', 'notes 12'],
    ])
  })

  it('shows no remaining stock when the line has no location', async () => {
    const w = await mountDialog({itemId: '9', locationId: '', batchId: '15'})
    expect(itemLotService.listItemLots).toHaveBeenCalledWith({item_ids: ['9'], operation_ids: [], newest_first: true, location_id: '0'})
    expect(w.find('[data-test=no-location]').exists()).toBe(true)
    expect(w.findAll('tbody tr').map((r) => r.findAll('td').map((c) => [c.text()]).map((c) => c[0]).slice(0, 4))).toEqual([['31', expect.any(String), '', ''], ['12', expect.any(String), '', '']])
  })

  it('creates a lot of the current batch for the line item and picks it', async () => {
    vi.mocked(itemLotService.createItemLot).mockResolvedValue({item_lot: lot('44', '20261103100000'), violations: []})
    const w = await mountDialog()
    expect(w.find('[data-test=save-first]').exists()).toBe(false)
    await w.find('[data-test=create-lot]').trigger('click')
    await flushPromises()
    expect(itemLotService.createItemLot).toHaveBeenCalledWith({batch_id: '15', item_id: '9'})
    expect(w.emitted('pick')).toEqual([['44']])
  })

  it('shows the violations of a rejected creation and does not pick', async () => {
    vi.mocked(itemLotService.createItemLot).mockResolvedValue({item_lot: undefined, violations: [{field: 'batch_id', key: 'error.item_lot_batch_posted', params: {batch: '15'}, message: 'm'}]})
    const w = await mountDialog()
    await w.find('[data-test=create-lot]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test=error]').text()).toContain('15')
    expect(w.emitted('pick')).toBeUndefined()
  })

  it('disables the create button with a hint while the batch is not saved and never saves it by itself', async () => {
    const w = await mountDialog({itemId: '9', locationId: '4', batchId: ''})
    expect(w.find('[data-test=create-lot]').attributes('disabled')).toBeDefined()
    expect(w.find('[data-test=save-first]').text()).toContain('Save the batch first')
    await w.find('[data-test=create-lot]').trigger('click')
    expect(itemLotService.createItemLot).not.toHaveBeenCalled()
  })

  it('picks the selected lot by Enter and a lot by double-click', async () => {
    const w = await mountDialog()
    const grid = w.find('[data-test=lots-grid]')
    await grid.trigger('keydown', {key: 'ArrowDown'})
    await grid.trigger('keydown', {key: 'Enter'})
    expect(w.emitted('pick')).toEqual([['12']])
    await w.findAll('tbody tr')[0]!.trigger('dblclick')
    expect(w.emitted('pick')).toEqual([['12'], ['31']])
  })
})
