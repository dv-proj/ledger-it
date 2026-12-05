import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, batchService, databaseService, periodCloseService} from '@/api/rpc'
import {resetRevisions, revisionOf} from '@/catalog/revisions'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {resetTabPosition} from '@/tabs/position'
import {openTrialBalanceTab} from '@/reports/openTab'
import PeriodCloseTab from './PeriodCloseTab.vue'
import {closeAccounts, periodClose, preview, settings, total, uzs, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/reports/openTab', () => ({openTrialBalanceTab: vi.fn()}))
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  batchService: {listBatches: vi.fn()},
  periodCloseService: {listPeriodCloses: vi.fn(), previewPeriodClose: vi.fn(), closePeriod: vi.fn(), reopenLastPeriod: vi.fn()},
}))

const mounted: VueWrapper[] = []
const mountTab = async () => {
  const w = mount(PeriodCloseTab, {attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const press = async (key: string) => {
  window.dispatchEvent(new KeyboardEvent('keydown', {key, bubbles: true}))
  await flushPromises()
}
// Разделитель разрядов - неразрывный пробел: в ожиданиях - обычный
const plain = (s: string) => s.replace(/[\u00a0\u202f]/g, ' ')
const rowsOf = (w: VueWrapper) => w.findAll('tbody tr.doc-row')

const last = periodClose('2', {close_date: '20261031', totals: [total(), total(uzs, '5000', '1000', '4000')]})
const first = periodClose('1', {close_date: '20260930', note: ''})

describe('PeriodCloseTab', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    resetRevisions()
    resetTabPosition('period_close')
    const dialogs = useDialogs()
    dialogs.closeMessage()
    dialogs.answerConfirm(false)
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: closeAccounts})
    vi.mocked(periodCloseService.listPeriodCloses).mockResolvedValue({period_closes: [last, first], closed_through: '20261031'})
    vi.mocked(periodCloseService.previewPeriodClose).mockResolvedValue(preview())
    await useShell().refreshSettings()
  })

  it('renders the closings with totals per currency and the closed-through date', async () => {
    const w = await mountTab()
    expect(w.find('[data-test=status]').text()).toBe('Period closed through 31.10.2026')
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Date', 'Income', 'Expenses', 'Result', 'Note', 'GL operation'])
    const rows = rowsOf(w)
    expect(rows).toHaveLength(2)
    const cells = rows[0]!.findAll('td')
    expect(cells[0]!.text()).toBe('31.10.2026')
    expect(cells[1]!.findAll('div').map((d) => plain(d.text()))).toEqual(['1 000,00 USD', '5 000 UZS'])
    expect(cells[3]!.findAll('div').map((d) => plain(d.text()))).toEqual(['600,00 USD', '4 000 UZS'])
    expect(cells[4]!.text()).toBe('note2')
    expect(cells[5]!.text()).toBe('72')
    // по умолчанию выбрано последнее закрытие
    expect(rows[0]!.classes()).toContain('selected')
  })

  it('shows the no-closings text and disables reopen for an empty list', async () => {
    vi.mocked(periodCloseService.listPeriodCloses).mockResolvedValue({period_closes: [], closed_through: '0'})
    const w = await mountTab()
    expect(w.find('[data-test=status]').text()).toBe('No closings')
    expect(w.find('[data-test=reopen]').attributes('disabled')).toBeDefined()
    expect(w.find('[data-test=open]').attributes('disabled')).toBeDefined()
  })

  it('opens the closing dialog with F2 and reloads the list after a close', async () => {
    vi.mocked(periodCloseService.closePeriod).mockResolvedValue({period_close: periodClose('3'), violations: []})
    const w = await mountTab()
    await press('F2')
    expect(document.body.querySelector('[data-test=close-period]')).not.toBeNull()
    const done = w.find('[data-test=close-period]').trigger('click')
    await flushPromises()
    useDialogs().answerConfirm(true)
    await done
    await flushPromises()
    expect(periodCloseService.closePeriod).toHaveBeenCalled()
    expect(w.find('[data-test=close-period]').exists()).toBe(false)
    expect(periodCloseService.listPeriodCloses).toHaveBeenCalledTimes(2)
  })

  it('opens the GL operation of the selected closing with F7', async () => {
    vi.mocked(batchService.listBatches).mockResolvedValue({batches: []})
    await mountTab()
    await press('F7')
    expect(vi.mocked(batchService.listBatches).mock.calls[0]![0]).toMatchObject({number: '72'})
  })

  it('opens the trial balance for the period of the selected closing', async () => {
    const w = await mountTab()
    expect(w.find('[data-test=trial-balance]').attributes('title')).toBe('Trial balance')
    await w.find('[data-test=trial-balance]').trigger('click')
    expect(openTrialBalanceTab).toHaveBeenLastCalledWith({dateFrom: '01.10.2026', dateTo: '31.10.2026'})
    await rowsOf(w)[1]!.trigger('click')
    await w.find('[data-test=trial-balance]').trigger('click')
    expect(openTrialBalanceTab).toHaveBeenLastCalledWith({dateFrom: '', dateTo: '30.09.2026'})
  })

  it('reopens the last closing after confirmation', async () => {
    vi.mocked(periodCloseService.reopenLastPeriod).mockResolvedValue({violations: []})
    const w = await mountTab()
    vi.mocked(periodCloseService.listPeriodCloses).mockResolvedValue({period_closes: [first], closed_through: '20260930'})
    const done = press('F8')
    await flushPromises()
    expect(useDialogs().confirm.value?.text).toContain('31.10.2026')
    useDialogs().answerConfirm(true)
    await done
    await flushPromises()
    expect(periodCloseService.reopenLastPeriod).toHaveBeenCalledWith({})
    expect(rowsOf(w)).toHaveLength(1)
    expect(w.find('[data-test=status]').text()).toBe('Period closed through 30.09.2026')
    expect(revisionOf('accounts')).toBe(1)
  })

  it('shows reopen violations like list deletes', async () => {
    vi.mocked(periodCloseService.reopenLastPeriod).mockResolvedValue({violations: [violation('', 'error.period_close_none')]})
    const w = await mountTab()
    const done = w.find('[data-test=reopen]').trigger('click')
    await flushPromises()
    useDialogs().answerConfirm(true)
    await done
    await flushPromises()
    expect(document.body.textContent).toContain('Closing not reopened')
    expect(document.body.textContent).toContain('There are no period closes.')
    expect(rowsOf(w)).toHaveLength(2)
  })

  // Вкладка создается заново при каждой активации
  it('returns to the selected row when the tab is created again', async () => {
    const w = await mountTab()
    await rowsOf(w)[1]!.trigger('click')
    w.unmount()
    mounted.pop()
    const again = await mountTab()
    expect(rowsOf(again)[1]!.classes()).toContain('selected')
  })
})
