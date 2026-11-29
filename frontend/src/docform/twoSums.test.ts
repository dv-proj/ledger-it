import {flushPromises} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {nextTick, ref} from 'vue'
import type {Currency} from '@/api/gen/common'
import {exchangeRateService} from '@/api/rpc'
import {mulDivRound, secondByRate, useTwoSums} from './twoSums'

vi.mock('@/api/rpc', () => ({exchangeRateService: {resolveRate: vi.fn()}}))

const usd: Currency = {id: 'USD', symbol: '$', name: 'Dollar', denom: 100}
const eur: Currency = {id: 'EUR', symbol: '€', name: 'Euro', denom: 100}
const jpy: Currency = {id: 'JPY', symbol: '¥', name: 'Yen', denom: 1}

function setup(over: {editable?: boolean} = {}) {
  const h = ref<Currency | undefined>(undefined)
  const x = ref<Currency | undefined>(undefined)
  const lines = ref('0')
  const onError = vi.fn()
  const sums = useTwoSums({
    primary: () => h.value, second: () => x.value, linesSum: () => lines.value, dateTime: () => '20261105103000',
    editable: () => over.editable ?? true, decimalSeparator: () => ',', onError,
  })
  return {h, x, lines, sums, onError}
}

describe('mulDivRound', () => {
  it('rounds half away from zero', () => {
    expect(mulDivRound(5n, 1n, 2n)).toBe(3n)
    expect(mulDivRound(-5n, 1n, 2n)).toBe(-3n)
    expect(mulDivRound(4n, 1n, 3n)).toBe(1n)
    expect(mulDivRound(5n, 1n, -2n)).toBe(-3n)
    expect(mulDivRound(7n, 3n, 0n)).toBe(0n)
  })
  it('keeps precision beyond the safe integer range', () => {
    expect(mulDivRound(9007199254740993n, 3n, 1n)).toBe(27021597764222979n)
  })
  it('secondByRate gives 0 without a rate', () => {
    expect(secondByRate(100n, undefined)).toBe(0n)
    expect(secondByRate(1050n, {num: 9n, den: 10n})).toBe(945n)
  })
})

describe('useTwoSums', () => {
  beforeEach(() => {
    vi.resetAllMocks()
  })

  it('is visible only when both currencies are known and differ', async () => {
    const {h, x, sums} = setup()
    expect(sums.visible.value).toBe(false)
    h.value = usd
    x.value = usd
    expect(sums.visible.value).toBe(false)
    x.value = eur
    expect(sums.visible.value).toBe(true)
    // одинаковые валюты справочник не спрашивают
    await flushPromises()
  })

  it('initializes the second sum from ResolveRate on the document date', async () => {
    vi.mocked(exchangeRateService.resolveRate).mockResolvedValue({found: true, from_amount: '10', to_amount: '9'})
    const {h, x, lines, sums} = setup()
    lines.value = '1050'
    h.value = usd
    x.value = eur
    await flushPromises()
    expect(exchangeRateService.resolveRate).toHaveBeenCalledWith({from_currency_id: 'USD', to_currency_id: 'EUR', date_time: '20261105103000'})
    expect(sums.text.value).toBe('9,45')
    expect(sums.minor()).toBe('945')
  })

  it('gives 0 when there is no rate', async () => {
    vi.mocked(exchangeRateService.resolveRate).mockResolvedValue({found: false, from_amount: '0', to_amount: '0'})
    const {h, x, lines, sums} = setup()
    lines.value = '1050'
    h.value = usd
    x.value = eur
    await flushPromises()
    expect(sums.minor()).toBe('0')
  })

  it('recomputes the second sum by the document rate when lines change', async () => {
    vi.mocked(exchangeRateService.resolveRate).mockResolvedValue({found: true, from_amount: '1', to_amount: '2'})
    const {h, x, lines, sums} = setup()
    h.value = usd
    x.value = eur
    lines.value = '100'
    await flushPromises()
    expect(sums.minor()).toBe('200')
    // ручная правка меняет курс документа: 300 / 100
    sums.set('3,00')
    lines.value = '150'
    await nextTick()
    expect(sums.minor()).toBe('450')
    expect(exchangeRateService.resolveRate).toHaveBeenCalledTimes(1)
  })

  it('re-initializes from the rate table when a currency changes', async () => {
    vi.mocked(exchangeRateService.resolveRate).mockResolvedValueOnce({found: true, from_amount: '1', to_amount: '2'})
      .mockResolvedValueOnce({found: true, from_amount: '100', to_amount: '15000'})
    const {h, x, lines, sums} = setup()
    lines.value = '100'
    h.value = usd
    x.value = eur
    await flushPromises()
    sums.set('5,00')
    x.value = jpy
    await flushPromises()
    expect(exchangeRateService.resolveRate).toHaveBeenLastCalledWith({from_currency_id: 'USD', to_currency_id: 'JPY', date_time: '20261105103000'})
    expect(sums.minor()).toBe('15000')
    expect(sums.text.value).toBe('15000')
  })

  it('keeps the rate of a loaded document and handles signed sums', async () => {
    const {h, x, lines, sums} = setup()
    h.value = usd
    x.value = eur
    lines.value = '-1000'
    sums.load('-900', '-1000', 'USD', 'EUR')
    await flushPromises()
    expect(exchangeRateService.resolveRate).not.toHaveBeenCalled()
    expect(sums.text.value).toBe('-9,00')
    lines.value = '-1005'
    await nextTick()
    // -1005 * 900 / 1000 = -904,5 -> -905
    expect(sums.minor()).toBe('-905')
  })

  it('asks the rate table when the loaded sums give no rate', async () => {
    vi.mocked(exchangeRateService.resolveRate).mockResolvedValue({found: true, from_amount: '1', to_amount: '2'})
    const {h, x, lines, sums} = setup()
    h.value = usd
    x.value = eur
    lines.value = '100'
    sums.load('0', '100', 'USD', 'EUR')
    await flushPromises()
    expect(sums.minor()).toBe('200')
  })

  it('does not recompute a view-only document', async () => {
    const {h, x, lines, sums} = setup({editable: false})
    h.value = usd
    x.value = eur
    sums.load('900', '1000', 'USD', 'EUR')
    lines.value = '2000'
    await flushPromises()
    expect(sums.text.value).toBe('9,00')
    expect(exchangeRateService.resolveRate).not.toHaveBeenCalled()
  })

  it('sends the lines sum when there is no second currency', () => {
    const {h, lines, sums} = setup()
    h.value = usd
    lines.value = '1050'
    expect(sums.minor()).toBe('1050')
  })

  it('reports a failed rate request', async () => {
    vi.mocked(exchangeRateService.resolveRate).mockRejectedValue(new Error('boom'))
    const {h, x, onError} = setup()
    h.value = usd
    x.value = eur
    await flushPromises()
    expect(onError).toHaveBeenCalled()
  })
})
