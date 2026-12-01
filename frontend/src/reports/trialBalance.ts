import {computed, reactive, ref, shallowRef, watch} from 'vue'
import type {Account} from '@/api/gen/account'
import {PostedFilter} from '@/api/gen/batch'
import type {TrialBalanceReport, TrialBalanceRequest, TrialBalanceRow, TrialBalanceTotal} from '@/api/gen/trial_balance'
import {accountService, trialBalanceService} from '@/api/rpc'
import {accountOptions} from '@/batches/accounts'
import {lineAccountText} from '@/batches/rows'
import {violationText} from '@/batches/violationText'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {reformatFilterDatesOnFormatChange} from '@/docform/filterDates'
import {formatScaled} from '@/format/scaled'
import {bound, isBoundValid} from '@/rates/filter'
import {useShell} from '@/shell/store'
import {currentMonthRange, postedCode, postedCodes} from './accountActivity'
import {captureReportFormat, postedSettingText, type ReportFormat, reportPeriodText, reportViolationContext} from './reportFormat'
import {createReportInstances} from './reportInstances'
import {boolFromCode, createParamsSaver, dateCode, dateFromCode, idCode, idFromCode, loadReportParams, type ReportParamCodes} from './reportParams'

// Параметры отчета «Оборотно-сальдовая ведомость» в том виде, как их вводит пользователь
export interface TrialBalanceParams {
  // даты в формате БД (дата или дата со временем); пусто - без границы
  dateFrom: string
  dateTo: string
  // id счета; пусто - все счета
  accountId: string
  // фильтр по признаку проведения; по умолчанию - только проведенные
  posted: PostedFilter
  byAnalytics: boolean
  includeZero: boolean
  // только строки с оборотами за период (Дт или Кт не 0). Только для показа, в запрос не идет: итоги остаются полными
  onlyTurnover: boolean
  // сколько уровней дерева счетов показывать (1 - только корни); 0 - все. Только для показа, в запрос не идет
  level: number
}

export const emptyTrialBalanceParams = (): TrialBalanceParams => ({
  dateFrom: '', dateTo: '', accountId: '', posted: PostedFilter.POSTED_FILTER_YES, byAnalytics: false, includeZero: false, onlyTurnover: false, level: 0,
})

// Идентификатор отчета в сохраненных параметрах (report_params)
export const TRIAL_BALANCE_REPORT = 'trial_balance'

/** Параметры -> коды для сохранения; undefined, если непустая дата не читается (сохранять нечего). */
export function toTrialBalanceCodes(p: TrialBalanceParams, dateFormat: string, timeFormat: string): ReportParamCodes | undefined {
  const dateFrom = dateCode(p.dateFrom, dateFormat, timeFormat)
  const dateTo = dateCode(p.dateTo, dateFormat, timeFormat)
  if (dateFrom === undefined || dateTo === undefined) return undefined
  return {
    account_id: idCode(p.accountId), date_from: dateFrom, date_to: dateTo, posted: postedCode(p.posted),
    by_analytics: p.byAnalytics, include_zero: p.includeZero, only_turnover: p.onlyTurnover, level: p.level > 0 ? p.level : null,
  }
}

/** Применяет сохраненные коды поверх параметров; отсутствующие и неверные значения оставляют параметр как есть. */
export function applyTrialBalanceCodes(p: TrialBalanceParams, codes: Record<string, unknown>, dateFormat: string, timeFormat: string): void {
  const accountId = idFromCode(codes.account_id)
  if (accountId !== undefined) p.accountId = accountId
  const dateFrom = dateFromCode(codes.date_from, dateFormat, timeFormat)
  if (dateFrom !== undefined) p.dateFrom = dateFrom
  const dateTo = dateFromCode(codes.date_to, dateFormat, timeFormat)
  if (dateTo !== undefined) p.dateTo = dateTo
  if (typeof codes.posted === 'string' && codes.posted in postedCodes) p.posted = postedCodes[codes.posted]!
  const byAnalytics = boolFromCode(codes.by_analytics)
  if (byAnalytics !== undefined) p.byAnalytics = byAnalytics
  const includeZero = boolFromCode(codes.include_zero)
  if (includeZero !== undefined) p.includeZero = includeZero
  const onlyTurnover = boolFromCode(codes.only_turnover)
  if (onlyTurnover !== undefined) p.onlyTurnover = onlyTurnover
  if (codes.level === null) p.level = 0
  else if (typeof codes.level === 'number' && Number.isInteger(codes.level) && codes.level > 0) p.level = codes.level
}

