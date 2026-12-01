import type {BarSeriesOption, LineSeriesOption} from 'echarts/charts'
import type {GridComponentOption, LegendComponentOption, TooltipComponentOption} from 'echarts/components'
import type {ComposeOption} from 'echarts/core'
import type {Currency} from '@/api/gen/common'
import type {IncomeExpenseReport} from '@/api/gen/income_expense'
import type {ChartTheme} from '@/charts/theme'
import {escapeHtml, type IncomeExpenseKind, kindTotal, moneyText, type PeriodAxis} from './incomeExpenseModel'

// Вид «Доходы против расходов»: одна диаграмма за все отрезки в валюте отчета; доходы вверх, расходы вниз, линия сальдо

export type VersusOption = ComposeOption<BarSeriesOption | LineSeriesOption | GridComponentOption | LegendComponentOption | TooltipComponentOption>

// Названия рядов
export interface VersusLabels {
  kind: Record<IncomeExpenseKind, string>
  balance: string
}

// Итоги видов по отрезкам в минимальных единицах валюты отчета (со знаком, как в отчете)
export interface VersusModel {
  currency: Currency
  periods: PeriodAxis[]
  income: number[]
  expenses: number[]
  // доходы минус расходы
  balance: number[]
}

/** Модель: итоги видов (сумма итогов счетов верхнего уровня) по всем отрезкам; null - в отчете нет строк. */
export function versusModel(report: IncomeExpenseReport, period: (dateFrom: string, dateTo: string) => PeriodAxis): VersusModel | null {
  const currency = report.currency
  if (!currency || report.periods.every((p) => p.rows.length === 0)) return null
  const total = (rows: IncomeExpenseReport['periods'][number]['rows'], kind: IncomeExpenseKind): number => Number(kindTotal(rows.filter((r) => r.kind === kind)))
  const income = report.periods.map((p) => total(p.rows, 'income'))
  const expenses = report.periods.map((p) => total(p.rows, 'expenses'))
  return {
    currency,
    periods: report.periods.map((p) => period(p.date_from, p.date_to)),
    income, expenses,
    balance: income.map((v, i) => v - expenses[i]!),
  }
}

/** Цвета рядов: доходы и расходы - первые слоты палитры, сальдо - цвет текста. */
export const versusColors = (theme: ChartTheme): {income: string; expenses: string; balance: string} =>
  ({income: theme.palette[0]!, expenses: theme.palette[1]!, balance: theme.text})

/** Тексты подсказок по отрезкам: доходы, расходы (положительной суммой) и сальдо. */
export function versusTips(m: VersusModel, labels: VersusLabels, theme: ChartTheme, decimalSeparator: string): string[] {
  const c = versusColors(theme)
  const line = (color: string, name: string, v: number): string =>
    `<span style="color:${color}">●</span> ${escapeHtml(name)}: ${escapeHtml(moneyText(v, m.currency, decimalSeparator))}`
  return m.periods.map((p, i) => [
    `<b>${escapeHtml(p.title)}</b>`,
    line(c.income, labels.kind.income, m.income[i]!),
    line(c.expenses, labels.kind.expenses, m.expenses[i]!),
    line(c.balance, labels.balance, m.balance[i]!),
  ].join('<br/>'))
}

/** Опции ECharts: два ряда bar на одном stack (расходы с обратным знаком) и линия сальдо на той же оси Y. */
export function versusOption(m: VersusModel, labels: VersusLabels, theme: ChartTheme, decimalSeparator: string): VersusOption {
  const tips = versusTips(m, labels, theme, decimalSeparator)
  const c = versusColors(theme)
  return {
    grid: {left: 8, right: 8, top: 16, bottom: 40, containLabel: true},
    tooltip: {
      trigger: 'axis', axisPointer: {type: 'shadow'}, backgroundColor: theme.background, borderColor: theme.border, textStyle: {color: theme.text},
      formatter: (params) => {
        const p = Array.isArray(params) ? params[0] : params
        return typeof p?.dataIndex === 'number' ? (tips[p.dataIndex] ?? '') : ''
      },
    },
    legend: {bottom: 0, textStyle: {color: theme.text}, data: [labels.kind.income, labels.kind.expenses, labels.balance]},
    xAxis: {
      type: 'category', data: m.periods.map((p) => p.label),
      axisLabel: {color: theme.text}, axisLine: {onZero: true, lineStyle: {color: theme.border}}, axisTick: {show: false},
    },
    yAxis: {
      type: 'value',
      axisLabel: {color: theme.muted, formatter: (v: number) => moneyText(v, m.currency, decimalSeparator)},
      splitLine: {lineStyle: {color: theme.border}},
    },
    series: [
      {type: 'bar', id: 'income', name: labels.kind.income, stack: 'versus', barMaxWidth: 48, itemStyle: {color: c.income}, data: m.income},
      {type: 'bar', id: 'expenses', name: labels.kind.expenses, stack: 'versus', barMaxWidth: 48, itemStyle: {color: c.expenses}, data: m.expenses.map((v) => -v)},
      {type: 'line', id: 'balance', name: labels.balance, symbol: 'circle', symbolSize: 6, itemStyle: {color: c.balance}, lineStyle: {color: c.balance, width: 2}, data: m.balance},
    ],
  }
}
