import type {TreemapSeriesOption} from 'echarts/charts'
import type {TooltipComponentOption} from 'echarts/components'
import type {ComposeOption} from 'echarts/core'
import type {IncomeExpenseReport} from '@/api/gen/income_expense'
import type {ChartTheme} from '@/charts/theme'
import {nodeTip, type SunburstBlock, type SunburstLabels, sunburstBlocks, type SunburstModel, type SunNode} from './incomeExpenseModel'

// Вид «Карта-дерево»: та же модель дерева, что у «Солнечных лучей» (площадь - сумма в валюте отчета, цвет - тон счета
// второго уровня); щелчок по счету - переход в него, навигация вверх - строкой пути

export type TreemapOption = ComposeOption<TreemapSeriesOption | TooltipComponentOption>

export const treemapBlocks = (report: IncomeExpenseReport, labels: SunburstLabels, theme: ChartTheme): SunburstBlock[] =>
  sunburstBlocks(report, labels, theme)

/** Опции ECharts: вложенные прямоугольники до двух уровней за раз, подписи только у достаточно крупных. */
export function treemapOption(m: SunburstModel, kindLabel: string, theme: ChartTheme, decimalSeparator: string): TreemapOption {
  const tips = new Map<string, string>()
  type Item = NonNullable<TreemapSeriesOption['data']>[number]
  const item = (n: SunNode): Item => {
    tips.set(n.id, nodeTip(n, m, decimalSeparator))
    return {id: n.id, name: n.name, value: n.value, itemStyle: {color: n.color}, children: n.children.length > 0 ? n.children.map(item) : undefined}
  }
  const data = m.nodes.map(item)
  return {
    tooltip: {
      trigger: 'item', backgroundColor: theme.background, borderColor: theme.border, textStyle: {color: theme.text},
      formatter: (params) => {
        const p = Array.isArray(params) ? params[0] : params
        const d = p?.data as {id?: unknown} | undefined
        return typeof d?.id === 'string' ? (tips.get(d.id) ?? '') : ''
      },
    },
    series: [{
      type: 'treemap',
      name: kindLabel,
      left: 0, right: 0, top: 0, bottom: 28,
      roam: false,
      leafDepth: 2,
      nodeClick: 'zoomToNode',
      // подписи у прямоугольников площадью от visibleMin; меньшие без подписи
      visibleMin: 300,
      label: {show: true, color: theme.text, fontSize: 11, overflow: 'truncate'},
      upperLabel: {show: true, height: 18, color: theme.text, fontSize: 11},
      itemStyle: {borderColor: theme.background, borderWidth: 1, gapWidth: 1},
      breadcrumb: {show: true, bottom: 0, itemStyle: {color: theme.background, borderColor: theme.border, textStyle: {color: theme.text}}},
      data,
    }],
  }
}
