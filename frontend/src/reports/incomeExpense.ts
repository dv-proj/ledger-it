import {computed, reactive, ref, shallowRef, watch} from 'vue'
import {IncomeExpenseSplit, type IncomeExpenseReport, type IncomeExpenseRequest} from '@/api/gen/income_expense'
import type {Violation} from '@/api/gen/common'
import {incomeExpenseService, periodCloseService} from '@/api/rpc'
import {useViolationContext} from '@/batches/batchesList'
import {violationText} from '@/batches/violationText'
import {useDialogs} from '@/dialogs/store'
import {reformatFilterDatesOnFormatChange} from '@/docform/filterDates'
import {formatDate, parseDate} from '@/format/datetime'
import {useShell} from '@/shell/store'
import {createParamsSaver, loadReportParams, type ReportParamCodes} from './reportParams'

// Виды отчета «Доходы и расходы» (коды в сохраненных параметрах) в порядке показа в списке
export const INCOME_EXPENSE_VIEWS = ['donut', 'bars', 'stacked', 'versus', 'treemap', 'sunburst', 'sankey'] as const
export type IncomeExpenseView = (typeof INCOME_EXPENSE_VIEWS)[number]

// Разбивка периода (коды в сохраненных параметрах)
export const INCOME_EXPENSE_SPLITS = ['none', 'day', 'week', 'month'] as const
export type IncomeExpenseSplitCode = (typeof INCOME_EXPENSE_SPLITS)[number]

// Код разбивки -> значение API
export const SPLIT_VALUES: Record<IncomeExpenseSplitCode, IncomeExpenseSplit> = {
  none: IncomeExpenseSplit.INCOME_EXPENSE_SPLIT_UNSPECIFIED,
  day: IncomeExpenseSplit.INCOME_EXPENSE_SPLIT_DAY,
  week: IncomeExpenseSplit.INCOME_EXPENSE_SPLIT_WEEK,
  month: IncomeExpenseSplit.INCOME_EXPENSE_SPLIT_MONTH,
}

// Разбивка по умолчанию для вида: при выборе вида разбивка всегда сбрасывается на нее
const VIEW_DEFAULT_SPLIT: Record<IncomeExpenseView, IncomeExpenseSplitCode> = {
  donut: 'none', bars: 'none', stacked: 'month', versus: 'month', treemap: 'none', sunburst: 'none', sankey: 'none',
}

export const DEFAULT_INCOME_EXPENSE_VIEW: IncomeExpenseView = 'sunburst'

export const defaultSplit = (view: IncomeExpenseView): IncomeExpenseSplitCode => VIEW_DEFAULT_SPLIT[view]

export const isIncomeExpenseView = (code: unknown): code is IncomeExpenseView => typeof code === 'string' && (INCOME_EXPENSE_VIEWS as readonly string[]).includes(code)
export const isIncomeExpenseSplit = (code: unknown): code is IncomeExpenseSplitCode => typeof code === 'string' && (INCOME_EXPENSE_SPLITS as readonly string[]).includes(code)

// Параметры отчета в том виде, как их вводит пользователь
export interface IncomeExpenseParams {
  // даты без времени в формате даты БД; пустая дата не допускается
  dateFrom: string
  dateTo: string
  view: IncomeExpenseView
  split: IncomeExpenseSplitCode
}

export const emptyIncomeExpenseParams = (): IncomeExpenseParams => ({dateFrom: '', dateTo: '', view: DEFAULT_INCOME_EXPENSE_VIEW, split: defaultSplit(DEFAULT_INCOME_EXPENSE_VIEW)})

/** Смена вида: разбивка сбрасывается на разбивку вида по умолчанию. */
export function changeIncomeExpenseView(p: IncomeExpenseParams, view: IncomeExpenseView): void {
  p.view = view
  p.split = defaultSplit(view)
}

// Идентификатор отчета в сохраненных параметрах (report_params)
export const INCOME_EXPENSE_REPORT = 'income_expense'

const ymdOf = (d: Date): number => d.getFullYear() * 10000 + (d.getMonth() + 1) * 100 + d.getDate()

