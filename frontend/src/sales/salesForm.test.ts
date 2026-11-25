import {flushPromises} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, counterpartyService, databaseService, itemService, locationService, salesService} from '@/api/rpc'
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
    vi.mocked(salesService.resolveSalesDefaults).mockResolvedValue({account: undefined, currency: undefined, items: []})
    await useShell().refreshSettings()
  })

  it('offers only non-virtual, non-trading accounts', async () => {
    const form = await make()
    expect(form.accountChoices.value.map((o) => o.value)).toEqual(['1', '2', '3', '4', '5'])
  })

  it('converts the quantity by the unit denom and the amounts by the line account currency', async () => {
    vi.mocked(salesService.createSalesTable).mockResolvedValue(ok())
    const form = await make()
    form.setAccount('4')
    const [line] = form.lines.value
    await form.setItem(line!, '5') // молоко: denom 1000
    form.setQty(line!, '2,5')
    form.setLineAccount(line!, '2') // USD, denom 100
    form.setAmount(line!, '10,5')
    form.addLine() // пустая строка не отправляется
    await form.submit()
    const input = vi.mocked(salesService.createSalesTable).mock.calls[0]![0]
    expect(input).toMatchObject({account_id: '4', counterparty_id: '0', location_id: '0', amount_sum: '1050'})
    expect(input.lines).toEqual([{item_id: '5', qty: '2500', amount: '1050', account_id: '2', cost: '0', stock_account_id: '0'}])
  })

  it('sums line amounts in different currencies by their own denom and takes the total from the user only when the header currency differs', async () => {
    const form = await make()
    form.setAccount('4') // USD
    const [a] = form.lines.value
    form.setLineAccount(a!, '2') // USD
    form.setAmount(a!, '1,5')
    form.addLine()
    const b = form.lines.value[1]!
    form.setLineAccount(b, '2')
    form.setAmount(b, '2,25')
    expect(form.sumEditable.value).toBe(false)
    expect(form.linesSumMinor.value).toBe('375')
    expect(form.computedSumText.value).toBe('3,75')
    form.setAccount('3') // UZS
    expect(form.sumEditable.value).toBe(true)
  })

  it('does not ask the backend for defaults in view-only mode and ignores a stale answer', async () => {
    const form = await make(sales('1', {posted: true}))
    await form.setCounterparty('3')
    expect(salesService.resolveSalesDefaults).not.toHaveBeenCalled()

    const editable = await make(sales('2', {account: undefined, currency: undefined}))
    let release: (v: Awaited<ReturnType<typeof salesService.resolveSalesDefaults>>) => void = () => {}
    vi.mocked(salesService.resolveSalesDefaults).mockReturnValueOnce(new Promise((r) => (release = r)))
    const slow = editable.setCounterparty('1')
    vi.mocked(salesService.resolveSalesDefaults).mockResolvedValueOnce({account: {id: '3', full_code: '10~02', name: 'Som'}, currency: undefined, items: []})
    await editable.setCounterparty('3')
    release({account: {id: '4', full_code: '20', name: 'Bank'}, currency: undefined, items: []})
    await slow
    expect(editable.account.value).toBe('3')
  })

  it('maps posting violations by sales_field and lists the ones without a field', async () => {
    vi.mocked(salesService.postSalesTable).mockResolvedValue({sales_table: undefined, violations: [
      violation('lines[0].item_id', 'error.sales_line_account_required', {sales_field: 'lines[0].account_id'}),
      violation('id', 'error.sales_already_posted'),
    ]})
    const form = await make(sales('1'))
    expect(await form.post()).toBe(false)
    expect(form.lineError(form.lines.value[0]!, 'account_id')).toBe('Select the line income account.')
    expect(form.generalErrors.value).toEqual(['The sale is already posted.'])
  })

  it('reloads the form from the posted result and becomes view-only', async () => {
    vi.mocked(salesService.postSalesTable).mockResolvedValue(ok(sales('1', {posted: true, ledger_batch_id: '4', lines: [salesLine('1', {cost: '700'})]})))
    const form = await make(sales('1'))
    expect(form.viewOnly.value).toBe(false)
    expect(await form.post()).toBe(true)
    expect(form.viewOnly.value).toBe(true)
    expect(form.lines.value[0]!.cost).toBe('7,00')
    expect(form.lines.value[0]!.stockAccount).toBe('4')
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
