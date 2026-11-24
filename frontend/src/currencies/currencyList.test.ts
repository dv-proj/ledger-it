import {flushPromises} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {effectScope} from 'vue'
import type {CurrencyRow} from '@/api/gen/currency'
import {currencyService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {toRow, useCurrencyList} from './currencyList'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  currencyService: {listCurrencyRows: vi.fn(), deleteCurrency: vi.fn()},
}))

const row = (id: string, over: Partial<CurrencyRow> = {}, denom = 100): CurrencyRow => ({
  currency: {id, symbol: id === 'USD' ? '$' : '', name: `Name ${id}`, denom}, used: false, ...over,
})
const rows3 = [row('EUR'), row('JPY', {}, 1), row('USD', {used: true})]

describe('toRow', () => {
  it('shows the precision as fraction digits and the raw denom, and passes the used flag', () => {
    expect(toRow(row('USD', {used: true}))).toEqual({id: 'USD', symbol: '$', name: 'Name USD', precision: '2 (100)', used: true})
    expect(toRow(row('JPY', {}, 1)).precision).toBe('0 (1)')
    expect(toRow(row('KWD', {}, 1000)).precision).toBe('3 (1000)')
  })
})

describe('useCurrencyList', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    useDialogs().answerConfirm(false)
    setLanguage('en_US')
    vi.mocked(currencyService.listCurrencyRows).mockResolvedValue({currencies: rows3})
  })

  const make = () => effectScope().run(() => useCurrencyList())!

  const answer = async (ok: boolean) => {
    await flushPromises()
    useDialogs().answerConfirm(ok)
    await flushPromises()
  }

  it('loads rows in server order and selects the first one', async () => {
    const list = make()
    await list.init()
    expect(list.rows.value.map((r) => r.id)).toEqual(['EUR', 'JPY', 'USD'])
    expect(list.selectedId.value).toBe('EUR')
  })

  it('keeps the selection on reload, prefers the given id and falls back to the first row', async () => {
    const list = make()
    await list.init()
    list.select('JPY')
    await list.reload()
    expect(list.selectedId.value).toBe('JPY')
    await list.reload('USD')
    expect(list.selectedId.value).toBe('USD')
    await list.reload('XXX')
    expect(list.selectedId.value).toBe('EUR')
  })

  it('selects nothing for an empty list', async () => {
    vi.mocked(currencyService.listCurrencyRows).mockResolvedValue({currencies: []})
    const list = make()
    await list.init()
    expect(list.selectedId.value).toBe('')
    expect(list.selected.value).toBeUndefined()
  })

  it('moves the selection within the bounds', async () => {
    const list = make()
    await list.init()
    list.move(-1)
    expect(list.selectedId.value).toBe('EUR')
    list.move(1)
    list.move(1)
    list.move(1)
    expect(list.selectedId.value).toBe('USD')
  })

  it('shows a request error', async () => {
    vi.mocked(currencyService.listCurrencyRows).mockRejectedValue(new Error('boom'))
    const list = make()
    await list.init()
    expect(useDialogs().message.value?.text).toBe('boom')
  })

  describe('removeSelected', () => {
    it('asks for confirmation with the code and name, deletes, reloads and selects the next row', async () => {
      vi.mocked(currencyService.deleteCurrency).mockResolvedValue({violations: []})
      const list = make()
      await list.init()
      list.select('JPY')
      const done = list.removeSelected()
      await flushPromises()
      expect(useDialogs().confirm.value?.text).toContain('JPY Name JPY')
      expect(currencyService.deleteCurrency).not.toHaveBeenCalled()
      vi.mocked(currencyService.listCurrencyRows).mockResolvedValue({currencies: [rows3[0]!, rows3[2]!]})
      await answer(true)
      await done
      expect(currencyService.deleteCurrency).toHaveBeenCalledWith({id: 'JPY'})
      expect(list.rows.value.map((r) => r.id)).toEqual(['EUR', 'USD'])
      expect(list.selectedId.value).toBe('USD')
    })

    it('selects the previous row when the last one is deleted', async () => {
      vi.mocked(currencyService.deleteCurrency).mockResolvedValue({violations: []})
      const list = make()
      await list.init()
      list.select('USD')
      const done = list.removeSelected()
      vi.mocked(currencyService.listCurrencyRows).mockResolvedValue({currencies: [rows3[0]!, rows3[1]!]})
      await answer(true)
      await done
      expect(list.selectedId.value).toBe('JPY')
    })

    it('does nothing when the confirmation is cancelled', async () => {
      const list = make()
      await list.init()
      const done = list.removeSelected()
      await answer(false)
      await done
      expect(currencyService.deleteCurrency).not.toHaveBeenCalled()
      expect(list.rows.value).toHaveLength(3)
    })

    it('shows the translated violation in a message dialog and reloads', async () => {
      vi.mocked(currencyService.deleteCurrency).mockResolvedValue({
        violations: [{field: 'id', key: 'error.currency_used', params: {tables: 'settings, exchange_rates'}, message: 'raw'}],
      })
      const list = make()
      await list.init()
      list.select('USD')
      const done = list.removeSelected()
      await answer(true)
      await done
      expect(useDialogs().message.value?.text).toBe('The currency is in use in: settings, exchange_rates.')
      expect(useDialogs().message.value?.text).not.toContain('raw')
      expect(currencyService.listCurrencyRows).toHaveBeenCalledTimes(2)
      expect(list.selectedId.value).toBe('USD')
    })

    it('shows an RPC error as an error message', async () => {
      vi.mocked(currencyService.deleteCurrency).mockRejectedValue(new Error('unknown currency'))
      const list = make()
      await list.init()
      const done = list.removeSelected()
      await answer(true)
      await done
      expect(useDialogs().message.value?.text).toBe('unknown currency')
    })
  })
})
