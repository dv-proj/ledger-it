import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, counterpartyService, databaseService, inventService, itemService, locationService} from '@/api/rpc'
import {choose, openPicker, pickerLabel, pickerValues, pressBrowse} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import InventEditDialog from './InventEditDialog.vue'
import {counterparties, exchangeAccounts, itemList, journal, locationList, settings, usd, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  counterpartyService: {listCounterparties: vi.fn()},
  locationService: {listLocations: vi.fn()},
  itemService: {listItems: vi.fn()},
  inventService: {
    listInventOperations: vi.fn(), resolveInventDefaults: vi.fn(), createInventJournal: vi.fn(), updateInventJournal: vi.fn(),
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
    vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
    vi.mocked(itemService.listItems).mockResolvedValue({items: itemList})
    vi.mocked(inventService.listInventOperations).mockResolvedValue({operations: [{id: 'income', label: 'Receipt'}]})
    vi.mocked(inventService.resolveInventDefaults).mockResolvedValue({pair_account: undefined, pair_currency: undefined, items: []})
    await useShell().refreshSettings()
  })

  it('starts with one empty line; accounts are picked with PickerSelect and virtual/trading accounts are hidden', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('New item receipt journal')
    expect(w.findAll('[data-test=line]')).toHaveLength(1)
    expect(w.find('[data-test=operation]').exists()).toBe(false)
    expect(pickerLabel(w.find('[data-test=counterparty]'))).toBe('— not set —')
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
    await choose(cell(w, 'line-account'), '2')
    await cell(w, 'amount').setValue('10,5')
    expect(cell(w, 'line-currency').text()).toBe('$')
    await save(w)
    const input = vi.mocked(inventService.createInventJournal).mock.calls[0]![0]
    expect(input).toMatchObject({to_location_id: '1', from_location_id: '0', from_account_id: '4', to_account_id: '0', amount_sum: '1050', lines: [{item_id: '5', qty: '2500', amount: '1050', account_id: '2'}]})
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('shows the amount sum read-only when the currencies are equal and editable when they differ', async () => {
    const w = await mountDialog()
    await choose(w.find('[data-test=pair-account]'), '4') // USD
    await choose(cell(w, 'line-account'), '2') // USD
    await cell(w, 'amount').setValue('10,5')
    const sum = () => w.find('[data-test=amount-sum]')
    expect(sum().attributes('readonly')).toBeDefined()
    expect((sum().element as HTMLInputElement).value).toBe('10,50')
    await choose(w.find('[data-test=pair-account]'), '3') // UZS
    expect(sum().attributes('readonly')).toBeUndefined()
    await sum().setValue('130000')
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    await save(w)
    expect(vi.mocked(inventService.createInventJournal).mock.calls[0]![0].amount_sum).toBe('130000')
  })

  it('prefills the header account from the counterparty and the line account from the item', async () => {
    vi.mocked(inventService.resolveInventDefaults).mockImplementation(async (req) => req.item_ids.length > 0
      ? {pair_account: undefined, pair_currency: undefined, items: [{item_id: '5', account: {id: '2', full_code: '10~01', name: 'Cash'}, currency: usd}]}
      : {pair_account: {id: '4', full_code: '20', name: 'Bank'}, pair_currency: usd, items: []})
    const w = await mountDialog()
    await choose(w.find('[data-test=counterparty]'), '1')
    await flushPromises()
    expect(pickerLabel(w.find('[data-test=pair-account]'))).toBe('20')
    await choose(cell(w, 'item'), '5')
    await flushPromises()
    expect(pickerLabel(cell(w, 'line-account'))).toBe('10:01')
  })

  it('the stock account (N/O) disables the line accounts, shows its value there and keeps the own line accounts in the payload', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(w.find('[data-test=location]'), '1')
    await choose(w.find('[data-test=pair-account]'), '4')
    await choose(cell(w, 'item'), '5')
    await cell(w, 'qty').setValue('2,5')
    await choose(cell(w, 'line-account'), '2') // USD
    await cell(w, 'amount').setValue('10,5')
    expect(cell(w, 'line-account').attributes('disabled')).toBeUndefined()
    await choose(w.find('[data-test=stock-account]'), '3') // UZS
    expect(cell(w, 'line-account').attributes('disabled')).toBeDefined()
    expect(pickerLabel(cell(w, 'line-account'))).toBe('10:02')
    expect(cell(w, 'line-currency').text()).toBe('UZS')
    await save(w)
    expect(vi.mocked(inventService.createInventJournal).mock.calls[0]![0]).toMatchObject({
      to_location_id: '1', from_location_id: '0', from_account_id: '4', to_account_id: '3', lines: [{item_id: '5', account_id: '2'}],
    })
    // сброс N/O возвращает собственные значения строк
    await choose(w.find('[data-test=stock-account]'), '')
    expect(cell(w, 'line-account').attributes('disabled')).toBeUndefined()
    expect(pickerLabel(cell(w, 'line-account'))).toBe('10:01')
    expect(cell(w, 'line-currency').text()).toBe('$')
  })

  it('does not send a line account that was never chosen when the stock account is set', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    const w = await mountDialog()
    await choose(w.find('[data-test=stock-account]'), '2')
    await choose(cell(w, 'item'), '5')
    await cell(w, 'qty').setValue('1')
    await save(w)
    expect(vi.mocked(inventService.createInventJournal).mock.calls[0]![0]).toMatchObject({to_account_id: '2', lines: [{item_id: '5', account_id: '0'}]})
  })

  it('opens an existing journal with the stock account and shows it for all lines', async () => {
    const w = await mountDialog(journal('4', {to_account: {id: '3', full_code: '10~02', name: 'Som'}, to_currency: undefined}))
    expect(pickerLabel(w.find('[data-test=stock-account]'))).toBe('10:02')
    expect(cell(w, 'line-account').attributes('disabled')).toBeDefined()
  })

  it('maps the unused location and the stock account violations', async () => {
    vi.mocked(inventService.createInventJournal).mockResolvedValue({journal: undefined, violations: [
      violation('from_location_id', 'error.invent_field_unused'),
      violation('to_account_id', 'error.invent_account_invalid'),
    ]})
    const w = await mountDialog()
    await save(w)
    expect(w.find('[data-test=general-errors]').text()).toBe('This field is not used by the operation and must be empty.')
    expect(w.text()).toContain('A virtual or trading account cannot be used in an inventory journal.')
  })

  it('has the paired entries and stock account labels', async () => {
    const w = await mountDialog()
    expect(w.text()).toContain('Paired entries account')
    expect(w.text()).toContain('Stock account (all lines)')
    expect(w.text()).not.toContain('Header account')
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
      violation('lines[0].account_id', 'error.invent_line_account_required'),
      violation('lines', 'error.invent_lines_currency_mixed', {currencies: 'USD, UZS'}),
    ]})
    const w = await mountDialog()
    await choose(cell(w, 'item'), '5')
    await save(w)
    expect(w.text()).toContain('Select a location.')
    expect(lineRow(w).text()).toContain('The quantity must be greater than zero.')
    expect(lineRow(w).text()).toContain('Select the line account.')
    expect(w.find('[data-test=general-errors]').text()).toBe('The line accounts must have one currency (found: USD, UZS).')
    expect(w.emitted('close')).toBeUndefined()
    await choose(w.find('[data-test=location]'), '1')
    expect(w.text()).not.toContain('Select a location.')
  })

  it('opens the catalogs in pick mode with "..." for counterparty, location and item', async () => {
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

  it('edits an existing journal by id', async () => {
    vi.mocked(inventService.updateInventJournal).mockResolvedValue(ok(journal('4')))
    const w = await mountDialog(journal('4'))
    expect(w.find('.dialog-title-text').text()).toBe('Item receipt journal')
    expect((cell(w, 'qty').element as HTMLInputElement).value).toBe('2,500')
    expect((cell(w, 'amount').element as HTMLInputElement).value).toBe('10,50')
    await save(w)
    expect(vi.mocked(inventService.updateInventJournal).mock.calls[0]![0]).toMatchObject({id: '4', journal: {amount_sum: '1050', lines: [{qty: '2500', amount: '1050'}]}})
  })

  it('opens a posted journal read-only with only the unpost and close buttons', async () => {
    const w = await mountDialog(journal('5', {posted: true, ledger_batch_id: '3'}))
    expect(w.find('.dialog-title-text').text()).toBe('Item receipt journal (posted)')
    expect(w.find('[data-test=view-notice]').exists()).toBe(true)
    expect(w.find('[data-test=counterparty]').element.tagName).toBe('SPAN')
    expect(w.find('[data-test=counterparty]').text()).toBe('A Alpha')
    expect(w.find('[data-test=add-line]').exists()).toBe(false)
    expect(w.find('footer button[type=submit]').exists()).toBe(false)
    expect(w.find('[data-test=save-and-post]').exists()).toBe(false)
    expect(lineRow(w).text()).toContain('Milk')
    expect(lineRow(w).text()).toContain('2,500')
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
        violation('lines[0].counterparty_id', 'error.invent_counterparty_unknown', {id: '5', invent_field: 'counterparty_id'}),
        violation('from_account_id', 'error.invent_header_account_required'),
      ]})
      const w = await mountDialog(journal('9'))
      await saveAndPost(w)
      expect(w.emitted('close')).toBeUndefined()
      expect(w.emitted('saved')![0]).toEqual(['9'])
      expect(w.text()).toContain('Unknown counterparty: 5.')
      expect(w.text()).toContain('Select the account.')
    })
  })
})
