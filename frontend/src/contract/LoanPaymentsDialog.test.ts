import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import type {LoanPaymentsResponse} from '@/api/gen/contract'
import {contractService, databaseService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import LoanPaymentsDialog from './LoanPaymentsDialog.vue'
import {loanContract, settings, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  contractService: {previewLoanPayments: vi.fn(), createLoanPayments: vi.fn()},
}))

const response = (over: Partial<LoanPaymentsResponse> = {}): LoanPaymentsResponse => ({
  start_date: '20261115', debt: '800000', remaining: '10', computed_value: '84321', value: '84321',
  rows: [
    {date: '20261215', body: '76321', interest: '8000', total: '84321', debt_after: '723679'},
    {date: '20270115', body: '77084', interest: '7237', total: '84321', debt_after: '646595'},
  ],
  skipped: [{date: '20270215', reason: 'out_of_range'}], created_ids: [], violations: [], ...over,
})

const mounted: VueWrapper[] = []
const mountDialog = async (c = loanContract('1')) => {
  const w = mount(LoanPaymentsDialog, {props: {contract: c}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const field = (w: VueWrapper, name: string) => w.find(`[data-test=${name}]`)
const click = async (w: VueWrapper, name: string) => {
  await field(w, name).trigger('click')
  await flushPromises()
}

describe('LoanPaymentsDialog', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    await useShell().refreshSettings()
  })

  it('previews the payments: start point, computed payment, rows and skipped dates', async () => {
    vi.mocked(contractService.previewLoanPayments).mockResolvedValue(response())
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('Calculate payments')
    expect(field(w, 'create').attributes('disabled')).toBeDefined()
    expect(w.text()).toContain('Payment')
    await field(w, 'periods').setValue('3')
    await field(w, 'include-drafts').setValue(false)
    await w.find('footer button[type=submit]').trigger('click')
    await flushPromises()
    expect(contractService.previewLoanPayments).toHaveBeenCalledWith({contract_id: '1', periods: '3', include_drafts: false, value: '0', time_of_day: '0'})
    expect(field(w, 'start-date').text()).toBe('15.11.2026')
    expect(field(w, 'debt').text()).toBe('8\u00A0000,00 $')
    expect(field(w, 'remaining').text()).toBe('10')
    expect(field(w, 'computed-value').text()).toBe('843,21 $')
    expect(w.findAll('[data-test=preview-row]').map((r) => r.findAll('td').map((c) => c.text()))).toEqual([
      ['15.12.2026', '763,21 $', '80,00 $', '843,21 $', '7\u00A0236,79 $'],
      ['15.01.2027', '770,84 $', '72,37 $', '843,21 $', '6\u00A0465,95 $'],
    ])
    expect(w.findAll('[data-test=skipped]').map((s) => s.text())).toEqual(['15.02.2027 — Outside the contract period'])
    expect(field(w, 'create').attributes('disabled')).toBeUndefined()
    // правка параметра делает таблицу устаревшей
    await field(w, 'periods').setValue('4')
    expect(field(w, 'preview').exists()).toBe(false)
  })

  it('lets the user adjust the computed value and creates the drafts', async () => {
    vi.mocked(contractService.previewLoanPayments).mockResolvedValue(response())
    vi.mocked(contractService.createLoanPayments).mockResolvedValue(response({created_ids: ['20', '21'], value: '85000'}))
    const w = await mountDialog(loanContract('1', {loan: {...loanContract('1').loan!, repayment_kind_id: 'equal'}}))
    expect(w.text()).toContain('Principal per payment')
    await click(w, 'calculate')
    await click(w, 'apply-computed')
    expect((field(w, 'value').element as HTMLInputElement).value).toBe('843,21')
    await field(w, 'value').setValue('850')
    await click(w, 'calculate')
    await click(w, 'create')
    expect(contractService.createLoanPayments).toHaveBeenCalledWith(expect.objectContaining({value: '85000', include_drafts: true, periods: '12'}))
    expect(field(w, 'created').text()).toBe('Drafts created: 2.')
    expect(w.emitted('created')![0]).toEqual([['20', '21']])
    expect(field(w, 'calculate').exists()).toBe(false)
  })

  it('shows the violations at the fields and the general ones without a preview', async () => {
    vi.mocked(contractService.previewLoanPayments).mockResolvedValue(response({rows: [], violations: [
      violation('periods', 'error.contract_loan_periods_invalid', {limit: '120'}), violation('contract_id', 'error.contract_loan_no_debt'),
    ]}))
    const w = await mountDialog()
    await click(w, 'calculate')
    expect(w.find('.error').text()).toBe('The number of periods must be between 1 and 120.')
    expect(field(w, 'general-errors').exists()).toBe(true)
    expect(field(w, 'preview').exists()).toBe(false)
    expect(field(w, 'create').attributes('disabled')).toBeDefined()
  })
})
