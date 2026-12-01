<script setup lang="ts">
import {computed, onMounted} from 'vue'
import EChart from '@/charts/EChart.vue'
import {useChartTheme} from '@/charts/theme'
import DateInput from '@/components/DateInput.vue'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {useDialogs} from '@/dialogs/store'
import {type MessageKey, useI18n} from '@/i18n'
import {formatDate} from '@/format/datetime'
import {useShell} from '@/shell/store'
import {whileTabShown} from '@/tabs/active'
import type {EChartsCoreOption} from 'echarts/core'
import type {Currency} from '@/api/gen/common'
import type {IncomeExpenseReport} from '@/api/gen/income_expense'
import type {ChartTheme} from '@/charts/theme'
import type {ReportFormat} from './reportFormat'
import {dateOfYmd, dateYmd, INCOME_EXPENSE_SPLITS, INCOME_EXPENSE_VIEWS, type IncomeExpenseView, isIncomeExpenseView, useIncomeExpense} from './incomeExpense'
import {barsBlocks, barsHeight, barsOption} from './incomeExpenseBars'
import {donutBlocks, donutOption} from './incomeExpenseDonut'
import {accountAmountText, axisDateFormat, type HiddenAmount, INCOME_EXPENSE_KINDS, moneyText, type PeriodAxis, type SunburstBlock, type SunburstLabels, type SunburstModel} from './incomeExpenseModel'
import {type SankeyLabels, sankeyBlocks, sankeyOption} from './incomeExpenseSankey'
import {stackedModel, stackedOption} from './incomeExpenseStacked'
import {sunburstBlocks, sunburstOption} from './incomeExpenseSunburst'
import {treemapBlocks, treemapOption} from './incomeExpenseTreemap'
import {versusModel, versusOption} from './incomeExpenseVersus'

// Вкладка отчета «Доходы и расходы» (только чтение): параметры и диаграммы выбранного вида
const {t} = useI18n()
const shell = useShell()
const dialogs = useDialogs()
const theme = useChartTheme()
// instanceId - экземпляр отчета: каждое открытие отчета - своя вкладка со своими параметрами
const props = defineProps<{instanceId: string}>()
const report = useIncomeExpense(props.instanceId)
const {params, formed, violations, dateFromInvalid, dateToInvalid, splitInvalid} = report

// Подсказка к неверной дате: пустая дата обязательна, непустая не читается
const dateHint = (text: string): string | undefined => {
  if (!text.trim()) return t('report.income_expense.error.date_required')
  return dateYmd(text, shell.dateFormat.value) === undefined ? t('rates.filter.date_invalid', {format: shell.dateFormat.value}) : undefined
}
const dateFromHint = computed(() => dateHint(params.dateFrom))
const dateToHint = computed(() => dateHint(params.dateTo))
const dateErrors = computed(() => [...new Set([dateFromHint.value, dateToHint.value].filter((x): x is string => !!x))])

function onViewChange(e: Event): void {
  const value = (e.target as HTMLSelectElement).value
  if (isIncomeExpenseView(value)) report.setView(value)
}

// Тело отчета показывается после успешного формирования (без нарушений параметров)
// Диаграммы и их тексты строятся по снимку настроек формирования (язык, формат даты, десятичный разделитель):
// смена настроек их не меняет до нового формирования. Вид отчета и тема применяются сразу
const hasReport = computed(() => formed.value !== null && violations.value.length === 0)

const labelsOf = (ft: ReportFormat['t']): SankeyLabels => ({
  kind: {income: ft('report.income_expense.kind.income'), expenses: ft('report.income_expense.kind.expenses')},
  other: ft('report.income_expense.other'),
  own: (name) => ft('report.income_expense.own', {name}),
  budget: ft('report.income_expense.budget'),
  savings: ft('report.income_expense.savings'),
  shortfall: ft('report.income_expense.shortfall'),
})

