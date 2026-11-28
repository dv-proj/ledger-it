import {flushPromises} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, counterpartyService, databaseService, exchangeRateService, inventService, itemService, locationService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {CORRECTION_OPERATION, mapInventViolations, TRANSFER_OPERATION, useInventForm, WRITEOFF_OPERATION} from './inventForm'
import {correctionJournal, counterparties, exchangeAccounts, itemList, journal, kwd, locationList, settings, transferJournal, usd, uzs, violation, writeoffJournal} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn(), listDatabaseCurrencies: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  counterpartyService: {listCounterparties: vi.fn()},
  locationService: {listLocations: vi.fn()},
  itemService: {listItems: vi.fn()},
  exchangeRateService: {resolveRate: vi.fn()},
  inventService: {
    listInventOperations: vi.fn(), resolveInventDefaults: vi.fn(), createInventJournal: vi.fn(), updateInventJournal: vi.fn(),
    postInventJournal: vi.fn(), unpostInventJournal: vi.fn(),
  },
}))

// Счета: 2 - 10:01 (USD), 3 - 10:02 (UZS), 4 - 20 (USD), 5 - 30 (KWD); склады: W1 (1) - счет 10:01 (USD), W2 (2) - счет 10:02 (UZS)
const make = async (j?: ReturnType<typeof journal>, operation?: string) => {
  const form = useInventForm(j, operation)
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
    vi.mocked(databaseService.listDatabaseCurrencies).mockResolvedValue({currencies: [usd, uzs, kwd]})
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
    vi.mocked(itemService.listItems).mockResolvedValue({items: itemList})
    vi.mocked(inventService.listInventOperations).mockResolvedValue({operations: [{id: 'income', label: 'Receipt'}]})
    vi.mocked(inventService.resolveInventDefaults).mockResolvedValue({pair_account: undefined, pair_currency: undefined})
    // 1 цент = 130 UZS
    vi.mocked(exchangeRateService.resolveRate).mockResolvedValue({found: true, from_amount: '1', to_amount: '130'})
    await useShell().refreshSettings()
  })

  it('offers only non-virtual, non-trading accounts', async () => {
    const form = await make()
    expect(form.accountChoices.value.map((o) => o.value)).toEqual(['1', '2', '3', '4', '5'])
  })

  it('sends a receipt: the journal currency, the pair account, the location and lines without accounts in minimal units', async () => {
    const form = await make()
    vi.mocked(inventService.createInventJournal).mockResolvedValue(ok())
    expect(form.currencyId.value).toBe('USD') // валюта БД по умолчанию
    form.setPairAccount('4')
    form.setLocation('1')
    const [line] = form.lines.value
    form.setItem(line!, '5') // молоко: denom 1000
    form.setQty(line!, '2,5')
    form.setAmount(line!, '10,5')
    form.addLine() // пустая строка не отправляется
    await form.submit()
    const input = vi.mocked(inventService.createInventJournal).mock.calls[0]![0]
    expect(input).toMatchObject({operation_id: 'income', currency_id: 'USD', from_account_id: '4', to_account_id: '0', counterparty_id: '0', from_location_id: '0', to_location_id: '1', amount_sum: '1050'})
    expect(input.lines).toEqual([{item_id: '5', qty: '2500', amount: '1050'}])
    expect(input.date_time).toMatch(/^\d{14}$/)
  })

  it('limits the quantity input to the unit digits', async () => {
    const form = await make()
    const [line] = form.lines.value
    form.setItem(line!, '6') // штучный товар: без дроби
    form.setQty(line!, '3,7')
    expect(line!.qty).toBe('3')
  })

  it('takes the location currency as the receipt currency, lets the user change it and uses its digits for the lines', async () => {
    const form = await make()
    form.setLocation('2') // W2 - UZS
    expect(form.currencyId.value).toBe('UZS')
    expect(form.amountDigits.value).toBe(0)
    form.setCurrency('KWD')
    expect(form.journalCurrency.value?.id).toBe('KWD')
    expect(form.amountDigits.value).toBe(3)
  })

  it('shows the second amount of a receipt in the currency of the location or the pair account that differs from the journal currency', async () => {
    const form = await make()
    form.setLocation('1') // USD
    form.setPairAccount('4') // USD
    form.setAmount(form.lines.value[0]!, '1,5')
    await flushPromises()
    expect(form.sums.visible.value).toBe(false)
    form.setPairAccount('3') // UZS
    await flushPromises()
    expect(form.secondCurrency.value?.id).toBe('UZS')
    expect(exchangeRateService.resolveRate).toHaveBeenCalledWith(expect.objectContaining({from_currency_id: 'USD', to_currency_id: 'UZS'}))
    expect(form.sums.minor()).toBe('19500')
    form.setAmountSum('30000')
    expect(form.buildInput().input.amount_sum).toBe('30000')
  })

  it('fills an empty pair account from the counterparty defaults by the journal currency and the location; keeps an entered one', async () => {
    const form = await make()
    form.setLocation('2')
    vi.mocked(inventService.resolveInventDefaults).mockResolvedValue({pair_account: {id: '3', full_code: '10~02', name: 'Som'}, pair_currency: uzs})
    await form.setCounterparty('1')
    expect(inventService.resolveInventDefaults).toHaveBeenCalledWith({counterparty_id: '1', operation_id: 'income', location_id: '2', currency_id: 'UZS'})
    expect(form.pairAccount.value).toBe('3')
    form.setPairAccount('2')
    await form.setCounterparty('3')
    expect(form.pairAccount.value).toBe('2')
  })

  it('fills the form from a journal and updates it by id', async () => {
    const form = await make(journal('7', {note: 'n', amount_currency: uzs, amount_sum: '200000', from_account: {id: '3', full_code: '10~02', name: 'Som'}, from_currency: uzs}))
    vi.mocked(inventService.updateInventJournal).mockResolvedValue(ok(journal('7')))
    expect(form.note.value).toBe('n')
    expect(form.location.value).toBe('1')
    expect(form.pairAccount.value).toBe('3')
    expect(form.currencyId.value).toBe('USD')
    expect(form.lines.value[0]).toMatchObject({item: '5', qty: '2,500', amount: '10,50'})
    // курс документа - из сохраненных сумм, справочник не спрашивается
    expect(form.sums.text.value).toBe('200000')
    expect(exchangeRateService.resolveRate).not.toHaveBeenCalled()
    await form.submit()
    expect(vi.mocked(inventService.updateInventJournal).mock.calls[0]![0]).toMatchObject({id: '7', journal: {currency_id: 'USD', from_account_id: '3', to_location_id: '1', amount_sum: '200000'}})
  })

  it('maps violations to the header fields and to lines by the sent index, and keeps them until the field is edited', async () => {
    const form = await make()
    vi.mocked(inventService.createInventJournal).mockResolvedValue({journal: undefined, violations: [
      violation('from_account_id', 'error.invent_header_account_required'),
      violation('currency_id', 'error.invent_currency_unknown'),
      violation('to_location_id', 'error.location_account_required', {location: 'W1'}),
      violation('lines[0].qty', 'error.invent_qty_invalid'),
      violation('lines', 'error.invent_lines_required'),
    ]})
    form.setItem(form.lines.value[0]!, '5')
    await form.submit()
    expect(form.headerError('pair_account_id')).not.toBe('')
    expect(form.headerError('currency_id')).toBe('The journal currency does not exist.')
    expect(form.headerError('location_id')).toBe('Location W1 has no stock account.')
    expect(form.lineError(form.lines.value[0]!, 'qty')).not.toBe('')
    expect(form.generalErrors.value).toHaveLength(1)
    form.setCurrency('UZS')
    expect(form.headerError('currency_id')).toBe('')
  })

  it('does not change a posted journal', async () => {
    const form = await make(journal('1', {posted: true}))
    await form.setCounterparty('3')
    expect(inventService.resolveInventDefaults).not.toHaveBeenCalled()
    expect(await form.submit()).toBeUndefined()
  })
})

