import type {Currency} from '@/api/gen/common'
import type {IncomeExpenseReport, IncomeExpenseRow} from '@/api/gen/income_expense'
import type {ChartTheme} from '@/charts/theme'
import {formatDecimal} from '@/format/datetime'
import {formatMoney} from '@/format/scaled'

// Общая модель видов отчета «Доходы и расходы»: дерево счетов от второго уровня, отрицательные итоги, «Прочее», цвета, тексты сумм

export const INCOME_EXPENSE_KINDS = ['income', 'expenses'] as const
export type IncomeExpenseKind = (typeof INCOME_EXPENSE_KINDS)[number]

// Доля от итога диаграммы, ниже которой братья сворачиваются в «Прочее» (если таких не меньше двух)
export const OTHER_SHARE = 0.01

// Тексты, которые модель берет из i18n
export interface SunburstLabels {
  kind: Record<IncomeExpenseKind, string>
  other: string
  // название части «собственные проводки счета»
  own: (name: string) => string
}

// Сумма счета со знаком (строки int64): в валюте счета и в валюте отчета
export interface AccountAmount {
  amount: string
  currency: Currency
  report: string
}

// Узел диаграммы; value - в минимальных единицах валюты отчета, только положительные части
export interface SunNode {
  id: string
  name: string
  // путь названий от счета внутреннего кольца (второй уровень) до узла
  path: string[]
  value: number
  color: string
  children: SunNode[]
  // свернутые в «Прочее» узлы (названия); только у «Прочее»
  members?: string[]
  // итог счета (или собственные проводки) в валюте счета и отчета; нет у «Прочее»
  account?: AccountAmount
}

// Не показанная на диаграмме часть: счет (или собственные проводки счета) с отрицательным итогом
export interface HiddenAmount extends AccountAmount {
  label: string
}

export interface SunburstModel {
  kind: IncomeExpenseKind
  currency: Currency
  // настоящий итог вида в валюте отчета со знаком (строка int64)
  total: string
  // итог диаграммы: сумма положительных частей
  value: number
  nodes: SunNode[]
  hidden: HiddenAmount[]
}

// Промежуточный узел при построении: скрытые части поддерева решает родитель
interface Built {
  node: SunNode
  hidden: HiddenAmount[]
  total: AccountAmount
}

export const PATH_SEPARATOR = ' / '

/** Смешивает цвет #rrggbb с цветом to в доле share (0 - исходный цвет, 1 - to). */
export function mixColor(color: string, to: string, share: number): string {
  const rgb = (hex: string): number[] => {
    const h = hex.replace('#', '')
    return [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16) || 0)
  }
  const a = rgb(color)
  const b = rgb(to)
  return `#${a.map((v, i) => Math.round(v + (b[i]! - v) * share).toString(16).padStart(2, '0')).join('')}`
}

// Заливка потомков верхнего счета: тот же тон, светлее (ближе к фону) с каждым уровнем
const depthShare = (depth: number): number => Math.min(depth * 0.18, 0.6)

/** Корни (строки, чей родитель не входит в набор) и подчиненные по id родителя; порядок строк сохраняется. */
export function splitTree(rows: readonly IncomeExpenseRow[]): {roots: IncomeExpenseRow[]; childrenOf: Map<string, IncomeExpenseRow[]>} {
  const ids = new Set(rows.map((r) => r.account?.id ?? '0'))
  const childrenOf = new Map<string, IncomeExpenseRow[]>()
  const roots: IncomeExpenseRow[] = []
  for (const r of rows) {
    if (ids.has(r.parent_id) && r.parent_id !== (r.account?.id ?? '0')) {
      const list = childrenOf.get(r.parent_id) ?? []
      list.push(r)
      childrenOf.set(r.parent_id, list)
    } else {
      roots.push(r)
    }
  }
  return {roots, childrenOf}
}

