import {describe, expect, it} from 'vitest'
import type {Currency} from '@/api/gen/common'
import type {IncomeExpenseReport, IncomeExpenseRow} from '@/api/gen/income_expense'
import {chartTheme, LIGHT_OTHER, LIGHT_PALETTE} from '@/charts/theme'
import {barsHeight, barsModel, barsOption} from './incomeExpenseBars'
import {DONUT_MAX, donutModel, donutOption} from './incomeExpenseDonut'
import {axisDateFormat, type PeriodAxis, type SunburstLabels} from './incomeExpenseModel'
import {type SankeyLabels, sankeyBlocks, sankeyModel, sankeyOption} from './incomeExpenseSankey'
import {stackedModel, stackedOption} from './incomeExpenseStacked'
import {sunburstModel} from './incomeExpenseSunburst'
import {treemapOption} from './incomeExpenseTreemap'
import {versusModel, versusOption} from './incomeExpenseVersus'

const usd: Currency = {id: 'USD', symbol: '$', name: 'US dollar', denom: 100}
const eur: Currency = {id: 'EUR', symbol: '€', name: 'Euro', denom: 100}
const labels: SunburstLabels = {kind: {income: 'Income', expenses: 'Expenses'}, other: 'Other', own: (n) => `${n} (own)`}
const theme = chartTheme(false)

// own/total - в валюте счета, report - в валюте отчета (по умолчанию те же)
const row = (id: string, name: string, parent: string, total: number, report = total, over: Partial<IncomeExpenseRow> = {}): IncomeExpenseRow => ({
  account: {id, full_code: id, name}, parent_id: parent, level: 1, is_leaf: true, kind: 'expenses', currency: usd,
  own: String(total), total: String(total), report_own: String(report), report_total: String(report), ...over,
})
const root = (total: number, own = 0): IncomeExpenseRow => row('R', 'All', '0', total, total, {own: String(own), report_own: String(own)})

// Второй уровень: валютный счет с суммой в валюте отчета больше, чем в своей; отрицательный счет; мелкие счета
const rows: IncomeExpenseRow[] = [
  root(10450, 200),
  row('1', 'Rent', 'R', 3000),
  row('2', 'Travel', 'R', 2000, 4000, {currency: eur}),
  row('3', 'Food', 'R', 3000, 3000, {own: '0', report_own: '0'}),
  row('31', 'Cafe', '3', 3000),
  row('4', 'Gifts', 'R', -300),
  row('5', 'Tips', 'R', 30),
  row('6', 'Fees', 'R', 20),
  row('7', 'Car', 'R', 500),
]

describe('levelModel (donut, bars)', () => {
  it('uses second-level report totals, sorts descending, folds small ones into Other last, hides negatives', () => {
    const m = barsModel(rows, 'expenses', usd, labels, theme)
    expect(m.nodes.map((n) => `${n.name}=${n.value}`)).toEqual(['Travel=4000', 'Rent=3000', 'Food=3000', 'Car=500', 'All (own)=200', 'Other=50'])
    expect(m.nodes.at(-1)!.members).toEqual(['Tips', 'Fees'])
    expect(m.hidden).toEqual([{label: 'Gifts', amount: '-300', currency: usd, report: '-300'}])
    expect(m.total).toBe('10450')
    expect(m.value).toBe(10750)
  })

  it('colors slices by tree order (negative and folded accounts keep their slots), Other is gray', () => {
    const m = barsModel(rows, 'expenses', usd, labels, theme)
    const color = Object.fromEntries(m.nodes.map((n) => [n.name, n.color]))
    expect(color).toMatchObject({Rent: LIGHT_PALETTE[0], Travel: LIGHT_PALETTE[1], Food: LIGHT_PALETTE[2], Car: LIGHT_PALETTE[6], Other: LIGHT_OTHER})
  })

  it('donut keeps at most DONUT_MAX slices', () => {
    const m = donutModel(rows, 'expenses', usd, labels, theme)
    expect(m.nodes).toHaveLength(DONUT_MAX)
    const many = [root(800), ...Array.from({length: 9}, (_, i) => row(`${i + 1}`, `A${i + 1}`, 'R', 100 - i))]
    const d = donutModel(many, 'expenses', usd, labels, theme)
    expect(d.nodes.map((n) => n.name)).toEqual(['A1', 'A2', 'A3', 'A4', 'A5', 'A6', 'Other'])
    expect(d.nodes[6]!.value).toBe(94 + 93 + 92)
  })
})