describe('useInventForm of a writeoff', () => {
  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
    vi.mocked(itemService.listItems).mockResolvedValue({items: itemList})
    vi.mocked(inventService.listInventOperations).mockResolvedValue({operations: []})
    vi.mocked(inventService.resolveInventDefaults).mockResolvedValue({pair_account: undefined, pair_currency: undefined})
    vi.mocked(exchangeRateService.resolveRate).mockResolvedValue({found: false, from_amount: '0', to_amount: '0'})
    await useShell().refreshSettings()
  })

  it('takes the journal currency from the location and the second currency from the pair account', async () => {
    const form = await make(undefined, WRITEOFF_OPERATION)
    form.setLocation('2') // UZS
    form.setPairAccount('4') // USD
    await flushPromises()
    expect(form.journalCurrency.value?.id).toBe('UZS')
    expect(form.secondCurrency.value?.id).toBe('USD')
    expect(form.sums.visible.value).toBe(true)
    // курса нет - вторая сумма 0
    expect(form.sums.minor()).toBe('0')
    await form.setCounterparty('1')
    expect(inventService.resolveInventDefaults).toHaveBeenCalledWith({counterparty_id: '1', operation_id: 'writeoff', location_id: '2', currency_id: ''})
    const input = form.buildInput().input
    expect(input).toMatchObject({from_location_id: '2', to_location_id: '0', from_account_id: '0', to_account_id: '4', currency_id: ''})
  })

  it('opens a saved writeoff with the location currency taken from the journal before the locations load', async () => {
    vi.mocked(locationService.listLocations).mockReturnValue(new Promise(() => {}))
    const form = await make(writeoffJournal('3', {currency: uzs, from_location_currency: uzs, lines_sum: '1050', lines: []}))
    expect(form.journalCurrency.value?.id).toBe('UZS')
    expect(form.pairAccount.value).toBe('4')
  })
})

