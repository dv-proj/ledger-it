import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {defineComponent, h} from 'vue'
import {IncomeExpenseSplit, type IncomeExpenseReport, type IncomeExpenseRow} from '@/api/gen/income_expense'
import {incomeExpenseService, periodCloseService, reportParamsService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import IncomeExpenseTab from './IncomeExpenseTab.vue'
import {useShell} from '@/shell/store'
import {disposeIncomeExpense} from './incomeExpense'
import {REPORT_PARAMS_SAVE_DELAY_MS} from './reportParams'

vi.mock('@/api/shell')
// ECharts в jsdom не рисуется: обертка заменяется заглушкой, которая показывает идентификаторы узлов
vi.mock('@/charts/EChart.vue', () => ({
  default: defineComponent({
    props: {option: {type: Object, required: true}, ariaLabel: {type: String, default: ''}},
    setup: (props) => () => h('div', {'data-test': 'chart', 'aria-label': props.ariaLabel}),
  }),
}))
vi.mock('@/api/rpc', () => ({
  incomeExpenseService: {getIncomeExpense: vi.fn()},
  periodCloseService: {listPeriodCloses: vi.fn()},
  reportParamsService: {getReportParams: vi.fn(), saveReportParams: vi.fn()},
}))

const usd = {id: 'USD', symbol: '$', name: 'US dollar', denom: 100}

const row = (id: string, name: string, kind: string, own: number, over: Partial<IncomeExpenseRow> = {}): IncomeExpenseRow => ({
  account: {id, full_code: id, name}, parent_id: 'R', level: 1, is_leaf: true, kind, currency: usd, own: String(own), total: String(own), report_own: String(own), report_total: String(own), ...over,
})

const report = (over: Partial<IncomeExpenseReport> = {}): IncomeExpenseReport => ({
  periods: [{date_from: '20260101', date_to: '20261201', rows: [
    row('RI', 'Income', 'income', 0, {parent_id: '0', level: 0, total: '10000', report_total: '10000'}), row('1', 'Salary', 'income', 10000, {parent_id: 'RI'}),
    row('RE', 'Expenses', 'expenses', 0, {parent_id: '0', level: 0, total: '-500', report_total: '-500'}), row('2', 'Gifts', 'expenses', -500, {parent_id: 'RE'}),
  ]}],
  violations: [],
  currency: usd,
  ...over,
})

// Экземпляр отчета теста: у каждого теста свой
let seq = 0
let instance = ''
const mounted: VueWrapper[] = []
const mountTab = async () => {
  const w = mount(IncomeExpenseTab, {attachTo: document.body, props: {instanceId: instance}})
  mounted.push(w)
  await flushPromises()
  return w
}
const ymd = (d: Date): string => `${d.getFullYear()}${String(d.getMonth() + 1).padStart(2, '0')}${String(d.getDate()).padStart(2, '0')}`

describe('IncomeExpenseTab', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(() => {
    disposeIncomeExpense(instance)
    instance = `income-expense:${++seq}`
    useShell().dbPath.value = '/x.ledger'
    vi.resetAllMocks()
    useDialogs().closeMessage()
    setLanguage('en_US')
    vi.mocked(periodCloseService.listPeriodCloses).mockResolvedValue({period_closes: [], closed_through: '20261031'})
    vi.mocked(incomeExpenseService.getIncomeExpense).mockResolvedValue(report())
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'income_expense', params: {}})
    vi.mocked(reportParamsService.saveReportParams).mockResolvedValue({})
  })

  it('opens with the period after the last close up to today and builds the sunburst', async () => {
    const w = await mountTab()
    expect(incomeExpenseService.getIncomeExpense).toHaveBeenCalledWith({date_from: '20261101', date_to: ymd(new Date()), split: IncomeExpenseSplit.INCOME_EXPENSE_SPLIT_UNSPECIFIED})
    expect(w.findAll('[data-test=block]')).toHaveLength(1)
    expect(w.find('[data-test=block-header]').exists()).toBe(false)
    expect(w.find('[data-test=cell-income] [data-test=chart]').exists()).toBe(true)
    expect(w.find('[data-test=cell-expenses] [data-test=no-data]').exists()).toBe(true)
    expect(w.find('[data-test=cell-expenses] [data-test=hidden]').text()).toContain('Gifts -5.00 $')
  })

  it('applies saved parameters, shows period headers with a split and resets the split with the view', async () => {
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'income_expense', params: {date_from: 20260101, date_to: 20260131, view: 'sunburst', split: 'week'}})
    const w = await mountTab()
    expect(incomeExpenseService.getIncomeExpense).toHaveBeenCalledWith({date_from: '20260101', date_to: '20260131', split: IncomeExpenseSplit.INCOME_EXPENSE_SPLIT_WEEK})
    expect(w.find('[data-test=block-header]').exists()).toBe(true)
    await w.find('[data-test=view]').setValue('stacked')
    expect((w.find('[data-test=split]').element as HTMLSelectElement).value).toBe('month')
    expect(w.find('[data-test=cell-income] [data-test=chart-stacked]').exists()).toBe(true)
  })

  it.each(['donut', 'bars', 'treemap'])('renders the %s view', async (view) => {
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'income_expense', params: {view}})
    const w = await mountTab()
    expect(w.find(`[data-test=cell-income] [data-test=chart-${view}] [data-test=chart]`).exists()).toBe(true)
    expect(w.find('[data-test=cell-expenses] [data-test=hidden]').text()).toContain('Gifts -5.00 $')
  })

  it('renders the stacked view as one pair over all periods', async () => {
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'income_expense', params: {view: 'stacked'}})
    const base = report().periods[0]!
    vi.mocked(incomeExpenseService.getIncomeExpense).mockResolvedValue(report({periods: [
      {...base, date_from: '20260101', date_to: '20260131'}, {date_from: '20260201', date_to: '20260228', rows: []}, {...base, date_from: '20260301', date_to: '20260331'},
    ]}))
    const w = await mountTab()
    expect(w.findAll('[data-test=block]')).toHaveLength(1)
    expect(w.find('[data-test=block-header]').exists()).toBe(false)
    expect(w.find('[data-test=cell-income] [data-test=chart-stacked] [data-test=chart]').exists()).toBe(true)
    expect(w.find('[data-test=cell-income] [data-test=caption]').text()).toBe('Income: 200.00 $')
    expect(w.find('[data-test=cell-expenses] [data-test=no-data]').exists()).toBe(true)
    expect(w.find('[data-test=cell-expenses] [data-test=hidden]').text()).toContain('Gifts -10.00 $')
  })

  it('renders the versus view as one chart', async () => {
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'income_expense', params: {view: 'versus'}})
    const w = await mountTab()
    expect(w.findAll('[data-test=block]')).toHaveLength(1)
    expect(w.find('[data-test=cell-income]').exists()).toBe(false)
    expect(w.findAll('[data-test=chart-versus] [data-test=chart]')).toHaveLength(1)
    expect(w.find('[data-test=cell-versus] [data-test=chart]').attributes('aria-label')).toBe('Income versus expenses')
  })

  it('renders the sankey view per period with negatives below', async () => {
    vi.mocked(reportParamsService.getReportParams).mockResolvedValue({report: 'income_expense', params: {view: 'sankey', split: 'month'}})
    const base = report().periods[0]!
    vi.mocked(incomeExpenseService.getIncomeExpense).mockResolvedValue(report({periods: [
      {...base, date_from: '20260101', date_to: '20260131'}, {date_from: '20260201', date_to: '20260228', rows: []}, {...base, date_from: '20260301', date_to: '20260331'},
    ]}))
    const w = await mountTab()
    expect(w.findAll('[data-test=block]')).toHaveLength(2)
    expect(w.findAll('[data-test=block-header]')).toHaveLength(2)
    expect(w.findAll('[data-test=cell-sankey] [data-test=chart-sankey] [data-test=chart]')).toHaveLength(2)
    expect(w.find('[data-test=cell-sankey] [data-test=hidden]').text()).toContain('Expenses / Gifts -5.00 $')
  })

  it('does not query with an empty date and marks the field invalid', async () => {
    const w = await mountTab()
    vi.mocked(incomeExpenseService.getIncomeExpense).mockClear()
    await w.find('[data-test=date-from] input').setValue('')
    await w.find('[data-test=run]').trigger('click')
    await flushPromises()
    expect(incomeExpenseService.getIncomeExpense).not.toHaveBeenCalled()
    expect(w.find('[data-test=date-from]').classes()).toContain('invalid')
    expect(w.find('[data-test=date-error]').text()).toBe('Enter a date')
  })

  it('formats the date of a missing rate violation', async () => {
    vi.mocked(incomeExpenseService.getIncomeExpense).mockResolvedValue(report({periods: [], violations: [
      {field: 'date_to', key: 'report.income_expense.error.rate_missing', message: 'no rate', params: {from: 'EUR', to: 'USD', date: '20260305'}},
    ]}))
    const w = await mountTab()
    expect(w.find('[data-test=violation]').text()).toContain('EUR')
    expect(w.find('[data-test=violation]').text()).not.toContain('20260305')
    expect(w.find('[data-test=date-to]').classes()).toContain('invalid')
  })

  it('shows violations bound to fields', async () => {
    vi.mocked(incomeExpenseService.getIncomeExpense).mockResolvedValue(report({periods: [], violations: [
      {field: 'split', key: 'report.income_expense.error.too_many_periods', message: 'too many', params: {count: '70', max: '60'}},
    ]}))
    const w = await mountTab()
    expect(w.find('[data-test=violation]').text()).toContain('70')
    expect(w.find('[data-test=split]').classes()).toContain('invalid')
    expect(w.find('[data-test=block]').exists()).toBe(false)
  })

  it('saves changed parameters as codes', async () => {
    vi.useFakeTimers({toFake: ['setTimeout', 'clearTimeout']})
    try {
      const w = await mountTab()
      await w.find('[data-test=view]').setValue('versus')
      await vi.advanceTimersByTimeAsync(REPORT_PARAMS_SAVE_DELAY_MS)
      expect(reportParamsService.saveReportParams).toHaveBeenCalledWith({report: 'income_expense',
        params: {date_from: 20261101, date_to: Number(ymd(new Date())), view: 'versus', split: 'month'}})
    } finally {
      vi.useRealTimers()
    }
  })
})
