import {computed, reactive, ref, shallowRef, watch} from 'vue'
import type {Account} from '@/api/gen/account'
import {PostedFilter} from '@/api/gen/batch'
import type {TrialBalanceReport, TrialBalanceRequest, TrialBalanceRow, TrialBalanceTotal} from '@/api/gen/trial_balance'
import {accountService, trialBalanceService} from '@/api/rpc'
import {accountOptions} from '@/batches/accounts'
import {useViolationContext} from '@/batches/batchesList'
import {lineAccountText} from '@/batches/rows'
import {violationText} from '@/batches/violationText'
import {reloadOnRevision} from '@/catalog/revisions'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {reformatFilterDatesOnFormatChange} from '@/docform/filterDates'
import {formatScaled} from '@/format/scaled'
import {bound, isBoundValid} from '@/rates/filter'
import {useShell} from '@/shell/store'
import {currentMonthRange, postedCode, postedCodes} from './accountActivity'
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

// Состояние отчета живет вместе с приложением (вкладка пересоздается при каждой активации) и сбрасывается при смене БД
const params = reactive<TrialBalanceParams>(emptyTrialBalanceParams())
const report = shallowRef<TrialBalanceReport | null>(null)
// Параметры, с которыми сформирован показанный отчет (для шапки и перехода в движение по счету)
const shown = shallowRef<TrialBalanceParams | null>(null)
// Свернутые счета (id); только для показа
const collapsed = ref<ReadonlySet<string>>(new Set())
// Запрос сформировать отчет (например, из окна закрытия периода): вкладка забирает его после загрузки
const runRequest = ref(0)
// Заданные параметры ждут первой загрузки параметров: при ней они важнее сохраненных
let pendingPreset: Partial<TrialBalanceParams> = {}
// Параметры заполнены (по умолчанию, затем сохраненными) для открытой БД; поколение отличает загрузку до смены БД
let paramsLoaded = false
let generation = 0
const saver = createParamsSaver(TRIAL_BALANCE_REPORT, (err) => useDialogs().showError(err))

export function resetTrialBalance(): void {
  saver.reset()
  Object.assign(params, emptyTrialBalanceParams())
  report.value = null
  shown.value = null
  collapsed.value = new Set()
  runRequest.value = 0
  pendingPreset = {}
  paramsLoaded = false
  generation++
}

watch(useShell().dbPath, resetTrialBalance)
// Правка параметров сохраняется в БД (после паузы); пока параметры не загружены, сохранять нечего
watch(params, () => {
  if (!paramsLoaded) return
  const shell = useShell()
  const codes = toTrialBalanceCodes(params, shell.dateFormat.value, shell.timeFormat.value)
  if (codes) saver.schedule(codes)
}, {deep: true})
// Даты следуют за форматом даты и времени БД
reformatFilterDatesOnFormatChange(params)

/** Задает параметры отчета (например, период закрытия) и просит вкладку сформировать отчет. */
export function presetTrialBalance(preset: Partial<TrialBalanceParams>): void {
  Object.assign(params, preset)
  if (!paramsLoaded) pendingPreset = {...preset}
  runRequest.value++
}

/** Забирает ожидающий запрос сформировать отчет. */
export function takeTrialBalanceRunRequest(): boolean {
  const pending = runRequest.value > 0
  runRequest.value = 0
  return pending
}

export const trialBalanceRunRequest = runRequest

// Состояние вкладки отчета: параметры, счета для выбора, отчет с сервера (только чтение)
export function useTrialBalance() {
  const shell = useShell()
  const dialogs = useDialogs()

  const accounts = ref<Account[]>([])
  const loading = ref(false)
  let loadSeq = 0

  const accountChoices = computed<PickerOption[]>(() => accountOptions(accounts.value, shell.codeSeparator.value).map((o) => ({value: o.id, label: o.code, detail: o.name})))
  const invalidDate = (text: string): boolean => text.trim() !== '' && !isBoundValid(text, shell.dateFormat.value, shell.timeFormat.value)
  const dateFromInvalid = computed(() => invalidDate(params.dateFrom))
  const dateToInvalid = computed(() => invalidDate(params.dateTo))

  const violationFields = computed(() => new Set((report.value?.violations ?? []).map((v) => v.field)))
  const accountInvalid = computed(() => violationFields.value.has('account_id'))
  const periodInvalid = computed(() => violationFields.value.has('date_to'))
  const violationContext = useViolationContext(() => accounts.value)
  const violations = computed(() => {
    const list = report.value?.violations ?? []
    if (list.length === 0) return []
    const ctx = violationContext()
    return list.map((v) => violationText(v, ctx))
  })

  const fmt = (noAnalyticSet: string): TrialBalanceFormat => ({decimalSeparator: shell.decimalSeparator.value, codeSeparator: shell.codeSeparator.value, noAnalyticSet})
  const totals = computed(() => (report.value?.totals ?? []).map((x) => trialBalanceTotalRow(x, shell.decimalSeparator.value)))

  function toggle(accountId: string): void {
    const next = new Set(collapsed.value)
    if (!next.delete(accountId)) next.add(accountId)
    collapsed.value = next
  }

  const loadAccounts = reloadOnRevision(['accounts', 'currencies'], async (): Promise<void> => {
    try {
      accounts.value = (await accountService.listAccounts({})).accounts
    } catch (err) {
      dialogs.showError(err)
    }
  })

  // Формирует отчет по текущим параметрам; при нечитаемой дате запрос не отправляется
  async function run(): Promise<void> {
    const request = toTrialBalanceRequest(params, shell.dateFormat.value, shell.timeFormat.value)
    if (!request) return
    const seq = ++loadSeq
    loading.value = true
    try {
      const res = await trialBalanceService.getTrialBalance(request)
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

  // При первом открытии в БД параметры заполняются значениями по умолчанию (период - текущий месяц), затем
  // сохраненными; параметры, заданные запросом сформировать отчет, важнее сохраненных
  async function loadParams(now: Date): Promise<void> {
    const gen = generation
    const preset = runRequest.value > 0 ? pendingPreset : {}
    pendingPreset = {}
    Object.assign(params, currentMonthRange(now, shell.dateFormat.value))
    let saved: Record<string, unknown> = {}
    try {
      saved = await loadReportParams(TRIAL_BALANCE_REPORT)
    } catch (err) {
      dialogs.showError(err)
    }
    if (gen !== generation) return
    applyTrialBalanceCodes(params, saved, shell.dateFormat.value, shell.timeFormat.value)
    const codes = toTrialBalanceCodes(params, shell.dateFormat.value, shell.timeFormat.value)
    if (codes) saver.remember(codes)
    Object.assign(params, preset)
    paramsLoaded = true
  }

  // Затем отчет формируется, если его запросили (кнопка окна закрытия периода)
  async function init(now: Date = new Date()): Promise<void> {
    if (!paramsLoaded) await loadParams(now)
    await loadAccounts()
    if (takeTrialBalanceRunRequest()) await run()
  }

  return {
    params, report, shown, collapsed, totals, violations, accountInvalid, periodInvalid, accountChoices, dateFromInvalid, dateToInvalid, loading,
    fmt, toggle, init, run, loadAccounts,
  }
}
