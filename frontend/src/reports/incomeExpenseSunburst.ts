import type {SunburstSeriesOption} from 'echarts/charts'
import type {TooltipComponentOption} from 'echarts/components'
import type {ComposeOption} from 'echarts/core'
import type {ChartTheme} from '@/charts/theme'
import {escapeHtml, moneyText, nodeTip, type SunburstModel, type SunNode} from './incomeExpenseModel'

// Вид «Солнечные лучи» отчета «Доходы и расходы»: модель дерева (incomeExpenseModel) -> опции ECharts (без DOM)
export * from './incomeExpenseModel'

export type SunburstOption = ComposeOption<SunburstSeriesOption | TooltipComponentOption>

/**
 * Опции ECharts для модели: в центре - вид и его итог со знаком в валюте отчета; в подсказке - сумма счета в его
 * валюте (в другой валюте - в скобках сумма в валюте отчета) и доля; щелчок по сектору - переход в него, по центру - вверх. */
export function sunburstOption(m: SunburstModel, kindLabel: string, theme: ChartTheme, decimalSeparator: string): SunburstOption {
  const money = (v: string | number): string => moneyText(v, m.currency, decimalSeparator)
  // Подсказки по id узла: полный путь, сумма, доля от итога диаграммы
  const tips = new Map<string, string>()
  const rootTip = `${escapeHtml(kindLabel)}<br/>${escapeHtml(money(m.total))}`
  tips.set('root', rootTip)

  type Item = NonNullable<SunburstSeriesOption['data']>[number]
  const item = (n: SunNode): Item => {
    tips.set(n.id, nodeTip(n, m, decimalSeparator))
    return {id: n.id, name: n.name, value: n.value, itemStyle: {color: n.color}, children: n.children.length > 0 ? n.children.map(item) : undefined}
  }

  const root: Item = {
    id: 'root', name: kindLabel, value: m.value, children: m.nodes.map(item),
    itemStyle: {color: theme.background, borderColor: theme.border, borderWidth: 1},
    label: {formatter: `${kindLabel}\n${money(m.total)}`, rotate: 0, fontWeight: 'bold', color: theme.text, overflow: 'break'},
  }

  return {
    tooltip: {
      trigger: 'item', backgroundColor: theme.background, borderColor: theme.border, textStyle: {color: theme.text},
      formatter: (params) => {
        const p = Array.isArray(params) ? params[0] : params
        const data = p?.data as {id?: unknown} | undefined
        return typeof data?.id === 'string' ? (tips.get(data.id) ?? '') : ''
      },
    },
    series: [{
      type: 'sunburst',
      radius: [0, '95%'],
      // порядок дерева, без сортировки по величине
      sort: () => 0,
      nodeClick: 'rootToNode',
      emphasis: {focus: 'ancestor'},
      itemStyle: {borderColor: theme.background, borderWidth: 1},
      label: {color: theme.text, fontSize: 11, rotate: 'radial', minAngle: 12, overflow: 'truncate', width: 90},
      data: [root],
    }],
  }
}
