import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, counterpartyService, databaseService, exchangeService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import ExchangesTab from './ExchangesTab.vue'
import {EXCHANGE_FILTER_DEBOUNCE_MS, resetExchangeFilter} from './exchangesList'
import {counterparties, exchange, exchangeAccounts, settings, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  accountService: {listKinds: vi.fn(), listAccounts: vi.fn()},
  counterpartyService: {listCounterparties: vi.fn()},
  databaseService: {getSettings: vi.fn()},
  batchService: {},
  exchangeService: {listExchanges: vi.fn(), createExchange: vi.fn(), updateExchange: vi.fn(), deleteExchange: vi.fn(), postExchange: vi.fn(), unpostExchange: vi.fn()},
}))

const mounted: VueWrapper[] = []
const mountTab = async () => {
  const w = mount(ExchangesTab, {attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const press = async (key: string, init: KeyboardEventInit = {}) => {
  window.dispatchEvent(new KeyboardEvent('keydown', {key, bubbles: true, ...init}))
  await flushPromises()
}
const wait = (ms: number) => new Promise((r) => setTimeout(r, ms))
const rowsOf = (w: VueWrapper) => w.findAll('tbody tr')
const btn = (w: VueWrapper, name: string) => w.find(`[data-test=${name}]`)
const disabled = (w: VueWrapper) => ['new', 'edit', 'delete', 'post', 'unpost'].map((n) => btn(w, n).attributes('disabled') !== undefined)

const plain = exchange('1')
const posted = exchange('2', {posted: true, ledger_batch_id: '9'})

describe('ExchangesTab', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    resetExchangeFilter()
    const dialogs = useDialogs()
    dialogs.closeMessage()
    dialogs.answerConfirm(false)
    dialogs.closeCounterparties()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties})
    vi.mocked(exchangeService.listExchanges).mockResolvedValue({exchanges: [plain, posted]})
    await useShell().refreshSettings()
  })

  it('renders the table with the required columns in server order and requests the default year range', async () => {
    const w = await mountTab()
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Date and time', 'Counterparty', 'From account', 'Given', 'To account', 'Received', 'Note', 'GL entry'])
    const rows = rowsOf(w)
    expect(rows).toHaveLength(2)
    expect(rows[0]!.findAll('td').map((c) => c.text()).slice(1)).toEqual(['', '10:01 Cash', '10,50 $', '10:02 Som', '130000 UZS', 'note1', 'Not posted'])
    expect(rows[1]!.findAll('td')[7]!.text()).toBe('Posted')
    const req = vi.mocked(exchangeService.listExchanges).mock.calls[0]![0]
    expect(req.date_from).toMatch(/^\d{14}$/)
    expect(Number(req.date_to)).toBeGreaterThan(Number(req.date_from))
    // горизонтальная прокрутка: фиксированная ширина столбцов в прокручиваемом контейнере
    expect(w.findAll('colgroup col')).toHaveLength(8)
    expect(w.find('table').attributes('style')).toMatch(/width: \d+px/)
    expect(w.find('.table-wrap').exists()).toBe(true)
  })

  it('shows the Russian status texts', async () => {
    setLanguage('ru_RU')
    const w = await mountTab()
    expect(rowsOf(w).map((r) => r.findAll('td')[7]!.text())).toEqual(['Не разнесена', 'Разнесена'])
    expect(btn(w, 'post').text()).toContain('Разнести')
    expect(btn(w, 'unpost').text()).toContain('Отменить разноску')
  })

  it('requests the date filter from the backend with a debounce', async () => {
    const w = await mountTab()
    vi.mocked(exchangeService.listExchanges).mockClear()
    const input = w.findAll('.filter input')[0]!
    await input.setValue('')
    expect(exchangeService.listExchanges).not.toHaveBeenCalled()
    await wait(EXCHANGE_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    expect(exchangeService.listExchanges).toHaveBeenCalledTimes(1)
    expect(vi.mocked(exchangeService.listExchanges).mock.calls[0]![0].date_from).toBe('0')
  })

  it('enables the commands by the state of the selected row', async () => {
    const w = await mountTab()
    expect(disabled(w)).toEqual([false, true, true, true, true])
    await rowsOf(w)[0]!.trigger('click')
    expect(disabled(w)).toEqual([false, false, false, false, true])
    await rowsOf(w)[1]!.trigger('click')
    expect(disabled(w)).toEqual([false, true, true, true, false])
  })

  it('opens the editor with Insert, F2 and Enter; a posted exchange is not edited', async () => {
    const w = await mountTab()
    await press('Insert')
    expect(w.find('.dialog-title-text').text()).toBe('New currency exchange')
    await w.find('footer .btn:last-child').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').exists()).toBe(false)
    await rowsOf(w)[0]!.trigger('click')
    await press('F2')
    expect(w.find('.dialog-title-text').text()).toBe('Currency exchange')
    await w.find('footer .btn:last-child').trigger('click')
    await flushPromises()
    await w.find('.table-wrap').trigger('keydown', {key: 'Enter'})
    await flushPromises()
    expect(w.find('.dialog-title-text').exists()).toBe(true)
    await w.find('footer .btn:last-child').trigger('click')
    await flushPromises()
    await rowsOf(w)[1]!.trigger('click')
    await press('F2')
    expect(w.find('.dialog-title-text').exists()).toBe(false)
  })

  it('posts the selected exchange with F9, reloads the list and keeps the selection', async () => {
    vi.mocked(exchangeService.postExchange).mockResolvedValue({exchange: {...plain, posted: true}, violations: []})
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    vi.mocked(exchangeService.listExchanges).mockResolvedValue({exchanges: [{...plain, posted: true, ledger_batch_id: '5'}, posted]})
    await press('F9')
    expect(exchangeService.postExchange).toHaveBeenCalledWith({id: '1'})
    expect(exchangeService.listExchanges).toHaveBeenCalledTimes(2)
    expect(rowsOf(w)[0]!.classes()).toContain('selected')
    expect(rowsOf(w)[0]!.findAll('td')[7]!.text()).toBe('Posted')
    expect(disabled(w)).toEqual([false, true, true, true, false])
  })

  it('unposts only a posted exchange with Shift+F9', async () => {
    vi.mocked(exchangeService.unpostExchange).mockResolvedValue({exchange: {...posted, posted: false}, violations: []})
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await press('F9', {shiftKey: true})
    expect(exchangeService.unpostExchange).not.toHaveBeenCalled()
    await rowsOf(w)[1]!.trigger('click')
    await btn(w, 'unpost').trigger('click')
    await flushPromises()
    expect(exchangeService.unpostExchange).toHaveBeenCalledWith({id: '2'})
    expect(exchangeService.listExchanges).toHaveBeenCalledTimes(2)
    expect(rowsOf(w)[1]!.classes()).toContain('selected')
  })

  it('shows the posting violations in the common dialog and does not reload', async () => {
    vi.mocked(exchangeService.postExchange).mockResolvedValue({exchange: undefined, violations: [
      violation('to_account_id', 'error.exchange_trading_account_missing', {currency_id: 'UZS'}),
      violation('lines[2].counterparty_id', 'error.batch_counterparty_required', {exchange_field: 'counterparty_id'}),
    ]})
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await btn(w, 'post').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('The exchange cannot be posted')
    expect(w.findAll('.line').map((l) => l.text())[0]).toBe('Currency UZS has no trading account.')
    expect(w.findAll('.line')).toHaveLength(2)
    expect(exchangeService.listExchanges).toHaveBeenCalledTimes(1)
    expect(rowsOf(w)[0]!.classes()).toContain('selected')
  })

  it('shows an RPC error (unknown id) in the error dialog', async () => {
    vi.mocked(exchangeService.postExchange).mockRejectedValue(new Error('exchange not found'))
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await press('F9')
    expect(useDialogs().message.value?.text).toContain('exchange not found')
  })

  it('deletes only an unposted exchange after confirmation and selects the neighbour', async () => {
    vi.mocked(exchangeService.deleteExchange).mockResolvedValue({violations: []})
    const w = await mountTab()
    await rowsOf(w)[1]!.trigger('click')
    await press('Delete')
    expect(useDialogs().confirm.value).toBeNull()
    await rowsOf(w)[0]!.trigger('click')
    vi.mocked(exchangeService.listExchanges).mockResolvedValue({exchanges: [posted]})
    const done = press('Delete')
    await flushPromises()
    expect(useDialogs().confirm.value?.title).toBe('Delete exchange')
    expect(exchangeService.deleteExchange).not.toHaveBeenCalled()
    useDialogs().answerConfirm(true)
    await done
    await flushPromises()
    expect(exchangeService.deleteExchange).toHaveBeenCalledWith({id: '1'})
    expect(rowsOf(w)).toHaveLength(1)
    expect(rowsOf(w)[0]!.classes()).toContain('selected')
  })

  it('does not delete when the confirmation is declined', async () => {
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    const done = press('Delete')
    await flushPromises()
    useDialogs().answerConfirm(false)
    await done
    expect(exchangeService.deleteExchange).not.toHaveBeenCalled()
  })

  it('refreshes with F5', async () => {
    await mountTab()
    await press('F5')
    expect(exchangeService.listExchanges).toHaveBeenCalledTimes(2)
  })
})
