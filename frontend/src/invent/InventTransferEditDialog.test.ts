import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import type {Item} from '@/api/gen/item'
import {accountService, analyticService, databaseService, exchangeRateService, inventService, itemService, itemStockService, locationService} from '@/api/rpc'
import {choose, chooseFrom, openPicker, pickerLabel, pickerValues, pressBrowse} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import InventTransferEditDialog from './InventTransferEditDialog.vue'
import {analyticSets, exchangeAccounts, itemList, locationList, settings, stockRow, transferJournal, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  analyticService: {listAnalyticSets: vi.fn().mockResolvedValue({sets: []})},
  locationService: {listLocations: vi.fn()},
  itemService: {listItems: vi.fn()},
  itemStockService: {listItemStocks: vi.fn()},
  exchangeRateService: {resolveRate: vi.fn()},
  inventService: {
    listInventOperations: vi.fn(), createInventJournal: vi.fn(), updateInventJournal: vi.fn(),
    postInventJournal: vi.fn(), unpostInventJournal: vi.fn(),
  },
}))

const service: Item = {...itemList[1]!, id: '9', name: 'Delivery', type: {id: 'service', label: 'Service'}}
const mounted: VueWrapper[] = []
const mountDialog = async (j?: ReturnType<typeof transferJournal>) => {
  const w = mount(InventTransferEditDialog, {props: {journal: j}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const ok = (j = transferJournal('9')) => ({journal: j, violations: []})
const save = async (w: VueWrapper) => {
  await w.find('footer button[type=submit]').trigger('click')
  await flushPromises()
}
const lineRow = (w: VueWrapper, i = 0) => w.findAll('[data-test=line]')[i]!
const cell = (w: VueWrapper, name: string, i = 0) => lineRow(w, i).find(`[data-test=${name}]`)
const field = (w: VueWrapper, name: string) => w.find(`[data-test=${name}]`)
const amountOf = (w: VueWrapper) => (cell(w, 'amount').element as HTMLInputElement).value
const stocksCall = () => vi.mocked(itemStockService.listItemStocks).mock.calls.map((c) => c[0])

describe('InventTransferEditDialog', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(analyticService.listAnalyticSets).mockResolvedValue({sets: analyticSets})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
    vi.mocked(itemService.listItems).mockResolvedValue({items: [...itemList, service]})
    vi.mocked(itemStockService.listItemStocks).mockImplementation(async (req) => ({item_stocks: req.item_id === '0' || req.item_id === '5' ? [stockRow('2')] : []}))
    vi.mocked(inventService.listInventOperations).mockResolvedValue({operations: [{id: 'income', label: 'Receipt'}, {id: 'transfer', label: 'Transfer'}]})
    vi.mocked(exchangeRateService.resolveRate).mockResolvedValue({found: true, from_amount: '1', to_amount: '130'})
    await useShell().refreshSettings()
  })

  it('has its own titles and header labels without an analytic set', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('New item transfer journal')
    for (const label of ['Source location', 'Destination location', 'Currency', 'Amount']) {
      expect(w.text()).toContain(label)
    }
    expect(field(w, 'analyticSet').exists()).toBe(false)
    expect(field(w, 'from-account').exists()).toBe(false)
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Item', 'Quantity', 'Unit', 'Amount', ''])
    w.unmount()
    setLanguage('ru_RU')
    const ru = await mountDialog()
    expect(ru.find('.dialog-title-text').text()).toBe('Новый журнал перемещения номенклатур')
    for (const label of ['Склад-источник', 'Склад-получатель', 'Валюта']) expect(ru.text()).toContain(label)
    const edit = await mountDialog(transferJournal('4'))
    expect(edit.find('.dialog-title-text').text()).toBe('Журнал перемещения номенклатур')
    const view = await mountDialog(transferJournal('5', {posted: true, ledger_batch_id: '3'}))
    expect(view.find('.dialog-title-text').text()).toBe('Журнал перемещения номенклатур (разнесен)')
  })

  it('opens an existing transfer with the source and the destination', async () => {
    const w = await mountDialog(transferJournal('4'))
    expect(pickerLabel(field(w, 'from-location'))).toBe('W1')
    expect(pickerLabel(field(w, 'to-location'))).toBe('W2')
    expect((field(w, 'amount-sum').element as HTMLInputElement).value).toBe('10,50')
    expect((field(w, 'currency').element as HTMLInputElement).value).toBe('USD US Dollar')
    expect((field(w, 'second-sum').element as HTMLInputElement).value).toBe('136500')
    expect(exchangeRateService.resolveRate).not.toHaveBeenCalled()
    expect(w.find('[data-test=same-notice]').exists()).toBe(false)
  })

  it('offers the stocks at the source location and the catalog without services', async () => {
    const w = await mountDialog()
    await choose(field(w, 'from-location'), '1')
    await openPicker(cell(w, 'item'))
    await flushPromises()
    expect(stocksCall().at(-1)).toMatchObject({location_id: '1', account_id: '0', item_id: '0', hide_zero: true})
    expect(pickerValues()).toEqual(['', '5'])
    ;(document.body.querySelector('[data-test=picker-source-catalog]') as HTMLElement).click()
    await flushPromises()
    expect(pickerValues()).toEqual(['', '8', '5', '6', '7'])
    expect(pickerValues()).not.toContain('9')
  })

  it('picking an item from the stocks proposes the amount by the quantity', async () => {
    const w = await mountDialog()
    await choose(field(w, 'from-location'), '1')
    await openPicker(cell(w, 'item'))
    await flushPromises()
    expect(stocksCall().at(-1)).toMatchObject({location_id: '1', account_id: '0'})
    await chooseFrom(cell(w, 'item'), 'stocks', '5')
    await flushPromises()
    // 10,50 USD за 2,5 л: 1 л -> 4,20; весь остаток -> 10,50
    await cell(w, 'qty').setValue('1')
    await flushPromises()
    expect(amountOf(w)).toBe('4,20')
    await cell(w, 'qty').setValue('2,5')
    await flushPromises()
    expect(amountOf(w)).toBe('10,50')
  })

  it('shows the amount of a FIFO item read-only', async () => {
    vi.mocked(itemService.listItems).mockResolvedValue({items: [{...itemList[0]!, cost_method_effective_id: 'fifo'}, ...itemList.slice(1), service]})
    const w = await mountDialog()
    await choose(field(w, 'from-location'), '1')
    await chooseFrom(cell(w, 'item'), 'stocks', '5')
    await cell(w, 'qty').setValue('1')
    await flushPromises()
    expect(cell(w, 'amount').exists()).toBe(false)
    expect(cell(w, 'amount-computed').attributes('title')).toBe('FIFO amount is calculated by the program when posting')
    expect(cell(w, 'amount-computed').text()).toBe('')
  })

  it('does not overwrite an amount entered by the user; an emptied amount is proposed again', async () => {
    const w = await mountDialog()
    await choose(field(w, 'from-location'), '1')
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await flushPromises()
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

  it('creates a transfer without accounts and analytic set; one currency - the second amount is the lines sum', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(field(w, 'from-location'), '1')
    await choose(field(w, 'to-location'), '1')
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await cell(w, 'qty').setValue('0,5')
    await flushPromises()
    await cell(w, 'amount').setValue('1,5')
    expect(field(w, 'second-sum').exists()).toBe(false)
    await save(w)
    expect(inventService.createInventJournal).toHaveBeenCalledWith(expect.objectContaining({
      operation_id: 'transfer', analytic_set_id: '0', from_location_id: '1', to_location_id: '1', from_account_id: '0', to_account_id: '0', currency_id: '', amount_sum: '150',
      lines: [{item_id: '5', qty: '500', amount: '150', analytic_set_id: '0'}],
    }))
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('edits the amount in the destination currency when the currencies differ', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(field(w, 'from-location'), '1') // USD
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await cell(w, 'qty').setValue('1')
    await flushPromises()
    await cell(w, 'amount').setValue('2')
    await choose(field(w, 'to-location'), '2') // UZS
    await flushPromises()
    expect(field(w, 'second-sum').element.closest('.field')!.querySelector('label')!.textContent).toBe('Amount in UZS')
    expect((field(w, 'second-sum').element as HTMLInputElement).value).toBe('26000')
    await field(w, 'second-sum').setValue('25000')
    await save(w)
    expect(inventService.createInventJournal).toHaveBeenCalledWith(expect.objectContaining({to_location_id: '2', amount_sum: '25000', lines: [expect.objectContaining({amount: '200'})]}))
  })

  it('warns, without blocking the save, when the source and the destination are the same', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(field(w, 'from-location'), '1')
    expect(w.find('[data-test=same-notice]').exists()).toBe(false)
    await choose(field(w, 'to-location'), '1')
    expect(w.find('[data-test=same-notice]').text()).toBe('The source and the destination are the same location: this transfer changes nothing.')
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await cell(w, 'qty').setValue('1')
    await save(w)
    expect(inventService.createInventJournal).toHaveBeenCalledOnce()
    expect(w.emitted('saved')).toHaveLength(1)
  })

  it('maps the header violations to the source and destination fields and the line violations to the cells', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue({journal: undefined, violations: [
      violation('from_location_id', 'error.invent_location_required'),
      violation('to_location_id', 'error.invent_location_unknown', {id: '7'}),
      violation('amount_sum', 'error.invent_amount_sum_required'),
      violation('lines[0].qty', 'error.invent_qty_invalid'),
      violation('lines[0].amount', 'error.invent_amount_invalid'),
      violation('lines', 'error.invent_lines_required'),
    ]})
    const w = await mountDialog()
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await cell(w, 'qty').setValue('1')
    await save(w)
    const near = (name: string) => field(w, name).element.closest('.field, label, div')!.parentElement!.textContent ?? ''
    expect(near('from-location')).toContain('Select a location.')
    expect(near('to-location')).toContain('Unknown location: 7.')
    expect(w.text()).toContain('Enter the amount')
    expect(w.text()).toContain('The quantity must be greater than zero.')
    expect(w.text()).toContain('The amount must not be negative.')
    expect(w.find('[data-test=general-errors]').text()).toBe('Add at least one line.')
  })

  it('maps the posting violations carrying invent_field and keeps the dialog open', async () => {
    vi.mocked(inventService.updateInventJournal).mockResolvedValue(ok(transferJournal('9')))
    vi.mocked(inventService.postInventJournal).mockResolvedValue({journal: undefined, violations: [
      {field: 'lines[0].qty', key: 'error.location_account_required', params: {invent_field: 'to_location_id', location: 'W2'}, message: 'x'},
    ]})
    const w = await mountDialog(transferJournal('9'))
    await w.find('[data-test=save-and-post]').trigger('click')
    await flushPromises()
    expect(w.emitted('close')).toBeUndefined()
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(field(w, 'to-location').element.closest('.field')!.textContent).toContain('Location W2 has no stock account.')
    expect(w.find('[data-test=general-errors]').exists()).toBe(false)
  })

  it('opens the locations catalog with "..."', async () => {
    const dialogs = useDialogs()
    const w = await mountDialog()
    await pressBrowse(field(w, 'from-location'))
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['locations'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '1')
    await flushPromises()
    expect(pickerLabel(field(w, 'from-location'))).toBe('W1')
    await pressBrowse(field(w, 'to-location'))
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '2')
    await flushPromises()
    expect(pickerLabel(field(w, 'to-location'))).toBe('W2')
  })

  it('opens a posted transfer read-only and unposts it', async () => {
    const w = await mountDialog(transferJournal('5', {posted: true, ledger_batch_id: '3'}))
    expect(w.find('[data-test=view-notice]').exists()).toBe(true)
    expect(field(w, 'to-location').text()).toBe('W2 Shop')
    expect(w.find('[data-test=add-line]').exists()).toBe(false)
    vi.mocked(inventService.unpostInventJournal).mockResolvedValue(ok(transferJournal('5')))
    await field(w, 'unpost').trigger('click')
    await flushPromises()
    expect(inventService.unpostInventJournal).toHaveBeenCalledWith({id: '5'})
    expect(w.find('[data-test=add-line]').exists()).toBe(true)
  })

  it('keeps the stored amount of an existing line when its quantity is edited', async () => {
    const w = await mountDialog(transferJournal('4'))
    await cell(w, 'qty').setValue('1')
    await flushPromises()
    expect(amountOf(w)).toBe('10,50')
  })
})
