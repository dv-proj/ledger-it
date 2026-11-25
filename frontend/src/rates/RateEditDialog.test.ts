import {flushPromises, mount} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import type {Currency} from '@/api/gen/common'
import type {ExchangeRate} from '@/api/gen/exchangerate'
import {exchangeRateService} from '@/api/rpc'
import {choose, openPicker, pickerLabel, pickerValues, pressBrowse} from '@/components/pickerTest'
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
    const pickers = w.findAll('button.picker-field')
    // дата и время одним полем, сумма из, сумма в - поля ввода; из валюты и в валюту - выбор
    return {dateTime: inputs[0]!, from: pickers[0]!, fromAmount: inputs[1]!, to: pickers[1]!, toAmount: inputs[2]!}
  }

  it('creates a rate sending whole-unit input as minimal units and the local moment as a UTC stamp', async () => {
    const w = mountDialog()
    const f = fields(w)
    await f.dateTime.setValue('05.11.2026 07:08')
    await choose(f.from, 'JPY')
    await f.fromAmount.setValue('100')
    await choose(f.to, 'USD')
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
    await choose(f.from, 'USD')
    await f.fromAmount.setValue('1.239x')
    expect((f.fromAmount.element as HTMLInputElement).value).toBe('1,23')
    await choose(f.from, 'JPY')
    await flushPromises()
    expect((f.fromAmount.element as HTMLInputElement).value).toBe('1')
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
    expect(w.find('.dialog-title-text').text()).toBe('Edit exchange rate')
    expect([pickerLabel(f.from), (f.fromAmount.element as HTMLInputElement).value, pickerLabel(f.to), (f.toAmount.element as HTMLInputElement).value]).toEqual(['JPY', '100', 'USD', '0,65'])
    await openPicker(f.from)
    expect(pickerValues()).toEqual(['USD', 'JPY'])
    await f.from.trigger('keydown', {key: 'Escape'})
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

  // Заполняет обязательные поля, чтобы сохранение зависело только от даты
  const fill = async (w: ReturnType<typeof mountDialog>) => {
    const f = fields(w)
    await choose(f.from, 'JPY')
    await f.fromAmount.setValue('100')
    await choose(f.to, 'USD')
    await f.toAmount.setValue('0,65')
    return f
  }
  const submitAndGetStamp = async (w: ReturnType<typeof mountDialog>): Promise<string | undefined> => {
    await w.find('form').trigger('submit')
    await flushPromises()
    return vi.mocked(exchangeRateService.createExchangeRate).mock.calls[0]?.[0].date_time
  }

  it('sends the typed date and time as a UTC stamp', async () => {
    const w = mountDialog()
    const f = await fill(w)
    await f.dateTime.setValue('05.11.2026 07:08')
    expect(await submitAndGetStamp(w)).toBe(toStamp(new Date(2026, 10, 5, 7, 8, 0)))
    w.unmount()
  })

  it('accepts digits-only input', async () => {
    const w = mountDialog()
    const f = await fill(w)
    await f.dateTime.setValue('051120260708')
    expect(await submitAndGetStamp(w)).toBe(toStamp(new Date(2026, 10, 5, 7, 8, 0)))
    w.unmount()
  })

  it('sends date_time "0" (now) for an empty text', async () => {
    const w = mountDialog()
    const f = await fill(w)
    await f.dateTime.setValue('')
    expect(await submitAndGetStamp(w)).toBe('0')
    w.unmount()
  })

  it('marks an unparsable moment invalid and does not send it', async () => {
    const w = mountDialog()
    const f = await fill(w)
    await f.dateTime.setValue('nonsense')
    expect(f.dateTime.attributes('aria-invalid')).toBe('true')
    expect(f.dateTime.attributes('title')).toContain('DD.MM.YYYY hh:mm')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(exchangeRateService.createExchangeRate).not.toHaveBeenCalled()
    w.unmount()
  })

  describe('"..." buttons open the currency window in pick mode', () => {
    const dialogs = useDialogs()
    afterEach(() => dialogs.pickers.value.slice().forEach((p) => dialogs.finishPick(p.key, null)))

    it('picks a currency for the target field, reloads the list and selects it', async () => {
      const reload = vi.fn().mockResolvedValue(undefined)
      const w = mount(RateEditDialog, {props: {currencies, reloadCurrencies: reload}, attachTo: document.body})
      await flushPromises()
      await pressBrowse(fields(w).to)
      expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['currencies'])
      dialogs.finishPick(dialogs.pickers.value[0]!.key, 'JPY')
      await flushPromises()
      expect(reload).toHaveBeenCalledTimes(1)
      expect(pickerLabel(fields(w).to)).toBe('JPY')
      expect(pickerLabel(fields(w).from)).toBe('')
      w.unmount()
    })

    it('keeps the value when the window is closed without a choice', async () => {
      const w = mountDialog(saved)
      await pressBrowse(fields(w).from)
      dialogs.finishPick(dialogs.pickers.value[0]!.key, null)
      await flushPromises()
      expect(pickerLabel(fields(w).from)).toBe('JPY')
      w.unmount()
    })
  })
})
