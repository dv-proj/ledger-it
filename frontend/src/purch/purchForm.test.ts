import {flushPromises} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, counterpartyService, databaseService, itemService, locationService, purchService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {toStamp} from '@/format/datetime'
import {useShell} from '@/shell/store'
import {usePurchForm} from './purchForm'
import {counterparties, exchangeAccounts, itemList, locationList, purch, purchLine, settings, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  counterpartyService: {listCounterparties: vi.fn()},
  locationService: {listLocations: vi.fn()},
  itemService: {listItems: vi.fn()},
  purchService: {resolvePurchDefaults: vi.fn(), createPurchTable: vi.fn(), updatePurchTable: vi.fn(), postPurchTable: vi.fn(), unpostPurchTable: vi.fn()},
}))

const make = async (p?: ReturnType<typeof purch>) => {
  const form = usePurchForm(p)
  await flushPromises()
  return form
}
const ok = (p = purch('1')) => ({purch_table: p, violations: []})

describe('usePurchForm', () => {
  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
    vi.mocked(itemService.listItems).mockResolvedValue({items: itemList})
    vi.mocked(purchService.resolvePurchDefaults).mockResolvedValue({account: undefined, currency: undefined, items: []})
    await useShell().refreshSettings()
  })

  it('offers only non-virtual, non-trading accounts', async () => {
    const form = await make()
    expect(form.accountChoices.value.map((o) => o.value)).toEqual(['1', '2', '3', '4', '5'])
  })

  it('converts the quantity by the unit denom and the amounts by the line account currency', async () => {
    vi.mocked(purchService.createPurchTable).mockResolvedValue(ok())
    const form = await make()
    form.setAccount('4')
    const [line] = form.lines.value
    await form.setItem(line!, '5') // молоко: denom 1000
    form.setQty(line!, '2,5')
    form.setLineAccount(line!, '2') // USD, denom 100
    form.setAmount(line!, '10,5')
    form.addLine() // пустая строка не отправляется
    await form.submit()
    const input = vi.mocked(purchService.createPurchTable).mock.calls[0]![0]
    expect(input).toMatchObject({account_id: '4', counterparty_id: '0', location_id: '0', amount_sum: '1050'})
    expect(input.lines).toEqual([{item_id: '5', qty: '2500', amount: '1050', account_id: '2', expensed: false}])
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
    const form = await make(purch('1', {posted: true}))
    await form.setCounterparty('3')
    expect(purchService.resolvePurchDefaults).not.toHaveBeenCalled()

    const editable = await make(purch('2', {account: undefined, currency: undefined}))
    let release: (v: Awaited<ReturnType<typeof purchService.resolvePurchDefaults>>) => void = () => {}
    vi.mocked(purchService.resolvePurchDefaults).mockReturnValueOnce(new Promise((r) => (release = r)))
    const slow = editable.setCounterparty('1')
    vi.mocked(purchService.resolvePurchDefaults).mockResolvedValueOnce({account: {id: '3', full_code: '10~02', name: 'Som'}, currency: undefined, items: []})
    await editable.setCounterparty('3')
    release({account: {id: '4', full_code: '20', name: 'Bank'}, currency: undefined, items: []})
    await slow
    expect(editable.account.value).toBe('3')
  })

  it('maps posting violations by purch_field and lists the ones without a field', async () => {
    vi.mocked(purchService.postPurchTable).mockResolvedValue({purch_table: undefined, violations: [
      violation('lines[0].item_id', 'error.purch_line_account_required', {purch_field: 'lines[0].account_id'}),
      violation('id', 'error.purch_already_posted'),
    ]})
    const form = await make(purch('1'))
    expect(await form.post()).toBe(false)
    expect(form.lineError(form.lines.value[0]!, 'account_id')).toBe('Select the line account.')
    expect(form.generalErrors.value).toEqual(['The purchase is already posted.'])
  })

  it('reloads the form from the posted result and becomes view-only', async () => {
    vi.mocked(purchService.postPurchTable).mockResolvedValue(ok(purch('1', {posted: true, ledger_batch_id: '4', lines: [purchLine('1', {expensed: true})]})))
    const form = await make(purch('1'))
    expect(form.viewOnly.value).toBe(false)
    expect(await form.post()).toBe(true)
    expect(form.viewOnly.value).toBe(true)
    expect(form.lines.value[0]!.expensed).toBe(true)
  })

  describe('date and time field', () => {
    const sendWith = async (text: string) => {
      const form = await make()
      vi.mocked(purchService.createPurchTable).mockResolvedValue(ok())
      form.setDateTime(text)
      await form.submit()
      return {form, input: vi.mocked(purchService.createPurchTable).mock.calls[0]?.[0]}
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
