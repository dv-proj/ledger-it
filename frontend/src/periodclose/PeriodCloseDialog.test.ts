import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, databaseService, periodCloseService} from '@/api/rpc'
import {resetRevisions, revisionOf} from '@/catalog/revisions'
import {choose, openPicker, pickerValues} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {PREVIEW_DEBOUNCE_MS} from './closeForm'
import PeriodCloseDialog from './PeriodCloseDialog.vue'
import {closeAccounts, periodClose, preview, settings, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  periodCloseService: {previewPeriodClose: vi.fn(), closePeriod: vi.fn()},
}))

const mounted: VueWrapper[] = []
const mountDialog = async () => {
  const w = mount(PeriodCloseDialog, {attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const wait = (ms: number) => new Promise((r) => setTimeout(r, ms))
const afterEdit = async () => {
  await wait(PREVIEW_DEBOUNCE_MS + 60)
  await flushPromises()
}
const previewCalls = () => vi.mocked(periodCloseService.previewPeriodClose).mock.calls.map((c) => c[0])
// Разделитель разрядов - неразрывный пробел: в ожиданиях - обычный
const plain = (s: string) => s.replace(/[\u00a0\u202f]/g, ' ')
const dateInput = (w: VueWrapper) => w.find('[data-test=date] input')

describe('PeriodCloseDialog', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    resetRevisions()
    const dialogs = useDialogs()
    dialogs.closeMessage()
    dialogs.answerConfirm(false)
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: closeAccounts})
    vi.mocked(periodCloseService.previewPeriodClose).mockResolvedValue(preview())
    await useShell().refreshSettings()
  })

  it('takes the default date from the first preview and shows accounts, entries and totals', async () => {
    const w = await mountDialog()
    expect(previewCalls()).toEqual([{close_date: '0', accounts: [], note: ''}])
    expect((dateInput(w).element as HTMLInputElement).value).toBe('31.10.2026')
    const rows = w.findAll('[data-test=account-row]')
    expect(rows.map((r) => r.find('[data-test=currency]').text())).toEqual(['USD US Dollar', 'UZS Som'])
    expect(rows[0]!.find('[data-test=income-account]').text()).toContain('80')
    const lines = w.findAll('[data-test=preview-line]').map((r) => r.findAll('td').map((c) => plain(c.text())))
    expect(lines).toEqual([['10:01 Cash', 'A Alpha', '1 000,00 USD', ''], ['80 Retained', '', '', '1 000,00 USD']])
    expect(w.find('[data-test=total]').findAll('td').map((c) => plain(c.text()))).toEqual(['USD', '1 000,00 USD', '0,00 USD', '1 000,00 USD'])
    // без правок повторного запроса нет
    await afterEdit()
    expect(previewCalls()).toHaveLength(1)
  })

  it('recomputes the preview after the date changes', async () => {
    const w = await mountDialog()
    await dateInput(w).setValue('30.09.2026')
    await afterEdit()
    expect(previewCalls()).toHaveLength(2)
    expect(previewCalls()[1]).toEqual({close_date: '20260930', accounts: [], note: ''})
  })

  it('offers only non-virtual equity accounts of the row currency and sends the chosen account', async () => {
    const w = await mountDialog()
    const usdExpense = w.findAll('[data-test=account-row]')[0]!.find('[data-test=expense-account]')
    await openPicker(usdExpense)
    expect(pickerValues()).toEqual(['80', '81'])
    await choose(usdExpense, '81')
    await afterEdit()
    expect(previewCalls().at(-1)).toEqual({close_date: '20261031', accounts: [{currency_id: 'USD', income_account_id: '0', expense_account_id: '81'}], note: ''})
    await openPicker(w.findAll('[data-test=account-row]')[1]!.find('[data-test=income-account]'))
    expect(pickerValues()).toEqual(['82'])
  })

  it('shows preview violations at the fields', async () => {
    vi.mocked(periodCloseService.previewPeriodClose).mockResolvedValue(preview({violations: [
      violation('close_date', 'error.period_close_date_in_future'),
      violation('accounts[1].income_account_id', 'error.period_close_account_required', {currency_id: 'UZS'}),
      violation('', 'error.period_close_drafts_batch', {count: '2'}),
    ]}))
    const w = await mountDialog()
    expect(w.find('.field.invalid .error').text()).toBe('The close date cannot be later than today.')
    const errors = w.findAll('[data-test=account-error]')
    expect(errors).toHaveLength(1)
    expect(errors[0]!.text()).toContain('UZS')
    expect(w.findAll('[data-test=account-row]')[1]!.find('[data-test=account-error]').exists()).toBe(true)
    expect(w.find('[data-test=general-errors]').text()).toContain('2')
  })

  it('closes the period after confirmation and bumps the accounts revision', async () => {
    vi.mocked(periodCloseService.closePeriod).mockResolvedValue({period_close: periodClose('5'), violations: []})
    const w = await mountDialog()
    await w.find('input[data-test=note]').setValue('year end')
    const done = w.find('[data-test=close-period]').trigger('click')
    await flushPromises()
    expect(useDialogs().confirm.value?.text).toContain('31.10.2026')
    useDialogs().answerConfirm(true)
    await done
    await flushPromises()
    expect(periodCloseService.closePeriod).toHaveBeenCalledWith({close_date: '20261031', accounts: [], note: 'year end'})
    expect(w.emitted('closed')).toHaveLength(1)
    expect(w.emitted('close')).toHaveLength(1)
    expect(revisionOf('accounts')).toBe(1)
  })

  it('does not close when the confirmation is declined', async () => {
    const w = await mountDialog()
    const done = w.find('[data-test=close-period]').trigger('click')
    await flushPromises()
    useDialogs().answerConfirm(false)
    await done
    await flushPromises()
    expect(periodCloseService.closePeriod).not.toHaveBeenCalled()
    expect(w.emitted('close')).toBeUndefined()
  })

  it('shows the violations summary when the close fails and keeps the dialog open', async () => {
    vi.mocked(periodCloseService.closePeriod).mockResolvedValue({period_close: undefined, violations: [
      violation('accounts[0].expense_account_id', 'error.period_close_account_required', {currency_id: 'USD'}),
    ]})
    const w = await mountDialog()
    const done = w.find('[data-test=close-period]').trigger('click')
    await flushPromises()
    useDialogs().answerConfirm(true)
    await done
    await flushPromises()
    const list = document.body.querySelector('[data-test=violations-list]')
    expect(list?.textContent).toContain('Expense result account: ')
    expect(w.findAll('[data-test=account-row]')[0]!.find('[data-test=account-error]').exists()).toBe(true)
    expect(w.emitted('close')).toBeUndefined()
  })
})
