import {flushPromises} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, counterpartyService, databaseService, inventService, itemService, locationService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {toStamp} from '@/format/datetime'
import {useShell} from '@/shell/store'
import {mapInventViolations, useInventForm} from './inventForm'
import {correctionJournal, counterparties, exchangeAccounts, itemList, journal, locationList, settings, transferJournal, usd, violation} from './testData'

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
    vi.mocked(inventService.resolveInventDefaults).mockResolvedValue({pair_account: undefined, pair_currency: undefined, items: []})
    await useShell().refreshSettings()
  })

  it('offers only non-virtual, non-trading accounts', async () => {
    const form = await make()
    expect(form.accountChoices.value.map((o) => o.value)).toEqual(['1', '2', '3', '4', '5'])
  })

  it('converts the quantity by the unit denom and the amounts by the line account currency', async () => {
    const form = await make()
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    form.setPairAccount('4')
    const [line] = form.lines.value
    await form.setItem(line!, '5') // молоко: denom 1000
    form.setQty(line!, '2,5')
    form.setAccount(line!, '2') // USD, denom 100
    form.setAmount(line!, '10,5')
    form.addLine() // пустая строка не отправляется
    await form.submit()
    const input = vi.mocked(inventService.createInventJournal).mock.calls[0]![0]
    expect(input).toMatchObject({operation_id: 'income', from_account_id: '4', to_account_id: '0', counterparty_id: '0', from_location_id: '0', to_location_id: '0', amount_sum: '1050'})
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
    form.setPairAccount('4') // USD
    const [line] = form.lines.value
    form.setAccount(line!, '2') // USD
    form.setAmount(line!, '10,5')
    form.addLine()
    form.setAccount(form.lines.value[1]!, '4')
    form.setAmount(form.lines.value[1]!, '0,25')
    expect(form.sumEditable.value).toBe(false)
    expect(form.computedSumText.value).toBe('10,75')
    form.setPairAccount('3') // UZS
    expect(form.sumEditable.value).toBe(true)
    form.setAmountSum('130000')
    await form.submit()
    expect(vi.mocked(inventService.createInventJournal).mock.calls[0]![0].amount_sum).toBe('130000')
  })

  it('fills an empty header account from the counterparty defaults and keeps an entered one', async () => {
    const form = await make()
    vi.mocked(inventService.resolveInventDefaults).mockResolvedValue({pair_account: {id: '4', full_code: '20', name: 'Bank'}, pair_currency: usd, items: []})
    await form.setCounterparty('1')
    expect(inventService.resolveInventDefaults).toHaveBeenCalledWith({counterparty_id: '1', item_ids: [], operation_id: 'income', location_id: '0'})
    expect(form.pairAccount.value).toBe('4')
    form.setPairAccount('2')
    await form.setCounterparty('3')
    expect(form.pairAccount.value).toBe('2')
  })

  it('fills an empty line account from the item defaults and keeps an entered one', async () => {
    const form = await make()
    vi.mocked(inventService.resolveInventDefaults).mockResolvedValue({
      pair_account: undefined, pair_currency: undefined, items: [{item_id: '5', account: {id: '2', full_code: '10~01', name: 'Cash'}, currency: usd}],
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
    expect(form.pairAccount.value).toBe('4')
    expect(form.amountSumText.value).toBe('10,50')
    expect(form.lines.value[0]).toMatchObject({item: '5', qty: '2,500', amount: '10,50', account: '2'})
    expect(form.viewOnly.value).toBe(false)
    vi.mocked(inventService.updateInventJournal).mockResolvedValue(ok(journal('7')))
    expect(await form.submit()).toBeTruthy()
    const req = vi.mocked(inventService.updateInventJournal).mock.calls[0]![0]
    expect(req.id).toBe('7')
    expect(req.journal).toMatchObject({counterparty_id: '1', to_location_id: '1', from_location_id: '0', amount_sum: '1050', lines: [{item_id: '5', qty: '2500', amount: '1050', account_id: '2'}]})
  })

  it('maps violations to the header fields and to lines by the sent index, and keeps them until the field is edited', async () => {
    const form = await make()
    const [first] = form.lines.value
    form.addLine()
    const second = form.lines.value[1]!
    await form.setItem(first!, '5')
    await form.setItem(second, '6')
    vi.mocked(inventService.createInventJournal).mockResolvedValue({journal: undefined, violations: [
      violation('to_location_id', 'error.invent_location_required'),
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
      violation('from_account_id', 'error.invent_trading_account_missing', {currency_id: 'USD'}),
    ]}).mockResolvedValueOnce(ok(journal('9', {posted: true, ledger_batch_id: '5'})))
    expect(await form.submitAndPost()).toEqual({id: '9', posted: false})
    expect(form.headerError('counterparty_id')).toContain('counterparty')
    expect(form.headerError('pair_account_id')).toBe('Currency USD has no trading account.')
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

describe('useInventForm of a transfer', () => {
  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
    vi.mocked(itemService.listItems).mockResolvedValue({items: itemList})
    vi.mocked(inventService.listInventOperations).mockResolvedValue({operations: [{id: 'transfer', label: 'Transfer'}]})
    await useShell().refreshSettings()
  })

  it('fills the form from a transfer and sends the source, the destination and no line account', async () => {
    const form = useInventForm(transferJournal('7'))
    await flushPromises()
    expect(form.operationId.value).toBe('transfer')
    expect([form.location.value, form.stockAccount.value, form.toLocation.value, form.pairAccount.value]).toEqual(['1', '2', '2', '4'])
    expect(form.counterparty.value).toBe('')
    expect(form.lines.value[0]).toMatchObject({item: '5', qty: '2,500', amount: '10,50', account: ''})
    vi.mocked(inventService.updateInventJournal).mockResolvedValue(ok(transferJournal('7')))
    expect(await form.submit()).toBeTruthy()
    expect(vi.mocked(inventService.updateInventJournal).mock.calls[0]![0].journal).toMatchObject({
      operation_id: 'transfer', counterparty_id: '0', from_location_id: '1', to_location_id: '2', from_account_id: '2', to_account_id: '4', amount_sum: '1050',
      lines: [{item_id: '5', qty: '2500', amount: '1050', account_id: '0'}],
    })
  })

  it('detects the same source and destination by the location and the account', async () => {
    const form = useInventForm(undefined, 'transfer')
    await flushPromises()
    expect(form.sameEndpoints.value).toBe(false)
    form.setLocation('1')
    form.setStockAccount('2')
    form.setToLocation('1')
    expect(form.sameEndpoints.value).toBe(false)
    form.setPairAccount('2')
    expect(form.sameEndpoints.value).toBe(true)
    form.setToLocation('2')
    expect(form.sameEndpoints.value).toBe(false)
    // у поступления предупреждения нет
    const income = useInventForm(journal('1'))
    expect(income.sameEndpoints.value).toBe(false)
  })

  it('uses the source account currency for the lines and makes the sum editable when the destination currency differs', async () => {
    const form = useInventForm(undefined, 'transfer')
    await flushPromises()
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok(transferJournal('9')))
    form.setLocation('1')
    form.setToLocation('2')
    form.setStockAccount('2') // USD
    form.setPairAccount('4') // USD
    const [line] = form.lines.value
    await form.setItem(line!, '5')
    form.setQty(line!, '1')
    form.setAmount(line!, '10,5')
    expect(form.lineCurrency(line!)?.id).toBe('USD')
    expect(form.sumEditable.value).toBe(false)
    expect(form.computedSumText.value).toBe('10,50')
    form.setPairAccount('3') // UZS
    expect(form.sumEditable.value).toBe(true)
    form.setAmountSum('130000')
    await form.submit()
    expect(inventService.resolveInventDefaults).not.toHaveBeenCalled()
    expect(vi.mocked(inventService.createInventJournal).mock.calls[0]![0]).toMatchObject({amount_sum: '130000', lines: [{amount: '1050', account_id: '0'}]})
  })

  it('shows the violations of the destination location and clears them on edit', async () => {
    const form = useInventForm(undefined, 'transfer')
    await flushPromises()
    vi.mocked(inventService.createInventJournal).mockResolvedValue({journal: undefined, violations: [violation('to_location_id', 'error.invent_location_required')]})
    await form.submit()
    expect(form.headerError('to_location_id')).toBe('Select a location.')
    expect(form.headerError('location_id')).toBe('')
    form.setToLocation('2')
    expect(form.headerError('to_location_id')).toBe('')
  })
})

describe('useInventForm of a correction', () => {
  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
    vi.mocked(itemService.listItems).mockResolvedValue({items: itemList})
    vi.mocked(inventService.listInventOperations).mockResolvedValue({operations: [{id: 'correction', label: 'Correction'}]})
    vi.mocked(inventService.resolveInventDefaults).mockResolvedValue({pair_account: {id: '4', full_code: '20', name: 'Bank'}, pair_currency: usd, items: []})
    await useShell().refreshSettings()
  })

  it('fills the form from a correction: negative quantity, amount and total round-trip through the minimal units', async () => {
    const form = useInventForm(correctionJournal('7'))
    await flushPromises()
    expect(form.operationId.value).toBe('correction')
    // склад - from_location; парный счет излишков (from_account) - stockAccount, недостач (to_account) - pairAccount
    expect([form.location.value, form.stockAccount.value, form.pairAccount.value, form.toLocation.value]).toEqual(['1', '4', '', ''])
    expect(form.lines.value[0]).toMatchObject({item: '5', qty: '-2,500', amount: '-10,50', account: '2'})
    expect(form.amountSumText.value).toBe('-10,50')
    expect(form.effectiveAccount(form.lines.value[0]!)).toBe('2')
    expect(form.lineCurrency(form.lines.value[0]!)?.id).toBe('USD')
    vi.mocked(inventService.updateInventJournal).mockResolvedValue(ok(correctionJournal('7')))
    expect(await form.submit()).toBeTruthy()
    expect(vi.mocked(inventService.updateInventJournal).mock.calls[0]![0].journal).toMatchObject({
      operation_id: 'correction', counterparty_id: '0', from_location_id: '1', to_location_id: '0', from_account_id: '4', to_account_id: '0', amount_sum: '-1050',
      lines: [{item_id: '5', qty: '-2500', amount: '-1050', account_id: '2'}],
    })
  })

  it('does not apply a header stock account to the lines and does not fill the pair accounts from the counterparty', async () => {
    const form = useInventForm(undefined, 'correction')
    await flushPromises()
    form.setStockAccount('4')
    expect(form.effectiveAccount({account: '3'})).toBe('3')
    await form.setCounterparty('1')
    expect(inventService.resolveInventDefaults).not.toHaveBeenCalled()
    expect(form.pairAccount.value).toBe('')
  })

  it('takes the sum currency from the set pair account, warns about different pair currencies and makes the sum editable', async () => {
    const form = useInventForm(undefined, 'correction')
    await flushPromises()
    form.setLocation('1')
    const [line] = form.lines.value
    await form.setItem(line!, '5')
    form.setAccount(line!, '2') // USD
    form.setQty(line!, '-1')
    form.setAmount(line!, '-2,5')
    expect(form.pairCurrencyMismatch.value).toBe(false)
    expect(form.sumEditable.value).toBe(false)
    expect(form.computedSumText.value).toBe('-2,50')
    form.setPairAccount('4') // недостачи, USD
    expect(form.pairCurrency.value?.id).toBe('USD')
    form.setStockAccount('3') // излишки, UZS: валюта суммы - излишков
    expect(form.pairCurrency.value?.id).toBe('UZS')
    expect(form.pairCurrencyMismatch.value).toBe(true)
    expect(form.sumEditable.value).toBe(true)
    form.setAmountSum('-30000')
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok(correctionJournal('9')))
    await form.submit()
    expect(vi.mocked(inventService.createInventJournal).mock.calls[0]![0]).toMatchObject({from_account_id: '3', to_account_id: '4', amount_sum: '-30000'})
    // и для поступления предупреждения о парных счетах нет
    expect(useInventForm(journal('1')).pairCurrencyMismatch.value).toBe(false)
  })

  it('shows the violations at the form fields and clears them on edit', async () => {
    const form = useInventForm(undefined, 'correction')
    await flushPromises()
    vi.mocked(inventService.createInventJournal).mockResolvedValue({journal: undefined, violations: [
      violation('to_location_id', 'error.invent_location_mismatch'),
      violation('from_account_id', 'error.invent_pair_currency_mismatch', {currencies: 'USD, UZS'}),
      violation('lines[0].amount', 'error.invent_line_sign_mismatch'),
    ]})
    const [line] = form.lines.value
    await form.setItem(line!, '5')
    await form.submit()
    expect(form.headerError('location_id')).toBe('The second location must be empty or equal to the first one.')
    expect(form.headerError('stock_account_id')).toContain('USD, UZS')
    expect(form.lineError(line!, 'amount')).toBe('The quantity and the amount must not have opposite signs.')
    form.setAmount(line!, '1')
    expect(form.lineError(line!, 'amount')).toBe('')
    form.setLocation('1')
    expect(form.headerError('location_id')).toBe('')
  })
})

