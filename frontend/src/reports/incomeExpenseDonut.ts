import type {PieSeriesOption} from 'echarts/charts'
import type {LegendComponentOption, TooltipComponentOption} from 'echarts/components'
import type {ComposeOption} from 'echarts/core'
import type {Currency} from '@/api/gen/common'
import type {IncomeExpenseReport, IncomeExpenseRow} from '@/api/gen/income_expense'
import type {ChartTheme} from '@/charts/theme'
import {type AccountColors, type IncomeExpenseKind, levelModel, modelBlocks, moneyText, nodeAmountText, nodeTip, percentText, type SunburstBlock, type SunburstLabels, type SunburstModel} from './incomeExpenseModel'

// Вид «Кольцевая диаграмма»: доли счетов второго уровня, итог в центре, не больше DONUT_MAX секторов

export type DonutOption = ComposeOption<PieSeriesOption | LegendComponentOption | TooltipComponentOption>

// Наибольшее число секторов вместе с «Прочее»
export const DONUT_MAX = 7

/** Модель кольца: один уровень, хвост после DONUT_MAX - 1 крупнейших - «Прочее». */
export const donutModel = (rows: readonly IncomeExpenseRow[], kind: IncomeExpenseKind, currency: Currency, labels: SunburstLabels, theme: ChartTheme, colors?: AccountColors): SunburstModel =>
  levelModel(rows, kind, currency, labels, theme, {max: DONUT_MAX}, colors)

export const donutBlocks = (report: IncomeExpenseReport, labels: SunburstLabels, theme: ChartTheme): SunburstBlock[] =>
  modelBlocks(report, labels, theme, (rows, kind, currency, colors) => donutModel(rows, kind, currency, labels, theme, colors))

/** Опции ECharts: кольцо, в центре вид и итог в валюте отчета, легенда с суммой и долей, подсказка как у «Солнечных лучей». */
export function donutOption(m: SunburstModel, kindLabel: string, theme: ChartTheme, decimalSeparator: string): DonutOption {
  const byName = new Map(m.nodes.map((n) => [n.name, n]))
  const tips = new Map(m.nodes.map((n) => [n.id, nodeTip(n, m, decimalSeparator)]))
  return {
    tooltip: {
      trigger: 'item', backgroundColor: theme.background, borderColor: theme.border, textStyle: {color: theme.text},
      formatter: (params) => {
        const p = Array.isArray(params) ? params[0] : params
        const data = p?.data as {id?: unknown} | undefined
        return typeof data?.id === 'string' ? (tips.get(data.id) ?? '') : ''
      },
    },
    legend: {
      type: 'scroll', orient: 'vertical', left: 0, top: 'middle', textStyle: {color: theme.text},
      formatter: (name: string) => {
        const n = byName.get(name)
        return n ? `${name}  ${nodeAmountText(n, m, decimalSeparator)} · ${percentText(n.value, m.value, decimalSeparator)}` : name
      },
    },
    series: [{
      type: 'pie',
      radius: ['55%', '85%'],
      center: ['70%', '50%'],
      avoidLabelOverlap: true,
      itemStyle: {borderColor: theme.background, borderWidth: 1},
      label: {show: true, position: 'center', formatter: `${kindLabel}\n${moneyText(m.total, m.currency, decimalSeparator)}`, color: theme.text, fontWeight: 'bold'},
      labelLine: {show: false},
      emphasis: {scale: true, label: {show: true}},
      data: m.nodes.map((n) => ({id: n.id, name: n.name, value: n.value, itemStyle: {color: n.color}})),
    }],
  }
}
