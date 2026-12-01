import {computed, reactive, ref, shallowRef, watch} from 'vue'
import type {Account} from '@/api/gen/account'
import type {AccountActivityLine, AccountActivityReport, AccountActivityRequest, AccountActivityTotal} from '@/api/gen/account_activity'
import {PostedFilter} from '@/api/gen/batch'
import {accountActivityService, accountService} from '@/api/rpc'
import {accountOptions} from '@/batches/accounts'
import {lineAccountText} from '@/batches/rows'
import {violationText} from '@/batches/violationText'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {reformatFilterDatesOnFormatChange} from '@/docform/filterDates'
import {formatDate} from '@/format/datetime'
import {locationLabel} from '@/format/refs'
import {formatScaled} from '@/format/scaled'
import {bound, isBoundValid} from '@/rates/filter'
import {useShell} from '@/shell/store'
import {captureReportFormat, postedSettingText, type ReportFormat, reportPeriodText, reportViolationContext} from './reportFormat'
import {createReportInstances} from './reportInstances'
import {boolFromCode, createParamsSaver, dateCode, dateFromCode, idCode, idFromCode, loadReportParams, type ReportParamCodes} from './reportParams'

// Параметры отчета «Движение по счету» в том виде, как их вводит пользователь
export interface ActivityParams {
  // даты в формате БД (дата или дата со временем); пусто - без границы
  dateFrom: string
  dateTo: string
  // id счета; пусто - не выбран
  accountId: string
  excludeSubaccounts: boolean
  // фильтр по признаку проведения; по умолчанию - только проведенные
  posted: PostedFilter
}

export const emptyActivityParams = (): ActivityParams => ({dateFrom: '', dateTo: '', accountId: '', excludeSubaccounts: false, posted: PostedFilter.POSTED_FILTER_YES})

/** Период по умолчанию - текущий месяц (с первого по последний день) в формате даты БД. */
export function currentMonthRange(now: Date, dateFormat: string): {dateFrom: string; dateTo: string} {
  const first = new Date(now.getFullYear(), now.getMonth(), 1)
  const last = new Date(now.getFullYear(), now.getMonth() + 1, 0)
  return {dateFrom: formatDate(first, dateFormat), dateTo: formatDate(last, dateFormat)}
}

// Идентификатор отчета в сохраненных параметрах (report_params)
export const ACTIVITY_REPORT = 'account_activity'

// Коды фильтра по признаку проведения в сохраненных параметрах
export const postedCodes: Record<string, PostedFilter> = {any: PostedFilter.POSTED_FILTER_UNSPECIFIED, yes: PostedFilter.POSTED_FILTER_YES, no: PostedFilter.POSTED_FILTER_NO}
export const postedCode = (f: PostedFilter): string => Object.keys(postedCodes).find((k) => postedCodes[k] === f) ?? 'any'

/** Параметры -> коды для сохранения; undefined, если непустая дата не читается (сохранять нечего). */
export function toActivityCodes(p: ActivityParams, dateFormat: string, timeFormat: string): ReportParamCodes | undefined {
  const dateFrom = dateCode(p.dateFrom, dateFormat, timeFormat)
  const dateTo = dateCode(p.dateTo, dateFormat, timeFormat)
  if (dateFrom === undefined || dateTo === undefined) return undefined
  return {account_id: idCode(p.accountId), date_from: dateFrom, date_to: dateTo, exclude_subaccounts: p.excludeSubaccounts, posted: postedCode(p.posted)}
}

/** Применяет сохраненные коды поверх параметров; отсутствующие и неверные значения оставляют параметр как есть. */
export function applyActivityCodes(p: ActivityParams, codes: Record<string, unknown>, dateFormat: string, timeFormat: string): void {
  const accountId = idFromCode(codes.account_id)
  if (accountId !== undefined) p.accountId = accountId
  const dateFrom = dateFromCode(codes.date_from, dateFormat, timeFormat)
  if (dateFrom !== undefined) p.dateFrom = dateFrom
  const dateTo = dateFromCode(codes.date_to, dateFormat, timeFormat)
  if (dateTo !== undefined) p.dateTo = dateTo
  const exclude = boolFromCode(codes.exclude_subaccounts)
  if (exclude !== undefined) p.excludeSubaccounts = exclude
  if (typeof codes.posted === 'string' && codes.posted in postedCodes) p.posted = postedCodes[codes.posted]!
}

