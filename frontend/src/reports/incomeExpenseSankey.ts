import type {SankeySeriesOption} from 'echarts/charts'
import type {TooltipComponentOption} from 'echarts/components'
import type {ComposeOption} from 'echarts/core'
import type {Currency} from '@/api/gen/common'
import type {IncomeExpenseReport, IncomeExpenseRow} from '@/api/gen/income_expense'
import type {ChartTheme} from '@/charts/theme'
import {type AccountColors, accountAmountText, escapeHtml, type IncomeExpenseKind, type HiddenAmount, levelModel, membersText, moneyText, PATH_SEPARATOR, percentText, reportColors, type SunburstLabels, type SunNode} from './incomeExpenseModel'

// Вид «Потоки денег»: источники доходов -> бюджет отрезка -> статьи расходов и остаток (или недостача слева)

export type SankeyOption = ComposeOption<SankeySeriesOption | TooltipComponentOption>

// Тексты вида
export interface SankeyLabels extends SunburstLabels {
  budget: string
  savings: string
  shortfall: string
}

// Узел потока; value - в минимальных единицах валюты отчета
export interface SankeyNode {
  // уникальный ключ узла (ECharts связывает узлы по name, поэтому в опции он идет как name)
  id: string
  name: string
  column: 0 | 1 | 2
  value: number
  color: string
  // счет (сумма в валюте счета и отчета), «Прочее» (members) или служебный узел (ни того, ни другого)
  node?: SunNode
}

export interface SankeyLink {
  source: string
  target: string
  value: number
}

export interface SankeyModel {
  currency: Currency
  // суммы положительных частей доходов и расходов
  income: number
  expenses: number
  nodes: SankeyNode[]
  links: SankeyLink[]
  hidden: HiddenAmount[]
}

export const BUDGET_ID = 'budget'
export const SAVINGS_ID = 'savings'
export const SHORTFALL_ID = 'shortfall'

/**
 * Модель потоков одного отрезка: слева счета второго уровня доходов, в середине «Бюджет», справа счета расходов и
 * «Остаток» (если доходы больше расходов); если расходы больше, слева добавляется «Недостача». Счета меньше OTHER_SHARE
 * большей стороны (не меньше двух) сворачиваются в «Прочее» своей стороны; отрицательные итоги - в hidden с видом в подписи.
 */
export function sankeyModel(rows: readonly IncomeExpenseRow[], currency: Currency, labels: SankeyLabels, theme: ChartTheme, colors?: Record<IncomeExpenseKind, AccountColors>): SankeyModel {
  const side = (kind: IncomeExpenseKind, base?: number) =>
    levelModel(rows.filter((r) => r.kind === kind), kind, currency, labels, theme, base === undefined ? {max: Number.MAX_SAFE_INTEGER} : {base}, colors?.[kind])
  const base = Math.max(side('income').value, side('expenses').value)
  const inc = side('income', base)
  const exp = side('expenses', base)

  const nodes: SankeyNode[] = []
  const links: SankeyLink[] = []
  const add = (prefix: string, column: 0 | 2, list: SunNode[]): void => {
    for (const n of list) {
      const id = `${prefix}:${n.id}`
      nodes.push({id, name: n.name, column, value: n.value, color: n.color, node: n})
      links.push(column === 0 ? {source: id, target: BUDGET_ID, value: n.value} : {source: BUDGET_ID, target: id, value: n.value})
    }
  }
  add('in', 0, inc.nodes)
  // служебные узлы: недостача и остаток - цвета палитры «красный» и «зеленый», бюджет - приглушенный
  if (exp.value > inc.value) {
    nodes.push({id: SHORTFALL_ID, name: labels.shortfall, column: 0, value: exp.value - inc.value, color: theme.palette[7 % theme.palette.length]!})
    links.push({source: SHORTFALL_ID, target: BUDGET_ID, value: exp.value - inc.value})
  }
  nodes.push({id: BUDGET_ID, name: labels.budget, column: 1, value: base, color: theme.muted})
  add('out', 2, exp.nodes)
  if (inc.value > exp.value) {
    nodes.push({id: SAVINGS_ID, name: labels.savings, column: 2, value: inc.value - exp.value, color: theme.palette[2 % theme.palette.length]!})
    links.push({source: BUDGET_ID, target: SAVINGS_ID, value: inc.value - exp.value})
  }
  const hidden = [
    ...inc.hidden.map((h) => ({...h, label: `${labels.kind.income}${PATH_SEPARATOR}${h.label}`})),
    ...exp.hidden.map((h) => ({...h, label: `${labels.kind.expenses}${PATH_SEPARATOR}${h.label}`})),
  ]
  return {currency, income: inc.value, expenses: exp.value, nodes, links, hidden}
}