describe('useInventForm of a transfer', () => {
  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
    vi.mocked(itemService.listItems).mockResolvedValue({items: itemList})
    vi.mocked(inventService.listInventOperations).mockResolvedValue({operations: []})
    vi.mocked(exchangeRateService.resolveRate).mockResolvedValue({found: true, from_amount: '1', to_amount: '130'})
    await useShell().refreshSettings()
  })

  it('fills the form from a transfer and sends the source and the destination without accounts and counterparty', async () => {
    const form = await make(transferJournal('5'))
    vi.mocked(inventService.updateInventJournal).mockResolvedValue(ok(transferJournal('5')))
    expect(form.location.value).toBe('1')
    expect(form.toLocation.value).toBe('2')
    await form.submit()
    expect(vi.mocked(inventService.updateInventJournal).mock.calls[0]![0].journal).toMatchObject({
      operation_id: 'transfer', counterparty_id: '0', from_location_id: '1', to_location_id: '2', from_account_id: '0', to_account_id: '0', currency_id: '',
    })
  })

  it('detects the same source and destination by the location', async () => {
    const form = await make(undefined, TRANSFER_OPERATION)
    form.setLocation('1')
    form.setToLocation('2')
    expect(form.sameEndpoints.value).toBe(false)
    form.setToLocation('1')
    expect(form.sameEndpoints.value).toBe(true)
  })

  it('uses the source location currency for the lines and the destination currency for the second amount', async () => {
    const form = await make(undefined, TRANSFER_OPERATION)
    form.setLocation('1') // USD
    form.setToLocation('2') // UZS
    form.setAmount(form.lines.value[0]!, '2')
    await flushPromises()
    expect(form.journalCurrency.value?.id).toBe('USD')
    expect(form.secondCurrency.value?.id).toBe('UZS')
    expect(form.sums.minor()).toBe('26000')
  })
})