/** Параметры -> запрос отчета; undefined, если непустая дата не читается. Дата без времени в "по" - до конца дня. */
export function toActivityRequest(p: ActivityParams, dateFormat: string, timeFormat = ''): AccountActivityRequest | undefined {
  const dateFrom = bound(p.dateFrom, dateFormat, false, timeFormat)
  const dateTo = bound(p.dateTo, dateFormat, true, timeFormat)
  if (dateFrom === undefined || dateTo === undefined) return undefined
  return {account_id: p.accountId || '0', date_from: dateFrom, date_to: dateTo, exclude_subaccounts: p.excludeSubaccounts, posted: p.posted}
}

// Форматирование строк отчета: настройки БД
export interface ActivityFormat {
  decimalSeparator: string
  codeSeparator: string
  dateTime: (stamp: string) => string
}

// Строка таблицы: значения готовы к показу
export interface ActivityRow {
  key: string
  batchId: string
  dateTime: string
  operation: string
  posted: boolean
  batchNotes: string
  // первая строка группы подряд идущих строк одной операции: только в ней показываются поля операции
  batchHead: boolean
  transId: string
  // Полный код счета проводки.
  account: string
  // остаток валюты строки до и после проводки (со знаком)
  balanceBefore: string
  debit: string
  credit: string
  balanceAfter: string
  currency: string
  analyticSet: string
  location: string
  item: string
  // количество со знаком (+/-) по denom единицы; пусто - нет номенклатуры или ноль
  qty: string
  unit: string
  note: string
}

const absRaw = (raw: string): string => raw.replace(/^-/, '')
const isNegativeRaw = (raw: string): boolean => raw.startsWith('-')
const isZeroRaw = (raw: string): boolean => /^-?0*$/.test(raw)

/** Количество со знаком: "+1.500", "-2"; пусто - нет номенклатуры или ноль. */
function signedQty(l: AccountActivityLine, decimalSeparator: string): string {
  if (!l.item || l.item.id === '0' || isZeroRaw(l.qty)) return ''
  const text = formatScaled(l.qty, l.item.unit?.denom ?? 1, decimalSeparator, true)
  return text === '' || text.startsWith('-') ? text : `+${text}`
}

/** Проводка -> строка таблицы: amount > 0 - дебет, amount < 0 - кредит (без знака); сумма по denom валюты. */
export function activityRow(l: AccountActivityLine, fmt: ActivityFormat): ActivityRow {
  const denom = l.currency?.denom ?? 1
  const amount = formatScaled(absRaw(l.amount), denom, fmt.decimalSeparator, true)
  const zero = isZeroRaw(l.amount)
  const credit = !zero && isNegativeRaw(l.amount)
  const hasItem = !!l.item && l.item.id !== '0'
  return {
    key: l.trans_id,
    batchId: l.batch_id,
    dateTime: fmt.dateTime(l.date_time),
    operation: l.operation?.label ?? '',
    posted: l.posted,
    batchNotes: l.batch_notes.trim(),
    batchHead: true,
    transId: l.trans_id,
    account: lineAccountText(l.account?.full_code ?? '', '', fmt.codeSeparator),
    balanceBefore: formatScaled(l.balance_before, denom, fmt.decimalSeparator, true),
    debit: credit || zero ? '' : amount,
    credit: credit ? amount : '',
    balanceAfter: formatScaled(l.balance_after, denom, fmt.decimalSeparator, true),
    currency: l.currency?.id ?? '',
    analyticSet: l.analytic_set && l.analytic_set.id !== '0' ? lineAccountText(l.analytic_set.code, l.analytic_set.name, fmt.codeSeparator) : '',
    location: locationLabel(l.location),
    item: hasItem ? l.item!.name : '',
    qty: signedQty(l, fmt.decimalSeparator),
    unit: hasItem ? l.item!.unit?.code ?? '' : '',
    note: l.note.trim(),
  }
}

/** Отмечает первые строки групп подряд идущих строк одной операции: поля операции в группе не повторяются. */
export function markBatchHeads(rows: readonly ActivityRow[]): ActivityRow[] {
  return rows.map((r, i) => ({...r, batchHead: i === 0 || rows[i - 1]!.batchId !== r.batchId}))
}

// Итоги по валюте для показа
export interface ActivityTotalRow {
  currency: string
  opening: string
  debit: string
  credit: string
  closing: string
}

/** Итоги по валюте -> строка итогов: суммы по denom валюты. */
export function activityTotalRow(x: AccountActivityTotal, decimalSeparator: string): ActivityTotalRow {
  const f = (raw: string): string => formatScaled(raw, x.currency?.denom ?? 1, decimalSeparator, true)
  return {currency: x.currency?.id ?? '', opening: f(x.opening), debit: f(x.debit), credit: f(x.credit), closing: f(x.closing)}
}