/** Текст даты -> YYYYMMDD; пусто или нечитаемо - undefined. */
export function dateYmd(text: string, dateFormat: string): number | undefined {
  if (!text.trim()) return undefined
  const d = parseDate(text, dateFormat)
  return d ? ymdOf(d) : undefined
}

/** YYYYMMDD (число или строка int64) -> дата; неверное значение или 0 - undefined. */
export function dateOfYmd(code: unknown): Date | undefined {
  const n = typeof code === 'string' && /^\d+$/.test(code) ? Number(code) : code
  if (typeof n !== 'number' || !Number.isInteger(n) || n < 10000101 || n > 99991231) return undefined
  const y = Math.trunc(n / 10000)
  const m = Math.trunc(n / 100) % 100
  const day = n % 100
  const d = new Date(y, m - 1, day)
  return d.getMonth() === m - 1 && d.getDate() === day ? d : undefined
}

/**
 * Период по умолчанию: с дня после последнего закрытия периода (closedThrough YYYYMMDD; 0 - закрытий нет, тогда с
 * 1 января текущего года) по сегодня.
 */
export function defaultIncomeExpensePeriod(now: Date, closedThrough: string, dateFormat: string): {dateFrom: string; dateTo: string} {
  const closed = dateOfYmd(closedThrough)
  const from = closed ? new Date(closed.getFullYear(), closed.getMonth(), closed.getDate() + 1) : new Date(now.getFullYear(), 0, 1)
  return {dateFrom: formatDate(from, dateFormat), dateTo: formatDate(now, dateFormat)}
}

/** Параметры -> коды для сохранения; undefined, если непустая дата не читается (сохранять нечего). */
export function toIncomeExpenseCodes(p: IncomeExpenseParams, dateFormat: string): ReportParamCodes | undefined {
  const code = (text: string): number | null | undefined => (text.trim() ? dateYmd(text, dateFormat) : null)
  const dateFrom = code(p.dateFrom)
  const dateTo = code(p.dateTo)
  if (dateFrom === undefined || dateTo === undefined) return undefined
  return {date_from: dateFrom, date_to: dateTo, view: p.view, split: p.split}
}

/**
 * Применяет сохраненные коды поверх параметров; отсутствующие, пустые (дата обязательна) и неверные значения
 * оставляют параметр как есть. Разбивка применяется после вида и не сбрасывается им.
 */
export function applyIncomeExpenseCodes(p: IncomeExpenseParams, codes: Record<string, unknown>, dateFormat: string): void {
  const dateFrom = dateOfYmd(codes.date_from)
  if (dateFrom && typeof codes.date_from === 'number') p.dateFrom = formatDate(dateFrom, dateFormat)
  const dateTo = dateOfYmd(codes.date_to)
  if (dateTo && typeof codes.date_to === 'number') p.dateTo = formatDate(dateTo, dateFormat)
  if (isIncomeExpenseView(codes.view)) p.view = codes.view
  if (isIncomeExpenseSplit(codes.split)) p.split = codes.split
}

/** Параметры -> запрос; undefined, если дата пуста или не читается (запрос не отправляется). */
export function toIncomeExpenseRequest(p: IncomeExpenseParams, dateFormat: string): IncomeExpenseRequest | undefined {
  const dateFrom = dateYmd(p.dateFrom, dateFormat)
  const dateTo = dateYmd(p.dateTo, dateFormat)
  if (dateFrom === undefined || dateTo === undefined) return undefined
  return {date_from: String(dateFrom), date_to: String(dateTo), split: SPLIT_VALUES[p.split]}
}

/** Параметр date нарушения (местная дата YYYYMMDD) -> дата в формате пользователя; прочие нарушения - как есть. */
export function withDisplayDate(v: Violation, dateFormat: string): Violation {
  const d = dateOfYmd(v.params.date)
  return d ? {...v, params: {...v.params, date: formatDate(d, dateFormat)}} : v
}

// Состояние отчета живет вместе с приложением (вкладка пересоздается при каждой активации) и сбрасывается при смене БД
const params = reactive<IncomeExpenseParams>(emptyIncomeExpenseParams())
const report = shallowRef<IncomeExpenseReport | null>(null)
// Параметры, с которыми сформирован показанный отчет
const shown = shallowRef<IncomeExpenseParams | null>(null)
// Параметры заполнены (по умолчанию, затем сохраненными) для открытой БД; поколение отличает загрузку до смены БД
let paramsLoaded = false
let generation = 0
const saver = createParamsSaver(INCOME_EXPENSE_REPORT, (err) => useDialogs().showError(err))