/**
 * Модель диаграммы по строкам одного вида (строки в порядке дерева, суммы в валюте отчета). Корни - строки, чей
 * родитель не входит в набор (счета верхнего уровня); они секторами не рисуются: внутреннее кольцо - их подчиненные
 * счета (нескольких корней вместе), положительные собственные проводки корня - узел «(собственные)» в том же кольце. Значение узла - только положительные части: max(own, 0) + сумма значений
 * подчиненных; положительные собственные проводки счета с показанными подчиненными - отдельный узел «(собственные)».
 * Узлы с нулевым значением не показываются, а отрицательные итоги таких узлов и отрицательные собственные проводки
 * показанных счетов попадают в hidden. Братья меньше OTHER_SHARE итога (не меньше двух) сворачиваются в «Прочее».
 * Цвета счетов внутреннего кольца - из colors (общие для отчета, по умолчанию - по строкам rows), потомки - тот же тон светлее.
 */
export function sunburstModel(rows: readonly IncomeExpenseRow[], kind: IncomeExpenseKind, currency: Currency, labels: SunburstLabels, theme: ChartTheme, colors: AccountColors = rowsColors(rows, currency, labels, theme)): SunburstModel {
  const {roots, childrenOf} = splitTree(rows)

  // Оставляет показанные узлы; не показанные дают одну строку hidden со своим итогом (без подробностей поддерева)
  const keep = (built: Built[], hidden: HiddenAmount[]): SunNode[] => {
    const shown: SunNode[] = []
    for (const b of built) {
      if (b.node.value > 0) {
        shown.push(b.node)
        hidden.push(...b.hidden)
      } else if (BigInt(b.total.report) !== 0n || BigInt(b.total.amount) !== 0n) {
        hidden.push({label: b.node.path.join(PATH_SEPARATOR), ...b.total})
      }
    }
    return shown
  }

  function build(r: IncomeExpenseRow, parentPath: string[]): Built {
    const id = r.account?.id ?? '0'
    const name = r.account?.name ?? ''
    const path = [...parentPath, name]
    const hidden: HiddenAmount[] = []
    const cur = r.currency ?? currency
    const children = keep((childrenOf.get(id) ?? []).map((c) => build(c, path)), hidden)
    const own = Number(r.report_own)
    const value = Math.max(own, 0) + children.reduce((s, c) => s + c.value, 0)
    if (own > 0 && children.length > 0) {
      const ownName = labels.own(name)
      children.push({id: `${id}:own`, name: ownName, path: [...parentPath, ownName], value: own, color: '', children: [], account: {amount: r.own, currency: cur, report: r.report_own}})
    } else if (own < 0) {
      hidden.push({label: children.length > 0 ? labels.own(path.join(PATH_SEPARATOR)) : path.join(PATH_SEPARATOR), amount: r.own, currency: cur, report: r.report_own})
    }
    const total = {amount: r.total, currency: cur, report: r.report_total}
    return {node: {id, name, path, value, color: '', children, account: total}, hidden, total}
  }

  // Внутреннее кольцо: подчиненные корней и собственные проводки корней
  const hidden: HiddenAmount[] = []
  const nodes: SunNode[] = []
  for (const r of roots) {
    const id = r.account?.id ?? '0'
    const name = r.account?.name ?? ''
    nodes.push(...keep((childrenOf.get(id) ?? []).map((c) => build(c, [])), hidden))
    const cur = r.currency ?? currency
    const own = Number(r.report_own)
    if (own > 0) {
      const ownName = labels.own(name)
      nodes.push({id: `${id}:own`, name: ownName, path: [ownName], value: own, color: '', children: [], account: {amount: r.own, currency: cur, report: r.report_own}})
    } else if (own < 0) {
      hidden.push({label: labels.own(name), amount: r.own, currency: cur, report: r.report_own})
    }
  }
  const value = nodes.reduce((s, n) => s + n.value, 0)
  const total = roots.reduce((s, r) => s + BigInt(r.report_total), 0n).toString()

  // Сворачивание мелких братьев в «Прочее» (на каждом уровне)
  const fold = (list: SunNode[], parentId: string, parentPath: string[]): SunNode[] => {
    const small = list.filter((n) => n.value < value * OTHER_SHARE)
    const out = small.length >= 2 ? list.filter((n) => !small.includes(n)) : list
    for (const n of out) n.children = fold(n.children, n.id, n.path)
    if (small.length >= 2) {
      out.push({
        id: `${parentId}:other`, name: labels.other, path: [...parentPath, labels.other], value: small.reduce((s, n) => s + n.value, 0),
        color: '', children: [], members: small.map((n) => n.name),
      })
    }
    return out
  }
  const folded = fold(nodes, 'root', [])

  // Цвета: цвет счета внутреннего кольца из общей раскладки, «Прочее» - серый
  const paint = (n: SunNode, base: string, depth: number): void => {
    n.color = n.members ? theme.other : depth === 0 ? base : mixColor(base, theme.background, depthShare(depth))
    for (const c of n.children) paint(c, base, depth + 1)
  }
  for (const n of folded) paint(n, n.members ? theme.other : colorOf(colors, n.id, theme), 0)

  return {kind, currency, total, value, nodes: folded, hidden}
}