// Сформированный отчет: все, что показывается, готово к показу по снимку настроек на момент формирования и не
// меняется до нового формирования (смена настроек, справочников и документов его не трогает)
export interface ActivityFormed {
  // параметры, с которыми сформирован отчет
  shown: ActivityParams
  // настройки показа на момент формирования (язык документа и т. п.)
  fmt: ReportFormat
  rows: ActivityRow[]
  totals: ActivityTotalRow[]
  // тексты нарушений параметров; есть нарушения - тела отчета нет
  violations: string[]
  accountInvalid: boolean
  // шапка: счет, период, настройки
  account: string
  period: string
  settings: string
  // полный код счета для имени файла
  accountCode: string
}

/** Ответ сервера -> сформированный отчет по снимку настроек; accounts - счета на момент формирования (denom валют в нарушениях). */
export function formActivity(res: AccountActivityReport, shown: ActivityParams, fmt: ReportFormat, accounts: readonly Account[] = []): ActivityFormed {
  const ctx = reportViolationContext(fmt, accounts)
  const a = res.account
  const sub = fmt.t(shown.excludeSubaccounts ? 'activity.settings.subaccounts_excluded' : 'activity.settings.subaccounts_included')
  return {
    shown,
    fmt,
    rows: markBatchHeads(res.lines.map((l) => activityRow(l, {decimalSeparator: fmt.decimalSeparator, codeSeparator: fmt.codeSeparator, dateTime: fmt.formatDateTime}))),
    totals: res.totals.map((x) => activityTotalRow(x, fmt.decimalSeparator)),
    violations: res.violations.map((v) => violationText(v, ctx)),
    accountInvalid: res.violations.some((v) => v.field === 'account_id'),
    account: a && a.id !== '0' ? lineAccountText(a.full_code, a.name, fmt.codeSeparator) : '',
    period: reportPeriodText(shown.dateFrom, shown.dateTo, fmt.t),
    settings: `${sub} · ${postedSettingText(shown.posted, fmt.t)}`,
    accountCode: a ? a.full_code.split('~').join(fmt.codeSeparator) : '',
  }
}

// Состояние одного открытого отчета (экземпляра, вкладки): живет до закрытия вкладки и сбрасывается при смене БД
function createActivityState() {
  const shell = useShell()
  const state = {
    params: reactive<ActivityParams>(emptyActivityParams()),
    // Сформированный отчет; null - еще не формировался
    formed: shallowRef<ActivityFormed | null>(null),
    // Запрос сформировать отчет (например, из окна счетов): вкладка забирает его после загрузки
    runRequested: false,
    // Параметры заполнены (по умолчанию, затем сохраненными) для открытой БД; поколение отличает загрузку до смены БД
    paramsLoaded: false,
    // Заданные параметры ждут первой загрузки параметров: при ней они важнее сохраненных
    pendingPreset: {} as Partial<ActivityParams>,
    generation: 0,
    // БД, для которой заполнены параметры: правка сохраняется только в нее
    dbPath: shell.dbPath.value,
    saver: createParamsSaver(ACTIVITY_REPORT, (err) => useDialogs().showError(err)),
  }
  const {params} = state

  watch(shell.dbPath, (path) => {
    state.saver.reset()
    Object.assign(params, emptyActivityParams())
    state.formed.value = null
    state.runRequested = false
    state.pendingPreset = {}
    state.paramsLoaded = false
    state.generation++
    state.dbPath = path
  })
  // Правка параметров сохраняется в БД (после паузы); пока параметры не загружены, сохранять нечего
  watch(params, () => {
    if (!state.paramsLoaded) return
    const codes = toActivityCodes(params, shell.dateFormat.value, shell.timeFormat.value)
    if (codes) state.saver.schedule(codes)
  }, {deep: true})
  // Даты следуют за форматом даты и времени БД
  reformatFilterDatesOnFormatChange(params)
  return state
}

type ActivityState = ReturnType<typeof createActivityState>

// При закрытии вкладки отложенная правка параметров сохраняется, если БД та же
const instances = createReportInstances(createActivityState, (state: ActivityState) => {
  if (useShell().dbPath.value === state.dbPath) state.saver.flush()
  else state.saver.cancel()
})

/** Освобождает состояние экземпляра отчета (закрытие вкладки). */
export function disposeAccountActivity(instanceId: string): void {
  views.dispose(instanceId)
  instances.dispose(instanceId)
}

