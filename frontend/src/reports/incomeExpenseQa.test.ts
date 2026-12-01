import {describe, expect, it} from 'vitest'
import type {Currency} from '@/api/gen/common'
import type {IncomeExpenseReport, IncomeExpenseRow} from '@/api/gen/income_expense'
import {chartTheme} from '@/charts/theme'
import {donutBlocks} from './incomeExpenseDonut'
import type {SunburstLabels} from './incomeExpenseModel'

// QA: цвет счета должен следовать за счетом, а не за его местом среди положительных частей отрезка
const usd: Currency = {id: 'USD', symbol: '$', name: 'US dollar', denom: 100}
const labels: SunburstLabels = {kind: {income: 'Income', expenses: 'Expenses'}, other: 'Other', own: (n) => `${n} (own)`}
const theme = chartTheme(false)
const row = (id: string, name: string, parent: string, total: number): IncomeExpenseRow => ({
  account: {id, full_code: id, name}, parent_id: parent, level: 1, is_leaf: true, kind: 'expenses', currency: usd,
  own: id === 'R' ? '0' : String(total), total: String(total), report_own: id === 'R' ? '0' : String(total), report_total: String(total),
})

describe('income/expense colors across periods', () => {
  it('keeps the color of an account when an earlier sibling turns negative in another period', () => {
    const report = {
      currency: usd, violations: [],
      periods: [
        {date_from: '20260101', date_to: '20260131', rows: [row('R', 'All', '0', 200), row('1', 'Rent', 'R', 100), row('2', 'Food', 'R', 100)]},
        {date_from: '20260201', date_to: '20260228', rows: [row('R', 'All', '0', 50), row('1', 'Rent', 'R', -50), row('2', 'Food', 'R', 100)]},
      ],
    } as unknown as IncomeExpenseReport
    const color = (i: number): string | undefined => donutBlocks(report, labels, theme)[i]!.models.expenses!.nodes.find((n) => n.name === 'Food')?.color
    expect(color(1)).toBe(color(0))
  })
})
