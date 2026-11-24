import {flushPromises} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, counterpartyService, databaseService, inventService, itemService, locationService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {mapInventViolations, useInventForm} from './inventForm'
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

const make = async (j?: ReturnType<typeof journal>) => {
  const form = useInventForm(j)
  await flushPromises()
  return form
}
const ok = (j = journal('1')) => ({journal: j, violations: []})

describe('useInventForm', () => {
  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
    vi.mocked(itemService.listItems).mockResolvedValue({items: itemList})
    vi.mocked(inventService.listInventOperations).mockResolvedValue({operations: [{id: 'income', label: 'Receipt'}]})
    vi.mocked(inventService.resolveInventDefaults).mockResolvedValue({header_account: undefined, header_currency: undefined, items: []})
    await useShell().refreshSettings()
  })

  it('offers only non-virtual, non-trading accounts', async () => {
    const form = await make()
    expect(form.accountChoices.value.map((o) => o.value)).toEqual(['1', '2', '3', '4', '5'])
  })

  it('converts the quantity by the unit denom and the amounts by the line account currency', async () => {
    const form = await make()
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    form.setHeaderAccount('4')
    const [line] = form.lines.value
    await form.setItem(line!, '5') // молоко: denom 1000
    form.setQty(line!, '2,5')
    form.setAccount(line!, '2') // USD, denom 100
    form.setAmount(line!, '10,5')
    form.addLine() // пустая строка не отправляется
    await form.submit()
    const input = vi.mocked(inventService.createInventJournal).mock.calls[0]![0]
    expect(input).toMatchObject({operation_id: 'income', header_account_id: '4', counterparty_id: '0', location_id: '0', amount_sum: '1050'})
    expect(input.lines).toEqual([{item_id: '5', qty: '2500', amount: '1050', account_id: '2'}])
    expect(input.date_time).toMatch(/^\d{14}$/)
  })

  it('limits the quantity input to the unit digits', async () => {
    const form = await make()
    const [line] = form.lines.value
    await form.setItem(line!, '6') // штучный товар: без дроби
    form.setQty(line!, '3,7')
    expect(line!.qty).toBe('3')
  })

  it('computes the sum when the currencies are equal and makes it editable when they differ', async () => {
    const form = await make()
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    form.setHeaderAccount('4') // USD
    const [line] = form.lines.value
    form.setAccount(line!, '2') // USD
    form.setAmount(line!, '10,5')
    form.addLine()
    form.setAccount(form.lines.value[1]!, '4')
    form.setAmount(form.lines.value[1]!, '0,25')
    expect(form.sumEditable.value).toBe(false)
    expect(form.computedSumText.value).toBe('10,75')
    form.setHeaderAccount('3') // UZS
    expect(form.sumEditable.value).toBe(true)
    form.setAmountSum('130000')
    await form.submit()
    expect(vi.mocked(inventService.createInventJournal).mock.calls[0]![0].amount_sum).toBe('130000')
  })

  it('fills an empty header account from the counterparty defaults and keeps an entered one', async () => {
    const form = await make()
    vi.mocked(inventService.resolveInventDefaults).mockResolvedValue({header_account: {id: '4', full_code: '20', name: 'Bank'}, header_currency: usd, items: []})
    await form.setCounterparty('1')
    expect(inventService.resolveInventDefaults).toHaveBeenCalledWith({counterparty_id: '1', item_ids: [], operation_id: 'income', location_id: '0'})
    expect(form.headerAccount.value).toBe('4')
    form.setHeaderAccount('2')
    await form.setCounterparty('3')
    expect(form.headerAccount.value).toBe('2')
  })

  it('fills an empty line account from the item defaults and keeps an entered one', async () => {
    const form = await make()
    vi.mocked(inventService.resolveInventDefaults).mockResolvedValue({
      header_account: undefined, header_currency: undefined, items: [{item_id: '5', account: {id: '2', full_code: '10~01', name: 'Cash'}, currency: usd}],
    })
    const [line] = form.lines.value
    await form.setItem(line!, '5')
    expect(inventService.resolveInventDefaults).toHaveBeenCalledWith({counterparty_id: '0', item_ids: ['5'], operation_id: 'income', location_id: '0'})
    expect(line!.account).toBe('2')
    form.setAccount(line!, '4')
    await form.setItem(line!, '5')
    expect(line!.account).toBe('4')
  })

  it('fills the form from a journal and updates it by id', async () => {
    const form = await make(journal('7'))
    expect(form.counterparty.value).toBe('1')
    expect(form.location.value).toBe('1')
    expect(form.headerAccount.value).toBe('4')
    expect(form.amountSumText.value).toBe('10,50')
    expect(form.lines.value[0]).toMatchObject({item: '5', qty: '2,500', amount: '10,50', account: '2'})
    expect(form.viewOnly.value).toBe(false)
    vi.mocked(inventService.updateInventJournal).mockResolvedValue(ok(journal('7')))
    expect(await form.submit()).toBeTruthy()
    const req = vi.mocked(inventService.updateInventJournal).mock.calls[0]![0]
    expect(req.id).toBe('7')
    expect(req.journal).toMatchObject({counterparty_id: '1', location_id: '1', amount_sum: '1050', lines: [{item_id: '5', qty: '2500', amount: '1050', account_id: '2'}]})
  })

  it('maps violations to the header fields and to lines by the sent index, and keeps them until the field is edited', async () => {
    const form = await make()
    const [first] = form.lines.value
    form.addLine()
    const second = form.lines.value[1]!
    await form.setItem(first!, '5')
    await form.setItem(second, '6')
    vi.mocked(inventService.createInventJournal).mockResolvedValue({journal: undefined, violations: [
      violation('location_id', 'error.invent_location_required'),
      violation('lines[1].qty', 'error.invent_qty_invalid'),
      violation('lines[0].account_id', 'error.invent_line_account_required'),
      violation('lines', 'error.invent_lines_currency_mixed', {currencies: 'USD, UZS'}),
    ]})
    expect(await form.submit()).toBeUndefined()
    expect(form.headerError('location_id')).toBe('Select a location.')
    expect(form.lineError(second, 'qty')).toBe('The quantity must be greater than zero.')
    expect(form.lineError(first!, 'account_id')).toBe('Select the line account.')
    expect(form.lineError(first!, 'qty')).toBe('')
    expect(form.generalErrors.value).toEqual(['The line accounts must have one currency (found: USD, UZS).'])
    form.setLocation('1')
    form.setQty(second, '1')
    expect(form.headerError('location_id')).toBe('')
    expect(form.lineError(second, 'qty')).toBe('')
    expect(form.lineError(first!, 'account_id')).not.toBe('')
  })

  it('shows an RPC error in the error dialog', async () => {
    const form = await make()
    vi.mocked(inventService.createInventJournal).mockRejectedValue(new Error('boom'))
    expect(await form.submit()).toBeUndefined()
    expect(useDialogs().message.value?.text).toContain('boom')
  })

  it('posts after saving and keeps the saved journal when posting has violations', async () => {
    const form = await make()
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok(journal('9')))
    vi.mocked(inventService.updateInventJournal).mockResolvedValue(ok(journal('9')))
    vi.mocked(inventService.postInventJournal).mockResolvedValueOnce({journal: undefined, violations: [
      violation('lines[0].counterparty_id', 'error.batch_counterparty_required', {invent_field: 'counterparty_id'}),
      violation('header_account_id', 'error.invent_trading_account_missing', {currency_id: 'USD'}),
    ]}).mockResolvedValueOnce(ok(journal('9', {posted: true, ledger_batch_id: '5'})))
    expect(await form.submitAndPost()).toEqual({id: '9', posted: false})
    expect(form.headerError('counterparty_id')).toContain('counterparty')
    expect(form.headerError('header_account_id')).toBe('Currency USD has no trading account.')
    expect(await form.submitAndPost()).toEqual({id: '9', posted: true})
    expect(inventService.createInventJournal).toHaveBeenCalledTimes(1)
    expect(vi.mocked(inventService.updateInventJournal).mock.calls[0]![0].id).toBe('9')
    expect(form.viewOnly.value).toBe(true)
  })

  it('opens a posted journal read-only and does not save it; cancelling the posting makes it editable', async () => {
    const form = await make(journal('3', {posted: true, ledger_batch_id: '5'}))
    expect(form.viewOnly.value).toBe(true)
    expect(await form.submit()).toBeUndefined()
    expect(inventService.updateInventJournal).not.toHaveBeenCalled()
    vi.mocked(inventService.unpostInventJournal).mockResolvedValue(ok(journal('3')))
    expect(await form.unpost()).toBe(true)
    expect(inventService.unpostInventJournal).toHaveBeenCalledWith({id: '3'})
    expect(form.viewOnly.value).toBe(false)
  })
})

describe('mapInventViolations', () => {
  it('maps posting violations with invent_field to the journal field', () => {
    const mapped = mapInventViolations([
      violation('lines[0].counterparty_id', 'error.batch_counterparty_required', {invent_field: 'counterparty_id'}),
      violation('lines[1].account_id', 'error.batch_x', {invent_field: 'lines[1].account_id'}),
      violation('header_account_id', 'error.invent_header_account_required'),
    ])
    expect(mapped.map((v) => v.field)).toEqual(['counterparty_id', 'lines[1].account_id', 'header_account_id'])
  })
})