const dateText = (ymd: string, dateFormat: string): string => {
  const d = dateOfYmd(ymd)
  return d ? formatDate(d, dateFormat) : ''
}
const rangeText = (from: string, to: string, dateFormat: string): string =>
  from === to ? dateText(from, dateFormat) : `${dateText(from, dateFormat)} – ${dateText(to, dateFormat)}`

// Ячейка диаграммы вида
interface Cell {
  kind: string
  kindLabel: string
  option: EChartsCoreOption | null
  height?: number
  caption?: string
  hidden: {label: string; amount: string}[]
}

// Блок вывода: заголовок отрезка (пустой - без заголовка) и ячейки (пара доходы/расходы или одна диаграмма)
interface Block {
  key: string
  header: string
  cells: Cell[]
}

// Данные для построения блоков вида
interface ViewContext {
  report: IncomeExpenseReport
  // перевод на языке формирования
  t: ReportFormat['t']
  // название выбранного вида (подпись одиночной диаграммы)
  viewLabel: string
  currency: Currency
  labels: SankeyLabels
  theme: ChartTheme
  sep: string
  // заголовок блока отрезка ('' без разбивки)
  header: (dateFrom: string, dateTo: string) => string
  // отрезок на оси диаграмм по отрезкам
  period: (dateFrom: string, dateTo: string) => PeriodAxis
}

const hiddenTexts = (list: readonly HiddenAmount[], ctx: ViewContext): Cell['hidden'] =>
  list.map((h) => ({label: h.label, amount: accountAmountText(h, ctx.currency, ctx.sep)}))

// Вид «пара доходы/расходы по отрезкам»: блоки моделей и опции диаграммы одной модели (height - высота, если не стандартная)
interface PairView {
  blocks: (report: IncomeExpenseReport, labels: SunburstLabels, theme: ChartTheme) => SunburstBlock[]
  option: (m: SunburstModel, kindLabel: string, theme: ChartTheme, sep: string) => EChartsCoreOption
  height?: (m: SunburstModel) => number
  // подпись над диаграммой «вид: итог» (если на самой диаграмме итога нет)
  caption?: boolean
}

// Блоки пары по отрезкам: для каждого непустого отрезка - доходы и расходы рядом
const pairBlocks = (view: PairView) => (ctx: ViewContext): Block[] =>
  view.blocks(ctx.report, ctx.labels, ctx.theme).map((b, i) => ({
    key: `${b.dateFrom}-${i}`,
    header: ctx.header(b.dateFrom, b.dateTo),
    cells: INCOME_EXPENSE_KINDS.map((kind): Cell => {
      const m = b.models[kind]
      const kindLabel = ctx.labels.kind[kind]
      return {
        kind, kindLabel,
        option: m && m.value > 0 ? view.option(m, kindLabel, ctx.theme, ctx.sep) : null,
        height: m && view.height ? view.height(m) : undefined,
        caption: m && view.caption ? `${kindLabel}: ${moneyText(m.total, ctx.currency, ctx.sep)}` : undefined,
        hidden: hiddenTexts(m?.hidden ?? [], ctx),
      }
    }),
  }))

// «Столбцы с накоплением»: один блок за все отрезки, пара доходы/расходы
function stackedBlocks(ctx: ViewContext): Block[] {
  const models = INCOME_EXPENSE_KINDS.map((kind) => ({kind, m: stackedModel(ctx.report, kind, ctx.labels, ctx.theme, ctx.period)}))
  if (models.every((x) => x.m === null)) return []
  const total = ctx.t('report.income_expense.total')
  return [{
    key: 'stacked', header: '',
    cells: models.map(({kind, m}): Cell => {
      const kindLabel = ctx.labels.kind[kind]
      return {
        kind, kindLabel,
        option: m && m.totals.some((v) => v > 0) ? stackedOption(m, total, ctx.theme, ctx.sep) : null,
        caption: m ? `${kindLabel}: ${moneyText(m.total, ctx.currency, ctx.sep)}` : undefined,
        hidden: hiddenTexts(m?.hidden ?? [], ctx),
      }
    }),
  }]
}