// Блок отрезка с моделью потоков
export interface SankeyBlock {
  dateFrom: string
  dateTo: string
  model: SankeyModel
}

/** Блоки по отрезкам отчета (цвета счетов общие для отчета); отрезки без строк пропускаются. */
export function sankeyBlocks(report: IncomeExpenseReport, labels: SankeyLabels, theme: ChartTheme): SankeyBlock[] {
  const currency = report.currency
  if (!currency) return []
  const colors = reportColors(report, labels, theme)
  return report.periods.filter((p) => p.rows.length > 0).map((p) => ({dateFrom: p.date_from, dateTo: p.date_to, model: sankeyModel(p.rows, currency, labels, theme, colors)}))
}

/** Текст суммы узла: счет - в его валюте (с суммой в валюте отчета), остальные - в валюте отчета. */
export function sankeyNodeAmount(n: SankeyNode, m: SankeyModel, decimalSeparator: string): string {
  return n.node?.account ? accountAmountText(n.node.account, m.currency, decimalSeparator) : moneyText(n.value, m.currency, decimalSeparator)
}

/** Опции ECharts: sankey с узлами по колонкам, подписи «название: сумма», подсказки узлов и потоков с долей от бюджета. */
export function sankeyOption(m: SankeyModel, theme: ChartTheme, decimalSeparator: string): SankeyOption {
  const byId = new Map(m.nodes.map((n) => [n.id, n]))
  const budget = Math.max(m.income, m.expenses)
  const amount = new Map(m.nodes.map((n) => [n.id, sankeyNodeAmount(n, m, decimalSeparator)]))
  const nodeTip = (n: SankeyNode): string => {
    const members = n.node?.members ? `<br/>${membersText(n.node.members)}` : ''
    const share = n.id === BUDGET_ID ? '' : ` · ${escapeHtml(percentText(n.value, budget, decimalSeparator))}`
    return `${escapeHtml(n.name)}<br/>${escapeHtml(amount.get(n.id) ?? '')}${share}${members}`
  }
  return {
    tooltip: {
      trigger: 'item', backgroundColor: theme.background, borderColor: theme.border, textStyle: {color: theme.text},
      formatter: (params) => {
        const p = Array.isArray(params) ? params[0] : params
        const data = p?.data as {name?: unknown; source?: unknown; target?: unknown} | undefined
        if (typeof data?.source === 'string' && typeof data.target === 'string') {
          const s = byId.get(data.source)
          const t = byId.get(data.target)
          // поток - сумма счета на его конце (не бюджета)
          const end = s?.id === BUDGET_ID ? t : s
          return s && t && end ? `${escapeHtml(s.name)} → ${escapeHtml(t.name)}<br/>${nodeTip(end).split('<br/>').slice(1).join('<br/>')}` : ''
        }
        const n = typeof data?.name === 'string' ? byId.get(data.name) : undefined
        return n ? nodeTip(n) : ''
      },
    },
    series: [{
      type: 'sankey',
      // поля под подписи крайних колонок: слева подписи доходов, справа - расходов
      left: '22%', right: '22%', top: 16, bottom: 8,
      nodeAlign: 'justify',
      nodeGap: 10,
      layoutIterations: 0,
      draggable: false,
      emphasis: {focus: 'adjacency'},
      lineStyle: {color: 'gradient', opacity: 0.35, curveness: 0.5},
      label: {
        color: theme.text, fontSize: 11, width: 160, overflow: 'truncate',
        formatter: (p) => {
          const n = byId.get(p.name)
          return n ? `${n.name}: ${amount.get(n.id) ?? ''}` : ''
        },
      },
      data: m.nodes.map((n) => ({
        name: n.id, value: n.value, depth: n.column, itemStyle: {color: n.color, borderColor: n.color},
        label: {position: n.column === 0 ? 'left' : n.column === 2 ? 'right' : 'top'},
      })),
      links: m.links.map((l) => ({...l})),
    }],
  }
}
