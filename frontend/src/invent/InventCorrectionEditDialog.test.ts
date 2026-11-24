import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import type {Item} from '@/api/gen/item'
import {accountService, counterpartyService, databaseService, inventService, itemService, itemStockService, locationService} from '@/api/rpc'
import {choose, chooseFrom, openPicker, pickerLabel, pickerValues, pressBrowse} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import InventCorrectionEditDialog from './InventCorrectionEditDialog.vue'
import {correctionJournal, counterparties, exchangeAccounts, itemList, locationList, settings, stockRow, usd, violation} from './testData'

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
const mountDialog = async (j?: ReturnType<typeof correctionJournal>) => {
  const w = mount(InventCorrectionEditDialog, {props: {journal: j}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const ok = (j = correctionJournal('9')) => ({journal: j, violations: []})
const save = async (w: VueWrapper) => {
  await w.find('footer button[type=submit]').trigger('click')
  await flushPromises()
}
const lineRow = (w: VueWrapper, i = 0) => w.findAll('[data-test=line]')[i]!
const cell = (w: VueWrapper, name: string, i = 0) => lineRow(w, i).find(`[data-test=${name}]`)
const field = (w: VueWrapper, name: string) => w.find(`[data-test=${name}]`)
const valueOf = (w: VueWrapper, name: string, i = 0) => (cell(w, name, i).element as HTMLInputElement).value
const near = (w: VueWrapper, name: string) => field(w, name).element.closest('.field, label, div')!.parentElement!.textContent ?? ''

describe('InventCorrectionEditDialog', () => {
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
    vi.mocked(inventService.listInventOperations).mockResolvedValue({operations: [{id: 'income', label: 'Receipt'}, {id: 'correction', label: 'Correction'}]})
    vi.mocked(inventService.resolveInventDefaults).mockResolvedValue({pair_account: undefined, pair_currency: undefined, items: []})
    await useShell().refreshSettings()
  })

  it('has its own titles and header labels', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('New stock correction journal')
    for (const label of ['Counterparty', 'Location', 'Paired entries account (surplus)', 'Paired entries account (shortage)', 'Total change']) expect(w.text()).toContain(label)
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Item', 'Quantity', 'Unit', 'Amount', 'Currency', 'Line account', ''])
    w.unmount()
    setLanguage('ru_RU')
    const ru = await mountDialog()
    expect(ru.find('.dialog-title-text').text()).toBe('Новый журнал корректировки остатков')
    for (const label of ['Счет парных проводок (излишки)', 'Счет парных проводок (недостачи)', 'Сумма изменений']) expect(ru.text()).toContain(label)
    expect((await mountDialog(correctionJournal('4'))).find('.dialog-title-text').text()).toBe('Журнал корректировки остатков')
    expect((await mountDialog(correctionJournal('5', {posted: true, ledger_batch_id: '3'}))).find('.dialog-title-text').text()).toBe('Журнал корректировки остатков (разнесен)')
  })

  it('opens an existing correction with signed quantity and amount and the signed total', async () => {
    const w = await mountDialog(correctionJournal('4'))
    expect(pickerLabel(field(w, 'location'))).toBe('W1')
    expect(pickerLabel(field(w, 'surplus-account'))).toBe('20')
    expect(pickerLabel(field(w, 'deficit-account'))).toBe('— not set —')
    expect(valueOf(w, 'qty')).toBe('-2,500')
    expect(valueOf(w, 'amount')).toBe('-10,50')
    expect((field(w, 'amount-sum').element as HTMLInputElement).value).toBe('-10,50')
    expect(cell(w, 'line-currency').text()).toBe('$')
    expect(pickerLabel(cell(w, 'line-account'))).toBe('10:01')
  })

  it('accepts a leading minus in the quantity and the amount cells and keeps zeros', async () => {
    const w = await mountDialog()
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await cell(w, 'qty').setValue('-1,5x')
    expect(valueOf(w, 'qty')).toBe('-1,5')
    await cell(w, 'amount').setValue('-2,345')
    expect(valueOf(w, 'amount')).toBe('-2,34')
    await cell(w, 'amount').setValue('3')
    expect(valueOf(w, 'amount')).toBe('3')
    await cell(w, 'qty').setValue('0')
    expect(valueOf(w, 'qty')).toBe('0')
  })

  it('offers the stocks of the warehouse and the catalog without services', async () => {
    const w = await mountDialog()
    await choose(field(w, 'location'), '1')
    await openPicker(cell(w, 'item'))
    await flushPromises()
    expect(vi.mocked(itemStockService.listItemStocks).mock.calls.at(-1)![0]).toMatchObject({location_id: '1', item_id: '0', hide_zero: true})
    expect(pickerValues()).toEqual(['', '5'])
    ;(document.body.querySelector('[data-test=picker-source-catalog]') as HTMLElement).click()
    await flushPromises()
    expect(pickerValues()).toEqual(['', '8', '5', '6', '7'])
    expect(pickerValues()).not.toContain('9')
  })

  it('takes the line account from the defaults of the item (as the writeoff does) and has no stock account of the header', async () => {
    vi.mocked(inventService.resolveInventDefaults).mockImplementation(async (req) => req.item_ids.length > 0
      ? {pair_account: undefined, pair_currency: undefined, items: [{item_id: '5', account: {id: '2', full_code: '10~01', name: 'Cash'}, currency: usd}]}
      : {pair_account: {id: '4', full_code: '20', name: 'Bank'}, pair_currency: usd, items: []})
    const w = await mountDialog()
    await choose(field(w, 'location'), '1')
    await choose(field(w, 'counterparty'), '1')
    await flushPromises()
    // парные счета по умолчанию от контрагента не подставляются
    expect(inventService.resolveInventDefaults).not.toHaveBeenCalled()
    expect(pickerLabel(field(w, 'surplus-account'))).toBe('— not set —')
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await flushPromises()
    expect(inventService.resolveInventDefaults).toHaveBeenLastCalledWith({counterparty_id: '1', item_ids: ['5'], operation_id: 'correction', location_id: '1'})
    expect(pickerLabel(cell(w, 'line-account'))).toBe('10:01')
    expect(cell(w, 'line-account').attributes('disabled')).toBeUndefined()
    expect(cell(w, 'line-currency').text()).toBe('$')
  })

  it('proposes a negative amount for a shortage by the stock cost, keeps the entered amount and proposes nothing for a surplus', async () => {
    const w = await mountDialog()
    await choose(field(w, 'location'), '1')
    await chooseFrom(cell(w, 'item'), 'stocks', '5')
    await flushPromises()
    expect(pickerLabel(cell(w, 'line-account'))).toBe('10:01')
    // 10,50 USD за 2,5 л: недостача 1 л -> -4,20; весь остаток -> -10,50; излишек - без предложения
    await cell(w, 'qty').setValue('-1')
    await flushPromises()
    expect(valueOf(w, 'amount')).toBe('-4,20')
    await cell(w, 'qty').setValue('-2,5')
    await flushPromises()
    expect(valueOf(w, 'amount')).toBe('-10,50')
    await cell(w, 'qty').setValue('1')
    await flushPromises()
    expect(valueOf(w, 'amount')).toBe('')
    await cell(w, 'amount').setValue('7')
    await cell(w, 'qty').setValue('-1')
    await flushPromises()
    expect(valueOf(w, 'amount')).toBe('7')
  })

  it('computes the signed total from the lines and makes it editable when the pair currency differs', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(field(w, 'location'), '1')
    await choose(field(w, 'surplus-account'), '4')
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await chooseFrom(cell(w, 'line-account'), 'catalog', '2')
    await cell(w, 'qty').setValue('-1')
    await cell(w, 'amount').setValue('-2,5')
    await w.find('[data-test=add-line]').trigger('click')
    await chooseFrom(cell(w, 'item', 1), 'catalog', '5')
    await chooseFrom(cell(w, 'line-account', 1), 'catalog', '2')
    await cell(w, 'qty', 1).setValue('0,5')
    await cell(w, 'amount', 1).setValue('1')
    expect(field(w, 'amount-sum').attributes('readonly')).toBeDefined()
    expect((field(w, 'amount-sum').element as HTMLInputElement).value).toBe('-1,50')
    await save(w)
    expect(inventService.createInventJournal).toHaveBeenCalledWith(expect.objectContaining({
      operation_id: 'correction', counterparty_id: '0', from_location_id: '1', to_location_id: '0', from_account_id: '4', to_account_id: '0', amount_sum: '-150',
      lines: [{item_id: '5', qty: '-1000', amount: '-250', account_id: '2'}, {item_id: '5', qty: '500', amount: '100', account_id: '2'}],
    }))
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
    // валюта парного счета (UZS, denom 1) отличается от валюты строк (USD): сумма вводится вручную со знаком
    await choose(field(w, 'surplus-account'), '3')
    expect(field(w, 'amount-sum').attributes('readonly')).toBeUndefined()
    await field(w, 'amount-sum').setValue('-19500x')
    expect((field(w, 'amount-sum').element as HTMLInputElement).value).toBe('-19500')
    // журнал уже сохранен: повторное сохранение - изменение
    vi.mocked(inventService.updateInventJournal).mockResolvedValue(ok())
    await save(w)
    expect(vi.mocked(inventService.updateInventJournal).mock.calls[0]![0].journal).toMatchObject({from_account_id: '3', amount_sum: '-19500'})
  })

  it('sends zero in either field or both and a deficit pair account with the counterparty', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(field(w, 'location'), '1')
    await choose(field(w, 'counterparty'), '1')
    await choose(field(w, 'deficit-account'), '4')
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await chooseFrom(cell(w, 'line-account'), 'catalog', '2')
    await cell(w, 'qty').setValue('-1')
    await cell(w, 'amount').setValue('0')
    await w.find('[data-test=add-line]').trigger('click')
    await chooseFrom(cell(w, 'item', 1), 'catalog', '5')
    await chooseFrom(cell(w, 'line-account', 1), 'catalog', '2')
    await cell(w, 'amount', 1).setValue('-3')
    await w.find('[data-test=add-line]').trigger('click')
    await chooseFrom(cell(w, 'item', 2), 'catalog', '5')
    await chooseFrom(cell(w, 'line-account', 2), 'catalog', '2')
    await cell(w, 'qty', 2).setValue('0')
    await save(w)
    expect(inventService.createInventJournal).toHaveBeenCalledWith(expect.objectContaining({
      counterparty_id: '1', from_account_id: '0', to_account_id: '4', amount_sum: '-300',
      lines: [
        {item_id: '5', qty: '-1000', amount: '0', account_id: '2'}, {item_id: '5', qty: '0', amount: '-300', account_id: '2'},
        {item_id: '5', qty: '0', amount: '0', account_id: '2'},
      ],
    }))
  })

  it('warns, without blocking the save, when the pair accounts have different currencies', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(field(w, 'surplus-account'), '4')
    expect(w.find('[data-test=pair-currency-notice]').exists()).toBe(false)
    await choose(field(w, 'deficit-account'), '3')
    expect(w.find('[data-test=pair-currency-notice]').text()).toContain('different currencies')
    await save(w)
    expect(inventService.createInventJournal).toHaveBeenCalledOnce()
    await choose(field(w, 'deficit-account'), '2')
    expect(w.find('[data-test=pair-currency-notice]').exists()).toBe(false)
  })

  it('maps the header violations to the fields and the line violations to the cells', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue({journal: undefined, violations: [
      violation('from_location_id', 'error.invent_location_required'),
      violation('from_account_id', 'error.invent_pair_currency_mismatch', {currencies: 'USD, UZS'}),
      violation('to_account_id', 'error.invent_pair_currency_mismatch', {currencies: 'USD, UZS'}),
      violation('counterparty_id', 'error.invent_counterparty_unknown', {id: '7'}),
      violation('amount_sum', 'error.invent_amount_sum_sign'),
      violation('lines[0].qty', 'error.invent_qty_invalid'),
      violation('lines[0].amount', 'error.invent_line_sign_mismatch'),
      violation('lines[0].account_id', 'error.invent_line_account_required'),
      violation('lines', 'error.invent_lines_required'),
    ]})
    const w = await mountDialog()
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await cell(w, 'qty').setValue('-1')
    await cell(w, 'amount').setValue('2')
    await save(w)
    expect(near(w, 'location')).toContain('Select a location.')
    expect(near(w, 'surplus-account')).toContain('The paired accounts must have the same currency (found: USD, UZS).')
    expect(near(w, 'deficit-account')).toContain('The paired accounts must have the same currency (found: USD, UZS).')
    expect(near(w, 'counterparty')).toContain('Unknown counterparty: 7.')
    expect(w.text()).toContain('The total amount must have the same sign as the net amount of the lines.')
    expect(lineRow(w).text()).toContain('The quantity must be greater than zero.')
    expect(lineRow(w).text()).toContain('The quantity and the amount must not have opposite signs.')
    expect(lineRow(w).text()).toContain('Select the line account.')
    expect(w.find('[data-test=general-errors]').text()).toBe('Add at least one line.')
    // правка поля снимает его нарушение
    await choose(field(w, 'surplus-account'), '4')
    expect(near(w, 'surplus-account')).not.toContain('same currency')
    expect(near(w, 'deficit-account')).toContain('same currency')
  })

  it('shows the location mismatch of the second location at the only location field', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue({journal: undefined, violations: [violation('to_location_id', 'error.invent_location_mismatch')]})
    const w = await mountDialog()
    await save(w)
    expect(near(w, 'location')).toContain('The second location must be empty or equal to the first one.')
    expect(w.find('[data-test=general-errors]').exists()).toBe(false)
    await choose(field(w, 'location'), '1')
    expect(near(w, 'location')).not.toContain('second location')
  })

  it('maps the posting violations carrying invent_field to the header and line fields and keeps the dialog open', async () => {
    vi.mocked(inventService.updateInventJournal).mockResolvedValue(ok(correctionJournal('9')))
    vi.mocked(inventService.postInventJournal).mockResolvedValue({journal: undefined, violations: [
      {field: 'lines[0].account_id', key: 'error.invent_account_invalid', params: {invent_field: 'to_account_id'}, message: 'x'},
      {field: 'lines[0].qty', key: 'error.stock_insufficient', params: {invent_field: 'lines[0].qty'}, message: 'Not enough stock'},
      {field: 'lines', key: 'error.invent_lines_currency_mixed', params: {currencies: 'USD, UZS'}, message: 'x'},
    ]})
    const w = await mountDialog(correctionJournal('9'))
    await w.find('[data-test=save-and-post]').trigger('click')
    await flushPromises()
    expect(w.emitted('close')).toBeUndefined()
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(near(w, 'deficit-account')).toContain('A virtual or trading account cannot be used in an inventory journal.')
    expect(w.find('[data-test=general-errors]').text()).toContain('The line accounts must have one currency (found: USD, UZS).')
  })

  it('opens the catalogs with "..."', async () => {
    const dialogs = useDialogs()
    const w = await mountDialog()
    await pressBrowse(field(w, 'location'))
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '1')
    await flushPromises()
    expect(pickerLabel(field(w, 'location'))).toBe('W1')
    await pressBrowse(field(w, 'surplus-account'))
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['accounts'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '4')
    await flushPromises()
    expect(pickerLabel(field(w, 'surplus-account'))).toBe('20')
    await pressBrowse(field(w, 'deficit-account'))
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '2')
    await flushPromises()
    expect(pickerLabel(field(w, 'deficit-account'))).toBe('10:01')
  })

  it('opens a posted correction read-only and unposts it', async () => {
    const w = await mountDialog(correctionJournal('5', {posted: true, ledger_batch_id: '3'}))
    expect(w.find('[data-test=view-notice]').exists()).toBe(true)
    expect(field(w, 'location').text()).toBe('W1 Main warehouse')
    expect(field(w, 'surplus-account').text()).toBe('20 Bank')
    expect((field(w, 'amount-sum').element as HTMLInputElement).value).toBe('-10,50')
    expect(w.find('[data-test=add-line]').exists()).toBe(false)
    expect(lineRow(w).text()).toContain('-2,500')
    vi.mocked(inventService.unpostInventJournal).mockResolvedValue(ok(correctionJournal('5')))
    await field(w, 'unpost').trigger('click')
    await flushPromises()
    expect(inventService.unpostInventJournal).toHaveBeenCalledWith({id: '5'})
    expect(w.find('[data-test=add-line]').exists()).toBe(true)
  })
})
