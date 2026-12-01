import type {BarSeriesOption} from 'echarts/charts'
import type {GridComponentOption, TooltipComponentOption} from 'echarts/components'
import type {ComposeOption} from 'echarts/core'
import type {Currency} from '@/api/gen/common'
import type {IncomeExpenseReport, IncomeExpenseRow} from '@/api/gen/income_expense'
import type {ChartTheme} from '@/charts/theme'
import {type AccountColors, type IncomeExpenseKind, levelModel, modelBlocks, nodeAmountText, nodeTip, type SunburstBlock, type SunburstLabels, type SunburstModel} from './incomeExpenseModel'

// Вид «Горизонтальные столбцы»: счета второго уровня по убыванию, «Прочее» последним, без ограничения числа строк

export type BarsOption = ComposeOption<BarSeriesOption | GridComponentOption | TooltipComponentOption>

// Высота одной строки и полей диаграммы, пикселей
export const BAR_ROW_HEIGHT = 28
const BAR_PADDING = 40

export const barsModel = (rows: readonly IncomeExpenseRow[], kind: IncomeExpenseKind, currency: Currency, labels: SunburstLabels, theme: ChartTheme, colors?: AccountColors): SunburstModel =>
  levelModel(rows, kind, currency, labels, theme, {}, colors)

export const barsBlocks = (report: IncomeExpenseReport, labels: SunburstLabels, theme: ChartTheme): SunburstBlock[] =>
  modelBlocks(report, labels, theme, (rows, kind, currency, colors) => barsModel(rows, kind, currency, labels, theme, colors))

/** Высота диаграммы по числу строк. */
export const barsHeight = (m: SunburstModel): number => m.nodes.length * BAR_ROW_HEIGHT + BAR_PADDING

/** Опции ECharts: категории на оси Y сверху вниз в порядке модели, сумма справа от столбца. */
export function barsOption(m: SunburstModel, theme: ChartTheme, decimalSeparator: string): BarsOption {
  const tips = new Map(m.nodes.map((n) => [n.id, nodeTip(n, m, decimalSeparator)]))
  const texts = new Map(m.nodes.map((n) => [n.id, nodeAmountText(n, m, decimalSeparator)]))
  return {
    grid: {left: 8, right: 8, top: 8, bottom: 8, containLabel: true},
    tooltip: {
      trigger: 'item', backgroundColor: theme.background, borderColor: theme.border, textStyle: {color: theme.text},
      formatter: (params) => {
        const p = Array.isArray(params) ? params[0] : params
        const data = p?.data as {id?: unknown} | undefined
        return typeof data?.id === 'string' ? (tips.get(data.id) ?? '') : ''
      },
    },
    xAxis: {type: 'value', show: false, max: (v: {max: number}) => v.max * 1.6},
    yAxis: {
      type: 'category', inverse: true, data: m.nodes.map((n) => n.name),
      axisLabel: {color: theme.text, width: 160, overflow: 'truncate'}, axisLine: {lineStyle: {color: theme.border}}, axisTick: {show: false},
    },
    series: [{
      type: 'bar',
      barMaxWidth: 20,
      label: {
        show: true, position: 'right', color: theme.text,
        formatter: (p) => {
          const data = p.data as {id?: unknown} | undefined
          return typeof data?.id === 'string' ? (texts.get(data.id) ?? '') : ''
        },
      },
      data: m.nodes.map((n) => ({id: n.id, value: n.value, itemStyle: {color: n.color}})),
    }],
  }
}
