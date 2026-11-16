import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import type {Currency, ExchangeRate} from '@/api/gen/ledger'
import {exchangeRateService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {toStamp} from '@/format/datetime'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {databaseService} from '@/api/rpc'
import RateEditDialog from './RateEditDialog.vue'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  exchangeRateService: {createExchangeRate: vi.fn(), updateExchangeRate: vi.fn()},
}))

const usd: Currency = {id: 'USD', symbol: '$', name: 'US Dollar', denom: 100}
const jpy: Currency = {id: 'JPY', symbol: '¥', name: 'Yen', denom: 1}
const currencies = [usd, jpy]

const saved: ExchangeRate = {id: '5', date_time: '20261105070800', from_currency: jpy, to_currency: usd, from_amount: '100', to_amount: '65'}

const mountDialog = (rate?: ExchangeRate) => mount(RateEditDialog, {props: {rate, currencies}, attachTo: document.body})

describe('RateEditDialog', () => {
  beforeEach(async () => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    setLanguage('en_US')
    vi.mocked(databaseService.getSettings).mockResolvedValue({
      created_at: '20261115102030', title: 'Home', default_currency_id: 'USD', language: 'en_US', code_separator: ':',
      date_format: 'DD.MM.YYYY', time_format: 'hh:mm', decimal_separator: ',',
    })
    vi.mocked(exchangeRateService.createExchangeRate).mockResolvedValue({rate: saved, violations: []})
    vi.mocked(exchangeRateService.updateExchangeRate).mockResolvedValue({rate: saved, violations: []})
    await useShell().refreshSettings()
  })

  const fields = (w: ReturnType<typeof mountDialog>) => {
    const inputs = w.findAll('input')
    // дата, время, из валюты, сумма из, в валюту, сумма в
    return {date: inputs[0]!, time: inputs[1]!, from: inputs[2]!, fromAmount: inputs[3]!, to: inputs[4]!, toAmount: inputs[5]!}
  }

  it('creates a rate sending whole-unit input as minimal units and the local moment as a UTC stamp', async () => {
    const w = mountDialog()
    const f = fields(w)
    await f.date.setValue('05.11.2026')
    await f.time.setValue('07:08')
    await f.from.setValue('jpy')
    await f.fromAmount.setValue('100')
    await f.to.setValue('USD')
    await f.toAmount.setValue('0,65')
    expect(w.find('output').text()).toBe('1 USD = 153,846154 JPY')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(exchangeRateService.createExchangeRate).toHaveBeenCalledWith({
      date_time: toStamp(new Date(2026, 10, 5, 7, 8, 0)), from_currency_id: 'JPY', to_currency_id: 'USD', from_amount: '100', to_amount: '65',
    })
    expect(w.emitted('saved')?.[0]).toEqual([saved])
    w.unmount()
  })

  it('restricts amount input by the currency denom', async () => {
    const w = mountDialog()
    const f = fields(w)
    await f.from.setValue('USD')
    await f.fromAmount.setValue('1.239x')
    expect((f.fromAmount.element as HTMLInputElement).value).toBe('1,23')
    await f.from.setValue('JPY')
    await flushPromises()
    expect((f.fromAmount.element as HTMLInputElement).value).toBe('123')
    w.unmount()
  })

  it('saves on Ctrl+Enter and Cmd+Enter from an input, with the hotkey in the button label', async () => {
    const w = mountDialog(saved)
    expect(w.find('button[type=submit]').text()).toBe('Save (Ctrl+Enter)')
    await fields(w).fromAmount.trigger('keydown', {key: 'Enter', ctrlKey: true})
    await flushPromises()
    expect(exchangeRateService.updateExchangeRate).toHaveBeenCalledTimes(1)
    await fields(w).toAmount.trigger('keydown', {key: 'Enter', metaKey: true})
    await flushPromises()
    expect(exchangeRateService.updateExchangeRate).toHaveBeenCalledTimes(2)
    await fields(w).toAmount.trigger('keydown', {key: 'Enter'})
    await flushPromises()
    expect(exchangeRateService.updateExchangeRate).toHaveBeenCalledTimes(2)
    w.unmount()
  })

  it('ignores Ctrl+Enter while a save is in progress', async () => {
    let done: (v: unknown) => void = () => {}
    vi.mocked(exchangeRateService.updateExchangeRate).mockReturnValue(new Promise((r) => { done = r }) as never)
    const w = mountDialog(saved)
    await fields(w).fromAmount.trigger('keydown', {key: 'Enter', ctrlKey: true})
    await fields(w).fromAmount.trigger('keydown', {key: 'Enter', ctrlKey: true})
    expect(exchangeRateService.updateExchangeRate).toHaveBeenCalledTimes(1)
    done({rate: saved, violations: []})
    await flushPromises()
    w.unmount()
  })

  it('prefills an existing rate in DB formats and updates it by id', async () => {
    const w = mountDialog(saved)
    const f = fields(w)
    expect(w.find('header').text()).toBe('Edit exchange rate')
    expect([f.from, f.fromAmount, f.to, f.toAmount].map((i) => (i.element as HTMLInputElement).value)).toEqual(['JPY', '100', 'USD', '0,65'])
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(exchangeRateService.updateExchangeRate).toHaveBeenCalledWith({
      id: '5',
      rate: expect.objectContaining({from_currency_id: 'JPY', to_currency_id: 'USD', from_amount: '100', to_amount: '65', date_time: '20261105070800'}),
    })
    w.unmount()
  })

  it('shows violations next to the fields and does not emit saved', async () => {
    vi.mocked(exchangeRateService.createExchangeRate).mockResolvedValue({
      rate: undefined,
      violations: [
        {field: 'to_currency_id', key: 'error.rate_currency_unknown', params: {id: 'XXX'}, message: 'm'},
        {field: 'from_amount', key: 'error.rate_amount_invalid', params: {}, message: 'm'},
      ],
    })
    const w = mountDialog()
    await w.find('form').trigger('submit')
    await flushPromises()
    const alerts = w.findAll('[role="alert"]').map((a) => a.text())
    expect(alerts).toEqual(['Enter an amount greater than zero.', 'Currency XXX is not in the database currency list.'])
    expect(w.emitted('saved')).toBeUndefined()
    // правка поля снимает его ошибку
    await fields(w).fromAmount.setValue('1')
    expect(w.findAll('[role="alert"]')).toHaveLength(1)
    w.unmount()
  })

  it('sends date_time "0" for an unparsable moment and lets the backend report it', async () => {
    const w = mountDialog()
    await fields(w).date.setValue('nonsense')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(exchangeRateService.createExchangeRate).toHaveBeenCalledWith(expect.objectContaining({date_time: '0'}))
    w.unmount()
  })
})
