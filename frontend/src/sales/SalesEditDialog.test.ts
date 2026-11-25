import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import type {Item} from '@/api/gen/item'
import {accountService, counterpartyService, databaseService, itemService, itemStockService, locationService, salesService} from '@/api/rpc'
import {choose, chooseFrom, openPicker, pickerLabel, pickerValues, pressBrowse} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import SalesEditDialog from './SalesEditDialog.vue'
import {counterparties, exchangeAccounts, itemList, locationList, sales, salesLine, settings, usd, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  counterpartyService: {listCounterparties: vi.fn()},
  locationService: {listLocations: vi.fn()},
  itemService: {listItems: vi.fn()},
  itemStockService: {listItemStocks: vi.fn()},
  salesService: {resolveSalesDefaults: vi.fn(), createSalesTable: vi.fn(), updateSalesTable: vi.fn(), postSalesTable: vi.fn(), unpostSalesTable: vi.fn()},
}))

// Услуга: счет остатка не нужен, в строке продажи это счет расходов
const service: Item = {
  id: '9', sku: 'S-1', name: 'Delivery', group: {id: 'g9', full_code: 'SERV', name: 'SERV'}, type: {id: 'service', label: 'service'},
  unit: {id: 'u9', code: 'pcs', name: 'pcs', denom: 1}, has_stocks: false, has_operations: false,
}

