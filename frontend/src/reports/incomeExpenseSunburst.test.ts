import {describe, expect, it} from 'vitest'
import type {Currency} from '@/api/gen/common'
import type {IncomeExpenseRow} from '@/api/gen/income_expense'
import {chartTheme, LIGHT_OTHER, LIGHT_PALETTE} from '@/charts/theme'
import {mixColor, type SunNode, sunburstBlocks, sunburstModel, sunburstOption, type SunburstLabels} from './incomeExpenseSunburst'

const usd: Currency = {id: 'USD', symbol: '$', name: 'US dollar', denom: 100}
const labels: SunburstLabels = {kind: {income: 'Income', expenses: 'Expenses'}, other: 'Other', own: (n) => `${n} (own)`}
const theme = chartTheme(false)

const row = (id: string, name: string, parent: string, own: number, total: number, over: Partial<IncomeExpenseRow> = {}): IncomeExpenseRow => ({
  account: {id, full_code: id, name}, parent_id: parent, level: 0, is_leaf: false, kind: 'expenses', currency: usd, own: String(own), total: String(total), report_own: String(own), report_total: String(total), ...over,
})

// Корень вида (верхний уровень): секторов не дает, внутреннее кольцо - его подчиненные
const root = (total: number, own = 0, id = 'R', name = 'All'): IncomeExpenseRow => row(id, name, '0', own, total)

// Дерево расходов: собственные проводки, отрицательные части, мелкие братья
const rows: IncomeExpenseRow[] = [
  root(9770),
  row('1', 'Home', 'R', 200, 9000),
  row('2', 'Food', '1', 0, 6000),
  row('3', 'Groceries', '2', 5000, 5000),
  row('4', 'Cafe', '2', 1000, 1000),
  row('5', 'Rent', '1', 3000, 3000),
  row('6', 'Refund', '1', -200, -200),
  row('7', 'Car', 'R', -50, 1000),
  row('8', 'Fuel', '7', 1000, 1000),
  row('12', 'Parking', '7', 50, 50),
  row('9', 'Gifts', 'R', -300, -300),
  row('10', 'Tips', 'R', 30, 30),
  row('11', 'Fees', 'R', 40, 40),
]

const shape = (n: SunNode): unknown => (n.children.length > 0 ? {[`${n.name}=${n.value}`]: n.children.map(shape)} : `${n.name}=${n.value}`)

describe('sunburstModel', () => {
  const m = sunburstModel(rows, 'expenses', usd, labels, theme)

  it('builds the hierarchy from positive parts with the own synthetic node and folds small siblings', () => {
    expect(m.nodes.map(shape)).toEqual([
      {'Home=9200': [{'Food=6000': ['Groceries=5000', 'Cafe=1000']}, 'Rent=3000', 'Home (own)=200']},
      {'Car=1050': ['Fuel=1000', 'Parking=50']},
      'Other=70',
    ])
    expect(m.nodes[2]!.members).toEqual(['Tips', 'Fees'])
    expect(m.value).toBe(10320)
    expect(m.total).toBe('9770')
  })

  it('lists negative totals and negative own parts that are not shown', () => {
    expect(m.hidden).toEqual([
      {label: 'Home / Refund', amount: '-200', currency: usd, report: '-200'},
      {label: 'Car (own)', amount: '-50', currency: usd, report: '-50'},
      {label: 'Gifts', amount: '-300', currency: usd, report: '-300'},
    ])
  })

  it('colors top accounts by palette slots in tree order, descendants in the same hue, other in gray', () => {
    const [home, car, other] = m.nodes
    expect(home!.color).toBe(LIGHT_PALETTE[0])
    expect(car!.color).toBe(LIGHT_PALETTE[1])
    expect(other!.color).toBe(LIGHT_OTHER)
    const food = home!.children[0]!
    expect(food.color).toBe(mixColor(LIGHT_PALETTE[0], theme.background, 0.18))
    expect(food.children[0]!.color).toBe(mixColor(LIGHT_PALETTE[0], theme.background, 0.36))
    expect(mixColor('#000000', '#ffffff', 0.5)).toBe('#808080')
  })

  it('does not fold a single small sibling and keeps a zero-total node out of the list', () => {
    const x = sunburstModel([root(1005), row('1', 'A', 'R', 1000, 1000), row('2', 'B', 'R', 5, 5), row('3', 'Z', 'R', 0, 0)], 'expenses', usd, labels, theme)
    expect(x.nodes.map(shape)).toEqual(['A=1000', 'B=5'])
    expect(x.hidden).toEqual([])
  })

  it('omits everything when there are no positive parts', () => {
    const x = sunburstModel([root(-10), row('1', 'A', 'R', -10, -10)], 'income', usd, labels, theme)
    expect(x.value).toBe(0)
    expect(x.nodes).toEqual([])
    expect(x.hidden).toEqual([{label: 'A', amount: '-10', currency: usd, report: '-10'}])
  })

  it('starts from second-level accounts of several roots; root own amounts are own sectors in the inner ring', () => {
    const x = sunburstModel([
      root(1500, 500, 'R1', 'Main'), row('1', 'A', 'R1', 1000, 1000),
      root(1990, -10, 'R2', 'Extra'), row('2', 'B', 'R2', 0, 2000), row('3', 'C', '2', 2000, 2000),
    ], 'expenses', usd, labels, theme)
    expect(x.nodes.map(shape)).toEqual(['A=1000', 'Main (own)=500', {'B=2000': ['C=2000']}])
    expect(x.nodes[2]!.path).toEqual(['B'])
    expect(x.hidden).toEqual([{label: 'Extra (own)', amount: '-10', currency: usd, report: '-10'}])
    expect(x.total).toBe('3490')
    expect(x.nodes.map((n) => n.color)).toEqual([LIGHT_PALETTE[0], LIGHT_PALETTE[1], LIGHT_PALETTE[2]])
  })
})

