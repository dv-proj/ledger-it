import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import type {Item} from '@/api/gen/item'
import {accountService, counterpartyService, databaseService, inventService, itemService, itemStockService, locationService} from '@/api/rpc'
import {choose, chooseFrom, openPicker, pickerLabel, pickerValues, pressBrowse} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import InventWriteoffEditDialog from './InventWriteoffEditDialog.vue'
import {counterparties, exchangeAccounts, itemList, locationList, settings, stockRow, usd, violation, writeoffJournal} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  counterpartyService: {listCounterparties: vi.fn()},
  locationService: {listLocations: vi.fn()},
  itemService: {listItems: vi.fn()},
  itemStockService: {listItemStocks: vi.fn()},
  inventService: {
    listInventOperations: vi.fn(), resolveInventDefaults: vi.fn(), createInventJournal: vi.fn(), updateInventJournal: vi.fn(),
    postInventJournal: vi.fn(), unpostInventJournal: vi.fn(),
  },
}))

const service: Item = {...itemList[1]!, id: '9', name: 'Delivery', type: {id: 'service', label: 'Service'}}
const mounted: VueWrapper[] = []
const mountDialog = async (j?: ReturnType<typeof writeoffJournal>) => {
  const w = mount(InventWriteoffEditDialog, {props: {journal: j}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const ok = (j = writeoffJournal('9')) => ({journal: j, violations: []})
const save = async (w: VueWrapper) => {
  await w.find('footer button[type=submit]').trigger('click')
  await flushPromises()
}
const lineRow = (w: VueWrapper, i = 0) => w.findAll('[data-test=line]')[i]!
const cell = (w: VueWrapper, name: string, i = 0) => lineRow(w, i).find(`[data-test=${name}]`)
const amountOf = (w: VueWrapper) => (cell(w, 'amount').element as HTMLInputElement).value
const stocksCall = () => vi.mocked(itemStockService.listItemStocks).mock.calls.map((c) => c[0])

describe('InventWriteoffEditDialog', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
    vi.mocked(itemService.listItems).mockResolvedValue({items: [...itemList, service]})
    vi.mocked(itemStockService.listItemStocks).mockImplementation(async (req) => ({item_stocks: req.item_id === '0' || req.item_id === '5' ? [stockRow('2')] : []}))
    vi.mocked(inventService.listInventOperations).mockResolvedValue({operations: [{id: 'income', label: 'Receipt'}, {id: 'writeoff', label: 'Writeoff'}]})
    vi.mocked(inventService.resolveInventDefaults).mockResolvedValue({pair_account: undefined, pair_currency: undefined, items: []})
    await useShell().refreshSettings()
  })

  it('has its own titles and header labels', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('New item writeoff journal')
    expect(w.text()).toContain('Source location')
    expect(w.text()).toContain('Writeoff account (debited)')
    expect(w.findAll('[data-test=line]')).toHaveLength(1)
    w.unmount()
    setLanguage('ru_RU')
    const ru = await mountDialog()
    expect(ru.find('.dialog-title-text').text()).toBe('Новый журнал списания номенклатур')
    const edit = await mountDialog(writeoffJournal('4'))
    expect(edit.find('.dialog-title-text').text()).toBe('Журнал списания номенклатур')
    const view = await mountDialog(writeoffJournal('5', {posted: true, ledger_batch_id: '3'}))
    expect(view.find('.dialog-title-text').text()).toBe('Журнал списания номенклатур (разнесен)')
  })

  it('asks for the writeoff defaults of the counterparty and of the item, passing the location', async () => {
    vi.mocked(inventService.resolveInventDefaults).mockImplementation(async (req) => req.item_ids.length > 0
      ? {pair_account: undefined, pair_currency: undefined, items: [{item_id: '5', account: {id: '2', full_code: '10~01', name: 'Cash'}, currency: usd}]}
      : {pair_account: {id: '4', full_code: '20', name: 'Bank'}, pair_currency: usd, items: []})
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '1')
    await choose(w.find('[data-test=counterparty]'), '1')
    await flushPromises()
    expect(inventService.resolveInventDefaults).toHaveBeenCalledWith({counterparty_id: '1', item_ids: [], operation_id: 'writeoff', location_id: '1'})
    expect(pickerLabel(w.find('[data-test=pair-account]'))).toBe('20')
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await flushPromises()
    expect(inventService.resolveInventDefaults).toHaveBeenLastCalledWith({counterparty_id: '1', item_ids: ['5'], operation_id: 'writeoff', location_id: '1'})
    expect(pickerLabel(cell(w, 'line-account'))).toBe('10:01')
  })

  it('offers the stocks of the location and the whole catalog without services as item sources', async () => {
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '1')
    const field = cell(w, 'item')
    await openPicker(field)
    await flushPromises()
    expect(stocksCall().at(-1)).toMatchObject({location_id: '1', account_id: '0', item_id: '0', hide_zero: true})
    expect(document.body.querySelector('[data-test=picker-source-stocks]')!.textContent).toBe('In stock')
    expect(document.body.querySelector('[data-test=picker-source-catalog]')!.textContent).toBe('Catalog')
    expect(pickerValues()).toEqual(['', '5'])
    ;(document.body.querySelector('[data-test=picker-source-catalog]') as HTMLElement).click()
    await flushPromises()
    expect(pickerValues()).toEqual(['', '8', '5', '6', '7'])
    expect(pickerValues()).not.toContain('9')
  })

  it('narrows the item stocks by the chosen line account', async () => {
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '1')
    await chooseFrom(cell(w, 'line-account'), 'catalog', '4')
    await openPicker(cell(w, 'item'))
    await flushPromises()
    expect(stocksCall().at(-1)).toMatchObject({location_id: '1', account_id: '4'})
  })

  it('the stock account (N/O) disables the line accounts, narrows the item stocks and is sent as from_account_id', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '1')
    await choose(w.find('[data-test=pair-account]'), '4')
    await chooseFrom(cell(w, 'line-account'), 'catalog', '2')
    await choose(w.find('[data-test=stock-account]'), '4')
    expect(cell(w, 'line-account').attributes('disabled')).toBeDefined()
    expect(pickerLabel(cell(w, 'line-account'))).toBe('20')
    await openPicker(cell(w, 'item'))
    await flushPromises()
    expect(stocksCall().at(-1)).toMatchObject({location_id: '1', account_id: '4'})
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await cell(w, 'qty').setValue('0,5')
    await cell(w, 'amount').setValue('1')
    await save(w)
    expect(inventService.createInventJournal).toHaveBeenCalledWith(expect.objectContaining({
      operation_id: 'writeoff', from_location_id: '1', to_location_id: '0', to_account_id: '4', from_account_id: '4', lines: [expect.objectContaining({item_id: '5', account_id: '2'})],
    }))
    await choose(w.find('[data-test=stock-account]'), '')
    expect(cell(w, 'line-account').attributes('disabled')).toBeUndefined()
    expect(pickerLabel(cell(w, 'line-account'))).toBe('10:01')
  })

  it('opens an existing writeoff with the stock account from from_account', async () => {
    const w = await mountDialog(writeoffJournal('4', {from_account: {id: '4', full_code: '20', name: 'Bank'}, from_currency: usd}))
    expect(pickerLabel(w.find('[data-test=stock-account]'))).toBe('20')
    expect(pickerLabel(w.find('[data-test=pair-account]'))).toBe('20')
    expect(pickerLabel(w.find('[data-test=location]'))).toBe('W1')
    expect(cell(w, 'line-account').attributes('disabled')).toBeDefined()
  })

  it('maps the writeoff violations by the field names of the operation', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue({journal: undefined, violations: [
      violation('from_location_id', 'error.invent_location_required'),
      violation('to_account_id', 'error.invent_header_account_required'),
      violation('from_account_id', 'error.invent_account_invalid'),
      violation('to_location_id', 'error.invent_field_unused'),
    ]})
    const w = await mountDialog()
    await save(w)
    expect(w.text()).toContain('Select a location.')
    expect(w.text()).toContain('Select the account.')
    expect(w.text()).toContain('A virtual or trading account cannot be used in an inventory journal.')
    expect(w.find('[data-test=general-errors]').text()).toBe('This field is not used by the operation and must be empty.')
  })

  it('picking an item from the stocks takes its account and proposes the amount by the quantity', async () => {
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '1')
    await openPicker(cell(w, 'item'))
    await flushPromises()
    await chooseFrom(cell(w, 'item'), 'stocks', '5')
    await flushPromises()
    expect(pickerLabel(cell(w, 'line-account'))).toBe('10:01')
    expect(cell(w, 'line-currency').text()).toBe('$')
    // 10,50 USD за 2,5 л: 1 л -> 4,20; весь остаток -> 10,50
    await cell(w, 'qty').setValue('1')
    await flushPromises()
    expect(amountOf(w)).toBe('4,20')
    await cell(w, 'qty').setValue('2,5')
    await flushPromises()
    expect(amountOf(w)).toBe('10,50')
    expect(cell(w, 'amount').attributes('readonly')).toBeUndefined()
  })

  it('does not overwrite an amount entered by the user; an emptied amount is proposed again', async () => {
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '1')
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await flushPromises()
    await chooseFrom(cell(w, 'line-account'), 'catalog', '2')
    await cell(w, 'qty').setValue('1')
    await flushPromises()
    expect(amountOf(w)).toBe('4,20')
    await cell(w, 'amount').setValue('3')
    await cell(w, 'qty').setValue('2')
    await flushPromises()
    expect(amountOf(w)).toBe('3')
    await cell(w, 'amount').setValue('')
    await cell(w, 'qty').setValue('2')
    await flushPromises()
    expect(amountOf(w)).toBe('8,40')
  })

  it('offers the stocks of the item as account sources and re-proposes the amount for the chosen account', async () => {
    vi.mocked(itemStockService.listItemStocks).mockImplementation(async (req) => ({
      item_stocks: req.item_id === '5' || req.item_id === '0' ? [stockRow('2'), stockRow('4', '1000', '1000')] : [],
    }))
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '1')
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await cell(w, 'qty').setValue('1')
    await openPicker(cell(w, 'line-account'))
    await flushPromises()
    expect(stocksCall().at(-1)).toMatchObject({location_id: '1', item_id: '5'})
    expect(pickerValues()).toEqual(['', '2', '4'])
    await chooseFrom(cell(w, 'line-account'), 'stocks', '4')
    await flushPromises()
    // на счете 20 лежит 1 л на 10,00: весь остаток
    expect(amountOf(w)).toBe('10,00')
  })

  it('opens the accounts catalog with "..." for the header and line accounts', async () => {
    const dialogs = useDialogs()
    const w = await mountDialog()
    await pressBrowse(w.find('[data-test=pair-account]'))
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['accounts'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '4')
    await flushPromises()
    expect(pickerLabel(w.find('[data-test=pair-account]'))).toBe('20')
    await pressBrowse(cell(w, 'line-account'))
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '2')
    await flushPromises()
    expect(pickerLabel(cell(w, 'line-account'))).toBe('10:01')
  })

  it('creates a writeoff journal with a zero line amount allowed and the minimal units', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '1')
    await choose(w.find('[data-test=pair-account]'), '4')
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await chooseFrom(cell(w, 'line-account'), 'catalog', '2')
    await cell(w, 'qty').setValue('0,5')
    await cell(w, 'amount').setValue('0')
    await save(w)
    expect(inventService.createInventJournal).toHaveBeenCalledWith(expect.objectContaining({
      operation_id: 'writeoff', from_location_id: '1', to_location_id: '0', to_account_id: '4', from_account_id: '0', amount_sum: '0', lines: [{item_id: '5', qty: '500', amount: '0', account_id: '2'}],
    }))
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('shows the amount sum read-only when the currencies are equal and editable when they differ', async () => {
    const w = await mountDialog()
    await choose(w.find('[data-test=pair-account]'), '4')
    await chooseFrom(cell(w, 'line-account'), 'catalog', '2')
    await cell(w, 'amount').setValue('10,5')
    expect(w.find('[data-test=amount-sum]').attributes('readonly')).toBeDefined()
    await choose(w.find('[data-test=pair-account]'), '3')
    expect(w.find('[data-test=amount-sum]').attributes('readonly')).toBeUndefined()
  })

  it('maps the writeoff violations to the fields and keeps the dialog open on posting failures', async () => {
    vi.mocked(inventService.updateInventJournal).mockResolvedValue(ok(writeoffJournal('9')))
    vi.mocked(inventService.postInventJournal).mockResolvedValue({journal: undefined, violations: [
      violation('lines[0].qty', 'error.stock_insufficient', {}),
      violation('lines', 'error.invent_amount_invalid'),
    ]})
    const w = await mountDialog(writeoffJournal('9'))
    await w.find('[data-test=save-and-post]').trigger('click')
    await flushPromises()
    expect(w.emitted('close')).toBeUndefined()
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.find('[data-test=general-errors]').text()).toBe('The amount must not be negative.')
  })

  it('opens a posted writeoff journal read-only and unposts it', async () => {
    const w = await mountDialog(writeoffJournal('5', {posted: true, ledger_batch_id: '3'}))
    expect(w.find('[data-test=view-notice]').exists()).toBe(true)
    expect(w.find('[data-test=add-line]').exists()).toBe(false)
    vi.mocked(inventService.unpostInventJournal).mockResolvedValue(ok(writeoffJournal('5')))
    await w.find('[data-test=unpost]').trigger('click')
    await flushPromises()
    expect(inventService.unpostInventJournal).toHaveBeenCalledWith({id: '5'})
    expect(w.find('[data-test=add-line]').exists()).toBe(true)
  })

  it('keeps the stored amount of an existing line when its quantity is edited', async () => {
    const w = await mountDialog(writeoffJournal('4'))
    await cell(w, 'qty').setValue('1')
    await flushPromises()
    expect(amountOf(w)).toBe('10,50')
  })
})