const mounted: VueWrapper[] = []
const mountDialog = async (p?: ReturnType<typeof sales>) => {
  const w = mount(SalesEditDialog, {props: {sales: p}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const ok = (p = sales('9')) => ({sales_table: p, violations: []})
const save = async (w: VueWrapper) => {
  await w.find('footer button[type=submit]').trigger('click')
  await flushPromises()
}
const saveAndPost = async (w: VueWrapper) => {
  await w.find('[data-test=save-and-post]').trigger('click')
  await flushPromises()
}
const lineRow = (w: VueWrapper, i = 0) => w.findAll('[data-test=line]')[i]!
const cell = (w: VueWrapper, name: string, i = 0) => lineRow(w, i).find(`[data-test=${name}]`)

describe('SalesEditDialog', () => {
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
    vi.mocked(salesService.resolveSalesDefaults).mockResolvedValue({account: undefined, currency: undefined, items: []})
    await useShell().refreshSettings()
  })

  it('starts with one empty line; accounts are picked with PickerSelect and virtual/trading accounts are hidden', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('New sale')
    expect(w.findAll('[data-test=line]')).toHaveLength(1)
    expect(pickerLabel(w.find('[data-test=counterparty]'))).toBe('— not set —')
    await openPicker(w.find('[data-test=account]'))
    expect(pickerValues()).toEqual(['', '1', '2', '3', '4', '5'])
  })

  it('sends the quantity and amounts in minimal units and closes with the saved id', async () => {
    vi.mocked(salesService.createSalesTable).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(w.find('[data-test=counterparty]'), '1')
    await choose(w.find('[data-test=location]'), '1')
    await choose(w.find('[data-test=account]'), '4')
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await cell(w, 'qty').setValue('2,5')
    await choose(cell(w, 'line-account'), '2')
    await cell(w, 'amount').setValue('10,5')
    expect(cell(w, 'line-currency').text()).toBe('$')
    await w.find('[data-test=add-line]').trigger('click') // пустая строка не отправляется
    await save(w)
    const input = vi.mocked(salesService.createSalesTable).mock.calls[0]![0]
    expect(input).toMatchObject({counterparty_id: '1', location_id: '1', account_id: '4', amount_sum: '1050', lines: [{item_id: '5', qty: '2500', amount: '1050', account_id: '2', cost: '0', stock_account_id: '0'}]})
    expect(input.lines).toHaveLength(1)
    expect(input.date_time).toMatch(/^\d{14}$/)
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('shows the amount sum read-only when the currencies are equal and editable when they differ', async () => {
    const w = await mountDialog()
    await choose(w.find('[data-test=account]'), '4') // USD
    await choose(cell(w, 'line-account'), '2') // USD
    await cell(w, 'amount').setValue('10,5')
    const sum = () => w.find('[data-test=amount-sum]')
    expect(sum().attributes('readonly')).toBeDefined()
    expect((sum().element as HTMLInputElement).value).toBe('10,50')
    expect(w.find('[data-test=sum-mark]').text()).toBe('$')
    await choose(w.find('[data-test=account]'), '3') // UZS
    expect(sum().attributes('readonly')).toBeUndefined()
    await sum().setValue('130000')
    vi.mocked(salesService.createSalesTable).mockResolvedValue(ok())
    await save(w)
    expect(vi.mocked(salesService.createSalesTable).mock.calls[0]![0].amount_sum).toBe('130000')
  })

  it('prefills the settlement account from the counterparty and the line account from the item without overwriting input', async () => {
    vi.mocked(salesService.resolveSalesDefaults).mockImplementation(async (req) => req.items.length > 0
      ? {account: undefined, currency: undefined, items: [{item_id: '5', stock_account: {id: '2', full_code: '10~01', name: 'Cash'}, stock_currency: usd, cost: '0', income_account: undefined, income_currency: undefined}]}
      : {account: {id: '4', full_code: '20', name: 'Bank'}, currency: usd, items: []})
    const w = await mountDialog()
    await choose(w.find('[data-test=counterparty]'), '1')
    await flushPromises()
    expect(vi.mocked(salesService.resolveSalesDefaults).mock.calls[0]![0]).toEqual({counterparty_id: '1', location_id: '0', items: []})
    expect(pickerLabel(w.find('[data-test=account]'))).toBe('20')
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await flushPromises()
    expect(pickerLabel(cell(w, 'stock-account'))).toBe('10:01')
    // выбранное пользователем не затирается
    await choose(w.find('[data-test=account]'), '3')
    await choose(w.find('[data-test=counterparty]'), '3')
    await flushPromises()
    expect(pickerLabel(w.find('[data-test=account]'))).toBe('10:02')
  })

  it('fills an empty line income account from the item group, keeps an entered one', async () => {
    vi.mocked(salesService.resolveSalesDefaults).mockImplementation(async (req) => ({
      account: undefined, currency: undefined,
      items: req.items.map((it) => it.item_id === '5'
        ? {item_id: '5', stock_account: undefined, stock_currency: undefined, cost: '0', income_account: {id: '3', full_code: '10~02', name: 'Som'}, income_currency: usd}
        : {item_id: it.item_id, stock_account: undefined, stock_currency: undefined, cost: '0', income_account: undefined, income_currency: undefined}),
    }))
    const w = await mountDialog()
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await flushPromises()
    expect(pickerLabel(cell(w, 'line-account'))).toBe('10:02')
    // введенный счет не затирается
    await choose(cell(w, 'line-account'), '2')
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await flushPromises()
    expect(pickerLabel(cell(w, 'line-account'))).toBe('10:01')
  })

  it('accepts a service: cost and stock account are disabled and sent as 0', async () => {
    vi.mocked(salesService.createSalesTable).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(w.find('[data-test=account]'), '4')
    await chooseFrom(cell(w, 'item'), 'catalog', '9')
    await flushPromises()
    // у услуги подсказывается только счет дохода группы: в ответе нет счета остатка и себестоимости
    expect(vi.mocked(salesService.resolveSalesDefaults).mock.calls.at(-1)![0].items).toEqual([{item_id: '9', qty: '0'}])
    expect(cell(w, 'cost').attributes('disabled')).toBeDefined()
    expect(cell(w, 'stock-account').attributes('disabled')).toBeDefined()
    await choose(cell(w, 'line-account'), '5')
    await cell(w, 'qty').setValue('1')
    await cell(w, 'amount').setValue('5')
    await save(w)
    expect(vi.mocked(salesService.createSalesTable).mock.calls[0]![0]).toMatchObject({location_id: '0', lines: [{item_id: '9', qty: '1', amount: '5000', account_id: '5', cost: '0', stock_account_id: '0'}]})
  })

  it('suggests the stock account and cost of a goods line by item and quantity, keeps manual cost and copies the income account to a new line', async () => {
    vi.mocked(salesService.resolveSalesDefaults).mockResolvedValue({
      account: undefined, currency: undefined, items: [{item_id: '5', stock_account: {id: '4', full_code: '20', name: 'Bank'}, stock_currency: usd, cost: '600', income_account: undefined, income_currency: undefined}],
    })
    vi.mocked(salesService.createSalesTable).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '1')
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await cell(w, 'qty').setValue('2')
    await flushPromises()
    const last = vi.mocked(salesService.resolveSalesDefaults).mock.calls.at(-1)![0]
    expect(last).toEqual({counterparty_id: '0', location_id: '1', items: [{item_id: '5', qty: '2000'}]})
    expect(pickerLabel(cell(w, 'stock-account'))).toBe('20')
    expect((cell(w, 'cost').element as HTMLInputElement).value).toBe('6,00')
    await cell(w, 'cost').setValue('7')
    await cell(w, 'qty').setValue('3')
    await flushPromises()
    expect((cell(w, 'cost').element as HTMLInputElement).value).toBe('7')
    await choose(cell(w, 'line-account'), '2')
    await w.find('[data-test=add-line]').trigger('click')
    expect(pickerLabel(lineRow(w, 1).find('[data-test=line-account]'))).toBe('10:01')
    await cell(w, 'amount').setValue('10')
    await save(w)
    expect(vi.mocked(salesService.createSalesTable).mock.calls[0]![0].lines).toEqual([{item_id: '5', qty: '3000', amount: '1000', account_id: '2', cost: '700', stock_account_id: '4'}])
  })

  it('sends empty references as 0 so that the backend fills the defaults', async () => {
    vi.mocked(salesService.createSalesTable).mockResolvedValue(ok())
    const w = await mountDialog()
    await chooseFrom(cell(w, 'item'), 'catalog', '6')
    await cell(w, 'qty').setValue('3')
    await save(w)
    expect(vi.mocked(salesService.createSalesTable).mock.calls[0]![0]).toMatchObject({
      counterparty_id: '0', location_id: '0', account_id: '0', lines: [{item_id: '6', qty: '3', amount: '0', account_id: '0'}],
    })
  })

  it('limits the quantity input to the unit digits', async () => {
    const w = await mountDialog()
    await chooseFrom(cell(w, 'item'), 'catalog', '6') // штучный товар: без дроби
    await cell(w, 'qty').setValue('2,5')
    expect((cell(w, 'qty').element as HTMLInputElement).value).not.toContain(',')
  })

  it('shows backend violations next to the fields and lines, lists the rest and stays open; editing clears them', async () => {
    vi.mocked(salesService.createSalesTable).mockResolvedValue({sales_table: undefined, violations: [
      violation('location_id', 'error.sales_location_required'),
      violation('lines[0].qty', 'error.sales_qty_required'),
      violation('lines[0].item_id', 'error.sales_cost_account_required', {id: '8'}),
      violation('lines', 'error.sales_lines_currency_mixed', {currencies: 'USD, UZS'}),
    ]})
    const w = await mountDialog()
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await save(w)
    expect(w.text()).toContain('Select a location: the sale contains goods.')
    expect(lineRow(w).text()).toContain('Enter the quantity: the line has a cost.')
    expect(lineRow(w).text()).toContain('has no cost of sales account')
    expect(w.find('[data-test=general-errors]').text()).toContain('USD, UZS')
    expect(w.emitted('close')).toBeUndefined()
    await choose(w.find('[data-test=location]'), '1')
    expect(w.text()).not.toContain('Select a location')
  })

  it('opens the catalogs in pick mode with "..." for counterparty, warehouse, item and accounts', async () => {
    const dialogs = useDialogs()
    const w = await mountDialog()
    await pressBrowse(w.find('[data-test=counterparty]'))
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['counterparties'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '3')
    await flushPromises()
    expect(pickerLabel(w.find('[data-test=counterparty]'))).toBe('B')
    await pressBrowse(w.find('[data-test=location]'))
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '2')
    await flushPromises()
    expect(pickerLabel(w.find('[data-test=location]'))).toBe('W2')
    await pressBrowse(cell(w, 'item'))
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['items'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '6')
    await flushPromises()
    expect(pickerLabel(cell(w, 'item'))).toContain('Pen')
    await pressBrowse(w.find('[data-test=account]'))
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['accounts'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '4')
    await flushPromises()
    expect(pickerLabel(w.find('[data-test=account]'))).toBe('20')
    await pressBrowse(cell(w, 'line-account'))
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '2')
    await flushPromises()
    expect(pickerLabel(cell(w, 'line-account'))).toBe('10:01')
  })

  it('appends an empty line when the last one gets data and does not send the empty trailing line', async () => {
    vi.mocked(salesService.createSalesTable).mockResolvedValue(ok())
    const w = await mountDialog()
    expect(w.findAll('[data-test=line]')).toHaveLength(1)
    await chooseFrom(cell(w, 'item'), 'catalog', '5')
    await flushPromises()
    expect(w.findAll('[data-test=line]')).toHaveLength(2)
    await save(w)
    expect(vi.mocked(salesService.createSalesTable).mock.calls[0]![0].lines).toHaveLength(1)
  })

  it('offers the stocks of the chosen warehouse first and the whole catalog (with services) on the second tab', async () => {
    vi.mocked(itemStockService.listItemStocks).mockResolvedValue({
      item_stocks: [{item: {id: '5', sku: 'M-1', name: 'Milk', group_full_code: 'FOOD', type: undefined, unit: undefined}, account: {id: '2', full_code: '10~01', name: 'Cash'}, qty: '2500', amount: '1000',
        unit: {id: 'u5', code: 'l', name: 'l', denom: 1000}, currency: {id: 'USD', symbol: '$', denom: 100}}] as never,
    })
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '1')
    await openPicker(cell(w, 'item'))
    await flushPromises()
    expect(vi.mocked(itemStockService.listItemStocks).mock.calls[0]![0]).toMatchObject({location_id: '1', hide_zero: true})
    expect(pickerValues()).toEqual(['', '5'])
    ;(document.body.querySelector('[data-test=picker-source-catalog]') as HTMLElement).click()
    await flushPromises()
    expect(pickerValues()).toContain('9')
  })

  it('adds and removes lines', async () => {
    const w = await mountDialog()
    await w.find('[data-test=add-line]').trigger('click')
    expect(w.findAll('[data-test=line]')).toHaveLength(2)
    await lineRow(w, 0).find('[data-test=remove-line]').trigger('click')
    expect(w.findAll('[data-test=line]')).toHaveLength(1)
  })

  it('edits an existing sale by id and shows the cost and the stock account of the line', async () => {
    vi.mocked(salesService.updateSalesTable).mockResolvedValue(ok(sales('4')))
    const w = await mountDialog(sales('4', {lines: [salesLine('1', {cost: '600'})]}))
    expect(w.find('.dialog-title-text').text()).toBe('Sale')
    expect((cell(w, 'qty').element as HTMLInputElement).value).toBe('2,500')
    expect((cell(w, 'amount').element as HTMLInputElement).value).toBe('10,50')
    expect((cell(w, 'cost').element as HTMLInputElement).value).toBe('6,00')
    expect(pickerLabel(cell(w, 'stock-account'))).toBe('20')
    await save(w)
    expect(vi.mocked(salesService.updateSalesTable).mock.calls[0]![0]).toMatchObject({id: '4', sales_table: {account_id: '4', amount_sum: '1050', lines: [{qty: '2500', amount: '1050', account_id: '2', cost: '600', stock_account_id: '4'}]}})
  })

  it('opens a posted sale read-only with only the unpost and close buttons', async () => {
    const w = await mountDialog(sales('5', {posted: true, ledger_batch_id: '3'}))
    expect(w.find('.dialog-title-text').text()).toBe('Sale (posted)')
    expect(w.find('[data-test=view-notice]').exists()).toBe(true)
    expect(w.find('[data-test=counterparty]').element.tagName).toBe('SPAN')
    expect(w.find('[data-test=counterparty]').text()).toBe('A Alpha')
    expect(w.find('[data-test=account]').text()).toBe('20 Bank')
    expect(w.find('[data-test=add-line]').exists()).toBe(false)
    expect(w.find('footer button[type=submit]').exists()).toBe(false)
    expect(w.find('[data-test=save-and-post]').exists()).toBe(false)
    expect(lineRow(w).text()).toContain('Milk')
    expect(lineRow(w).text()).toContain('2,500')
    // сохранение по Ctrl+Enter в режиме просмотра ничего не отправляет
    await w.find('[data-test=note]').trigger('keydown', {key: 'Enter', ctrlKey: true})
    await flushPromises()
    expect(salesService.updateSalesTable).not.toHaveBeenCalled()
    vi.mocked(salesService.unpostSalesTable).mockResolvedValue(ok(sales('5')))
    await w.find('[data-test=unpost]').trigger('click')
    await flushPromises()
    expect(salesService.unpostSalesTable).toHaveBeenCalledWith({id: '5'})
    expect(w.emitted('saved')![0]).toEqual(['5'])
    expect(w.find('[data-test=add-line]').exists()).toBe(true)
  })

  it('shows the unpost violations and stays read-only', async () => {
    vi.mocked(salesService.unpostSalesTable).mockResolvedValue({sales_table: undefined, violations: [violation('lines', 'error.stock_unpost_insufficient')]})
    const w = await mountDialog(sales('5', {posted: true}))
    await w.find('[data-test=unpost]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test=general-errors]').exists()).toBe(true)
    expect(w.find('[data-test=add-line]').exists()).toBe(false)
  })

  it('reports a transport error through the common message dialog', async () => {
    vi.mocked(salesService.createSalesTable).mockRejectedValue(new Error('boom'))
    const w = await mountDialog()
    await save(w)
    expect(useDialogs().message.value?.text).toBe('boom')
    expect(w.emitted('close')).toBeUndefined()
  })

  describe('save and post', () => {
    it('saves, posts and closes with the saved id', async () => {
      vi.mocked(salesService.createSalesTable).mockResolvedValue(ok())
      vi.mocked(salesService.postSalesTable).mockResolvedValue(ok(sales('9', {posted: true})))
      const w = await mountDialog()
      await saveAndPost(w)
      expect(salesService.postSalesTable).toHaveBeenCalledWith({id: '9'})
      expect(w.emitted('saved')![0]).toEqual(['9'])
      expect(w.emitted('close')).toHaveLength(1)
    })

    it('does not post when saving has violations', async () => {
      vi.mocked(salesService.createSalesTable).mockResolvedValue({sales_table: undefined, violations: [violation('lines', 'error.sales_posted')]})
      const w = await mountDialog()
      await saveAndPost(w)
      expect(salesService.postSalesTable).not.toHaveBeenCalled()
      expect(w.emitted('close')).toBeUndefined()
    })

    it('stays open on posting violations and maps sales_field to the field', async () => {
      vi.mocked(salesService.updateSalesTable).mockResolvedValue(ok())
      vi.mocked(salesService.postSalesTable).mockResolvedValue({sales_table: undefined, violations: [
        violation('lines[0].counterparty_id', 'error.sales_counterparty_required', {sales_field: 'counterparty_id'}),
        violation('account_id', 'error.sales_account_required'),
      ]})
      const w = await mountDialog(sales('9'))
      await saveAndPost(w)
      expect(w.emitted('close')).toBeUndefined()
      expect(w.emitted('saved')![0]).toEqual(['9'])
      expect(w.text()).toContain('Select a counterparty.')
      expect(w.text()).toContain('Select the settlement account.')
    })
  })
})
