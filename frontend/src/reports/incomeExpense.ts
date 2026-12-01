import {computed, reactive, ref, shallowRef, watch} from 'vue'
import {IncomeExpenseSplit, type IncomeExpenseReport, type IncomeExpenseRequest} from '@/api/gen/income_expense'
import type {Violation} from '@/api/gen/common'
import {incomeExpenseService, periodCloseService} from '@/api/rpc'
import {violationText} from '@/batches/violationText'
import {useDialogs} from '@/dialogs/store'
import {reformatFilterDatesOnFormatChange} from '@/docform/filterDates'
import {formatDate, parseDate} from '@/format/datetime'
import {useShell} from '@/shell/store'
import {captureReportFormat, type ReportFormat, reportViolationContext} from './reportFormat'
import {createReportInstances} from './reportInstances'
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

// Сформированный отчет: ответ сервера, параметры и снимок настроек показа на момент формирования. Диаграммы и тексты
// строятся только по снимку (язык, формат даты, десятичный разделитель) и не меняются до нового формирования
export interface IncomeExpenseFormed {
  report: IncomeExpenseReport
  // параметры, с которыми сформирован отчет
  shown: IncomeExpenseParams
  fmt: ReportFormat
  // тексты нарушений параметров; есть нарушения - тела отчета нет
  violations: string[]
  // поля с нарушениями
  fields: ReadonlySet<string>
}

/** Ответ сервера -> сформированный отчет по снимку настроек. */
export function formIncomeExpense(report: IncomeExpenseReport, shown: IncomeExpenseParams, fmt: ReportFormat): IncomeExpenseFormed {
  const ctx = reportViolationContext(fmt)
  return {
    report, shown, fmt,
    violations: report.violations.map((v) => violationText(withDisplayDate(v, fmt.dateFormat), ctx)),
    fields: new Set(report.violations.map((v) => v.field)),
  }
}

// Состояние одного открытого отчета (экземпляра, вкладки): живет до закрытия вкладки и сбрасывается при смене БД
function createIncomeExpenseState() {
  const shell = useShell()
  const state = {
    params: reactive<IncomeExpenseParams>(emptyIncomeExpenseParams()),
    // Сформированный отчет; null - еще не формировался
    formed: shallowRef<IncomeExpenseFormed | null>(null),
    // Параметры заполнены (по умолчанию, затем сохраненными) для открытой БД; поколение отличает загрузку до смены БД
    paramsLoaded: false,
    generation: 0,
    // БД, для которой заполнены параметры: правка сохраняется только в нее
    dbPath: shell.dbPath.value,
    saver: createParamsSaver(INCOME_EXPENSE_REPORT, (err) => useDialogs().showError(err)),
  }
  const {params} = state

  watch(shell.dbPath, (path) => {
    state.saver.reset()
    Object.assign(params, emptyIncomeExpenseParams())
    state.formed.value = null
    state.paramsLoaded = false
    state.generation++
    state.dbPath = path
  })
  // Правка параметров сохраняется в БД (после паузы); пока параметры не загружены, сохранять нечего
  watch(params, () => {
    if (!state.paramsLoaded) return
    const codes = toIncomeExpenseCodes(params, shell.dateFormat.value)
    if (codes) state.saver.schedule(codes)
  }, {deep: true})
  // Даты следуют за форматом даты БД
  reformatFilterDatesOnFormatChange(params)
  return state
}

type IncomeExpenseState = ReturnType<typeof createIncomeExpenseState>

// При закрытии вкладки отложенная правка параметров сохраняется, если БД та же
const instances = createReportInstances(createIncomeExpenseState, (state: IncomeExpenseState) => {
  if (useShell().dbPath.value === state.dbPath) state.saver.flush()
  else state.saver.cancel()
})

/** Освобождает состояние экземпляра отчета (закрытие вкладки). */
export function disposeIncomeExpense(instanceId: string): void {
  views.dispose(instanceId)
  instances.dispose(instanceId)
}

// Состояние вкладки отчета: параметры, отчет с сервера (только чтение), нарушения. instanceId - экземпляр отчета
function createIncomeExpenseView(instanceId: string) {
  const shell = useShell()
  const dialogs = useDialogs()
  const state = instances.get(instanceId)
  const {params, formed} = state
  const loading = ref(false)
  let loadSeq = 0

  // Пустая или нечитаемая дата - поле неверно, запрос не отправляется
  const badDate = (text: string): boolean => dateYmd(text, shell.dateFormat.value) === undefined
  const dateFromBad = computed(() => badDate(params.dateFrom))
  const dateToBad = computed(() => badDate(params.dateTo))

  // Нарушения - из сформированного отчета: не меняются до нового формирования
  const violationField = (field: string): boolean => formed.value?.fields.has(field) ?? false
  const dateFromInvalid = computed(() => dateFromBad.value || violationField('date_from'))
  const dateToInvalid = computed(() => dateToBad.value || violationField('date_to'))
  const splitInvalid = computed(() => violationField('split'))
  const violations = computed(() => formed.value?.violations ?? [])

  const setView = (view: IncomeExpenseView): void => changeIncomeExpenseView(params, view)

  // Формирует отчет по текущим параметрам; при пустой или нечитаемой дате запрос не отправляется
  async function run(): Promise<void> {
    const request = toIncomeExpenseRequest(params, shell.dateFormat.value)
    if (!request) return
    const seq = ++loadSeq
    loading.value = true
    try {
      const res = await incomeExpenseService.getIncomeExpense(request)
      // снимок настроек показа: дальше отчет не следит за изменениями
      if (seq === loadSeq) formed.value = formIncomeExpense(res, {...params}, captureReportFormat())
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
    const gen = state.generation
    const [closed, saved] = await Promise.all([
      closedThrough(),
      loadReportParams(INCOME_EXPENSE_REPORT).catch((err: unknown) => {
        dialogs.showError(err)
        return {} as Record<string, unknown>
      }),
    ])
    if (gen !== state.generation) return
    Object.assign(params, emptyIncomeExpenseParams(), defaultIncomeExpensePeriod(now, closed, shell.dateFormat.value))
    applyIncomeExpenseCodes(params, saved, shell.dateFormat.value)
    const codes = toIncomeExpenseCodes(params, shell.dateFormat.value)
    if (codes) state.saver.remember(codes)
    state.paramsLoaded = true
  }

  // Первое открытие в БД: параметры загружаются и отчет формируется сразу
  async function init(now: Date = new Date()): Promise<void> {
    if (state.paramsLoaded) return
    await loadParams(now)
    if (state.paramsLoaded && formed.value === null) await run()
  }

  return {params, formed, loading, dateFromInvalid, dateToInvalid, splitInvalid, violations, setView, run, init}
}

// Состояние вкладки живет вместе с экземпляром отчета: при переключении вкладок ничего не перечитывается
const views = createReportInstances(createIncomeExpenseView)

export const useIncomeExpense = (instanceId: string): ReturnType<typeof createIncomeExpenseView> => views.get(instanceId)