/** Параметры -> запрос отчета; undefined, если непустая дата не читается. Дата без времени в "по" - до конца дня. */
export function toTrialBalanceRequest(p: TrialBalanceParams, dateFormat: string, timeFormat = ''): TrialBalanceRequest | undefined {
  const dateFrom = bound(p.dateFrom, dateFormat, false, timeFormat)
  const dateTo = bound(p.dateTo, dateFormat, true, timeFormat)
  if (dateFrom === undefined || dateTo === undefined) return undefined
  return {date_from: dateFrom, date_to: dateTo, posted: p.posted, account_id: p.accountId || '0', by_analytics: p.byAnalytics, include_zero: p.includeZero}
}

// Форматирование строк отчета: настройки БД и текст строки «без аналитики»
export interface TrialBalanceFormat {
  decimalSeparator: string
  codeSeparator: string
  noAnalyticSet: string
}

// Строка таблицы: значения готовы к показу
export interface TrialBalanceViewRow {
  key: string
  accountId: string
  // уровень счета в дереве (0 - корень)
  level: number
  isLeaf: boolean
  isAnalytic: boolean
  // счет (полный код и название) или набор аналитик
  label: string
  currency: string
  openingDebit: string
  openingCredit: string
  debit: string
  credit: string
  closingDebit: string
  closingCredit: string
}

const isZeroRaw = (raw: string): boolean => /^-?0*$/.test(raw)

/** Сумма для показа: ноль - пусто. */
const amountText = (raw: string, denom: number, sep: string): string => (isZeroRaw(raw) ? '' : formatScaled(raw.replace(/^-/, ''), denom, sep, true))

/** Остаток со знаком -> пара Дт/Кт: положительный - в дебет, отрицательный - модулем в кредит; ноль - обе пусты. */
export function splitSigned(raw: string, denom: number, decimalSeparator: string): {debit: string; credit: string} {
  const text = amountText(raw, denom, decimalSeparator)
  return raw.startsWith('-') ? {debit: '', credit: text} : {debit: text, credit: ''}
}

/** Строка ответа -> строка таблицы. */
export function trialBalanceRow(r: TrialBalanceRow, fmt: TrialBalanceFormat): TrialBalanceViewRow {
  const denom = r.currency?.denom ?? 1
  const sep = fmt.decimalSeparator
  const accountId = r.account?.id ?? '0'
  const currency = r.currency?.id ?? ''
  const set = r.analytic_set
  const label = !r.is_analytic
    ? lineAccountText(r.account?.full_code ?? '', r.account?.name ?? '', fmt.codeSeparator)
    : !set || set.id === '0' ? fmt.noAnalyticSet : lineAccountText(set.code, set.name, fmt.codeSeparator)
  const opening = splitSigned(r.opening, denom, sep)
  const closing = splitSigned(r.closing, denom, sep)
  return {
    key: r.is_analytic ? `${accountId}:${currency}:a${set?.id ?? '0'}` : `${accountId}:${currency}`,
    accountId, level: r.level, isLeaf: r.is_leaf, isAnalytic: r.is_analytic, label, currency,
    openingDebit: opening.debit, openingCredit: opening.credit,
    debit: amountText(r.debit, denom, sep), credit: amountText(r.credit, denom, sep),
    closingDebit: closing.debit, closingCredit: closing.credit,
  }
}

// Итоги по валюте для показа
export interface TrialBalanceTotalRow {
  currency: string
  openingDebit: string
  openingCredit: string
  debit: string
  credit: string
  closingDebit: string
  closingCredit: string
}

/** Итоги по валюте -> строка итогов: суммы по denom валюты (ноль - пусто). */
export function trialBalanceTotalRow(x: TrialBalanceTotal, decimalSeparator: string): TrialBalanceTotalRow {
  const f = (raw: string): string => amountText(raw, x.currency?.denom ?? 1, decimalSeparator)
  return {
    currency: x.currency?.id ?? '', openingDebit: f(x.opening_debit), openingCredit: f(x.opening_credit), debit: f(x.debit), credit: f(x.credit),
    closingDebit: f(x.closing_debit), closingCredit: f(x.closing_credit),
  }
}