// Блок отрезка: доходы и расходы в валюте отчета (null - строк этого вида нет)
export interface SunburstBlock {
  dateFrom: string
  dateTo: string
  models: Record<IncomeExpenseKind, SunburstModel | null>
}

/** Блоки диаграмм по отрезкам отчета; отрезки без строк пропускаются. */
export const sunburstBlocks = (report: IncomeExpenseReport, labels: SunburstLabels, theme: ChartTheme): SunburstBlock[] =>
  modelBlocks(report, labels, theme, (rows, kind, currency, colors) => sunburstModel(rows, kind, currency, labels, theme, colors))

export const escapeHtml = (s: string): string => s.replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`)

/** Сумма в минимальных единицах с обозначением валюты по формату чисел пользователя. */
export const moneyText = (amount: string | number, currency: Currency, decimalSeparator: string): string =>
  formatMoney(typeof amount === 'number' ? String(Math.round(amount)) : amount, currency, decimalSeparator)

/** Сумма счета в его валюте; если валюта счета не валюта отчета - в скобках сумма в валюте отчета. */
export function accountAmountText(a: AccountAmount, reportCurrency: Currency, decimalSeparator: string): string {
  const text = moneyText(a.amount, a.currency, decimalSeparator)
  return a.currency.id === reportCurrency.id ? text : `${text} (${moneyText(a.report, reportCurrency, decimalSeparator)})`
}

/** Доля value от total в процентах с одним знаком после запятой. */
export const percentText = (value: number, total: number, decimalSeparator: string): string =>
  `${formatDecimal(total > 0 ? (value / total) * 100 : 0, 1, decimalSeparator)}%`

// Как сворачивать хвост плоского списка в «Прочее»: max - не больше max частей вместе с «Прочее»,
// иначе - части меньше OTHER_SHARE от base (по умолчанию - итога диаграммы), если их не меньше двух
export interface LevelFold {
  max?: number
  base?: number
}

// Часть плоского списка: счет второго уровня или собственные проводки счета верхнего уровня
export interface LevelItem {
  id: string
  name: string
  account: AccountAmount
}

/**
 * Части одного уровня в порядке дерева: счета второго уровня (подчиненные корней) с итогом и ненулевые собственные
 * проводки корней («(собственные)»). Знак сумм сохраняется.
 */
export function levelItems(rows: readonly IncomeExpenseRow[], currency: Currency, labels: Pick<SunburstLabels, 'own'>): LevelItem[] {
  const {roots, childrenOf} = splitTree(rows)
  const items: LevelItem[] = []
  for (const r of roots) {
    for (const c of childrenOf.get(r.account?.id ?? '0') ?? []) {
      items.push({id: c.account?.id ?? '0', name: c.account?.name ?? '', account: {amount: c.total, currency: c.currency ?? currency, report: c.report_total}})
    }
    if (BigInt(r.report_own) !== 0n || BigInt(r.own) !== 0n) {
      items.push({id: `${r.account?.id ?? '0'}:own`, name: labels.own(r.account?.name ?? ''), account: {amount: r.own, currency: r.currency ?? currency, report: r.report_own}})
    }
  }
  return items
}

/** Итог вида в валюте отчета со знаком (строка int64): сумма итогов корней. */
export const kindTotal = (rows: readonly IncomeExpenseRow[]): string =>
  splitTree(rows).roots.reduce((s, r) => s + BigInt(r.report_total), 0n).toString()

// Цвета счетов одного вида: id части уровня (счет второго уровня или «<корень>:own») -> цвет палитры
export type AccountColors = ReadonlyMap<string, string>

/**
 * Части уровня (id) нескольких наборов строк одного вида в порядке дерева: порядки наборов сливаются, новая часть
 * встает перед ближайшей следующей уже известной частью своего набора (иначе - в конец).
 */
export function levelOrder(sets: readonly (readonly IncomeExpenseRow[])[], currency: Currency, labels: Pick<SunburstLabels, 'own'>): string[] {
  const order: string[] = []
  const known = new Set<string>()
  for (const rows of sets) {
    const items = levelItems(rows, currency, labels)
    items.forEach((it, j) => {
      if (known.has(it.id)) return
      const next = items.slice(j + 1).find((x) => known.has(x.id))
      const at = next ? order.indexOf(next.id) : -1
      if (at >= 0) order.splice(at, 0, it.id)
      else order.push(it.id)
      known.add(it.id)
    })
  }
  return order
}

/** Цвета по порядку частей: слот палитры - место части в порядке (отрицательные и свернутые части тоже занимают слот). */
export const orderColors = (order: readonly string[], theme: ChartTheme): AccountColors =>
  new Map(order.map((id, i) => [id, theme.palette[i % theme.palette.length]!]))

/** Цвета частей одного набора строк (когда общих для отчета нет). */
export const rowsColors = (rows: readonly IncomeExpenseRow[], currency: Currency, labels: Pick<SunburstLabels, 'own'>, theme: ChartTheme): AccountColors =>
  orderColors(levelOrder([rows], currency, labels), theme)

/** Цвета счетов отчета по видам: одна раскладка на все отрезки и все виды диаграмм. */
export function reportColors(report: IncomeExpenseReport, labels: Pick<SunburstLabels, 'own'>, theme: ChartTheme): Record<IncomeExpenseKind, AccountColors> {
  const currency = report.currency
  const one = (kind: IncomeExpenseKind): AccountColors =>
    currency ? orderColors(levelOrder(report.periods.map((p) => p.rows.filter((r) => r.kind === kind)), currency, labels), theme) : new Map()
  return {income: one('income'), expenses: one('expenses')}
}

/** Цвет части по раскладке; неизвестная часть - первый слот палитры. */
export const colorOf = (colors: AccountColors, id: string, theme: ChartTheme): string => colors.get(id) ?? theme.palette[0]!

/**
 * Плоская модель одного уровня: счета второго уровня (подчиненные корней) по итогу в валюте отчета и положительные
 * собственные проводки корней («(собственные)»). Части с положительным итогом показываются, отрицательные - в hidden.
 * Цвета - из colors (общие для отчета, по умолчанию - по строкам rows); части сортируются по убыванию,
 * хвост сворачивается в «Прочее» (последним). Узлы без подчиненных (children пусты).
 */
export function levelModel(rows: readonly IncomeExpenseRow[], kind: IncomeExpenseKind, currency: Currency, labels: SunburstLabels, theme: ChartTheme, fold: LevelFold = {}, colors: AccountColors = rowsColors(rows, currency, labels, theme)): SunburstModel {
  const items: SunNode[] = []
  const hidden: HiddenAmount[] = []
  for (const {id, name, account: a} of levelItems(rows, currency, labels)) {
    const v = Number(a.report)
    if (v > 0) items.push({id, name, path: [name], value: v, color: colorOf(colors, id, theme), children: [], account: a})
    else if (v < 0 || BigInt(a.amount) !== 0n) hidden.push({label: name, ...a})
  }
  const value = items.reduce((s, n) => s + n.value, 0)
  const total = kindTotal(rows)
  const sorted = [...items].sort((a, b) => b.value - a.value)
  let small: SunNode[]
  if (fold.max !== undefined) small = sorted.length > fold.max ? sorted.slice(fold.max - 1) : []
  else small = sorted.filter((n) => n.value < (fold.base ?? value) * OTHER_SHARE)
  const nodes = small.length >= 2 ? sorted.filter((n) => !small.includes(n)) : sorted
  if (small.length >= 2) {
    nodes.push({id: 'root:other', name: labels.other, path: [labels.other], value: small.reduce((s, n) => s + n.value, 0), color: theme.other, children: [], members: small.map((n) => n.name)})
  }
  return {kind, currency, total, value, nodes, hidden}
}

/**
 * Блоки по отрезкам отчета с моделью, построенной функцией model (с цветами счетов, общими для всего отчета);
 * отрезки без строк пропускаются.
 */
export function modelBlocks(report: IncomeExpenseReport, labels: Pick<SunburstLabels, 'own'>, theme: ChartTheme,
  model: (rows: readonly IncomeExpenseRow[], kind: IncomeExpenseKind, currency: Currency, colors: AccountColors) => SunburstModel): SunburstBlock[] {
  const blocks: SunburstBlock[] = []
  const currency = report.currency
  if (!currency) return blocks
  const colors = reportColors(report, labels, theme)
  for (const p of report.periods) {
    if (p.rows.length === 0) continue
    const one = (kind: IncomeExpenseKind): SunburstModel | null => {
      const rows = p.rows.filter((r) => r.kind === kind)
      return rows.length > 0 ? model(rows, kind, currency, colors[kind]) : null
    }
    blocks.push({dateFrom: p.date_from, dateTo: p.date_to, models: {income: one('income'), expenses: one('expenses')}})
  }
  return blocks
}

/** Текст подсказки узла: путь, сумма счета (или значение «Прочее»), доля и свернутые счета. */
export function nodeTip(n: SunNode, m: SunburstModel, decimalSeparator: string): string {
  const members = n.members ? `<br/>${membersText(n.members)}` : ''
  const amount = n.account ? accountAmountText(n.account, m.currency, decimalSeparator) : moneyText(n.value, m.currency, decimalSeparator)
  return `${escapeHtml(n.path.join(PATH_SEPARATOR))}<br/>${escapeHtml(amount)} · ${escapeHtml(percentText(n.value, m.value, decimalSeparator))}${members}`
}

/** Текст суммы узла: сумма счета в его валюте (с суммой в валюте отчета) или значение «Прочее» в валюте отчета. */
export const nodeAmountText = (n: SunNode, m: SunburstModel, decimalSeparator: string): string =>
  n.account ? accountAmountText(n.account, m.currency, decimalSeparator) : moneyText(n.value, m.currency, decimalSeparator)

/** Подсказка со списком свернутых в «Прочее» счетов (не больше 10 названий). */
export const membersText = (members: readonly string[]): string =>
  `${members.slice(0, 10).map(escapeHtml).join(', ')}${members.length > 10 ? ', …' : ''}`

/**
 * Короткий формат даты для подписей оси отрезков: при разбивке по месяцам - без дня (месяц и год), иначе - полный.
 * Разделитель рядом с днем убирается вместе с ним.
 */
export function axisDateFormat(format: string, byMonth: boolean): string {
  if (!byMonth || !format.includes('DD')) return format
  return format.startsWith('DD') ? format.replace(/^DD[^A-Za-z]*/, '') : format.replace(/[^A-Za-z]*DD/, '')
}

// Отрезок на оси: даты отчета и подписи (короткая - на оси, полная - в подсказке)
export interface PeriodAxis {
  dateFrom: string
  dateTo: string
  label: string
  title: string
}
