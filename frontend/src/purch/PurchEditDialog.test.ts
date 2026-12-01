import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import type {Item} from '@/api/gen/item'
import {accountService, analyticService, databaseService, exchangeRateService, itemService, locationService, purchService} from '@/api/rpc'
import {choose, openPicker, pickerLabel, pickerValues, pressBrowse} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import PurchEditDialog from './PurchEditDialog.vue'
import {analyticSets, exchangeAccounts, itemList, locationList, purch, purchLine, settings, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  analyticService: {listAnalyticSets: vi.fn().mockResolvedValue({sets: []})},
  locationService: {listLocations: vi.fn()},
  itemService: {listItems: vi.fn()},
  purchService: {resolvePurchDefaults: vi.fn(), createPurchTable: vi.fn(), updatePurchTable: vi.fn(), postPurchTable: vi.fn(), unpostPurchTable: vi.fn()},
  exchangeRateService: {resolveRate: vi.fn()},
}))

// Услуга: счет остатка не нужен, в строке закупки это счет расходов
const service: Item = {
  id: '9', sku: 'S-1', name: 'Delivery', group: {id: 'g9', full_code: 'SERV', name: 'SERV'}, type: {id: 'service', label: 'service'},
  unit: {id: 'u9', code: 'pcs', name: 'pcs', denom: 1}, has_stocks: false, has_operations: false, cost_method_effective_id: 'average',
}

