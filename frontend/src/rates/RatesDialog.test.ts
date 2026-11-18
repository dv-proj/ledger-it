import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import type {ExchangeRate} from '@/api/gen/exchangerate'
import {databaseService, exchangeRateService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {saveColumnWidths} from '@/api/shell'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import RatesDialog from './RatesDialog.vue'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn(), listDatabaseCurrencies: vi.fn()},
  exchangeRateService: {listExchangeRates: vi.fn(), createExchangeRate: vi.fn(), updateExchangeRate: vi.fn(), deleteExchangeRate: vi.fn()},
}))

const usd = {id: 'USD', symbol: '$', name: 'US Dollar', denom: 100}
const uzs = {id: 'UZS', symbol: '', name: 'Uzbekistani Som', denom: 100}
const rate = (id: string, dateTime: string): ExchangeRate => ({
  id, date_time: dateTime, from_currency: usd, to_currency: uzs, from_amount: '10000', to_amount: '119507500',
})

describe('RatesDialog', () => {
  beforeEach(async () => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    useDialogs().answerConfirm(false)
    setLanguage('en_US')
    vi.mocked(databaseService.getSettings).mockResolvedValue({
      created_at: '20261115102030', title: 'Home', default_currency_id: 'USD', language: 'en_US', code_separator: ':',
      date_format: 'DD.MM.YYYY', time_format: 'hh:mm', decimal_separator: ',',
    })
    vi.mocked(databaseService.listDatabaseCurrencies).mockResolvedValue({currencies: [usd, uzs]})
    vi.mocked(exchangeRateService.listExchangeRates).mockResolvedValue({rates: [rate('2', '20261106000000'), rate('1', '20261105000000')]})
    await useShell().refreshSettings()
  })

  const mountDialog = async () => {
    const w = mount(RatesDialog, {attachTo: document.body})
    await flushPromises()
    return w
  }

  it('focuses the rates table on open', async () => {
    const w = await mountDialog()
    expect(document.activeElement).toBe(w.find('.table-wrap').element)
    w.unmount()
  })

  it('renders rows in server order with the formatted columns', async () => {
    const w = await mountDialog()
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Date and time', 'From currency', 'To currency', 'From amount', 'To amount', 'Rate'])
    const rows = w.findAll('tbody tr')
    expect(rows).toHaveLength(2)
    const cells = rows[0]!.findAll('td').map((c) => c.text())
    expect(cells[0]).toMatch(/^\d{2}\.\d{2}\.2026 \d{2}:\d{2}$/)
    expect(cells.slice(1)).toEqual(['USD $ US Dollar', 'UZS Uzbekistani Som', '100,00', '1195075,00', '1 USD = 11950,75 UZS'])
    expect(w.findAll('tbody tr')[0]!.classes()).toContain('selected')
    w.unmount()
  })

  it('shows the empty-list text', async () => {
    vi.mocked(exchangeRateService.listExchangeRates).mockResolvedValue({rates: []})
    const w = await mountDialog()
    expect(w.find('tr.empty').text()).toBe('No exchange rates.')
    expect(w.findAll('footer button')[1]!.attributes('disabled')).toBeDefined()
    expect(w.findAll('footer button')[2]!.attributes('disabled')).toBeDefined()
    w.unmount()
  })

  it('Insert opens the editor for a new rate, F2 and double click edit the selected one', async () => {
    const w = await mountDialog()
    await w.find('.rates').trigger('keydown', {key: 'Insert'})
    expect(document.body.querySelectorAll('header').length).toBe(2)
    expect(document.body.textContent).toContain('New exchange rate')
    w.unmount()

    const w2 = await mountDialog()
    await w2.find('.rates').trigger('keydown', {key: 'F2'})
    expect(document.body.textContent).toContain('Edit exchange rate')
    w2.unmount()

    const w3 = await mountDialog()
    await w3.findAll('tbody tr')[1]!.trigger('dblclick')
    expect(document.body.textContent).toContain('Edit exchange rate')
    w3.unmount()
  })

  it('Enter on the table edits the selected row, arrows move the selection', async () => {
    const w = await mountDialog()
    const table = w.find('.table-wrap')
    await table.trigger('keydown', {key: 'ArrowDown'})
    expect(w.findAll('tbody tr')[1]!.classes()).toContain('selected')
    await table.trigger('keydown', {key: 'Enter'})
    expect(document.body.textContent).toContain('Edit exchange rate')
    w.unmount()
  })

  it('shows the hotkeys in the button labels', async () => {
    const w = await mountDialog()
    expect(w.findAll('footer button').map((b) => b.text())).toEqual(['New (Insert)', 'Edit (F2)', 'Delete (Del)', 'Close'])
    w.unmount()
  })

  it('reloads the list and selects the saved rate after saving', async () => {
    vi.mocked(exchangeRateService.createExchangeRate).mockResolvedValue({rate: rate('9', '20261107000000'), violations: []})
    const w = await mountDialog()
    await w.find('.rates').trigger('keydown', {key: 'Insert'})
    vi.mocked(exchangeRateService.listExchangeRates).mockResolvedValue({
      rates: [rate('9', '20261107000000'), rate('2', '20261106000000'), rate('1', '20261105000000')],
    })
    await w.findComponent({name: 'RateEditDialog'}).find('form').trigger('submit')
    await flushPromises()
    expect(w.findAll('tbody tr')).toHaveLength(3)
    expect(w.findAll('tbody tr')[0]!.classes()).toContain('selected')
    expect(document.body.textContent).not.toContain('New exchange rate')
    w.unmount()
  })

  it('applies the default date range of one year around today to the first request', async () => {
    const w = await mountDialog()
    const inputs = w.findAll('.filter input[type="text"]')
    expect((inputs[0]!.element as HTMLInputElement).value).toMatch(/^\d{2}\.\d{2}\.\d{4}$/)
    const from = (inputs[0]!.element as HTMLInputElement).value
    const to = (inputs[1]!.element as HTMLInputElement).value
    const year = new Date().getFullYear()
    expect(from.endsWith(String(year - 1))).toBe(true)
    expect(to.endsWith(String(year + 1))).toBe(true)
    expect(exchangeRateService.listExchangeRates).toHaveBeenCalledTimes(1)
    expect(vi.mocked(exchangeRateService.listExchangeRates).mock.calls[0]![0].date_from).not.toBe('0')
    w.unmount()
  })

  describe('deleting', () => {
    const answer = async (ok: boolean) => {
      await flushPromises()
      useDialogs().answerConfirm(ok)
      await flushPromises()
    }

    it('Delete key asks for confirmation, then deletes the selected rate and reloads', async () => {
      vi.mocked(exchangeRateService.deleteExchangeRate).mockResolvedValue({})
      const w = await mountDialog()
      await w.find('.rates').trigger('keydown', {key: 'Delete'})
      await flushPromises()
      expect(useDialogs().confirm.value?.text).toContain('1 USD = 11950,75 UZS')
      expect(exchangeRateService.deleteExchangeRate).not.toHaveBeenCalled()
      vi.mocked(exchangeRateService.listExchangeRates).mockResolvedValue({rates: [rate('1', '20261105000000')]})
      await answer(true)
      expect(exchangeRateService.deleteExchangeRate).toHaveBeenCalledWith({id: '2'})
      expect(w.findAll('tbody tr')).toHaveLength(1)
      expect(w.findAll('tbody tr')[0]!.classes()).toContain('selected')
      w.unmount()
    })

    it('the Delete button works the same and cancelling does nothing', async () => {
      const w = await mountDialog()
      await w.findAll('footer button')[2]!.trigger('click')
      await answer(false)
      expect(exchangeRateService.deleteExchangeRate).not.toHaveBeenCalled()
      expect(w.findAll('tbody tr')).toHaveLength(2)
      w.unmount()
    })

    it('ignores Delete while typing in a filter field', async () => {
      const w = await mountDialog()
      await w.find('.filter input').trigger('keydown', {key: 'Delete'})
      await flushPromises()
      expect(useDialogs().confirm.value).toBeNull()
      w.unmount()
    })

    it('ignores Delete while the editor is open', async () => {
      const w = await mountDialog()
      await w.find('.rates').trigger('keydown', {key: 'Insert'})
      await w.find('.rates').trigger('keydown', {key: 'Delete'})
      await flushPromises()
      expect(useDialogs().confirm.value).toBeNull()
      w.unmount()
    })
  })

  it('renders a colgroup with resizer handles and a drag changes the column width', async () => {
    const w = await mountDialog()
    const cols = w.findAll('colgroup col')
    expect(cols).toHaveLength(w.findAll('th').length)
    expect(w.findAll('th .col-resizer')).toHaveLength(cols.length)
    const before = parseInt((cols[0]!.element as HTMLElement).style.width)
    const handle = w.findAll('th .col-resizer')[0]!
    await handle.trigger('pointerdown', {clientX: 100, button: 0})
    window.dispatchEvent(Object.assign(new Event('pointermove'), {clientX: 160}))
    window.dispatchEvent(new Event('pointerup'))
    await flushPromises()
    expect(parseInt((w.findAll('colgroup col')[0]!.element as HTMLElement).style.width)).toBe(before + 60)
    expect(saveColumnWidths).toHaveBeenCalledTimes(1)
    w.unmount()
  })
})
