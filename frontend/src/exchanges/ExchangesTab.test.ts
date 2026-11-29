import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, batchService, analyticService, databaseService, exchangeService} from '@/api/rpc'
import {batchFocusRequest} from '@/batches/focusRequest'
import {batch as glBatch} from '@/batches/testData'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {useTabs} from '@/tabs/store'
import ExchangesTab from './ExchangesTab.vue'
import {EXCHANGE_FILTER_DEBOUNCE_MS, resetExchangeFilter} from './exchangesList'
import {analyticSets, exchange, exchangeAccounts, settings, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  accountService: {listKinds: vi.fn(), listAccounts: vi.fn()},
  analyticService: {listAnalyticSets: vi.fn().mockResolvedValue({sets: []})},
  databaseService: {getSettings: vi.fn()},
  batchService: {listBatches: vi.fn()},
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
    dialogs.closeAnalyticSets()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(analyticService.listAnalyticSets).mockResolvedValue({sets: analyticSets})
    vi.mocked(exchangeService.listExchanges).mockResolvedValue({exchanges: [plain, posted]})
    await useShell().refreshSettings()
  })

  it('F6 duplicates the selected document and does nothing without a selection', async () => {
    vi.mocked(exchangeService.createExchange).mockResolvedValue({exchange: exchange('3'), violations: []})
    const w = await mountTab()
    await press('F6')
    await flushPromises()
    expect(exchangeService.createExchange).not.toHaveBeenCalled()
    await rowsOf(w)[1]!.trigger('click')
    await press('F6')
    await flushPromises()
    expect(exchangeService.createExchange).toHaveBeenCalledTimes(1)
  })

  it('renders the table with the required columns in server order and requests the default year range', async () => {
    const w = await mountTab()
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Number', 'Date and time', 'Analytics', 'From account', 'Given', 'To account', 'Received', 'GL entry', 'Note'])
    const rows = rowsOf(w)
    expect(rows).toHaveLength(2)
    expect(rows[0]!.findAll('td').map((c) => c.text()).slice(2)).toEqual(['', '10:01 Cash', '10,50 $', '10:02 Som', '130\u00A0000 UZS', 'Not posted', 'note1'])
    expect(rows[1]!.findAll('td')[7]!.text()).toBe('Posted')
    const req = vi.mocked(exchangeService.listExchanges).mock.calls[0]![0]
    expect(req.date_from).toMatch(/^\d{14}$/)
    expect(Number(req.date_to)).toBeGreaterThan(Number(req.date_from))
    // горизонтальная прокрутка: фиксированная ширина столбцов в прокручиваемом контейнере
    expect(w.findAll('colgroup col')).toHaveLength(9)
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
    const input = w.findAll('.filter input')[1]!
    await input.setValue('')
    expect(exchangeService.listExchanges).not.toHaveBeenCalled()
    await wait(EXCHANGE_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    expect(exchangeService.listExchanges).toHaveBeenCalledTimes(1)
    expect(vi.mocked(exchangeService.listExchanges).mock.calls[0]![0].date_from).toBe('0')
  })

  it('shows the header id in the first column and filters by number', async () => {
    const w = await mountTab()
    expect(rowsOf(w).map((r) => r.findAll('td')[0]!.text())).toEqual(['1', '2'])
    vi.mocked(exchangeService.listExchanges).mockClear()
    await w.find('[data-test=number-filter]').setValue('12')
    expect(exchangeService.listExchanges).not.toHaveBeenCalled()
    await wait(EXCHANGE_FILTER_DEBOUNCE_MS + 60)
    await flushPromises()
    expect(vi.mocked(exchangeService.listExchanges).mock.calls[0]![0]).toMatchObject({number: '12'})
  })

  it('enables the GL entries dropdown only for a posted exchange and goes to or shows the linked entry', async () => {
    vi.mocked(batchService.listBatches).mockResolvedValue({batches: [glBatch('9', {posted: true})]})
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    expect(btn(w, 'entries').attributes('disabled')).toBeDefined()
    await rowsOf(w)[1]!.trigger('click')
    expect(btn(w, 'entries').attributes('disabled')).toBeUndefined()
    await btn(w, 'entries').trigger('click')
    await w.find('[data-test=entries-show]').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('GL entry #9')
    await w.find('footer .btn:last-child').trigger('click')
    await btn(w, 'entries').trigger('click')
    await w.find('[data-test=entries-go]').trigger('click')
    expect(useTabs().activeId.value).toBe('batches')
    expect(batchFocusRequest.value?.id).toBe('9')
    useTabs().clear()
    batchFocusRequest.value = null
  })

  it('enables the commands by the state of the selected row', async () => {
    const w = await mountTab()
    expect(disabled(w)).toEqual([false, true, true, true, true])
    await rowsOf(w)[0]!.trigger('click')
    expect(disabled(w)).toEqual([false, false, false, false, true])
    await rowsOf(w)[1]!.trigger('click')
    expect(disabled(w)).toEqual([false, false, true, true, false])
  })

  it('opens the editor with F2, F7 and Enter; a posted exchange opens read-only', async () => {
    const w = await mountTab()
    await press('F2')
    expect(w.find('.dialog-title-text').text()).toBe('New currency exchange')
    await w.find('footer .btn:last-child').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').exists()).toBe(false)
    await rowsOf(w)[0]!.trigger('click')
    await press('F7')
    expect(w.find('.dialog-title-text').text()).toBe('Currency exchange')
    await w.find('footer .btn:last-child').trigger('click')
    await flushPromises()
    await w.find('.table-wrap').trigger('keydown', {key: 'Enter'})
    await flushPromises()
    expect(w.find('.dialog-title-text').exists()).toBe(true)
    await w.find('footer .btn:last-child').trigger('click')
    await flushPromises()
    await rowsOf(w)[1]!.trigger('click')
    await press('F7')
    expect(w.find('.dialog-title-text').text()).toBe('Currency exchange (posted)')
    await w.find('footer .btn:last-child').trigger('click')
    await flushPromises()
    await w.find('.table-wrap').trigger('keydown', {key: 'Enter'})
    await flushPromises()
    expect(w.find('[data-test=view-notice]').exists()).toBe(true)
    await w.find('footer .btn:last-child').trigger('click')
    await flushPromises()
    await rowsOf(w)[1]!.trigger('dblclick')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('Currency exchange (posted)')
  })

  it('unposts from the dialog of a posted exchange and refreshes the list after closing', async () => {
    vi.mocked(exchangeService.unpostExchange).mockResolvedValue({exchange: {...posted, posted: false}, violations: []})
    const w = await mountTab()
    await rowsOf(w)[1]!.trigger('dblclick')
    await flushPromises()
    vi.mocked(exchangeService.listExchanges).mockResolvedValue({exchanges: [plain, {...posted, posted: false}]})
    await w.find('footer [data-test=unpost]').trigger('click')
    await flushPromises()
    expect(exchangeService.unpostExchange).toHaveBeenCalledWith({id: '2'})
    expect(w.find('.dialog-title-text').text()).toBe('Currency exchange')
    // Shift+F9 при открытом диалоге список не трогает
    await press('F9', {shiftKey: true})
    expect(exchangeService.unpostExchange).toHaveBeenCalledTimes(1)
    await w.find('footer .btn:last-child').trigger('click')
    await flushPromises()
    expect(rowsOf(w)[1]!.text()).toContain('Not posted')
    expect(rowsOf(w)[1]!.classes()).toContain('selected')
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
    expect(disabled(w)).toEqual([false, false, true, true, false])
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
      violation('lines[2].analytic_set_id', 'error.batch_analytic_set_unknown', {exchange_field: 'analytic_set_id'}),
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
    await press('F8')
    expect(useDialogs().confirm.value).toBeNull()
    await rowsOf(w)[0]!.trigger('click')
    vi.mocked(exchangeService.listExchanges).mockResolvedValue({exchanges: [posted]})
    const done = press('F8')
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
    const done = press('F8')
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

  it('duplicates the selected exchange as a new unposted one and selects the copy', async () => {
    const copy = exchange('3')
    vi.mocked(exchangeService.createExchange).mockResolvedValue({exchange: copy, violations: []})
    const w = await mountTab()
    expect(btn(w, 'duplicate').attributes('disabled')).toBeDefined()
    await rowsOf(w)[1]!.trigger('click')
    vi.mocked(exchangeService.listExchanges).mockResolvedValue({exchanges: [copy, plain, posted]})
    await btn(w, 'duplicate').trigger('click')
    await flushPromises()
    expect(exchangeService.createExchange).toHaveBeenCalledWith({
      date_time: '0', note: `Duplicate of operation 2 dated ${useShell().formatDateTime(posted.date_time)} — note2`, analytic_set_id: '0',
      from_account_id: '2', from_amount: '1050', to_account_id: '3', to_amount: '130000',
    })
    expect(rowsOf(w)[0]!.classes()).toContain('selected')
  })
})