describe('mapInventViolations', () => {
  it('maps posting violations with invent_field to the journal field', () => {
    const mapped = mapInventViolations([
      violation('lines[0].counterparty_id', 'error.batch_counterparty_required', {invent_field: 'counterparty_id'}),
      violation('lines[1].account_id', 'error.batch_x', {invent_field: 'lines[1].account_id'}),
      violation('from_account_id', 'error.invent_header_account_required'),
    ])
    expect(mapped.map((v) => v.field)).toEqual(['counterparty_id', 'lines[1].account_id', 'pair_account_id'])
  })

  it('maps the from_/to_ journal fields to the form fields per operation', () => {
    const fields = ['to_location_id', 'from_location_id', 'from_account_id', 'to_account_id', 'amount_sum', 'lines', 'lines[0].qty']
    const map = (op: string) => mapInventViolations(fields.map((f) => violation(f, 'error.x')), op).map((v) => v.field)
    expect(map('income')).toEqual(['location_id', 'unused_location_id', 'pair_account_id', 'stock_account_id', 'amount_sum', 'lines', 'lines[0].qty'])
    expect(map('writeoff')).toEqual(['unused_location_id', 'location_id', 'stock_account_id', 'pair_account_id', 'amount_sum', 'lines', 'lines[0].qty'])
    // перемещение: источник - location_id/stock_account_id, получатель - to_location_id/pair_account_id
    expect(map('transfer')).toEqual(['to_location_id', 'location_id', 'stock_account_id', 'pair_account_id', 'amount_sum', 'lines', 'lines[0].qty'])
    // корректировка: склад один (to_location_id показывается у него), from_account_id - счет излишков, to_account_id - счет недостач
    expect(map('correction')).toEqual(['location_id', 'location_id', 'stock_account_id', 'pair_account_id', 'amount_sum', 'lines', 'lines[0].qty'])
  })

  it('maps invent_field of a posting violation by the operation', () => {
    const v = violation('lines[2].account_id', 'error.x', {invent_field: 'to_account_id'})
    expect(mapInventViolations([v], 'income')[0]!.field).toBe('stock_account_id')
    expect(mapInventViolations([v], 'writeoff')[0]!.field).toBe('pair_account_id')
    expect(mapInventViolations([v], 'transfer')[0]!.field).toBe('pair_account_id')
    expect(mapInventViolations([v], 'correction')[0]!.field).toBe('pair_account_id')
    const loc = violation('lines[0].qty', 'error.x', {invent_field: 'from_location_id'})
    expect(mapInventViolations([loc], 'correction')[0]!.field).toBe('location_id')
  })

  describe('date and time field', () => {
    const sendWith = async (text: string) => {
      const form = await make()
      vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
      form.setDateTime(text)
      await form.submit()
      return {form, input: vi.mocked(inventService.createInventJournal).mock.calls[0]?.[0]}
    }

    it('sends the typed date and time as a UTC stamp', async () => {
      const {input} = await sendWith('25.11.2026 10:49')
      expect(input?.date_time).toBe(toStamp(new Date(2026, 10, 25, 10, 49, 0)))
    })

    it('accepts digits-only input', async () => {
      const {input} = await sendWith('251120261049')
      expect(input?.date_time).toBe(toStamp(new Date(2026, 10, 25, 10, 49, 0)))
    })

    it('sends "0" (now) for an empty text', async () => {
      const {input} = await sendWith('')
      expect(input?.date_time).toBe('0')
    })

    it('does not send an unparsable text and reports the field invalid', async () => {
      const {form, input} = await sendWith('nonsense')
      expect(input).toBeUndefined()
      expect(form.dateTimeValid.value).toBe(false)
      expect(form.dateTimeHint.value).toContain('DD.MM.YYYY hh:mm')
    })
  })
})