/**
 * Видимые строки: подчиненные свернутого счета (и его строки аналитик) скрыты; maxLevels > 0 - счета глубже
 * maxLevels уровней скрыты вместе со своими аналитиками. Порядок строк сервера (дерево по lft) сохраняется.
 */
export function visibleTrialBalanceRows(rows: readonly TrialBalanceViewRow[], collapsed: ReadonlySet<string>, maxLevels: number): TrialBalanceViewRow[] {
  const out: TrialBalanceViewRow[] = []
  // счета глубже этого уровня скрыты (внутри свернутого счета)
  let hideDeeper = Infinity
  // показывать ли строки аналитик под последней строкой счета
  let showAnalytics = true
  for (const r of rows) {
    if (r.isAnalytic) {
      if (showAnalytics) out.push(r)
      continue
    }
    if (r.level > hideDeeper || (maxLevels > 0 && r.level >= maxLevels)) {
      showAnalytics = false
      continue
    }
    hideDeeper = Infinity
    out.push(r)
    const folded = collapsed.has(r.accountId)
    if (folded) hideDeeper = r.level
    showAnalytics = !folded
  }
  return out
}

/**
 * Строки с оборотами за период (Дт или Кт не 0). Обороты счета включают обороты подчиненных и его строк аналитик,
 * поэтому вместе со счетом без оборотов уходят и его подчиненные, и аналитики.
 */
export const trialBalanceRowsWithTurnover = (rows: readonly TrialBalanceViewRow[]): TrialBalanceViewRow[] =>
  rows.filter((r) => r.debit !== '' || r.credit !== '')

/** Сколько уровней дерева есть в отчете (для выбора уровня): глубина самого глубокого счета + 1. */
export const trialBalanceDepth = (rows: readonly TrialBalanceViewRow[]): number =>
  rows.reduce((max, r) => (r.isAnalytic ? max : Math.max(max, r.level + 1)), 0)

/** Отступ строки в таблице (в уровнях): от самого верхнего счета отчета; строка аналитик - на уровень глубже счета. */
export function rowIndent(r: TrialBalanceViewRow, minLevel: number): number {
  return Math.max(r.level - minLevel, 0) + (r.isAnalytic ? 1 : 0)
}

// Переключатель свертки есть только у строки счета, у которого есть подчиненные счета
export const canCollapse = (r: TrialBalanceViewRow): boolean => !r.isAnalytic && !r.isLeaf

// Сформированный отчет: все, что показывается, готово к показу по снимку настроек на момент формирования и не
// меняется до нового формирования (смена настроек, справочников и документов его не трогает). Фильтры показа
// (только с оборотами, уровень, свертка) применяются к готовым строкам на экране
export interface TrialBalanceFormed {
  // параметры, с которыми сформирован отчет
  shown: TrialBalanceParams
  // настройки показа на момент формирования (язык документа и т. п.)
  fmt: ReportFormat
  // все строки отчета (до фильтров показа)
  rows: TrialBalanceViewRow[]
  totals: TrialBalanceTotalRow[]
  // тексты нарушений параметров; есть нарушения - тела отчета нет
  violations: string[]
  accountInvalid: boolean
  periodInvalid: boolean
  // шапка: счет (полный код и название), период, настройки формирования
  account: string
  period: string
  settings: string
  // полный код счета для имени файла
  accountCode: string
}

