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

  it('takes the default date and accounts from the first preview and shows entries and totals', async () => {
    const w = await mountDialog()
    expect(previewCalls()).toEqual([{close_date: '0', income_account_id: '0', expense_account_id: '0', note: ''}])
    expect((dateInput(w).element as HTMLInputElement).value).toBe('31.10.2026')
    expect(w.find('[data-test=income-account]').text()).toContain('80')
    expect(w.find('[data-test=expense-account]').text()).toContain('81')
    expect(w.find('[data-test=accounts-hint]').text()).not.toBe('')
    const lines = w.findAll('[data-test=preview-line]').map((r) => r.findAll('td').map((c) => plain(c.text())))
    expect(lines).toEqual([['10:01 Cash', 'A Alpha', '1 000,00 USD', ''], ['80:USD USD (will be created)', '', '', '1 000,00 USD']])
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
    expect(previewCalls()[1]).toEqual({close_date: '20260930', income_account_id: '80', expense_account_id: '81', note: ''})
  })

  it('offers equity accounts of any currency and sends the chosen account', async () => {
    const w = await mountDialog()
    const expense = w.find('[data-test=expense-account]')
    await openPicker(expense)
    expect(pickerValues()).toEqual(['80', '81', '82', '83'])
    await choose(expense, '83')
    await afterEdit()
    expect(previewCalls().at(-1)).toEqual({close_date: '20261031', income_account_id: '80', expense_account_id: '83', note: ''})
  })

  it('shows preview violations at the fields', async () => {
    vi.mocked(periodCloseService.previewPeriodClose).mockResolvedValue(preview({violations: [
      violation('close_date', 'error.period_close_date_in_future'),
      violation('income_account_id', 'error.period_close_account_required'),
      violation('expense_account_id', 'error.period_close_account_invalid'),
      violation('', 'error.period_close_subaccount_invalid', {full_code: '80~EUR', currency_id: 'EUR'}),
    ]}))
    const w = await mountDialog()
    const errors = w.findAll('.field.invalid .error').map((x) => x.text())
    expect(errors).toEqual(['The close date cannot be later than today.', 'Select an equity account.', 'The account must be an equity account.'])
    expect(w.find('[data-test=general-errors]').text()).toContain('EUR')
    expect(w.find('[data-test=warnings]').exists()).toBe(false)
  })

  it('shows preview warnings and repeats them in the confirmation', async () => {
    vi.mocked(periodCloseService.previewPeriodClose).mockResolvedValue(preview({warnings: [
      violation('close_date', 'error.period_close_drafts_batch', {count: '2'}),
      violation('close_date', 'error.period_close_drafts_purch', {count: '1'}),
    ]}))
    vi.mocked(periodCloseService.closePeriod).mockResolvedValue({period_close: periodClose('5'), violations: []})
    const w = await mountDialog()
    const items = w.findAll('[data-test=warnings] li')
    expect(items.map((x) => x.text())).toEqual(['Unposted ledger batches in the period: 2.', 'Unposted purchases in the period: 1.'])
    expect(w.find('.field.invalid').exists()).toBe(false)
    expect(w.find('[data-test=general-errors]').exists()).toBe(false)
    const done = w.find('[data-test=close-period]').trigger('click')
    await flushPromises()
    const text = useDialogs().confirm.value?.text ?? ''
    expect(text).toContain('Unposted ledger batches in the period: 2.')
    expect(text).toContain('Unposted purchases in the period: 1.')
    useDialogs().answerConfirm(true)
    await done
    await flushPromises()
    expect(w.emitted('closed')).toHaveLength(1)
  })

  it('closes the period after confirmation and bumps the accounts revision', async () => {
    vi.mocked(periodCloseService.closePeriod).mockResolvedValue({period_close: periodClose('5'), violations: []})
    const w = await mountDialog()
    await w.find('input[data-test=note]').setValue('year end')
    const done = w.find('[data-test=close-period]').trigger('click')
    await flushPromises()
    expect(useDialogs().confirm.value?.text).toContain('31.10.2026')
    expect(useDialogs().confirm.value?.text).not.toContain('Unposted')
    useDialogs().answerConfirm(true)
    await done
    await flushPromises()
    expect(periodCloseService.closePeriod).toHaveBeenCalledWith({close_date: '20261031', income_account_id: '80', expense_account_id: '81', note: 'year end'})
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
      violation('expense_account_id', 'error.period_close_account_required'),
    ]})
    const w = await mountDialog()
    const done = w.find('[data-test=close-period]').trigger('click')
    await flushPromises()
    useDialogs().answerConfirm(true)
    await done
    await flushPromises()
    const list = document.body.querySelector('[data-test=violations-list]')
    expect(list?.textContent).toContain('Expense total account: ')
    expect(w.find('.field.invalid .error').text()).toBe('Select an equity account.')
    expect(w.emitted('close')).toBeUndefined()
  })
})