describe('useInventForm of a correction', () => {
  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
    vi.mocked(itemService.listItems).mockResolvedValue({items: itemList})
    vi.mocked(inventService.listInventOperations).mockResolvedValue({operations: []})
    vi.mocked(exchangeRateService.resolveRate).mockResolvedValue({found: true, from_amount: '1', to_amount: '130'})
    await useShell().refreshSettings()
  })

  it('fills the form from a correction: negative quantity, amount and total round-trip through the minimal units', async () => {
    const form = await make(correctionJournal('8'))
    vi.mocked(inventService.updateInventJournal).mockResolvedValue(ok(correctionJournal('8')))
    expect(form.lines.value[0]).toMatchObject({qty: '-2,500', amount: '-10,50'})
    expect(form.surplusAccount.value).toBe('4')
    expect(form.linesSumText.value).toBe('-10,50')
    await form.submit()
    expect(vi.mocked(inventService.updateInventJournal).mock.calls[0]![0].journal).toMatchObject({
      operation_id: 'correction', from_location_id: '1', to_location_id: '0', from_account_id: '4', to_account_id: '0', amount_sum: '-1050',
      lines: [{item_id: '5', qty: '-2500', amount: '-1050'}],
    })
  })

  it('does not fill the pair accounts from the counterparty', async () => {
    const form = await make(undefined, CORRECTION_OPERATION)
    await form.setCounterparty('1')
    expect(inventService.resolveInventDefaults).not.toHaveBeenCalled()
  })

  it('takes the second currency from the set pair account, warns about different pair currencies and keeps the sign', async () => {
    const form = await make(undefined, CORRECTION_OPERATION)
    form.setLocation('1') // USD
    form.setPairAccount('3') // недостачи: UZS
    form.setAmount(form.lines.value[0]!, '-1')
    await flushPromises()
    expect(form.secondCurrency.value?.id).toBe('UZS')
    expect(form.sums.minor()).toBe('-13000')
    form.setSurplusAccount('5') // излишки: KWD
    expect(form.pairCurrencyMismatch.value).toBe(true)
    expect(form.secondCurrency.value?.id).toBe('KWD')
  })

  it('shows the violations at the form fields and clears them on edit', async () => {
    const form = await make(undefined, CORRECTION_OPERATION)
    vi.mocked(inventService.createInventJournal).mockResolvedValue({journal: undefined, violations: [
      violation('from_account_id', 'error.invent_header_account_required'),
      violation('to_account_id', 'error.invent_pair_currency_mismatch', {currencies: 'USD,UZS'}),
      violation('to_location_id', 'error.invent_location_mismatch'),
    ]})
    form.setItem(form.lines.value[0]!, '5')
    await form.submit()
    expect(form.headerError('surplus_account_id')).not.toBe('')
    expect(form.headerError('pair_account_id')).not.toBe('')
    expect(form.headerError('location_id')).not.toBe('')
    form.setSurplusAccount('4')
    expect(form.headerError('surplus_account_id')).toBe('')
  })
})

describe('mapInventViolations', () => {
  it('maps the from_/to_ journal fields to the form fields per operation', () => {
    const vs = ['from_location_id', 'to_location_id', 'from_account_id', 'to_account_id', 'amount_sum', 'currency_id'].map((f) => violation(f, 'k'))
    const fields = (op: string) => mapInventViolations(vs, op).map((v) => v.field)
    expect(fields('income')).toEqual(['unused_location_id', 'location_id', 'pair_account_id', 'unused_account_id', 'amount_sum', 'currency_id'])
    expect(fields('writeoff')).toEqual(['location_id', 'unused_location_id', 'unused_account_id', 'pair_account_id', 'amount_sum', 'currency_id'])
    expect(fields('transfer')).toEqual(['location_id', 'to_location_id', 'unused_account_id', 'unused_account_id', 'amount_sum', 'currency_id'])
    expect(fields('correction')).toEqual(['location_id', 'location_id', 'surplus_account_id', 'pair_account_id', 'amount_sum', 'currency_id'])
  })

  it('maps invent_field of a posting violation by the operation', () => {
    const v = violation('lines[0].amount', 'error.batch_counterparty_required', {invent_field: 'to_account_id'})
    expect(mapInventViolations([v], 'writeoff')[0]!.field).toBe('pair_account_id')
    expect(mapInventViolations([violation('lines[1].qty', 'k')], 'income')[0]!.field).toBe('lines[1].qty')
  })
})
