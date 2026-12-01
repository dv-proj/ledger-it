import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import type {Item} from '@/api/gen/item'
import {accountService, analyticService, databaseService, exchangeRateService, inventService, itemService, itemStockService, locationService} from '@/api/rpc'
import {choose, chooseFrom, openPicker, pickerLabel, pickerValues, pressBrowse} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import InventWriteoffEditDialog from './InventWriteoffEditDialog.vue'
import {analyticSets, exchangeAccounts, inventLine, itemList, locationList, settings, stockRow, uzs, violation, writeoffJournal} from './testData'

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
    vi.mocked(analyticService.listAnalyticSets).mockResolvedValue({sets: analyticSets})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
    vi.mocked(itemService.listItems).mockResolvedValue({items: [...itemList, service]})
    vi.mocked(itemStockService.listItemStocks).mockImplementation(async (req) => ({item_stocks: req.item_id === '0' || req.item_id === '5' ? [stockRow('2')] : []}))
    vi.mocked(inventService.listInventOperations).mockResolvedValue({operations: [{id: 'income', label: 'Receipt'}, {id: 'writeoff', label: 'Writeoff'}]})
    vi.mocked(exchangeRateService.resolveRate).mockResolvedValue({found: true, from_amount: '1', to_amount: '130'})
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

  it('does not fill the pair account from the analytic set', async () => {
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '1')
    await choose(w.find('[data-test=analyticSet]'), '1')
    await flushPromises()
    expect(pickerLabel(w.find('[data-test=pair-account]'))).toBe('— not set —')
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

  it('shows the journal currency of the location read-only and the location account as a hint', async () => {
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '2') // W2 - UZS
    expect((w.find('[data-test=currency]').element as HTMLInputElement).value).toBe('UZS Som')
    expect(w.find('[data-test=currency]').attributes('readonly')).toBeDefined()
    expect(w.find('[data-test=location]').element.closest('.field')!.querySelector('.hint')!.textContent).toBe('Account: 10:02 Som')
    expect(w.find('[data-test=stock-account]').exists()).toBe(false)
    expect(cell(w, 'line-account').exists()).toBe(false)
  })

  it('maps the writeoff violations by the field names of the operation', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue({journal: undefined, violations: [
      violation('from_location_id', 'error.invent_location_required'),
      violation('to_account_id', 'error.invent_header_account_required'),
      violation('to_location_id', 'error.invent_field_unused'),
    ]})
    const w = await mountDialog()
    await save(w)
    expect(w.text()).toContain('Select a location.')
    expect(w.text()).toContain('Select the account.')
    expect(w.find('[data-test=general-errors]').text()).toBe('This field is not used by the operation and must be empty.')
  })

  it('picking an item from the stocks proposes the amount by the quantity', async () => {
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '1')
    await openPicker(cell(w, 'item'))
    await flushPromises()
    await chooseFrom(cell(w, 'item'), 'stocks', '5')
    await flushPromises()
    // 10,50 USD за 2,5 л: 1 л -> 4,20; весь остаток -> 10,50
    await cell(w, 'qty').setValue('1')
    await flushPromises()
    expect(amountOf(w)).toBe('4,20')
    await cell(w, 'qty').setValue('2,5')
    await flushPromises()
    expect(amountOf(w)).toBe('10,50')
    expect(cell(w, 'amount').attributes('readonly')).toBeUndefined()
  })

  it('shows the amount of a FIFO item read-only: not entered before posting, computed after', async () => {
    vi.mocked(itemService.listItems).mockResolvedValue({items: [{...itemList[0]!, cost_method_effective_id: 'fifo'}, ...itemList.slice(1), service]})
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '1')
    await choose(w.find('[data-test=pair-account]'), '4')
    await chooseFrom(cell(w, 'item'), 'stocks', '5')
    await cell(w, 'qty').setValue('1')
    await flushPromises()
    // сумма не предлагается и не вводится: вычисляется при разноске
    expect(cell(w, 'amount').exists()).toBe(false)
    expect(cell(w, 'amount-computed').attributes('title')).toBe('FIFO amount is calculated by the program when posting')
    expect(cell(w, 'amount-computed').text()).not.toContain('4,20')
    // у номенклатуры со средней оценкой сумма вводится
    await chooseFrom(cell(w, 'item', 1), 'catalog', '6')
    expect(cell(w, 'amount', 1).exists()).toBe(true)
    await save(w)
    expect(vi.mocked(inventService.createInventJournal).mock.calls[0]![0].lines[0]).toEqual({item_id: '5', qty: '1000', amount: '0', analytic_set_id: '0'})
    const view = await mountDialog(writeoffJournal('5', {posted: true, ledger_batch_id: '3', lines: [inventLine('1', {amount: '420'})]}))
    expect(lineRow(view).text()).toContain('4,20')
  })

  it('does not overwrite an amount entered by the user; an emptied amount is proposed again', async () => {
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '1')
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

  it('opens the accounts catalog with "..." for the pair account', async () => {
    const dialogs = useDialogs()
    const w = await mountDialog()
    await pressBrowse(w.find('[data-test=pair-account]'))
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['accounts'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '4')
    await flushPromises()
    expect(pickerLabel(w.find('[data-test=pair-account]'))).toBe('20')
  })

  it('creates a writeoff journal with a zero line amount allowed and the minimal units', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '1')
    await choose(w.find('[data-test=pair-account]'), '4')
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await cell(w, 'qty').setValue('0,5')
    await flushPromises()
    await cell(w, 'amount').setValue('0')
    expect(cell(w, 'cell-mark').text()).toBe('$')
    await choose(cell(w, 'line-analytic-set'), '2')
    await save(w)
    expect(inventService.createInventJournal).toHaveBeenCalledWith(expect.objectContaining({
      operation_id: 'writeoff', from_location_id: '1', to_location_id: '0', to_account_id: '4', from_account_id: '0', currency_id: '', amount_sum: '0', lines: [{item_id: '5', qty: '500', amount: '0', analytic_set_id: '2'}],
    }))
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('shows the amount in the pair account currency only when it differs from the location currency', async () => {
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '1') // USD
    await choose(w.find('[data-test=pair-account]'), '4') // USD
    await cell(w, 'amount').setValue('10,5')
    await flushPromises()
    expect(w.find('[data-test=amount-sum]').attributes('readonly')).toBeDefined()
    expect(w.find('[data-test=second-sum]').exists()).toBe(false)
    await choose(w.find('[data-test=pair-account]'), '3') // UZS
    await flushPromises()
    expect((w.find('[data-test=second-sum]').element as HTMLInputElement).value).toBe('136500')
  })

  it('opens a saved writeoff in another currency with its amounts', async () => {
    const w = await mountDialog(writeoffJournal('4', {to_account: {id: '3', full_code: '10~02', name: 'Som'}, to_currency: uzs, amount_currency: uzs, amount_sum: '140000'}))
    expect((w.find('[data-test=second-sum]').element as HTMLInputElement).value).toBe('140000')
    expect(exchangeRateService.resolveRate).not.toHaveBeenCalled()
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
    const w = await mountDialog(writeoffJournal('5', {posted: true, ledger_batch_id: '3', lines: [inventLine('1', {analytic_set: {id: '3', code: 'B', name: 'Beta'}})]}))
    expect(w.find('[data-test=view-notice]').exists()).toBe(true)
    expect(cell(w, 'line-analytic-set').text()).toBe('B Beta')
    expect(cell(w, 'cell-mark').text()).toBe('$')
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
