import {nextTick} from 'vue'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {exchangeService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {toStamp} from '@/format/datetime'
import {useShell} from '@/shell/store'
import {mapExchangeViolations, useExchangeForm} from './exchangeForm'
import {counterparties, exchange, exchangeAccounts, settings, violation} from './testData'
import {databaseService} from '@/api/rpc'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  exchangeService: {createExchange: vi.fn(), updateExchange: vi.fn()},
}))

const make = (e = undefined as ReturnType<typeof exchange> | undefined) => useExchangeForm(e, () => exchangeAccounts, () => counterparties)

describe('useExchangeForm', () => {
  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    await useShell().refreshSettings()
  })

  it('offers only non-virtual, non-trading accounts', () => {
    expect(make().accountChoices.value.map((o) => o.value)).toEqual(['10', '10:01', '10:02', '20', '30'])
  })

  it('converts amounts to the minimal units of each account currency (denom 1, 100, 1000)', async () => {
    const form = make()
    vi.mocked(exchangeService.createExchange).mockResolvedValue({exchange: exchange('1'), violations: []})
    form.fromAccount.value = '10:01' // USD, denom 100
    form.fromAmount.value = '12,5'
    form.toAccount.value = '30' // KWD, denom 1000
    form.toAmount.value = '3,2'
    await form.submit()
    expect(vi.mocked(exchangeService.createExchange).mock.calls[0]![0]).toMatchObject({from_account_id: '2', from_amount: '1250', to_account_id: '5', to_amount: '3200', counterparty_id: '0'})
    form.toAccount.value = '10:02' // UZS, denom 1
    form.toAmount.value = '130000'
    vi.mocked(exchangeService.updateExchange).mockResolvedValue({exchange: exchange('1'), violations: []})
    await form.submit()
    // обмен уже сохранен: повторная отправка изменяет его, а не создает дубликат
    expect(vi.mocked(exchangeService.updateExchange).mock.calls[0]![0]).toMatchObject({id: '1', exchange: {to_account_id: '3', to_amount: '130000'}})
  })

  it('limits the amount input to the currency digits and drops the fraction when the account changes to a currency without one', async () => {
    const form = make()
    form.toAccount.value = '30'
    expect(form.toDigits.value).toBe(3)
    form.toAmount.value = '1,234'
    form.toAccount.value = '10:02'
    await nextTick()
    expect(form.toDigits.value).toBe(0)
    // дробная часть отбрасывается, а не склеивается с целой
    expect(form.toAmount.value).toBe('1')
  })

  it('sends the counterparty id, the note and "now" for a valid date', async () => {
    const form = make()
    vi.mocked(exchangeService.createExchange).mockResolvedValue({exchange: exchange('1'), violations: []})
    form.counterparty.value = 'A:1'
    form.note.value = 'fx'
    await form.submit()
    const input = vi.mocked(exchangeService.createExchange).mock.calls[0]![0]
    expect(input).toMatchObject({counterparty_id: '2', note: 'fx', from_account_id: '0', to_account_id: '0', from_amount: '0'})
    expect(input.date_time).toMatch(/^\d{14}$/)
  })

  it('fills the form from an existing exchange and updates it by id', async () => {
    const form = make(exchange('7', {counterparty: {id: '3', full_code: 'B', name: 'Beta'}}))
    expect(form.fromAccount.value).toBe('10:01')
    expect(form.fromAmount.value).toBe('10,50')
    expect(form.toAccount.value).toBe('10:02')
    expect(form.toAmount.value).toBe('130000')
    expect(form.counterparty.value).toBe('B')
    vi.mocked(exchangeService.updateExchange).mockResolvedValue({exchange: exchange('7'), violations: []})
    expect(await form.submit()).toBeTruthy()
    expect(vi.mocked(exchangeService.updateExchange).mock.calls[0]![0]).toMatchObject({id: '7', exchange: {from_amount: '1050', to_amount: '130000', counterparty_id: '3'}})
  })

  it('maps violations to the fields and keeps them until the field is edited', async () => {
    const form = make()
    vi.mocked(exchangeService.createExchange).mockResolvedValue({exchange: undefined, violations: [
      violation('from_account_id', 'error.exchange_account_required'),
      violation('to_amount', 'error.exchange_amount_invalid'),
      violation('id', 'error.exchange_posted'),
    ]})
    expect(await form.submit()).toBeUndefined()
    expect(form.errors.value.fromAccount).toBe('Select an account.')
    expect(form.errors.value.toAmount).toBe('The amount must be greater than zero.')
    expect(form.generalError.value).toBe('The exchange is posted: cancel the posting first.')
    form.toAmount.value = '1'
    expect(form.errors.value.toAmount).toBeUndefined()
    expect(form.errors.value.fromAccount).toBeDefined()
  })

  it('shows an RPC error in the error dialog', async () => {
    const form = make()
    vi.mocked(exchangeService.createExchange).mockRejectedValue(new Error('boom'))
    expect(await form.submit()).toBeUndefined()
    expect(useDialogs().message.value?.text).toContain('boom')
  })
})

describe('mapExchangeViolations', () => {
  it('maps posting violations with exchange_field to the exchange field', () => {
    const mapped = mapExchangeViolations([
      violation('lines[0].counterparty_id', 'error.batch_counterparty_required', {exchange_field: 'from_account_id'}),
      violation('lines[2].counterparty_id', 'error.batch_counterparty_required', {exchange_field: 'counterparty_id'}),
      violation('to_account_id', 'error.exchange_trading_account_missing', {currency_id: 'UZS'}),
      violation('lines[1].amount', 'error.batch_x', {exchange_field: 'unknown'}),
    ])
    expect(mapped.map((v) => v.field)).toEqual(['from_account_id', 'counterparty_id', 'to_account_id', 'lines[1].amount'])
  })

  describe('date and time field', () => {
    const sendWith = async (text: string) => {
      const form = make()
      vi.mocked(exchangeService.createExchange).mockResolvedValue({exchange: exchange('1'), violations: []})
      form.dateTime.value = text
      await form.submit()
      return {form, input: vi.mocked(exchangeService.createExchange).mock.calls[0]?.[0]}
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