const mounted: VueWrapper[] = []
const mountDialog = async (p?: ReturnType<typeof purch>) => {
  const w = mount(PurchEditDialog, {props: {purch: p}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const ok = (p = purch('9')) => ({purch_table: p, violations: []})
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

describe('PurchEditDialog', () => {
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
    vi.mocked(purchService.resolvePurchDefaults).mockResolvedValue({items: []})
    await useShell().refreshSettings()
  })

  it('starts with one empty line; accounts are picked with PickerSelect and virtual/trading accounts are hidden', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('New purchase')
    expect(w.findAll('[data-test=line]')).toHaveLength(1)
    expect(pickerLabel(w.find('[data-test=analyticSet]'))).toBe('— not set —')
    await openPicker(w.find('[data-test=account]'))
    expect(pickerValues()).toEqual(['', '1', '2', '3', '4', '5'])
  })

  it('sends the quantity and amounts in minimal units and closes with the saved id', async () => {
    vi.mocked(purchService.createPurchTable).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(w.find('[data-test=analyticSet]'), '1')
    await choose(w.find('[data-test=location]'), '1')
    await choose(w.find('[data-test=account]'), '4')
    await choose(cell(w, 'item'), '5')
    await cell(w, 'qty').setValue('2,5')
    await cell(w, 'amount').setValue('10,5')
    await choose(cell(w, 'line-analytic-set'), '2')
    expect(cell(w, 'cell-mark').text()).toBe('$')
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Item', 'Quantity', 'Unit', 'Expensed', 'Amount', 'Analytics', ''])
    await w.find('[data-test=add-line]').trigger('click') // пустая строка не отправляется
    await save(w)
    const input = vi.mocked(purchService.createPurchTable).mock.calls[0]![0]
    expect(input).toMatchObject({analytic_set_id: '1', location_id: '1', account_id: '4', location_amount: '1050', lines: [{item_id: '5', qty: '2500', amount: '1050', expensed: false, analytic_set_id: '2'}]})
    expect(input.lines).toHaveLength(1)
    expect(input.date_time).toMatch(/^\d{14}$/)
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('shows the amount read-only and the amount in the location currency only when it differs', async () => {
    vi.mocked(exchangeRateService.resolveRate).mockResolvedValue({found: true, from_amount: '1', to_amount: '130'})
    const w = await mountDialog()
    await choose(w.find('[data-test=account]'), '4') // USD
    await cell(w, 'amount').setValue('10,5')
    const sum = () => w.find('[data-test=amount-sum]')
    expect(sum().attributes('readonly')).toBeDefined()
    expect((sum().element as HTMLInputElement).value).toBe('10,50')
    expect(w.find('[data-test=sum-mark]').text()).toBe('$')
    await choose(w.find('[data-test=location]'), '1') // склад W1 - USD
    await flushPromises()
    expect(w.find('[data-test=second-sum]').exists()).toBe(false)
    expect(w.find('[data-test=location]').element.closest('.field')!.querySelector('.hint')!.textContent).toBe('Account: 10:01 Cash')
    await choose(w.find('[data-test=location]'), '2') // склад W2 - UZS
    await flushPromises()
    const second = w.find('[data-test=second-sum]')
    expect(second.element.closest('.field')!.querySelector('label')!.textContent).toBe('Amount in UZS')
    expect((second.element as HTMLInputElement).value).toBe('136500')
    await second.setValue('140000')
    vi.mocked(purchService.createPurchTable).mockResolvedValue(ok())
    await save(w)
    expect(vi.mocked(purchService.createPurchTable).mock.calls[0]![0].location_amount).toBe('140000')
  })

  it('prefills the expensed flag from the item and leaves the header account alone on an analytic set change', async () => {
    vi.mocked(purchService.resolvePurchDefaults).mockResolvedValue({items: [{item_id: '5', expense_on_purchase: true}]})
    const w = await mountDialog()
    await choose(w.find('[data-test=analyticSet]'), '1')
    await flushPromises()
    expect(purchService.resolvePurchDefaults).not.toHaveBeenCalled()
    expect(pickerLabel(w.find('[data-test=account]'))).toBe('— not set —')
    await choose(cell(w, 'item'), '5')
    await flushPromises()
    expect(vi.mocked(purchService.resolvePurchDefaults).mock.calls[0]![0]).toEqual({item_ids: ['5']})
    expect((cell(w, 'line-expense').element as HTMLInputElement).checked).toBe(true)
  })

  it('accepts a service: the line is sent like any other', async () => {
    vi.mocked(purchService.createPurchTable).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(w.find('[data-test=account]'), '4')
    await choose(cell(w, 'item'), '9')
    await flushPromises()
    await cell(w, 'qty').setValue('1')
    await cell(w, 'amount').setValue('5')
    await save(w)
    expect(vi.mocked(purchService.createPurchTable).mock.calls[0]![0]).toMatchObject({location_id: '0', lines: [{item_id: '9', qty: '1', amount: '500', expensed: false}]})
  })

  it('sends empty references as 0 so that the backend fills the defaults', async () => {
    vi.mocked(purchService.createPurchTable).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(cell(w, 'item'), '6')
    await cell(w, 'qty').setValue('3')
    await save(w)
    expect(vi.mocked(purchService.createPurchTable).mock.calls[0]![0]).toMatchObject({
      analytic_set_id: '0', location_id: '0', account_id: '0', lines: [{item_id: '6', qty: '3', amount: '0', analytic_set_id: '0'}],
    })
  })

  it('limits the quantity input to the unit digits', async () => {
    const w = await mountDialog()
    await choose(cell(w, 'item'), '6') // штучный товар: без дроби
    await cell(w, 'qty').setValue('2,5')
    expect((cell(w, 'qty').element as HTMLInputElement).value).not.toContain(',')
  })

  it('shows backend violations next to the fields and lines, lists the rest and stays open; editing clears them', async () => {
    vi.mocked(purchService.createPurchTable).mockResolvedValue({purch_table: undefined, violations: [
      violation('location_id', 'error.purch_location_required'),
      violation('lines[0].qty', 'error.purch_qty_required'),
      violation('lines[0].item_id', 'error.purch_expense_account_required', {id: '8'}),
      violation('lines[0].analytic_set_id', 'error.purch_line_analytic_set_unknown', {id: '77'}),
      violation('lines', 'error.purch_currencies_too_many', {currencies: 'USD,UZS,KWD'}),
    ]})
    const w = await mountDialog()
    await choose(cell(w, 'item'), '5')
    await save(w)
    expect(w.text()).toContain('Select a location: the purchase contains goods.')
    expect(lineRow(w).text()).toContain('Enter the quantity: the line has an amount.')
    expect(lineRow(w).text()).toContain('has no expense account')
    expect(cell(w, 'line-analytic-set').element.closest('td')!.querySelector('.cell-error')!.textContent).toBe('Unknown analytic set: 77.')
    expect(w.find('[data-test=general-errors]').text()).toContain('USD, UZS, KWD')
    expect(w.emitted('close')).toBeUndefined()
    await choose(w.find('[data-test=location]'), '1')
    expect(w.text()).not.toContain('Select a location')
  })

  it('opens the catalogs in pick mode with "..." for analytic set, warehouse, item and accounts', async () => {
    const dialogs = useDialogs()
    const w = await mountDialog()
    await pressBrowse(w.find('[data-test=analyticSet]'))
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['analyticSets'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '3')
    await flushPromises()
    expect(pickerLabel(w.find('[data-test=analyticSet]'))).toBe('B')
    await pressBrowse(w.find('[data-test=location]'))
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '2')
    await flushPromises()
    expect(pickerLabel(w.find('[data-test=location]'))).toBe('W2')
    await pressBrowse(cell(w, 'item'))
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['items'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '6')
    await flushPromises()
    expect(pickerLabel(cell(w, 'item'))).toContain('Pen')
    await pressBrowse(cell(w, 'line-analytic-set'))
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['analyticSets'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '3')
    await flushPromises()
    expect(pickerLabel(cell(w, 'line-analytic-set'))).toBe('B')
    await pressBrowse(w.find('[data-test=account]'))
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['accounts'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '4')
    await flushPromises()
    expect(pickerLabel(w.find('[data-test=account]'))).toBe('20')
  })

  it('adds and removes lines', async () => {
    const w = await mountDialog()
    await w.find('[data-test=add-line]').trigger('click')
    expect(w.findAll('[data-test=line]')).toHaveLength(2)
    await lineRow(w, 0).find('[data-test=remove-line]').trigger('click')
    expect(w.findAll('[data-test=line]')).toHaveLength(1)
  })

  it('edits an existing purchase by id and shows the expense mark and the analytic set of the line', async () => {
    vi.mocked(purchService.updatePurchTable).mockResolvedValue(ok(purch('4')))
    const w = await mountDialog(purch('4', {lines: [purchLine('1', {expensed: true, analytic_set: {id: '3', code: 'B', name: 'Beta'}})]}))
    expect(w.find('.dialog-title-text').text()).toBe('Purchase')
    expect((cell(w, 'qty').element as HTMLInputElement).value).toBe('2,500')
    expect((cell(w, 'amount').element as HTMLInputElement).value).toBe('10,50')
    expect((cell(w, 'line-expense').element as HTMLInputElement).checked).toBe(true)
    expect(pickerLabel(cell(w, 'line-analytic-set'))).toBe('B')
    await save(w)
    expect(vi.mocked(purchService.updatePurchTable).mock.calls[0]![0]).toMatchObject({id: '4', purch_table: {account_id: '4', location_amount: '1050', lines: [{qty: '2500', amount: '1050', expensed: true, analytic_set_id: '3'}]}})
  })

  it('takes the expensed flag from the item default, lets the user change it, sends it and disables it for a service', async () => {
    vi.mocked(purchService.resolvePurchDefaults).mockImplementation(async (req) => ({
      items: [{item_id: req.item_ids[0]!, expense_on_purchase: req.item_ids[0] === '5'}],
    }))
    vi.mocked(purchService.createPurchTable).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(w.find('[data-test=account]'), '4')
    const flag = (i = 0) => cell(w, 'line-expense', i).element as HTMLInputElement
    expect(flag().disabled).toBe(true)
    await choose(cell(w, 'item'), '5')
    await flushPromises()
    expect(flag().checked).toBe(true)
    await cell(w, 'line-expense').setValue(false)
    await choose(cell(w, 'item'), '5')
    await flushPromises()
    expect(flag().checked).toBe(false)
    await cell(w, 'qty').setValue('1')
    await cell(w, 'line-expense').setValue(true)
    await choose(cell(w, 'item', 1), '9')
    await flushPromises()
    expect(flag(1).checked).toBe(false)
    expect(flag(1).disabled).toBe(true)
    await save(w)
    expect(vi.mocked(purchService.createPurchTable).mock.calls[0]![0].lines.map((l) => l.expensed)).toEqual([true, false])
  })

  it('appends an empty line when the last one gets data and does not send the empty trailing line', async () => {
    vi.mocked(purchService.createPurchTable).mockResolvedValue(ok())
    const w = await mountDialog()
    expect(w.findAll('[data-test=line]')).toHaveLength(1)
    await choose(cell(w, 'item'), '5')
    await flushPromises()
    expect(w.findAll('[data-test=line]')).toHaveLength(2)
    await save(w)
    expect(vi.mocked(purchService.createPurchTable).mock.calls[0]![0].lines).toHaveLength(1)
  })

  it('opens a posted purchase read-only with only the unpost and close buttons', async () => {
    const w = await mountDialog(purch('5', {posted: true, ledger_batch_id: '3', lines: [purchLine('1', {analytic_set: {id: '3', code: 'B', name: 'Beta'}})]}))
    expect(w.find('.dialog-title-text').text()).toBe('Purchase (posted)')
    expect(w.find('[data-test=view-notice]').exists()).toBe(true)
    expect(w.find('[data-test=analyticSet]').element.tagName).toBe('SPAN')
    expect(w.find('[data-test=analyticSet]').text()).toBe('A Alpha')
    expect(w.find('[data-test=account]').text()).toBe('20 Bank')
    expect(w.find('[data-test=add-line]').exists()).toBe(false)
    expect(w.find('footer button[type=submit]').exists()).toBe(false)
    expect(w.find('[data-test=save-and-post]').exists()).toBe(false)
    expect(lineRow(w).text()).toContain('Milk')
    expect(lineRow(w).text()).toContain('2,500')
    expect(cell(w, 'cell-mark').text()).toBe('$')
    expect(cell(w, 'line-analytic-set').text()).toBe('B Beta')
    // сохранение по Ctrl+Enter в режиме просмотра ничего не отправляет
    await w.find('[data-test=note]').trigger('keydown', {key: 'Enter', ctrlKey: true})
    await flushPromises()
    expect(purchService.updatePurchTable).not.toHaveBeenCalled()
    vi.mocked(purchService.unpostPurchTable).mockResolvedValue(ok(purch('5')))
    await w.find('[data-test=unpost]').trigger('click')
    await flushPromises()
    expect(purchService.unpostPurchTable).toHaveBeenCalledWith({id: '5'})
    expect(w.emitted('saved')![0]).toEqual(['5'])
    expect(w.find('[data-test=add-line]').exists()).toBe(true)
  })

  it('shows the unpost violations and stays read-only', async () => {
    vi.mocked(purchService.unpostPurchTable).mockResolvedValue({purch_table: undefined, violations: [violation('lines', 'error.stock_unpost_insufficient')]})
    const w = await mountDialog(purch('5', {posted: true}))
    await w.find('[data-test=unpost]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test=general-errors]').exists()).toBe(true)
    expect(w.find('[data-test=add-line]').exists()).toBe(false)
  })

  it('reports a transport error through the common message dialog', async () => {
    vi.mocked(purchService.createPurchTable).mockRejectedValue(new Error('boom'))
    const w = await mountDialog()
    await save(w)
    expect(useDialogs().message.value?.text).toBe('boom')
    expect(w.emitted('close')).toBeUndefined()
  })

  describe('save and post', () => {
    it('saves, posts and closes with the saved id', async () => {
      vi.mocked(purchService.createPurchTable).mockResolvedValue(ok())
      vi.mocked(purchService.postPurchTable).mockResolvedValue(ok(purch('9', {posted: true})))
      const w = await mountDialog()
      await saveAndPost(w)
      expect(purchService.postPurchTable).toHaveBeenCalledWith({id: '9'})
      expect(w.emitted('saved')![0]).toEqual(['9'])
      expect(w.emitted('close')).toHaveLength(1)
    })

    it('does not post when saving has violations', async () => {
      vi.mocked(purchService.createPurchTable).mockResolvedValue({purch_table: undefined, violations: [violation('lines', 'error.purch_posted')]})
      const w = await mountDialog()
      await saveAndPost(w)
      expect(purchService.postPurchTable).not.toHaveBeenCalled()
      expect(w.emitted('close')).toBeUndefined()
    })

    it('stays open on posting violations and maps purch_field to the field', async () => {
      vi.mocked(purchService.updatePurchTable).mockResolvedValue(ok())
      vi.mocked(purchService.postPurchTable).mockResolvedValue({purch_table: undefined, violations: [
        violation('lines[0].analytic_set_id', 'error.purch_analytic_set_required', {purch_field: 'analytic_set_id'}),
        violation('account_id', 'error.purch_account_required'),
      ]})
      const w = await mountDialog(purch('9'))
      await saveAndPost(w)
      expect(w.emitted('close')).toBeUndefined()
      expect(w.emitted('saved')![0]).toEqual(['9'])
      expect(w.text()).toContain('Select an analytic set.')
      expect(w.text()).toContain('Select the settlement account.')
    })
  })
})
