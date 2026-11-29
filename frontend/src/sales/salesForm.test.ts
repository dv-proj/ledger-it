import {flushPromises} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, counterpartyService, databaseService, exchangeRateService, itemService, locationService, salesService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {toStamp} from '@/format/datetime'
import {useShell} from '@/shell/store'
import {useSalesForm} from './salesForm'
import {counterparties, exchangeAccounts, itemList, locationList, sales, salesLine, settings, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  counterpartyService: {listCounterparties: vi.fn()},
  locationService: {listLocations: vi.fn()},
  itemService: {listItems: vi.fn()},
  salesService: {resolveSalesDefaults: vi.fn(), createSalesTable: vi.fn(), updateSalesTable: vi.fn(), postSalesTable: vi.fn(), unpostSalesTable: vi.fn()},
  exchangeRateService: {resolveRate: vi.fn()},
}))

const make = async (p?: ReturnType<typeof sales>) => {
  const form = useSalesForm(p)
  await flushPromises()
  return form
}
const ok = (p = sales('1')) => ({sales_table: p, violations: []})

describe('useSalesForm', () => {
  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
    vi.mocked(itemService.listItems).mockResolvedValue({items: itemList})
    vi.mocked(salesService.resolveSalesDefaults).mockResolvedValue({account: undefined, currency: undefined})
    vi.mocked(exchangeRateService.resolveRate).mockResolvedValue({found: true, from_amount: '1', to_amount: '130'})
    await useShell().refreshSettings()
  })

  it('offers only non-virtual, non-trading accounts', async () => {
    const form = await make()
    expect(form.accountChoices.value.map((o) => o.value)).toEqual(['1', '2', '3', '4', '5'])
  })

  it('converts the quantity by the unit denom and the revenue by the header account currency; sends only item, quantity and revenue', async () => {
    vi.mocked(salesService.createSalesTable).mockResolvedValue(ok())
    const form = await make()
    form.setAccount('4') // USD, denom 100
    const [line] = form.lines.value
    form.setItem(line!, '5') // молоко: denom 1000
    form.setQty(line!, '2,5')
    form.setAmount(line!, '10,5')
    form.addLine() // пустая строка не отправляется
    await form.submit()
    const input = vi.mocked(salesService.createSalesTable).mock.calls[0]![0]
    expect(input).toMatchObject({account_id: '4', counterparty_id: '0', location_id: '0', location_amount: '1050'})
    expect(input.lines).toEqual([{item_id: '5', qty: '2500', amount: '1050'}])
  })

  it('initializes the amount in the location currency by the rate and keeps the document rate when lines change', async () => {
    const form = await make()
    form.setAccount('4') // USD
    form.setAmount(form.lines.value[0]!, '1,5')
    form.setLocation('2') // склад W2 - UZS
    await flushPromises()
    expect(form.sums.visible.value).toBe(true)
    expect(form.sums.minor()).toBe('19500')
    form.setLocationAmount('30000') // курс документа 200
    form.addLine()
    form.setAmount(form.lines.value[1]!, '1,5')
    await flushPromises()
    expect(form.sums.minor()).toBe('60000')
    // смена счета шапки - повторная инициализация из справочника
    form.setAccount('3') // UZS: валюты совпали, поле скрыто
    await flushPromises()
    expect(form.sums.visible.value).toBe(false)
    expect(form.buildInput().input.location_amount).toBe(form.linesSumMinor.value)
  })

  it('does not ask the backend for defaults in view-only mode and ignores a stale answer', async () => {
    const form = await make(sales('1', {posted: true}))
    await form.setCounterparty('3')
    expect(salesService.resolveSalesDefaults).not.toHaveBeenCalled()

    const editable = await make(sales('2', {account: undefined, currency: undefined}))
    let release: (v: Awaited<ReturnType<typeof salesService.resolveSalesDefaults>>) => void = () => {}
    vi.mocked(salesService.resolveSalesDefaults).mockReturnValueOnce(new Promise((r) => (release = r)))
    const slow = editable.setCounterparty('1')
    vi.mocked(salesService.resolveSalesDefaults).mockResolvedValueOnce({account: {id: '3', full_code: '10~02', name: 'Som'}, currency: undefined})
    await editable.setCounterparty('3')
    release({account: {id: '4', full_code: '20', name: 'Bank'}, currency: undefined})
    await slow
    expect(editable.account.value).toBe('3')
  })

  it('maps posting violations by sales_field and lists the ones without a field', async () => {
    vi.mocked(salesService.postSalesTable).mockResolvedValue({sales_table: undefined, violations: [
      violation('lines[0].qty', 'error.account_currency_subaccount_missing', {sales_field: 'lines[0].item_id', account: 'INCOME~GOODS', currencies: 'USD'}),
      violation('location_id', 'error.location_account_required', {location: 'W1'}),
      violation('id', 'error.sales_already_posted'),
    ]})
    const form = await make(sales('1'))
    expect(await form.post()).toBe(false)
    expect(form.lineError(form.lines.value[0]!, 'item_id')).toBe('Account INCOME:GOODS has no subaccount in USD. Create a subaccount in one of these currencies.')
    expect(form.headerError('location_id')).toBe('Location W1 has no stock account.')
    expect(form.generalErrors.value).toEqual(['The sale is already posted.'])
  })

  it('reloads the form from the posted result and becomes view-only', async () => {
    vi.mocked(salesService.postSalesTable).mockResolvedValue(ok(sales('1', {posted: true, ledger_batch_id: '4', lines: [salesLine('1', {cost: '700'})]})))
    const form = await make(sales('1'))
    expect(form.viewOnly.value).toBe(false)
    expect(await form.post()).toBe(true)
    expect(form.viewOnly.value).toBe(true)
    expect(form.lines.value[0]).toMatchObject({costText: '7,00 $', incomeText: '10:01 Cash'})
  })

  describe('date and time field', () => {
    const sendWith = async (text: string) => {
      const form = await make()
      vi.mocked(salesService.createSalesTable).mockResolvedValue(ok())
      form.setDateTime(text)
      await form.submit()
      return {form, input: vi.mocked(salesService.createSalesTable).mock.calls[0]?.[0]}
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
