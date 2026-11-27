import {flushPromises} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {effectScope, type EffectScope} from 'vue'
import type {ExchangeRate} from '@/api/gen/exchangerate'
import {databaseService, exchangeRateService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {toStamp} from '@/format/datetime'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {FILTER_DEBOUNCE_MS, toRow, useRatesList} from './ratesList'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn(), listDatabaseCurrencies: vi.fn()},
  exchangeRateService: {listExchangeRates: vi.fn(), deleteExchangeRate: vi.fn()},
}))

const usd = {id: 'USD', symbol: '$', name: 'US Dollar', denom: 100}
const uzs = {id: 'UZS', symbol: '', name: 'Uzbekistani Som', denom: 100}

const rate = (id: string, over: Partial<ExchangeRate> = {}): ExchangeRate => ({
  id, date_time: '20261105070809', from_currency: usd, to_currency: uzs, from_amount: '10000', to_amount: '119507500', ...over,
})

describe('toRow', () => {
  it('formats amounts by currency denom and the separator, and builds the rate text', () => {
    const row = toRow(rate('7', {to_currency: {...uzs, denom: 1}, to_amount: '1195075'}), ',', (s) => `dt:${s}`)
    expect(row).toEqual({
      id: '7', dateTime: 'dt:20261105070809', fromCurrency: 'USD', toCurrency: 'UZS',
      fromAmount: '100,00', toAmount: '1\u00A0195\u00A0075', rate: '1 USD = 11\u00A0950,75 UZS',
    })
  })
})