// «Доходы против расходов»: одна диаграмма за все отрезки
function versusBlocks(ctx: ViewContext): Block[] {
  const m = versusModel(ctx.report, ctx.period)
  if (!m) return []
  const kindLabel = ctx.viewLabel
  const option = versusOption(m, {kind: ctx.labels.kind, balance: ctx.t('report.income_expense.balance')}, ctx.theme, ctx.sep)
  return [{key: 'versus', header: '', cells: [{kind: 'versus', kindLabel, option, hidden: []}]}]
}

// «Потоки денег»: одна диаграмма на каждый непустой отрезок
const sankeyView = (ctx: ViewContext): Block[] =>
  sankeyBlocks(ctx.report, ctx.labels, ctx.theme).map((b, i) => ({
    key: `${b.dateFrom}-${i}`,
    header: ctx.header(b.dateFrom, b.dateTo),
    cells: [{
      kind: 'sankey', kindLabel: ctx.viewLabel,
      option: b.model.income > 0 || b.model.expenses > 0 ? sankeyOption(b.model, ctx.theme, ctx.sep) : null,
      hidden: hiddenTexts(b.model.hidden, ctx),
    }],
  }))

// Построение блоков каждого вида
const VIEWS: Record<IncomeExpenseView, (ctx: ViewContext) => Block[]> = {
  donut: pairBlocks({blocks: donutBlocks, option: donutOption}),
  bars: pairBlocks({blocks: barsBlocks, option: (m, _k, th, sep) => barsOption(m, th, sep), height: barsHeight, caption: true}),
  stacked: stackedBlocks,
  versus: versusBlocks,
  treemap: pairBlocks({blocks: treemapBlocks, option: treemapOption, caption: true}),
  sunburst: pairBlocks({blocks: sunburstBlocks, option: sunburstOption}),
  sankey: sankeyView,
}

// Блоки с готовыми опциями диаграмм (пересчитываются при новом формировании, смене вида или темы)
const blocks = computed((): Block[] => {
  const f = formed.value
  const currency = f?.report.currency
  if (!hasReport.value || !f || !currency) return []
  const {dateFormat} = f.fmt
  const split = f.shown.split
  const axisFormat = axisDateFormat(dateFormat, split === 'month')
  return VIEWS[params.view]({
    report: f.report, t: f.fmt.t, viewLabel: f.fmt.t(`report.income_expense.view.${params.view}` as MessageKey),
    currency, labels: labelsOf(f.fmt.t), theme: theme.value, sep: f.fmt.decimalSeparator,
    header: (from, to) => (split === 'none' ? '' : rangeText(from, to, dateFormat)),
    period: (from, to) => {
      const d = dateOfYmd(from)
      return {dateFrom: from, dateTo: to, label: d ? formatDate(d, axisFormat) : '', title: rangeText(from, to, dateFormat)}
    },
  })
})

// F5 работает, пока вкладка показана и поверх нет диалогов
function onWindowKeydown(e: KeyboardEvent): void {
  if (e.key !== 'F5' || dialogs.anyOpen() || e.altKey || e.ctrlKey || e.metaKey) return
  e.preventDefault()
  void report.run()
}

// Горячая клавиша действует, только пока вкладка показана
whileTabShown(() => window.addEventListener('keydown', onWindowKeydown), () => window.removeEventListener('keydown', onWindowKeydown))

// Вкладка сохраняется до закрытия (не пересоздается при переключении): параметры читаются и отчет формируется один раз при создании
onMounted(() => report.init())
</script>

