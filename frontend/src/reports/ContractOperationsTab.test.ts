import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import type {NearestContractOperation} from '@/api/gen/contract'
import {contractService, reportParamsService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {formatDate} from '@/format/datetime'
import {useShell} from '@/shell/store'
import ContractOperationsTab from './ContractOperationsTab.vue'
import {REPORT_PARAMS_SAVE_DELAY_MS} from './reportParams'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  contractService: {listNearestContractOperations: vi.fn()},
  reportParamsService: {getReportParams: vi.fn(), saveReportParams: vi.fn()},
}))

const op = (over: Partial<NearestContractOperation> = {}): NearestContractOperation => ({
  contract_id: '5', kind: {id: 'loan', label: 'Loan'}, counterparty: {id: '3', full_code: '1~2', name: 'Bank'}, note: 'card', date: '20261120', overdue: true, operation_id: 'payment',
  ...over,
})

const mounted: VueWrapper[] = []
const mountTab = async () => {
  const w = mount(ContractOperationsTab, {attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const dateText = (y: number, m: number, d: number) => formatDate(new Date(y, m - 1, d), useShell().dateFormat.value)

describe('ContractOperationsTab', () => {
  afterEach(() => {
    mounted.splice(0).forEach((w) => w.unmount())
    vi.useRealTimers()
  })

  beforeEach(() => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    setLanguage('en_US')
    vi.mocked(contractService.listNearestContractOperations).mockResolvedValue({operations: [
      op(), op({contract_id: '7', kind: {id: 'deposit', label: 'Deposit'}, counterparty: undefined, note: '', date: '20261205', overdue: false, operation_id: 'topup'}),
    ]})
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'contract_operations', params: {}})
    vi.mocked(reportParamsService.saveReportParams).mockResolvedValue({})
  })

  it('renders the rows in server order with the nearest date colored, overdue in danger', async () => {
    const w = await mountTab()
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Contract kind', 'Counterparty', 'Note', 'Nearest operation date', 'Operation'])
    expect(w.findAll('[data-test=operation]').map((r) => r.findAll('td').map((c) => c.text()))).toEqual([
      ['Loan', '1:2 Bank', 'card', dateText(2026, 11, 20), 'payment'],
      ['Deposit', '', '', dateText(2026, 12, 5), 'topup'],
    ])
    expect(w.findAll('[data-test=date]').map((c) => [c.classes('date-notify'), c.classes('overdue')])).toEqual([[true, true], [true, false]])
    expect(contractService.listNearestContractOperations).toHaveBeenCalledWith({notify_only: false})
  })

  it('fills the param with the saved value over the default and reads the table once', async () => {
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'contract_operations', params: {notify_only: true, unknown: 1}})
    const w = await mountTab()
    expect(reportParamsService.getReportParams).toHaveBeenCalledWith({report: 'contract_operations'})
    expect((w.find('[data-test=notify-only]').element as HTMLInputElement).checked).toBe(true)
    expect(contractService.listNearestContractOperations).toHaveBeenCalledTimes(1)
    expect(contractService.listNearestContractOperations).toHaveBeenCalledWith({notify_only: true})
    expect(reportParamsService.saveReportParams).not.toHaveBeenCalled()
  })

  it('skips a saved value of a wrong type', async () => {
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'contract_operations', params: {notify_only: 'yes'}})
    await mountTab()
    expect(contractService.listNearestContractOperations).toHaveBeenCalledWith({notify_only: false})
  })

  it('reloads on the checkbox and saves it as a bool', async () => {
    vi.useFakeTimers()
    const w = await mountTab()
    await w.find('[data-test=notify-only]').setValue(true)
    await flushPromises()
    expect(contractService.listNearestContractOperations).toHaveBeenLastCalledWith({notify_only: true})
    await vi.advanceTimersByTimeAsync(REPORT_PARAMS_SAVE_DELAY_MS)
    expect(reportParamsService.saveReportParams).toHaveBeenCalledWith({report: 'contract_operations', params: {notify_only: true}})
  })

  it('shows the empty text', async () => {
    vi.mocked(contractService.listNearestContractOperations).mockResolvedValue({operations: []})
    const w = await mountTab()
    expect(w.find('tr.empty').text()).toBe('No upcoming operations')
  })
})
