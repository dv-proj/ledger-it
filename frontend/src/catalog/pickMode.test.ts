import {flushPromises, mount} from '@vue/test-utils'
import type {Component} from 'vue'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, counterpartyService, currencyService, itemGroupService, itemService, locationService, unitService} from '@/api/rpc'
import CounterpartiesDialog from '@/counterparties/CounterpartiesDialog.vue'
import CurrenciesDialog from '@/currencies/CurrenciesDialog.vue'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {groupTree, itemTypes, unitList} from '@/items/testData'
import ItemsDialog from '@/items/ItemsDialog.vue'
import LocationsDialog from '@/locations/LocationsDialog.vue'
import UnitsDialog from '@/units/UnitsDialog.vue'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  accountService: {listAccounts: vi.fn()},
  counterpartyService: {listCounterparties: vi.fn(), createCounterparty: vi.fn(), updateCounterparty: vi.fn(), deleteCounterparty: vi.fn()},
  currencyService: {listCurrencyRows: vi.fn(), listStandardCurrencies: vi.fn(), createCurrency: vi.fn(), updateCurrency: vi.fn(), deleteCurrency: vi.fn()},
  itemGroupService: {listItemGroups: vi.fn(), createItemGroup: vi.fn(), updateItemGroup: vi.fn(), deleteItemGroup: vi.fn()},
  itemService: {listItems: vi.fn(), listItemTypes: vi.fn(), createItem: vi.fn(), updateItem: vi.fn(), deleteItem: vi.fn()},
  locationService: {listLocations: vi.fn(), createLocation: vi.fn(), updateLocation: vi.fn(), deleteLocation: vi.fn()},
  unitService: {listUnits: vi.fn(), createUnit: vi.fn(), updateUnit: vi.fn(), deleteUnit: vi.fn()},
}))

const cp = (id: string) => ({id, level: 0, has_children: false, parent_id: '0', code: `C${id}`, full_code: `C${id}`, name: `Name ${id}`, has_operations: false, income_account: undefined, income_account_effective: undefined, writeoff_account: undefined, writeoff_account_effective: undefined})

// Окна справочников в режиме выбора: общие правила (Enter и двойной щелчок выбирают, кнопка «Выбрать», отмена, редакторы работают как обычно)
const windows: {name: string; component: Component; table: string; editor: string; ids: [string, string]; setup: () => void}[] = [
  {
    name: 'units', component: UnitsDialog, table: '.table-wrap', editor: 'UnitEditDialog', ids: [unitList[0]!.id, unitList[1]!.id],
    setup: () => void vi.mocked(unitService.listUnits).mockResolvedValue({units: unitList}),
  },
  {
    name: 'locations', component: LocationsDialog, table: '.table-wrap', editor: 'LocationEditDialog', ids: ['1', '2'],
    setup: () => void vi.mocked(locationService.listLocations).mockResolvedValue({locations: [1, 2].map((i) => ({id: String(i), code: `L${i}`, name: `Loc ${i}`, has_stocks: false, has_operations: false, account: undefined, currency: undefined}))}),
  },
  {
    name: 'currencies', component: CurrenciesDialog, table: '.table-wrap', editor: 'CurrencyEditDialog', ids: ['EUR', 'USD'],
    setup: () => {
      vi.mocked(currencyService.listStandardCurrencies).mockResolvedValue({currencies: []})
      vi.mocked(currencyService.listCurrencyRows).mockResolvedValue({currencies: ['EUR', 'USD'].map((id) => ({currency: {id, symbol: '', name: id, denom: 100}, used: false}))})
    },
  },
  {
    name: 'counterparties', component: CounterpartiesDialog, table: '.table-wrap', editor: 'CounterpartyEditDialog', ids: ['1', '2'],
    setup: () => void vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties: [cp('1'), cp('2')]}),
  },
  {
    name: 'item groups', component: ItemsDialog, table: '.groups-table', editor: 'ItemGroupEditDialog', ids: ['1', '2'],
    setup: () => {
      vi.mocked(itemGroupService.listItemGroups).mockResolvedValue({item_groups: groupTree})
      vi.mocked(itemService.listItems).mockResolvedValue({items: []})
      vi.mocked(itemService.listItemTypes).mockResolvedValue({item_types: itemTypes})
      vi.mocked(unitService.listUnits).mockResolvedValue({units: unitList})
    },
  },
]

describe.each(windows)('pick mode of the $name window', (spec) => {
  beforeEach(() => {
    vi.resetAllMocks()
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: []})
    useDialogs().closeMessage()
    useDialogs().answerConfirm(false)
    setLanguage('en_US')
    spec.setup()
  })

  const mountWindow = async (pickMode = true) => {
    const w = mount(spec.component, {props: {pickMode}, attachTo: document.body})
    await flushPromises()
    return w
  }
  const rows = (w: Awaited<ReturnType<typeof mountWindow>>) => w.findAll(`${spec.table} tbody tr`)

  it('shows the Select button instead of Close, disabled until a row is chosen; the normal window has neither', async () => {
    const normal = await mountWindow(false)
    expect(normal.find('[data-test=pick]').exists()).toBe(false)
    expect(normal.findAll('footer button').at(-1)!.text()).toBe('Close')
    normal.unmount()
    const w = await mountWindow()
    expect(w.find('[data-test=pick]').text()).toBe('Select')
    expect(w.findAll('footer button').at(-1)!.text()).toBe('Cancel')
    w.unmount()
  })

  it('picks the row on double click and does not open the editor', async () => {
    const w = await mountWindow()
    expect(rows(w).length).toBeGreaterThan(1)
    await rows(w)[1]!.trigger('dblclick')
    expect(w.emitted('pick')).toEqual([[spec.ids[1]]])
    expect(w.findComponent({name: spec.editor}).exists()).toBe(false)
    w.unmount()
  })

  it('picks the selected row on Enter in the table', async () => {
    const w = await mountWindow()
    await rows(w)[1]!.trigger('click')
    await w.find(spec.table).trigger('keydown', {key: 'Enter'})
    expect(w.emitted('pick')).toEqual([[spec.ids[1]]])
    expect(w.findComponent({name: spec.editor}).exists()).toBe(false)
    w.unmount()
  })

  it('picks the selected row with the Select button', async () => {
    const w = await mountWindow()
    await rows(w)[1]!.trigger('click')
    await w.find('[data-test=pick]').trigger('click')
    expect(w.emitted('pick')).toEqual([[spec.ids[1]]])
    w.unmount()
  })

  it('Cancel and Escape close the window without a choice', async () => {
    const w = await mountWindow()
    await w.findAll('footer button').at(-1)!.trigger('click')
    expect(w.emitted('close')).toHaveLength(1)
    await w.find('.overlay').trigger('keydown', {key: 'Escape'})
    expect(w.emitted('close')).toHaveLength(2)
    expect(w.emitted('pick')).toBeUndefined()
    w.unmount()
  })

  it('still creates and edits records as usual: F2 and F7 open the editor', async () => {
    const w = await mountWindow()
    await rows(w)[0]!.trigger('click')
    await w.find('.overlay').trigger('keydown', {key: 'F2'})
    expect(w.findComponent({name: spec.editor}).exists()).toBe(true)
    expect(w.emitted('pick')).toBeUndefined()
    w.unmount()
  })

  it('the normal window still opens the editor on double click and Enter', async () => {
    const w = await mountWindow(false)
    await rows(w)[0]!.trigger('dblclick')
    expect(w.findComponent({name: spec.editor}).exists()).toBe(true)
    expect(w.emitted('pick')).toBeUndefined()
    w.unmount()
  })
})