<template>
  <div class="income-expense">
    <div class="filter">
      <label>
        <span>{{ t('activity.filter.date_from') }}</span>
        <DateInput v-model="params.dateFrom" :invalid="dateFromInvalid" :title="dateFromHint" data-test="date-from"/>
      </label>
      <label>
        <span>{{ t('activity.filter.date_to') }}</span>
        <DateInput v-model="params.dateTo" :invalid="dateToInvalid" :title="dateToHint" data-test="date-to"/>
      </label>
      <label>
        <span>{{ t('report.income_expense.filter.view') }}</span>
        <select :value="params.view" data-test="view" @change="onViewChange">
          <option v-for="v in INCOME_EXPENSE_VIEWS" :key="v" :value="v">{{ t(`report.income_expense.view.${v}` as MessageKey) }}</option>
        </select>
      </label>
      <label>
        <span>{{ t('report.income_expense.filter.split') }}</span>
        <select v-model="params.split" :class="{invalid: splitInvalid}" :aria-invalid="splitInvalid || undefined" data-test="split">
          <option v-for="s in INCOME_EXPENSE_SPLITS" :key="s" :value="s">{{ t(`report.income_expense.split.${s}` as MessageKey) }}</option>
        </select>
      </label>
      <button type="button" class="btn" data-test="run" :disabled="report.loading.value" :title="hotkeyHint(t, 'activity.hint.run', 'F5')" @click="report.run()">{{ t('activity.button.run') }}</button>
    </div>
    <p v-for="text in dateErrors" :key="text" class="filter-error" role="alert" data-test="date-error">{{ text }}</p>
    <p v-for="(text, i) in violations" :key="i" class="filter-error" role="alert" data-test="violation">{{ text }}</p>

    <div class="body" data-test="report">
      <template v-if="hasReport">
        <p v-if="blocks.length === 0" class="placeholder" data-test="empty">{{ t('report.income_expense.empty') }}</p>
        <section v-for="b in blocks" :key="b.key" class="block" data-test="block">
          <h3 v-if="b.header" class="block-header" data-test="block-header">{{ b.header }}</h3>
          <div :class="b.cells.length > 1 ? 'pair' : 'single'">
            <div v-for="cell in b.cells" :key="cell.kind" class="cell" :data-test="`cell-${cell.kind}`">
              <p v-if="cell.option && cell.caption" class="caption" data-test="caption">{{ cell.caption }}</p>
              <div v-if="cell.option" class="chart" :style="cell.height ? {height: `${cell.height}px`} : undefined" :data-test="`chart-${params.view}`">
                <EChart :option="cell.option" :aria-label="cell.kindLabel"/>
              </div>
              <p v-else class="no-data" data-test="no-data">{{ cell.kindLabel }}: {{ t('report.income_expense.no_data') }}</p>
              <div v-if="cell.hidden.length > 0" class="negatives" data-test="hidden">
                <span>{{ t('report.income_expense.hidden') }}</span>
                <ul>
                  <li v-for="(h, i) in cell.hidden" :key="i">{{ h.label }} <span class="num">{{ h.amount }}</span></li>
                </ul>
              </div>
            </div>
          </div>
        </section>
      </template>
    </div>
  </div>
</template>

<style scoped>
.income-expense { flex: 1; min-height: 0; display: flex; flex-direction: column; padding: 8px; gap: 8px; }
.filter { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 12px; }
.filter label { display: flex; flex-direction: column; gap: 2px; }
.filter select.invalid { border-color: var(--danger); }
.filter-error { margin: 0; font-size: 12px; color: var(--danger); }
.body { flex: 1; min-height: 0; overflow: auto; border: 1px solid var(--border); background: var(--content-bg); padding: 8px; }
.placeholder { margin: 0; color: var(--text-disabled); }
.block + .block { margin-top: 16px; padding-top: 8px; border-top: 1px solid var(--border); }
.block-header { margin: 0 0 8px; font-size: 13px; font-weight: 600; }
/* Доходы и расходы рядом; на узкой вкладке - друг под другом */
.pair { display: grid; grid-template-columns: repeat(auto-fit, minmax(320px, 1fr)); gap: 12px; }
.cell { min-width: 0; display: flex; flex-direction: column; gap: 4px; }
.single { display: flex; flex-direction: column; }
.chart { height: 380px; }
.single .chart { height: 440px; }
.caption { margin: 0; font-weight: 600; }
.no-data { margin: 0; padding: 16px 0; color: var(--text-disabled); }
.negatives { font-size: 12px; color: var(--text-disabled); }
.negatives ul { margin: 2px 0 0; padding-left: 18px; }
.num { font-variant-numeric: tabular-nums; }
</style>