/** Ответ сервера -> сформированный отчет по снимку настроек; accounts - счета на момент формирования (шапка, нарушения). */
export function formTrialBalance(res: TrialBalanceReport, shown: TrialBalanceParams, fmt: ReportFormat, accounts: readonly Account[] = []): TrialBalanceFormed {
  const ctx = reportViolationContext(fmt, accounts)
  const fields = new Set(res.violations.map((v) => v.field))
  const rowFmt: TrialBalanceFormat = {decimalSeparator: fmt.decimalSeparator, codeSeparator: fmt.codeSeparator, noAnalyticSet: fmt.t('report.trial_balance.no_analytic_set')}
  const account = shown.accountId ? accountOptions(accounts, fmt.codeSeparator).find((o) => o.id === shown.accountId) : undefined
  const settings = [postedSettingText(shown.posted, fmt.t)]
  if (shown.byAnalytics) settings.push(fmt.t('report.trial_balance.filter.by_analytics'))
  if (shown.includeZero) settings.push(fmt.t('report.trial_balance.filter.include_zero'))
  return {
    shown,
    fmt,
    rows: res.rows.map((r) => trialBalanceRow(r, rowFmt)),
    totals: res.totals.map((x) => trialBalanceTotalRow(x, fmt.decimalSeparator)),
    violations: res.violations.map((v) => violationText(v, ctx)),
    accountInvalid: fields.has('account_id'),
    periodInvalid: fields.has('date_to'),
    account: account ? [account.code, account.name].filter(Boolean).join(' ') : '',
    period: reportPeriodText(shown.dateFrom, shown.dateTo, fmt.t),
    settings: settings.join(' · '),
    accountCode: account?.code ?? '',
  }
}

// Состояние одного открытого отчета (экземпляра, вкладки): живет до закрытия вкладки и сбрасывается при смене БД
function createTrialBalanceState() {
  const shell = useShell()
  const state = {
    params: reactive<TrialBalanceParams>(emptyTrialBalanceParams()),
    // Сформированный отчет (параметры формирования - для шапки и перехода в движение по счету); null - еще не формировался
    formed: shallowRef<TrialBalanceFormed | null>(null),
    // Свернутые счета (id); только для показа
    collapsed: ref<ReadonlySet<string>>(new Set()),
    // Запрос сформировать отчет (например, из окна закрытия периода): вкладка забирает его после загрузки
    runRequested: false,
    // Заданные параметры ждут первой загрузки параметров: при ней они важнее сохраненных
    pendingPreset: {} as Partial<TrialBalanceParams>,
    // Параметры заполнены (по умолчанию, затем сохраненными) для открытой БД; поколение отличает загрузку до смены БД
    paramsLoaded: false,
    generation: 0,
    // БД, для которой заполнены параметры: правка сохраняется только в нее
    dbPath: shell.dbPath.value,
    saver: createParamsSaver(TRIAL_BALANCE_REPORT, (err) => useDialogs().showError(err)),
  }
  const {params} = state

  watch(shell.dbPath, (path) => {
    state.saver.reset()
    Object.assign(params, emptyTrialBalanceParams())
    state.formed.value = null
    state.collapsed.value = new Set()
    state.runRequested = false
    state.pendingPreset = {}
    state.paramsLoaded = false
    state.generation++
    state.dbPath = path
  })
  // Правка параметров сохраняется в БД (после паузы); пока параметры не загружены, сохранять нечего
  watch(params, () => {
    if (!state.paramsLoaded) return
    const codes = toTrialBalanceCodes(params, shell.dateFormat.value, shell.timeFormat.value)
    if (codes) state.saver.schedule(codes)
  }, {deep: true})
  // Даты следуют за форматом даты и времени БД
  reformatFilterDatesOnFormatChange(params)
  return state
}

type TrialBalanceState = ReturnType<typeof createTrialBalanceState>

// При закрытии вкладки отложенная правка параметров сохраняется, если БД та же
const instances = createReportInstances(createTrialBalanceState, (state: TrialBalanceState) => {
  if (useShell().dbPath.value === state.dbPath) state.saver.flush()
  else state.saver.cancel()
})

/** Освобождает состояние экземпляра отчета (закрытие вкладки). */
export function disposeTrialBalance(instanceId: string): void {
  views.dispose(instanceId)
  instances.dispose(instanceId)
}

/** Задает параметры экземпляра отчета (например, период закрытия) и просит вкладку сформировать отчет. */
export function presetTrialBalance(instanceId: string, preset: Partial<TrialBalanceParams>): void {
  const state = instances.get(instanceId)
  Object.assign(state.params, preset)
  if (!state.paramsLoaded) state.pendingPreset = {...preset}
  state.runRequested = true
}

/** Забирает ожидающий запрос сформировать отчет. */
export function takeTrialBalanceRunRequest(instanceId: string): boolean {
  const state = instances.get(instanceId)
  const pending = state.runRequested
  state.runRequested = false
  return pending
}