describe('useRatesList', () => {
  let scope: EffectScope

  beforeEach(async () => {
    vi.useFakeTimers()
    vi.resetAllMocks()
    useDialogs().closeMessage()
    setLanguage('en_US')
    vi.mocked(databaseService.getSettings).mockResolvedValue({
      created_at: '20261115102030', title: 'Home', default_currency_id: 'USD', language: 'en_US', code_separator: ':',
      date_format: 'DD.MM.YYYY', time_format: 'hh:mm', decimal_separator: ',',
    })
    vi.mocked(databaseService.listDatabaseCurrencies).mockResolvedValue({currencies: [usd, uzs]})
    vi.mocked(exchangeRateService.listExchangeRates).mockResolvedValue({rates: [rate('1'), rate('2')]})
    await useShell().refreshSettings()
    scope = effectScope()
  })

  afterEach(() => {
    scope.stop()
    vi.useRealTimers()
  })

  const make = () => scope.run(() => useRatesList())!
  const NOW = new Date(2026, 10, 16, 12, 0, 0)

  it('loads currencies and the list within a year of the current date on init, selecting the first row', async () => {
    const list = make()
    await list.init(NOW)
    expect(list.filter.dateFrom).toBe('16.11.2025')
    expect(list.filter.dateTo).toBe('16.11.2027')
    expect(exchangeRateService.listExchangeRates).toHaveBeenCalledTimes(1)
    expect(exchangeRateService.listExchangeRates).toHaveBeenCalledWith({
      date_from: toStamp(new Date(2025, 10, 16, 0, 0, 0)), date_to: toStamp(new Date(2027, 10, 16, 23, 59, 59)), currency_id: '',
    })
    expect(list.currencies.value).toEqual([usd, uzs])
    expect(list.rows.value.map((r) => r.id)).toEqual(['1', '2'])
    expect(list.selectedId.value).toBe('1')
  })

  it('requests the filtered list from the backend after a pause, not client-side', async () => {
    const list = make()
    await list.init(NOW)
    vi.mocked(exchangeRateService.listExchangeRates).mockClear()
    list.filter.dateFrom = '05.11.2026'
    list.filter.dateTo = ''
    list.filter.currency = 'usd'
    await flushPromises()
    expect(exchangeRateService.listExchangeRates).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(FILTER_DEBOUNCE_MS)
    expect(exchangeRateService.listExchangeRates).toHaveBeenCalledTimes(1)
    expect(exchangeRateService.listExchangeRates).toHaveBeenCalledWith({
      date_from: toStamp(new Date(2026, 10, 5, 0, 0, 0)), date_to: '0', currency_id: 'USD',
    })
  })

  it('does not request again after init because of the default dates', async () => {
    const list = make()
    await list.init(NOW)
    await vi.advanceTimersByTimeAsync(FILTER_DEBOUNCE_MS * 2)
    expect(exchangeRateService.listExchangeRates).toHaveBeenCalledTimes(1)
  })

  it('does not request while a date does not match the DB format', async () => {
    const list = make()
    await list.init(NOW)
    vi.mocked(exchangeRateService.listExchangeRates).mockClear()
    list.filter.dateTo = '2026-11-05'
    await vi.advanceTimersByTimeAsync(FILTER_DEBOUNCE_MS)
    expect(list.dateToInvalid.value).toBe(true)
    expect(list.dateFromInvalid.value).toBe(false)
    expect(exchangeRateService.listExchangeRates).not.toHaveBeenCalled()
  })

  it('keeps the selection when the row stays, otherwise falls back to the first row', async () => {
    const list = make()
    await list.init(NOW)
    list.select('2')
    await list.reload()
    expect(list.selectedId.value).toBe('2')
    vi.mocked(exchangeRateService.listExchangeRates).mockResolvedValue({rates: [rate('3'), rate('4')]})
    await list.reload()
    expect(list.selectedId.value).toBe('3')
    await list.reload('4')
    expect(list.selectedId.value).toBe('4')
  })

  it('moves the selection within the list bounds', async () => {
    const list = make()
    await list.init(NOW)
    list.move(-1)
    expect(list.selectedId.value).toBe('1')
    list.move(1)
    list.move(1)
    expect(list.selectedId.value).toBe('2')
  })

  it('shows an error dialog when loading fails', async () => {
    vi.mocked(exchangeRateService.listExchangeRates).mockRejectedValue(new Error('boom'))
    const list = make()
    await list.init(NOW)
    expect(useDialogs().message.value?.text).toBe('boom')
  })

  describe('removeSelected', () => {
    const three = [rate('1'), rate('2'), rate('3')]
    const setup = async (selectId: string) => {
      vi.mocked(exchangeRateService.listExchangeRates).mockResolvedValue({rates: three})
      vi.mocked(exchangeRateService.deleteExchangeRate).mockResolvedValue({violations: []})
      const list = make()
      await list.init(NOW)
      list.select(selectId)
      return list
    }
    // Ответ пользователя на запрос подтверждения
    const answer = async (ok: boolean) => {
      await flushPromises()
      useDialogs().answerConfirm(ok)
      await flushPromises()
    }

    it('asks for confirmation with the rate line, deletes and selects the next row', async () => {
      const list = await setup('2')
      vi.mocked(exchangeRateService.listExchangeRates).mockResolvedValue({rates: [rate('1'), rate('3')]})
      const done = list.removeSelected()
      await flushPromises()
      expect(useDialogs().confirm.value?.text).toContain('1 USD = 11\u00A0950,75 UZS')
      expect(exchangeRateService.deleteExchangeRate).not.toHaveBeenCalled()
      await answer(true)
      await done
      expect(exchangeRateService.deleteExchangeRate).toHaveBeenCalledWith({id: '2'})
      expect(list.rows.value.map((r) => r.id)).toEqual(['1', '3'])
      expect(list.selectedId.value).toBe('3')
    })

    it('selects the previous row when the last one is deleted', async () => {
      const list = await setup('3')
      vi.mocked(exchangeRateService.listExchangeRates).mockResolvedValue({rates: [rate('1'), rate('2')]})
      const done = list.removeSelected()
      await answer(true)
      await done
      expect(list.selectedId.value).toBe('2')
    })

    it('empties the selection when the only row is deleted', async () => {
      vi.mocked(exchangeRateService.listExchangeRates).mockResolvedValue({rates: [rate('1')]})
      vi.mocked(exchangeRateService.deleteExchangeRate).mockResolvedValue({violations: []})
      const list = make()
      await list.init(NOW)
      vi.mocked(exchangeRateService.listExchangeRates).mockResolvedValue({rates: []})
      const done = list.removeSelected()
      await answer(true)
      await done
      expect(list.selectedId.value).toBe('')
      expect(list.rows.value).toEqual([])
    })

    it('does nothing when the confirmation is cancelled', async () => {
      const list = await setup('2')
      vi.mocked(exchangeRateService.listExchangeRates).mockClear()
      const done = list.removeSelected()
      await answer(false)
      await done
      expect(exchangeRateService.deleteExchangeRate).not.toHaveBeenCalled()
      expect(exchangeRateService.listExchangeRates).not.toHaveBeenCalled()
      expect(list.rows.value).toHaveLength(3)
    })

    it('does nothing without a selected row', async () => {
      vi.mocked(exchangeRateService.listExchangeRates).mockResolvedValue({rates: []})
      const list = make()
      await list.init(NOW)
      await list.removeSelected()
      expect(useDialogs().confirm.value).toBeNull()
    })

    it('reports an RPC error in the error dialog and keeps the list', async () => {
      const list = await setup('2')
      vi.mocked(exchangeRateService.deleteExchangeRate).mockRejectedValue(new Error('no way'))
      const done = list.removeSelected()
      await answer(true)
      await done
      expect(useDialogs().message.value?.text).toBe('no way')
      expect(list.rows.value).toHaveLength(3)
      expect(list.selectedId.value).toBe('2')
    })

    it('shows delete violations in the message dialog and keeps the row', async () => {
      const list = await setup('2')
      vi.mocked(exchangeRateService.deleteExchangeRate).mockResolvedValue({
        violations: [{field: 'id', key: 'error.unknown_key', message: 'rate is locked', params: {}}],
      })
      const done = list.removeSelected()
      await answer(true)
      await done
      expect(useDialogs().message.value?.text).toBe('rate is locked')
      expect(list.rows.value).toHaveLength(3)
      expect(list.selectedId.value).toBe('2')
    })
  })
})