describe('option builders', () => {
  const bars = barsModel(rows, 'expenses', usd, labels, theme)

  it('donut: ring radius, center total, legend with amount and percent', () => {
    const o = donutOption(bars, 'Expenses', theme, '.')
    const s = (o.series as {radius: string[]; label: {formatter: string}; data: {name: string; value: number}[]}[])[0]!
    expect(s.radius).toEqual(['55%', '85%'])
    expect(s.label.formatter).toBe('Expenses\n104.50 $')
    expect(s.data[0]).toMatchObject({name: 'Travel', value: 4000})
    const legend = (o.legend as {formatter: (n: string) => string}).formatter
    expect(legend('Travel')).toBe('Travel  20.00 € (40.00 $) · 37.2%')
  })

  it('bars: category axis in model order and amount labels with both currencies', () => {
    const o = barsOption(bars, theme, '.')
    expect((o.yAxis as {data: string[]}).data).toEqual(['Travel', 'Rent', 'Food', 'Car', 'All (own)', 'Other'])
    const s = (o.series as {label: {formatter: (p: unknown) => string}; data: {id: string}[]}[])[0]!
    expect(s.label.formatter({data: s.data[0]})).toBe('20.00 € (40.00 $)')
    expect(s.label.formatter({data: s.data[5]})).toBe('0.50 $')
    expect(barsHeight(bars)).toBeGreaterThan(barsHeight({...bars, nodes: bars.nodes.slice(0, 1)}))
  })

  it('treemap: hierarchy with sunburst colors, breadcrumb and tooltip', () => {
    const m = sunburstModel(rows, 'expenses', usd, labels, theme)
    const o = treemapOption(m, 'Expenses', theme, '.')
    const s = (o.series as {type: string; breadcrumb: {show: boolean}; data: {name: string; value: number; itemStyle: {color: string}; children?: {name: string}[]}[]}[])[0]!
    expect(s.type).toBe('treemap')
    expect(s.breadcrumb.show).toBe(true)
    const food = s.data.find((d) => d.name === 'Food')!
    expect(food.children?.map((c) => c.name)).toEqual(['Cafe'])
    expect(s.data.find((d) => d.name === 'Travel')).toMatchObject({value: 4000, itemStyle: {color: LIGHT_PALETTE[1]}})
    const tip = (o.tooltip as {formatter: (p: unknown) => string}).formatter
    expect(tip({data: {id: '2'}})).toContain('20.00 € (40.00 $)')
  })
})

// Отчет из отрезков (строки каждого отрезка - в порядке дерева)
const periodAxis = (from: string, to: string): PeriodAxis => ({dateFrom: from, dateTo: to, label: from.slice(4, 6), title: `${from}-${to}`})
const reportOf = (...periods: IncomeExpenseRow[][]): IncomeExpenseReport => ({
  currency: usd, violations: [],
  periods: periods.map((rows, i) => ({date_from: `20260${i + 1}01`, date_to: `20260${i + 1}28`, rows})),
})
// корень (parent '0') - без собственных проводок
const kindRow = (kind: string) => (id: string, name: string, parent: string, total: number, over: Partial<IncomeExpenseRow> = {}): IncomeExpenseRow =>
  row(id, name, parent, total, total, {kind, ...(parent === '0' ? {own: '0', report_own: '0'} : {}), ...over})
const inc = kindRow('income')
const exp = kindRow('expenses')

describe('stacked', () => {
  // 7 счетов расходов: A1..A7, A7 отрицательный за весь диапазон; A1 отрицательный в одном отрезке
  const p1 = [exp('E', 'Expenses', '0', 0), exp('1', 'A1', 'E', -10), exp('2', 'A2', 'E', 500), exp('3', 'A3', 'E', 400), exp('4', 'A4', 'E', 300),
    exp('5', 'A5', 'E', 200), exp('6', 'A6', 'E', 100), exp('7', 'A7', 'E', -50)]
  const p3 = [exp('E', 'Expenses', '0', 1060), exp('1', 'A1', 'E', 1000), exp('8', 'A8', 'E', 60)]
  const r = reportOf(p1, [], p3)

  it('keeps top accounts over the range, folds the rest into Other, keeps empty periods and colors by tree order', () => {
    const m = stackedModel(r, 'expenses', labels, theme, periodAxis)!
    expect(m.periods.map((p) => p.label)).toEqual(['01', '02', '03'])
    expect(m.series.map((s) => s.name)).toEqual(['A1', 'A2', 'A3', 'A4', 'A5', 'Other'])
    expect(m.series[0]!.values).toEqual([0, 0, 1000])
    expect(m.series.at(-1)).toMatchObject({values: [100, 0, 60], color: LIGHT_OTHER, members: ['A6', 'A8']})
    expect(m.series.find((s) => s.name === 'A2')!.color).toBe(LIGHT_PALETTE[1])
    expect(m.totals).toEqual([1500, 0, 1060])
    expect(m.hidden.map((h) => `${h.label}=${h.report}`)).toEqual(['A1 (20260101-20260128)=-10', 'A7=-50'])
    expect(m.total).toBe('1060')
    expect(stackedModel(r, 'income', labels, theme, periodAxis)).toBeNull()
  })

  it('builds stacked bars with a per-period tooltip', () => {
    const m = stackedModel(r, 'expenses', labels, theme, periodAxis)!
    const o = stackedOption(m, 'Total', theme, '.')
    expect((o.xAxis as {data: string[]}).data).toEqual(['01', '02', '03'])
    const series = o.series as {type: string; stack: string; data: number[]}[]
    expect(series.every((s) => s.type === 'bar' && s.stack === 'total')).toBe(true)
    const tip = (o.tooltip as {formatter: (p: unknown) => string}).formatter([{dataIndex: 2}])
    expect(tip).toContain('A1: 10.00 $')
    expect(tip).toContain('Other: 0.60 $')
    expect(tip).toContain('Total: 10.60 $')
    expect(tip).not.toContain('A2')
  })
})

