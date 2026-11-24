import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import type {Item} from '@/api/gen/item'
import {accountService, counterpartyService, databaseService, inventService, itemService, itemStockService, locationService} from '@/api/rpc'
import {choose, chooseFrom, openPicker, pickerLabel, pickerValues, pressBrowse} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import InventTransferEditDialog from './InventTransferEditDialog.vue'
import {counterparties, exchangeAccounts, itemList, locationList, settings, stockRow, transferJournal, violation} from './testData'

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
    vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
    vi.mocked(itemService.listItems).mockResolvedValue({items: [...itemList, service]})
    vi.mocked(itemStockService.listItemStocks).mockImplementation(async (req) => ({item_stocks: req.item_id === '0' || req.item_id === '5' ? [stockRow('2')] : []}))
    vi.mocked(inventService.listInventOperations).mockResolvedValue({operations: [{id: 'income', label: 'Receipt'}, {id: 'transfer', label: 'Transfer'}]})
    await useShell().refreshSettings()
  })

  it('has its own titles and header labels without a counterparty', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('New item transfer journal')
    for (const label of ['Source location', 'Source account', 'Destination location', 'Destination account', 'Total amount (in the destination currency)']) {
      expect(w.text()).toContain(label)
    }
    expect(field(w, 'counterparty').exists()).toBe(false)
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Item', 'Quantity', 'Unit', 'Amount', 'Currency', ''])
    w.unmount()
    setLanguage('ru_RU')
    const ru = await mountDialog()
    expect(ru.find('.dialog-title-text').text()).toBe('Новый журнал перемещения номенклатур')
    for (const label of ['Склад-источник', 'Счет-источник', 'Склад-получатель', 'Счет-получатель', 'Общая сумма (в валюте получателя)']) expect(ru.text()).toContain(label)
    const edit = await mountDialog(transferJournal('4'))
    expect(edit.find('.dialog-title-text').text()).toBe('Журнал перемещения номенклатур')
    const view = await mountDialog(transferJournal('5', {posted: true, ledger_batch_id: '3'}))
    expect(view.find('.dialog-title-text').text()).toBe('Журнал перемещения номенклатур (разнесен)')
  })

  it('opens an existing transfer with the source and the destination', async () => {
    const w = await mountDialog(transferJournal('4'))
    expect(pickerLabel(field(w, 'from-location'))).toBe('W1')
    expect(pickerLabel(field(w, 'from-account'))).toBe('10:01')
    expect(pickerLabel(field(w, 'to-location'))).toBe('W2')
    expect(pickerLabel(field(w, 'to-account'))).toBe('20')
    expect((field(w, 'amount-sum').element as HTMLInputElement).value).toBe('10,50')
    expect(cell(w, 'line-currency').text()).toBe('$')
    expect(w.find('[data-test=same-notice]').exists()).toBe(false)
  })

  it('offers the stocks at the source location and account and the catalog without services', async () => {
    const w = await mountDialog()
    await choose(field(w, 'from-location'), '1')
    await choose(field(w, 'from-account'), '2')
    await openPicker(cell(w, 'item'))
    await flushPromises()
    expect(stocksCall().at(-1)).toMatchObject({location_id: '1', account_id: '2', item_id: '0', hide_zero: true})
    expect(pickerValues()).toEqual(['', '5'])
    ;(document.body.querySelector('[data-test=picker-source-catalog]') as HTMLElement).click()
    await flushPromises()
    expect(pickerValues()).toEqual(['', '8', '5', '6', '7'])
    expect(pickerValues()).not.toContain('9')
  })

  it('picking an item from the stocks takes the source account and proposes the amount by the quantity', async () => {
    const w = await mountDialog()
    await choose(field(w, 'from-location'), '1')
    await openPicker(cell(w, 'item'))
    await flushPromises()
    expect(stocksCall().at(-1)).toMatchObject({location_id: '1', account_id: '0'})
    await chooseFrom(cell(w, 'item'), 'stocks', '5')
    await flushPromises()
    expect(pickerLabel(field(w, 'from-account'))).toBe('10:01')
    expect(cell(w, 'line-currency').text()).toBe('$')
    expect(cell(w, 'unit').exists()).toBe(false)
    // 10,50 USD за 2,5 л: 1 л -> 4,20; весь остаток -> 10,50
    await cell(w, 'qty').setValue('1')
    await flushPromises()
    expect(amountOf(w)).toBe('4,20')
    await cell(w, 'qty').setValue('2,5')
    await flushPromises()
    expect(amountOf(w)).toBe('10,50')
  })

  it('does not overwrite an amount entered by the user; an emptied amount is proposed again', async () => {
    const w = await mountDialog()
    await choose(field(w, 'from-location'), '1')
    await choose(field(w, 'from-account'), '2')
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

  it('creates a transfer with account_id 0 on the lines, no counterparty and the sum of the lines', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(field(w, 'from-location'), '1')
    await choose(field(w, 'from-account'), '2')
    await choose(field(w, 'to-location'), '2')
    await choose(field(w, 'to-account'), '4')
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await cell(w, 'qty').setValue('0,5')
    await cell(w, 'amount').setValue('1,5')
    expect(field(w, 'amount-sum').attributes('readonly')).toBeDefined()
    await save(w)
    expect(inventService.createInventJournal).toHaveBeenCalledWith(expect.objectContaining({
      operation_id: 'transfer', counterparty_id: '0', from_location_id: '1', to_location_id: '2', from_account_id: '2', to_account_id: '4', amount_sum: '150',
      lines: [{item_id: '5', qty: '500', amount: '150', account_id: '0'}],
    }))
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('allows editing the total in the destination currency when the currencies differ', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(field(w, 'from-location'), '1')
    await choose(field(w, 'from-account'), '2')
    await choose(field(w, 'to-location'), '2')
    await choose(field(w, 'to-account'), '4')
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await cell(w, 'qty').setValue('1')
    await cell(w, 'amount').setValue('2')
    expect(field(w, 'amount-sum').attributes('readonly')).toBeDefined()
    // UZS (denom 1): сумма вводится вручную в валюте получателя
    await choose(field(w, 'to-account'), '3')
    expect(field(w, 'amount-sum').attributes('readonly')).toBeUndefined()
    await field(w, 'amount-sum').setValue('25000')
    await save(w)
    expect(inventService.createInventJournal).toHaveBeenCalledWith(expect.objectContaining({to_account_id: '3', amount_sum: '25000', lines: [expect.objectContaining({amount: '200'})]}))
  })

  it('warns, without blocking the save, when the source and the destination are the same', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(field(w, 'from-location'), '1')
    await choose(field(w, 'from-account'), '2')
    expect(w.find('[data-test=same-notice]').exists()).toBe(false)
    await choose(field(w, 'to-location'), '1')
    await choose(field(w, 'to-account'), '2')
    expect(w.find('[data-test=same-notice]').text()).toBe('The source and the destination are the same (location and account): this transfer changes nothing.')
    await choose(field(w, 'to-account'), '4')
    expect(w.find('[data-test=same-notice]').exists()).toBe(false)
    await choose(field(w, 'to-account'), '2')
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await cell(w, 'qty').setValue('1')
    await save(w)
    expect(inventService.createInventJournal).toHaveBeenCalledOnce()
    expect(w.emitted('saved')).toHaveLength(1)
    await choose(field(w, 'to-location'), '2')
    expect(w.find('[data-test=same-notice]').exists()).toBe(false)
  })

  it('maps the header violations to the source and destination fields and the line violations to the cells', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue({journal: undefined, violations: [
      violation('from_location_id', 'error.invent_location_required'),
      violation('to_location_id', 'error.invent_location_unknown', {id: '7'}),
      violation('from_account_id', 'error.invent_header_account_required'),
      violation('to_account_id', 'error.invent_account_invalid'),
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
    expect(near('from-account')).toContain('Select the account.')
    expect(near('to-account')).toContain('A virtual or trading account cannot be used in an inventory journal.')
    expect(w.text()).toContain('Enter the amount: the account currencies differ.')
    expect(w.text()).toContain('The quantity must be greater than zero.')
    expect(w.text()).toContain('The amount must not be negative.')
    expect(w.find('[data-test=general-errors]').text()).toBe('Add at least one line.')
  })

  it('maps the posting violations carrying invent_field and keeps the dialog open', async () => {
    vi.mocked(inventService.updateInventJournal).mockResolvedValue(ok(transferJournal('9')))
    vi.mocked(inventService.postInventJournal).mockResolvedValue({journal: undefined, violations: [
      {field: 'lines[0].account_id', key: 'error.invent_account_invalid', params: {invent_field: 'to_account_id'}, message: 'x'},
    ]})
    const w = await mountDialog(transferJournal('9'))
    await w.find('[data-test=save-and-post]').trigger('click')
    await flushPromises()
    expect(w.emitted('close')).toBeUndefined()
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.text()).toContain('A virtual or trading account cannot be used in an inventory journal.')
    expect(w.find('[data-test=general-errors]').exists()).toBe(false)
  })

  it('opens the accounts and locations catalogs with "..."', async () => {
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
    await pressBrowse(field(w, 'from-account'))
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '2')
    await flushPromises()
    expect(pickerLabel(field(w, 'from-account'))).toBe('10:01')
    await pressBrowse(field(w, 'to-account'))
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '4')
    await flushPromises()
    expect(pickerLabel(field(w, 'to-account'))).toBe('20')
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