// Состояние вкладки отчета: параметры, счета для выбора, отчет с сервера (только чтение). instanceId - экземпляр отчета
function createTrialBalanceView(instanceId: string) {
  const shell = useShell()
  const dialogs = useDialogs()
  const state = instances.get(instanceId)
  const {params, formed, collapsed} = state

  const accounts = ref<Account[]>([])
  const loading = ref(false)
  let loadSeq = 0
  // Счета для выбора прочитаны (первое открытие вкладки)
  let accountsLoaded = false

  const accountChoices = computed<PickerOption[]>(() => accountOptions(accounts.value, shell.codeSeparator.value).map((o) => ({value: o.id, level: o.level, label: o.code, detail: o.name})))
  const invalidDate = (text: string): boolean => text.trim() !== '' && !isBoundValid(text, shell.dateFormat.value, shell.timeFormat.value)
  const dateFromInvalid = computed(() => invalidDate(params.dateFrom))
  const dateToInvalid = computed(() => invalidDate(params.dateTo))

  // Нарушения и неверные поля - из сформированного отчета: не меняются до нового формирования
  const accountInvalid = computed(() => formed.value?.accountInvalid ?? false)
  const periodInvalid = computed(() => formed.value?.periodInvalid ?? false)
  const violations = computed(() => formed.value?.violations ?? [])

  function toggle(accountId: string): void {
    const next = new Set(collapsed.value)
    if (!next.delete(accountId)) next.add(accountId)
    collapsed.value = next
  }

  // Счета для выбора: не следят за изменением справочников, перечитываются при формировании отчета и после окна выбора
  async function loadAccounts(): Promise<void> {
    try {
      accounts.value = (await accountService.listAccounts({})).accounts
    } catch (err) {
      dialogs.showError(err)
    }
  }


  // Формирует отчет по текущим параметрам; при нечитаемой дате запрос не отправляется
  async function run(): Promise<void> {
    const request = toTrialBalanceRequest(params, shell.dateFormat.value, shell.timeFormat.value)
    if (!request) return
    const seq = ++loadSeq
    loading.value = true
    try {
      // вместе с отчетом перечитываются счета для выбора: справочники обновляются только по запросу пользователя
      const [res] = await Promise.all([trialBalanceService.getTrialBalance(request), loadAccounts()])
      // строки, итоги, шапка и нарушения строятся сразу по снимку настроек: дальше отчет не следит за изменениями
      if (seq === loadSeq) formed.value = formTrialBalance(res, {...params}, captureReportFormat(), accounts.value)
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  // При первом открытии в БД параметры заполняются значениями по умолчанию (период - текущий месяц), затем
  // сохраненными; параметры, заданные запросом сформировать отчет, важнее сохраненных
  async function loadParams(now: Date): Promise<void> {
    const gen = state.generation
    const preset = state.runRequested ? state.pendingPreset : {}
    state.pendingPreset = {}
    Object.assign(params, currentMonthRange(now, shell.dateFormat.value))
    let saved: Record<string, unknown> = {}
    try {
      saved = await loadReportParams(TRIAL_BALANCE_REPORT)
    } catch (err) {
      dialogs.showError(err)
    }
    if (gen !== state.generation) return
    applyTrialBalanceCodes(params, saved, shell.dateFormat.value, shell.timeFormat.value)
    const codes = toTrialBalanceCodes(params, shell.dateFormat.value, shell.timeFormat.value)
    if (codes) state.saver.remember(codes)
    Object.assign(params, preset)
    state.paramsLoaded = true
  }

  // Затем отчет формируется, если его запросили (кнопка окна закрытия периода)
  async function init(now: Date = new Date()): Promise<void> {
    if (!state.paramsLoaded) await loadParams(now)
    if (takeTrialBalanceRunRequest(instanceId)) {
      accountsLoaded = true
      await run()
    } else if (!accountsLoaded) {
      accountsLoaded = true
      await loadAccounts()
    }
  }

  return {
    params, formed, collapsed, violations, accountInvalid, periodInvalid, accountChoices, dateFromInvalid, dateToInvalid, loading,
    toggle, init, run, loadAccounts,
  }
}

// Состояние вкладки живет вместе с экземпляром отчета: при переключении вкладок ничего не перечитывается
const views = createReportInstances(createTrialBalanceView)

export const useTrialBalance = (instanceId: string): ReturnType<typeof createTrialBalanceView> => views.get(instanceId)