// Параметры, заданные вместе со счетом (например, из оборотно-сальдовой ведомости): период, фильтр проведения и т. п.
export type ActivityPreset = Partial<Omit<ActivityParams, 'accountId'>>

/** Задает счет экземпляра отчета (и, при необходимости, другие параметры) и просит вкладку сформировать отчет. */
export function presetActivityAccount(instanceId: string, accountId: string, preset: ActivityPreset = {}): void {
  const state = instances.get(instanceId)
  const values: Partial<ActivityParams> = {...preset, accountId}
  Object.assign(state.params, values)
  if (!state.paramsLoaded) state.pendingPreset = values
  state.runRequested = true
}

/** Забирает ожидающий запрос сформировать отчет. */
export function takeActivityRunRequest(instanceId: string): boolean {
  const state = instances.get(instanceId)
  const pending = state.runRequested
  state.runRequested = false
  return pending
}

// Состояние вкладки отчета: параметры, счета для выбора, отчет с сервера (только чтение). instanceId - экземпляр отчета
function createActivityView(instanceId: string) {
  const shell = useShell()
  const dialogs = useDialogs()
  const state = instances.get(instanceId)
  const {params, formed} = state

  const accounts = ref<Account[]>([])
  const loading = ref(false)
  let loadSeq = 0
  // Счета для выбора прочитаны (первое открытие вкладки)
  let accountsLoaded = false

  const accountChoices = computed<PickerOption[]>(() => accountOptions(accounts.value, shell.codeSeparator.value).map((o) => ({value: o.id, level: o.level, label: o.code, detail: o.name})))
  const invalidDate = (text: string): boolean => text.trim() !== '' && !isBoundValid(text, shell.dateFormat.value, shell.timeFormat.value)
  const dateFromInvalid = computed(() => invalidDate(params.dateFrom))
  const dateToInvalid = computed(() => invalidDate(params.dateTo))

  // Нарушения и неверный счет - из сформированного отчета: не меняются до нового формирования
  const violations = computed(() => formed.value?.violations ?? [])
  const accountInvalid = computed(() => formed.value?.accountInvalid ?? false)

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
    const request = toActivityRequest(params, shell.dateFormat.value, shell.timeFormat.value)
    if (!request) return
    const seq = ++loadSeq
    loading.value = true
    try {
      // вместе с отчетом перечитываются счета для выбора: справочники обновляются только по запросу пользователя
      const [res] = await Promise.all([accountActivityService.getAccountActivity(request), loadAccounts()])
      // строки, итоги, шапка и нарушения строятся сразу по снимку настроек: дальше отчет не следит за изменениями
      if (seq === loadSeq) formed.value = formActivity(res, {...params}, captureReportFormat(), accounts.value)
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  // При первом открытии в БД параметры заполняются значениями по умолчанию (период - текущий месяц), затем
  // сохраненными; счет, заданный запросом сформировать отчет (кнопка окна счетов), важнее сохраненного
  async function loadParams(now: Date): Promise<void> {
    const gen = state.generation
    const preset = state.runRequested ? state.pendingPreset : {}
    state.pendingPreset = {}
    Object.assign(params, currentMonthRange(now, shell.dateFormat.value))
    let saved: Record<string, unknown> = {}
    try {
      saved = await loadReportParams(ACTIVITY_REPORT)
    } catch (err) {
      dialogs.showError(err)
    }
    if (gen !== state.generation) return
    applyActivityCodes(params, saved, shell.dateFormat.value, shell.timeFormat.value)
    const codes = toActivityCodes(params, shell.dateFormat.value, shell.timeFormat.value)
    if (codes) state.saver.remember(codes)
    Object.assign(params, preset)
    state.paramsLoaded = true
  }

  // Затем отчет формируется, если его запросили (кнопка окна счетов)
  async function init(now: Date = new Date()): Promise<void> {
    if (!state.paramsLoaded) await loadParams(now)
    if (takeActivityRunRequest(instanceId)) {
      accountsLoaded = true
      await run()
    } else if (!accountsLoaded) {
      accountsLoaded = true
      await loadAccounts()
    }
  }

  return {params, formed, violations, accountInvalid, accountChoices, dateFromInvalid, dateToInvalid, loading, init, run, loadAccounts}
}

// Состояние вкладки живет вместе с экземпляром отчета: при переключении вкладок ничего не перечитывается
const views = createReportInstances(createActivityView)

export const useAccountActivity = (instanceId: string): ReturnType<typeof createActivityView> => views.get(instanceId)
