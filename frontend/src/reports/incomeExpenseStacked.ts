import type {BarSeriesOption} from 'echarts/charts'
import type {GridComponentOption, LegendComponentOption, TooltipComponentOption} from 'echarts/components'
import type {ComposeOption} from 'echarts/core'
import type {Currency} from '@/api/gen/common'
import type {IncomeExpenseReport} from '@/api/gen/income_expense'
import type {ChartTheme} from '@/charts/theme'
import {type AccountAmount, accountAmountText, escapeHtml, type HiddenAmount, colorOf, type IncomeExpenseKind, kindTotal, levelItems, levelOrder, orderColors, membersText, moneyText, type PeriodAxis, type SunburstLabels} from './incomeExpenseModel'

// Вид «Столбцы с накоплением»: одна диаграмма на вид за все отрезки; столбец - отрезок, части - счета второго уровня

export type StackedOption = ComposeOption<BarSeriesOption | GridComponentOption | LegendComponentOption | TooltipComponentOption>

// Наибольшее число частей столбца вместе с «Прочее» (5 крупнейших счетов и «Прочее»)
export const STACKED_MAX = 6

// Ряд диаграммы: счет (или «Прочее») по отрезкам; values - в минимальных единицах валюты отчета, не меньше нуля
export interface StackedSeries {
  id: string
  name: string
  color: string
  values: number[]
  // сумма счета за отрезок в валюте счета и отчета (null - нет оборотов); у «Прочее» нет
  amounts?: (AccountAmount | null)[]
  members?: string[]
}

export interface StackedModel {
  kind: IncomeExpenseKind
  currency: Currency
  periods: PeriodAxis[]
  // настоящий итог вида за все отрезки в валюте отчета со знаком (строка int64)
  total: string
  series: StackedSeries[]
  // итог столбца каждого отрезка (сумма показанных частей)
  totals: number[]
  hidden: HiddenAmount[]
}

// Счет за весь диапазон: суммы по отрезкам и итог со знаком
interface Track {
  id: string
  name: string
  currency: Currency
  amounts: (AccountAmount | null)[]
  amount: bigint
  report: bigint
}

const addAmount = (a: string, b: string): string => (BigInt(a) + BigInt(b)).toString()

/**
 * Модель вида по всем отрезкам отчета (пустые отрезки остаются на оси нулями); null - строк вида нет ни в одном отрезке.
 * Счет с отрицательным итогом за весь диапазон не рисуется и попадает в hidden с итогом за диапазон; отрицательная сумма
 * показанного счета в отдельном отрезке рисуется нулем и попадает в hidden с подписью отрезка. Цвета - слоты палитры по
 * порядку дерева по всем отрезкам (общие для всех видов; отрицательные и свернутые счета тоже занимают слот); ряды по убыванию суммы, после STACKED_MAX - 1 крупнейших - «Прочее» (последним).
 */