describe('sunburstOption', () => {
  const m = sunburstModel(rows, 'expenses', usd, labels, theme)
  const option = sunburstOption(m, 'Expenses', theme, ',')
  const series = (option.series as Record<string, unknown>[])[0]!

  it('puts the kind and its signed total in the center and drills down on click', () => {
    expect(series.type).toBe('sunburst')
    expect(series.nodeClick).toBe('rootToNode')
    const data = series.data as {id: string; label: {formatter: string}; children: {id: string; itemStyle: {color: string}}[]}[]
    expect(data[0]!.label.formatter).toBe('Expenses\n97,70 $')
    expect(data[0]!.children.map((c) => c.id)).toEqual(['1', '7', 'root:other'])
    expect(data[0]!.children[0]!.itemStyle.color).toBe(LIGHT_PALETTE[0])
  })

  it('tooltip: full path, amount with currency and percent of the chart total', () => {
    const tooltip = option.tooltip as {formatter: (p: unknown) => string}
    expect(tooltip.formatter({data: {id: '3'}})).toBe('Home / Food / Groceries<br/>50,00 $ · 48,4%')
    expect(tooltip.formatter({data: {id: 'root:other'}})).toBe('Other<br/>0,70 $ · 0,7%<br/>Tips, Fees')
    expect(tooltip.formatter({data: {id: 'root'}})).toBe('Expenses<br/>97,70 $')
  })

  it('shows the account currency amount with the report currency amount in parentheses when they differ', () => {
    const eur: Currency = {id: 'EUR', symbol: '€', name: 'Euro', denom: 100}
    const x = sunburstOption(sunburstModel([root(2000), row('1', 'Trip', 'R', 1000, 1000, {currency: eur, report_own: '2000', report_total: '2000'})], 'expenses', usd, labels, theme), 'Expenses', theme, '.')
    expect((x.tooltip as {formatter: (p: unknown) => string}).formatter({data: {id: '1'}})).toBe('Trip<br/>10.00 € (20.00 $) · 100.0%')
  })

  it('escapes account names in the tooltip', () => {
    const x = sunburstOption(sunburstModel([root(10), row('1', '<b>', 'R', 10, 10)], 'expenses', usd, labels, theme), 'Expenses', theme, '.')
    expect((x.tooltip as {formatter: (p: unknown) => string}).formatter({data: {id: '1'}})).toContain('&#60;b&#62;')
  })
})

describe('sunburstBlocks', () => {
  it('skips empty periods and marks missing kinds; amounts in the report currency', () => {
    const blocks = sunburstBlocks({
      periods: [
        {date_from: '20260101', date_to: '20260131', rows: []},
        {date_from: '20260201', date_to: '20260228', rows: [
          row('R1', 'Income', '0', 0, 100, {kind: 'income'}), row('1', 'Salary', 'R1', 100, 100, {kind: 'income'}),
        ]},
      ],
      violations: [],
      currency: usd,
    }, labels, theme)
    expect(blocks).toHaveLength(1)
    expect(blocks[0]!.dateFrom).toBe('20260201')
    expect(blocks[0]!.models.income?.value).toBe(100)
    expect(blocks[0]!.models.income?.currency).toBe(usd)
    expect(blocks[0]!.models.expenses).toBeNull()
  })
})