describe('versus', () => {
  const r = reportOf([inc('I', 'Income', '0', 1000), exp('E', 'Expenses', '0', 400)], [], [exp('E', 'Expenses', '0', 300)])

  it('sums kind totals per period with balance', () => {
    const m = versusModel(r, periodAxis)!
    expect(m.income).toEqual([1000, 0, 0])
    expect(m.expenses).toEqual([400, 0, 300])
    expect(m.balance).toEqual([600, 0, -300])
    expect(versusModel(reportOf([]), periodAxis)).toBeNull()
  })

  it('draws expenses down, the balance as a line on the same axis, positive expenses in the tooltip', () => {
    const m = versusModel(r, periodAxis)!
    const o = versusOption(m, {kind: labels.kind, balance: 'Balance'}, theme, '.')
    const series = o.series as {type: string; name: string; data: number[]; yAxisIndex?: number}[]
    expect(series.map((s) => `${s.type}:${s.name}`)).toEqual(['bar:Income', 'bar:Expenses', 'line:Balance'])
    expect(series[1]!.data).toEqual([-400, -0, -300])
    expect(series.every((s) => s.yAxisIndex === undefined)).toBe(true)
    expect(Array.isArray(o.yAxis)).toBe(false)
    expect((o.legend as {data: string[]}).data).toEqual(['Income', 'Expenses', 'Balance'])
    const tip = (o.tooltip as {formatter: (p: unknown) => string}).formatter([{dataIndex: 0}])
    expect(tip).toContain('Expenses: 4.00 $')
    expect(tip).toContain('Balance: 6.00 $')
  })
})

describe('sankey', () => {
  const sl: SankeyLabels = {...labels, budget: 'Budget', savings: 'Savings', shortfall: 'Shortfall'}

  it('flows income through the budget to expenses and savings, folds small accounts, hides negatives', () => {
    const rows = [
      inc('I', 'Income', '0', 10000), inc('1', 'Salary', 'I', 9000), inc('2', 'Bonus', 'I', 1000), inc('3', 'Refund', 'I', -100),
      exp('E', 'Expenses', '0', 6000), exp('4', 'Rent', 'E', 5900, {currency: eur, total: '5000'}), exp('5', 'Tips', 'E', 50), exp('6', 'Fees', 'E', 50),
    ]
    const m = sankeyModel(rows, usd, sl, theme)
    expect(m.nodes.map((n) => `${n.column}:${n.name}=${n.value}`)).toEqual([
      '0:Salary=9000', '0:Bonus=1000', '1:Budget=10000', '2:Rent=5900', '2:Other=100', '2:Savings=4000',
    ])
    expect(m.links).toContainEqual({source: 'budget', target: 'savings', value: 4000})
    expect(m.links).toContainEqual({source: 'in:1', target: 'budget', value: 9000})
    expect(m.hidden.map((h) => h.label)).toEqual(['Income / Refund'])
    const o = sankeyOption(m, theme, '.')
    const s = (o.series as {type: string; data: {name: string}[]; links: unknown[]; label: {formatter: (p: {name: string}) => string}}[])[0]!
    expect(s.type).toBe('sankey')
    expect(s.data.map((d) => d.name)).toEqual(m.nodes.map((n) => n.id))
    expect(s.label.formatter({name: 'out:4'})).toBe('Rent: 50.00 € (59.00 $)')
    expect(s.label.formatter({name: 'budget'})).toBe('Budget: 100.00 $')
  })

  it('adds a shortfall on the left when expenses exceed income', () => {
    const rows = [inc('I', 'Income', '0', 100), inc('1', 'Salary', 'I', 100), exp('E', 'Expenses', '0', 300), exp('4', 'Rent', 'E', 300)]
    const m = sankeyModel(rows, usd, sl, theme)
    expect(m.nodes.map((n) => `${n.column}:${n.name}=${n.value}`)).toEqual(['0:Salary=100', '0:Shortfall=200', '1:Budget=300', '2:Rent=300'])
    expect(sankeyBlocks(reportOf(rows, []), sl, theme)).toHaveLength(1)
  })
})

describe('axisDateFormat', () => {
  it('drops the day for monthly splits', () => {
    expect(axisDateFormat('DD.MM.YYYY', true)).toBe('MM.YYYY')
    expect(axisDateFormat('YYYY-MM-DD', true)).toBe('YYYY-MM')
    expect(axisDateFormat('DD.MM.YYYY', false)).toBe('DD.MM.YYYY')
  })
})