export function stackedModel(report: IncomeExpenseReport, kind: IncomeExpenseKind, labels: SunburstLabels, theme: ChartTheme, period: (dateFrom: string, dateTo: string) => PeriodAxis): StackedModel | null {
  const currency = report.currency
  if (!currency) return null
  const count = report.periods.length
  const tracks = new Map<string, Track>()
  let any = false
  let total = 0n
  const sets = report.periods.map((p) => p.rows.filter((r) => r.kind === kind))
  // порядок дерева по всем отрезкам и цвета счетов - общие для отчета
  const order = levelOrder(sets, currency, labels)
  const colors = orderColors(order, theme)
  sets.forEach((rows, i) => {
    if (rows.length > 0) any = true
    total += BigInt(kindTotal(rows))
    for (const it of levelItems(rows, currency, labels)) {
      let t = tracks.get(it.id)
      if (!t) {
        t = {id: it.id, name: it.name, currency: it.account.currency, amounts: Array<AccountAmount | null>(count).fill(null), amount: 0n, report: 0n}
        tracks.set(it.id, t)
      }
      const old = t.amounts[i]
      t.amounts[i] = old ? {...old, amount: addAmount(old.amount, it.account.amount), report: addAmount(old.report, it.account.report)} : it.account
      t.amount += BigInt(it.account.amount)
      t.report += BigInt(it.account.report)
    }
  })
  if (!any) return null

  const periods = report.periods.map((p) => period(p.date_from, p.date_to))
  const hidden: HiddenAmount[] = []
  const shown: (StackedSeries & {sum: number})[] = []
  for (const id of order) {
    const t = tracks.get(id)!
    if (t.report <= 0n) {
      if (t.report !== 0n || t.amount !== 0n) hidden.push({label: t.name, amount: t.amount.toString(), currency: t.currency, report: t.report.toString()})
      continue
    }
    const values = t.amounts.map((a, i) => {
      const v = a ? Number(a.report) : 0
      if (a && v < 0) hidden.push({label: `${t.name} (${periods[i]!.title})`, ...a})
      return Math.max(v, 0)
    })
    shown.push({id, name: t.name, color: colorOf(colors, id, theme), values, amounts: t.amounts, sum: values.reduce((s, v) => s + v, 0)})
  }

  const sorted = [...shown].sort((a, b) => b.sum - a.sum)
  const small = sorted.length > STACKED_MAX ? sorted.slice(STACKED_MAX - 1) : []
  const series: StackedSeries[] = (small.length > 0 ? sorted.slice(0, STACKED_MAX - 1) : sorted).map(({sum: _sum, ...s}) => s)
  if (small.length > 0) {
    series.push({
      id: 'other', name: labels.other, color: theme.other, members: small.map((s) => s.name),
      values: periods.map((_, i) => small.reduce((s, x) => s + x.values[i]!, 0)),
    })
  }
  const totals = periods.map((_, i) => series.reduce((s, x) => s + x.values[i]!, 0))
  return {kind, currency, periods, total: total.toString(), series, totals, hidden}
}

/** Тексты подсказок по отрезкам: подпись отрезка, ненулевые части с суммами (в валюте счета) и итог столбца. */
export function stackedTips(m: StackedModel, totalLabel: string, decimalSeparator: string): string[] {
  return m.periods.map((p, i) => {
    const lines = [`<b>${escapeHtml(p.title)}</b>`]
    for (const s of m.series) {
      const v = s.values[i]!
      if (v <= 0) continue
      const a = s.amounts?.[i]
      const text = a ? accountAmountText(a, m.currency, decimalSeparator) : moneyText(v, m.currency, decimalSeparator)
      const members = s.members ? `<br/><small>${membersText(s.members)}</small>` : ''
      lines.push(`<span style="color:${s.color}">●</span> ${escapeHtml(s.name)}: ${escapeHtml(text)}${members}`)
    }
    lines.push(`${escapeHtml(totalLabel)}: ${escapeHtml(moneyText(m.totals[i]!, m.currency, decimalSeparator))}`)
    return lines.join('<br/>')
  })
}

/** Опции ECharts: ось X - отрезки, ряды bar с общим stack, легенда снизу, подсказка по отрезку. */
export function stackedOption(m: StackedModel, totalLabel: string, theme: ChartTheme, decimalSeparator: string): StackedOption {
  const tips = stackedTips(m, totalLabel, decimalSeparator)
  return {
    grid: {left: 8, right: 8, top: 16, bottom: 40, containLabel: true},
    tooltip: {
      trigger: 'axis', axisPointer: {type: 'shadow'}, backgroundColor: theme.background, borderColor: theme.border, textStyle: {color: theme.text},
      formatter: (params) => {
        const p = Array.isArray(params) ? params[0] : params
        return typeof p?.dataIndex === 'number' ? (tips[p.dataIndex] ?? '') : ''
      },
    },
    legend: {type: 'scroll', bottom: 0, textStyle: {color: theme.text}},
    xAxis: {
      type: 'category', data: m.periods.map((p) => p.label),
      axisLabel: {color: theme.text}, axisLine: {lineStyle: {color: theme.border}}, axisTick: {show: false},
    },
    yAxis: {
      type: 'value',
      axisLabel: {color: theme.muted, formatter: (v: number) => moneyText(v, m.currency, decimalSeparator)},
      splitLine: {lineStyle: {color: theme.border}},
    },
    series: m.series.map((s) => ({
      type: 'bar', id: s.id, name: s.name, stack: 'total', barMaxWidth: 48,
      itemStyle: {color: s.color, borderColor: theme.background, borderWidth: 0.5},
      emphasis: {focus: 'series'},
      data: s.values,
    })),
  }
}
