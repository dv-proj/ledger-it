import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, analyticService, databaseService, exchangeRateService, inventService, itemService, locationService} from '@/api/rpc'
import {choose, openPicker, pickerLabel, pickerValues, pressBrowse} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import InventEditDialog from './InventEditDialog.vue'
import {analyticSets, exchangeAccounts, inventLine, itemList, journal, kwd, locationList, settings, usd, uzs, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn(), listDatabaseCurrencies: vi.fn()},
  exchangeRateService: {resolveRate: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  analyticService: {listAnalyticSets: vi.fn().mockResolvedValue({sets: []})},
  locationService: {listLocations: vi.fn()},
  itemService: {listItems: vi.fn()},
  inventService: {
    listInventOperations: vi.fn(), createInventJournal: vi.fn(), updateInventJournal: vi.fn(),
    postInventJournal: vi.fn(), unpostInventJournal: vi.fn(),
  },
}))

const mounted: VueWrapper[] = []
const mountDialog = async (j?: ReturnType<typeof journal>) => {
  const w = mount(InventEditDialog, {props: {journal: j}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const ok = (j = journal('9')) => ({journal: j, violations: []})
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

describe('InventEditDialog', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    const dialogs = useDialogs()
    dialogs.closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(analyticService.listAnalyticSets).mockResolvedValue({sets: analyticSets})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
    vi.mocked(itemService.listItems).mockResolvedValue({items: itemList})
    vi.mocked(inventService.listInventOperations).mockResolvedValue({operations: [{id: 'income', label: 'Receipt'}]})
    vi.mocked(databaseService.listDatabaseCurrencies).mockResolvedValue({currencies: [usd, uzs, kwd]})
    vi.mocked(exchangeRateService.resolveRate).mockResolvedValue({found: true, from_amount: '1', to_amount: '130'})
    await useShell().refreshSettings()
  })

  it('starts with one empty line; accounts are picked with PickerSelect and virtual/trading accounts are hidden', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('New item receipt journal')
    expect(w.findAll('[data-test=line]')).toHaveLength(1)
    expect(w.find('[data-test=operation]').exists()).toBe(false)
    expect(pickerLabel(w.find('[data-test=analyticSet]'))).toBe('— not set —')
    await openPicker(w.find('[data-test=pair-account]'))
    expect(pickerValues()).toEqual(['', '1', '2', '3', '4', '5'])
  })

  it('sends the quantity and amounts in minimal units and closes with the saved id', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '1')
    await choose(w.find('[data-test=pair-account]'), '4')
    await choose(cell(w, 'item'), '5')
    await cell(w, 'qty').setValue('2,5')
    await cell(w, 'amount').setValue('10,5')
    expect(cell(w, 'line-account').exists()).toBe(false)
    await choose(cell(w, 'line-analytic-set'), '2')
    expect(cell(w, 'cell-mark').text()).toBe('$')
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Item', 'Quantity', 'Unit', 'Amount', 'Analytics', ''])
    await save(w)
    const input = vi.mocked(inventService.createInventJournal).mock.calls[0]![0]
    expect(input).toMatchObject({to_location_id: '1', from_location_id: '0', from_account_id: '4', to_account_id: '0', currency_id: 'USD', amount_sum: '1050', lines: [{item_id: '5', qty: '2500', amount: '1050', analytic_set_id: '2'}]})
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('picks the journal currency: the default currency, then the location currency, and the user may change it', async () => {
    const w = await mountDialog()
    const currency = () => w.find('[data-test=currency]')
    expect(pickerLabel(currency())).toBe('USD')
    await choose(w.find('[data-test=location]'), '2') // W2 - UZS
    expect(pickerLabel(currency())).toBe('UZS')
    expect(w.find('[data-test=location]').element.closest('.field')!.querySelector('.hint')!.textContent).toBe('Account: 10:02 Som')
    await openPicker(currency())
    expect(pickerValues()).toEqual(['', 'USD', 'UZS', 'KWD'])
    await choose(currency(), 'KWD')
    await cell(w, 'amount').setValue('1,2345')
    expect((cell(w, 'amount').element as HTMLInputElement).value).toBe('1,234')
  })

  it('shows the amount read-only and the amount in the second currency only when it differs', async () => {
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '1') // USD
    await choose(w.find('[data-test=pair-account]'), '4') // USD
    await cell(w, 'amount').setValue('10,5')
    const sum = () => w.find('[data-test=amount-sum]')
    expect(sum().attributes('readonly')).toBeDefined()
    expect((sum().element as HTMLInputElement).value).toBe('10,50')
    expect(w.find('[data-test=second-sum]').exists()).toBe(false)
    await choose(w.find('[data-test=pair-account]'), '3') // UZS
    await flushPromises()
    const second = w.find('[data-test=second-sum]')
    expect(second.element.closest('.field')!.querySelector('label')!.textContent).toBe('Amount in UZS')
    expect((second.element as HTMLInputElement).value).toBe('136500')
    await second.setValue('130000')
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    await save(w)
    expect(vi.mocked(inventService.createInventJournal).mock.calls[0]![0].amount_sum).toBe('130000')
  })

  it('maps the unused location violation and has no stock account fields', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue({journal: undefined, violations: [violation('from_location_id', 'error.invent_field_unused')]})
    const w = await mountDialog()
    await save(w)
    expect(w.find('[data-test=general-errors]').text()).toBe('This field is not used by the operation and must be empty.')
    expect(w.find('[data-test=stock-account]').exists()).toBe(false)
    expect(w.text()).toContain('Paired entries account')
  })

  it('appends an empty line when the last one gets data and does not send the empty trailing line', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    const w = await mountDialog()
    expect(w.findAll('[data-test=line]')).toHaveLength(1)
    await choose(cell(w, 'item'), '5')
    await flushPromises()
    expect(w.findAll('[data-test=line]')).toHaveLength(2)
    await save(w)
    expect(vi.mocked(inventService.createInventJournal).mock.calls[0]![0].lines).toHaveLength(1)
  })

  it('does not append an empty line to a posted journal', async () => {
    const w = await mountDialog(journal('5', {posted: true, ledger_batch_id: '3'}))
    expect(w.findAll('[data-test=line]')).toHaveLength(1)
  })

  it('adds and removes lines', async () => {
    const w = await mountDialog()
    await w.find('[data-test=add-line]').trigger('click')
    expect(w.findAll('[data-test=line]')).toHaveLength(2)
    await lineRow(w, 0).find('[data-test=remove-line]').trigger('click')
    expect(w.findAll('[data-test=line]')).toHaveLength(1)
  })

  it('shows violations next to the fields and lines, lists the rest and stays open', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue({journal: undefined, violations: [
      violation('to_location_id', 'error.invent_location_required'),
      violation('lines[0].qty', 'error.invent_qty_invalid'),
      violation('lines[0].item_id', 'error.invent_item_service', {id: '5'}),
      violation('lines[0].analytic_set_id', 'error.invent_line_analytic_set_unknown', {id: '77'}),
      violation('lines', 'error.invent_currencies_too_many', {currencies: 'USD,UZS,KWD'}),
    ]})
    const w = await mountDialog()
    await choose(cell(w, 'item'), '5')
    await save(w)
    expect(w.text()).toContain('Select a location.')
    expect(lineRow(w).text()).toContain('The quantity must be greater than zero.')
    expect(cell(w, 'line-analytic-set').element.closest('td')!.querySelector('.cell-error')!.textContent).toBe('Unknown analytic set: 77.')
    expect(w.find('[data-test=general-errors]').text()).toBe('The journal has more than two currencies (USD, UZS, KWD).')
    expect(w.emitted('close')).toBeUndefined()
    await choose(w.find('[data-test=location]'), '1')
    expect(w.text()).not.toContain('Select a location.')
  })

  it('opens the catalogs in pick mode with "..." for analytic set, location and item', async () => {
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
  })

  it('opens the accounts and currencies catalogs with "..."', async () => {
    const dialogs = useDialogs()
    const w = await mountDialog()
    await pressBrowse(w.find('[data-test=pair-account]'))
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['accounts'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '4')
    await flushPromises()
    expect(pickerLabel(w.find('[data-test=pair-account]'))).toBe('20')
    await pressBrowse(w.find('[data-test=currency]'))
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['currencies'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, 'KWD')
    await flushPromises()
    expect(pickerLabel(w.find('[data-test=currency]'))).toBe('KWD')
  })

  it('edits an existing journal by id', async () => {
    vi.mocked(inventService.updateInventJournal).mockResolvedValue(ok(journal('4')))
    const w = await mountDialog(journal('4', {lines: [inventLine('1', {analytic_set: {id: '3', code: 'B', name: 'Beta'}})]}))
    expect(w.find('.dialog-title-text').text()).toBe('Item receipt journal')
    expect((cell(w, 'qty').element as HTMLInputElement).value).toBe('2,500')
    expect((cell(w, 'amount').element as HTMLInputElement).value).toBe('10,50')
    expect(pickerLabel(cell(w, 'line-analytic-set'))).toBe('B')
    await save(w)
    expect(vi.mocked(inventService.updateInventJournal).mock.calls[0]![0]).toMatchObject({id: '4', journal: {amount_sum: '1050', lines: [{qty: '2500', amount: '1050', analytic_set_id: '3'}]}})
  })

  it('opens a posted journal read-only with only the unpost and close buttons', async () => {
    const w = await mountDialog(journal('5', {posted: true, ledger_batch_id: '3', lines: [inventLine('1', {analytic_set: {id: '3', code: 'B', name: 'Beta'}})]}))
    expect(w.find('.dialog-title-text').text()).toBe('Item receipt journal (posted)')
    expect(w.find('[data-test=view-notice]').exists()).toBe(true)
    expect(w.find('[data-test=analyticSet]').element.tagName).toBe('SPAN')
    expect(w.find('[data-test=analyticSet]').text()).toBe('A Alpha')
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
    expect(inventService.updateInventJournal).not.toHaveBeenCalled()
    vi.mocked(inventService.unpostInventJournal).mockResolvedValue(ok(journal('5')))
    await w.find('[data-test=unpost]').trigger('click')
    await flushPromises()
    expect(inventService.unpostInventJournal).toHaveBeenCalledWith({id: '5'})
    expect(w.emitted('saved')![0]).toEqual(['5'])
    expect(w.find('[data-test=add-line]').exists()).toBe(true)
  })

  describe('save and post', () => {
    it('saves, posts and closes with the saved id', async () => {
      vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
      vi.mocked(inventService.postInventJournal).mockResolvedValue(ok(journal('9', {posted: true})))
      const w = await mountDialog()
      await saveAndPost(w)
      expect(inventService.postInventJournal).toHaveBeenCalledWith({id: '9'})
      expect(w.emitted('saved')![0]).toEqual(['9'])
      expect(w.emitted('close')).toHaveLength(1)
    })

    it('does not post when saving has violations', async () => {
      vi.mocked(inventService.createInventJournal).mockResolvedValue({journal: undefined, violations: [violation('lines', 'error.invent_posted')]})
      const w = await mountDialog()
      await saveAndPost(w)
      expect(inventService.postInventJournal).not.toHaveBeenCalled()
      expect(w.emitted('close')).toBeUndefined()
    })

    it('stays open on posting violations and maps invent_field to the field', async () => {
      vi.mocked(inventService.updateInventJournal).mockResolvedValue(ok())
      vi.mocked(inventService.postInventJournal).mockResolvedValue({journal: undefined, violations: [
        violation('lines[0].analytic_set_id', 'error.invent_analytic_set_unknown', {id: '5', invent_field: 'analytic_set_id'}),
        violation('from_account_id', 'error.invent_header_account_required'),
      ]})
      const w = await mountDialog(journal('9'))
      await saveAndPost(w)
      expect(w.emitted('close')).toBeUndefined()
      expect(w.emitted('saved')![0]).toEqual(['9'])
      expect(w.text()).toContain('Unknown analytic set: 5.')
      expect(w.text()).toContain('Select the account.')
    })
  })
})