export function resetIncomeExpense(): void {
  saver.reset()
  Object.assign(params, emptyIncomeExpenseParams())
  report.value = null
  shown.value = null
  paramsLoaded = false
  generation++
}

watch(useShell().dbPath, resetIncomeExpense)
// Правка параметров сохраняется в БД (после паузы); пока параметры не загружены, сохранять нечего
watch(params, () => {
  if (!paramsLoaded) return
  const codes = toIncomeExpenseCodes(params, useShell().dateFormat.value)
  if (codes) saver.schedule(codes)
}, {deep: true})
// Даты следуют за форматом даты БД
reformatFilterDatesOnFormatChange(params)

// Состояние вкладки отчета: параметры, отчет с сервера (только чтение), нарушения
export function useIncomeExpense() {
  const shell = useShell()
  const dialogs = useDialogs()
  const loading = ref(false)
  let loadSeq = 0

  // Пустая или нечитаемая дата - поле неверно, запрос не отправляется
  const badDate = (text: string): boolean => dateYmd(text, shell.dateFormat.value) === undefined
  const dateFromBad = computed(() => badDate(params.dateFrom))
  const dateToBad = computed(() => badDate(params.dateTo))

  const violationFields = computed(() => new Set((report.value?.violations ?? []).map((v) => v.field)))
  const dateFromInvalid = computed(() => dateFromBad.value || violationFields.value.has('date_from'))
  const dateToInvalid = computed(() => dateToBad.value || violationFields.value.has('date_to'))
  const splitInvalid = computed(() => violationFields.value.has('split'))
  const violationContext = useViolationContext(() => [])
  const violations = computed(() => {
    const list = report.value?.violations ?? []
    if (list.length === 0) return []
    const ctx = violationContext()
    return list.map((v) => violationText(withDisplayDate(v, shell.dateFormat.value), ctx))
  })

  const setView = (view: IncomeExpenseView): void => changeIncomeExpenseView(params, view)

  // Формирует отчет по текущим параметрам; при пустой или нечитаемой дате запрос не отправляется
  async function run(): Promise<void> {
    const request = toIncomeExpenseRequest(params, shell.dateFormat.value)
    if (!request) return
    const seq = ++loadSeq
    loading.value = true
    try {
      const res = await incomeExpenseService.getIncomeExpense(request)
      if (seq === loadSeq) {
        report.value = res
        shown.value = {...params}
      }
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  // Последняя дата закрытия периода; ошибка - как будто закрытий нет
  async function closedThrough(): Promise<string> {
    try {
      return (await periodCloseService.listPeriodCloses({})).closed_through
    } catch (err) {
      dialogs.showError(err)
      return '0'
    }
  }

  // При первом открытии в БД параметры заполняются значениями по умолчанию, затем сохраненными
  async function loadParams(now: Date): Promise<void> {
    const gen = generation
    const [closed, saved] = await Promise.all([
      closedThrough(),
      loadReportParams(INCOME_EXPENSE_REPORT).catch((err: unknown) => {
        dialogs.showError(err)
        return {} as Record<string, unknown>
      }),
    ])
    if (gen !== generation) return
    Object.assign(params, emptyIncomeExpenseParams(), defaultIncomeExpensePeriod(now, closed, shell.dateFormat.value))
    applyIncomeExpenseCodes(params, saved, shell.dateFormat.value)
    const codes = toIncomeExpenseCodes(params, shell.dateFormat.value)
    if (codes) saver.remember(codes)
    paramsLoaded = true
  }

  // Первое открытие в БД: параметры загружаются и отчет формируется сразу
  async function init(now: Date = new Date()): Promise<void> {
    if (paramsLoaded) return
    await loadParams(now)
    if (paramsLoaded && report.value === null) await run()
  }

  return {params, report, shown, loading, dateFromInvalid, dateToInvalid, splitInvalid, violations, setView, run, init}
}
