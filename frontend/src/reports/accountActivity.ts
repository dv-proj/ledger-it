import {computed, reactive, ref, shallowRef, watch} from 'vue'
import type {Account} from '@/api/gen/account'
import type {AccountActivityLine, AccountActivityReport, AccountActivityRequest, AccountActivityTotal} from '@/api/gen/account_activity'
import {PostedFilter} from '@/api/gen/batch'
import {accountActivityService, accountService} from '@/api/rpc'
import {accountOptions} from '@/batches/accounts'
import {useViolationContext} from '@/batches/batchesList'
import {lineAccountText} from '@/batches/rows'
import {violationText} from '@/batches/violationText'
import {reloadOnRevision} from '@/catalog/revisions'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {reformatFilterDatesOnFormatChange} from '@/docform/filterDates'
import {formatDate} from '@/format/datetime'
import {locationLabel} from '@/format/refs'
import {formatScaled} from '@/format/scaled'
import {bound, isBoundValid} from '@/rates/filter'
import {useShell} from '@/shell/store'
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

// Состояние отчета живет вместе с приложением (вкладка пересоздается при каждой активации) и сбрасывается при смене БД
const params = reactive<ActivityParams>(emptyActivityParams())
const report = shallowRef<AccountActivityReport | null>(null)
// Параметры, с которыми сформирован показанный отчет (для шапки отчета)
const shown = shallowRef<ActivityParams | null>(null)
// Запрос сформировать отчет (например, из окна счетов): вкладка забирает его после загрузки
const runRequest = ref(0)
// Параметры заполнены (по умолчанию, затем сохраненными) для открытой БД; поколение отличает загрузку до смены БД
let paramsLoaded = false
// Заданные параметры ждут первой загрузки параметров: при ней они важнее сохраненных
let pendingPreset: Partial<ActivityParams> = {}
let generation = 0
const saver = createParamsSaver(ACTIVITY_REPORT, (err) => useDialogs().showError(err))

export function resetAccountActivity(): void {
  saver.reset()
  Object.assign(params, emptyActivityParams())
  report.value = null
  shown.value = null
  runRequest.value = 0
  pendingPreset = {}
  paramsLoaded = false
  generation++
}

watch(useShell().dbPath, resetAccountActivity)
// Правка параметров сохраняется в БД (после паузы); пока параметры не загружены, сохранять нечего
watch(params, () => {
  if (!paramsLoaded) return
  const shell = useShell()
  const codes = toActivityCodes(params, shell.dateFormat.value, shell.timeFormat.value)
  if (codes) saver.schedule(codes)
}, {deep: true})
// Даты следуют за форматом даты и времени БД
reformatFilterDatesOnFormatChange(params)

// Параметры, заданные вместе со счетом (например, из оборотно-сальдовой ведомости): период, фильтр проведения и т. п.
export type ActivityPreset = Partial<Omit<ActivityParams, 'accountId'>>

/** Задает счет отчета (и, при необходимости, другие параметры) и просит вкладку сформировать отчет. */
export function presetActivityAccount(accountId: string, preset: ActivityPreset = {}): void {
  const values: Partial<ActivityParams> = {...preset, accountId}
  Object.assign(params, values)
  if (!paramsLoaded) pendingPreset = values
  runRequest.value++
}

/** Забирает ожидающий запрос сформировать отчет. */
export function takeActivityRunRequest(): boolean {
  const pending = runRequest.value > 0
  runRequest.value = 0
  return pending
}

export const activityRunRequest = runRequest

// Состояние вкладки отчета: параметры, счета для выбора, отчет с сервера (только чтение)
export function useAccountActivity() {
  const shell = useShell()
  const dialogs = useDialogs()

  const accounts = ref<Account[]>([])
  const loading = ref(false)
  let loadSeq = 0

  const accountChoices = computed<PickerOption[]>(() => accountOptions(accounts.value, shell.codeSeparator.value).map((o) => ({value: o.id, label: o.code, detail: o.name})))
  const invalidDate = (text: string): boolean => text.trim() !== '' && !isBoundValid(text, shell.dateFormat.value, shell.timeFormat.value)
  const dateFromInvalid = computed(() => invalidDate(params.dateFrom))
  const dateToInvalid = computed(() => invalidDate(params.dateTo))

  const fmt = computed<ActivityFormat>(() => ({decimalSeparator: shell.decimalSeparator.value, codeSeparator: shell.codeSeparator.value, dateTime: shell.formatDateTime}))
  const rows = computed(() => markBatchHeads((report.value?.lines ?? []).map((l) => activityRow(l, fmt.value))))
  const totals = computed(() => (report.value?.totals ?? []).map((x) => activityTotalRow(x, shell.decimalSeparator.value)))
  const violationContext = useViolationContext(() => accounts.value)
  const violations = computed(() => {
    const list = report.value?.violations ?? []
    if (list.length === 0) return []
    const ctx = violationContext()
    return list.map((v) => violationText(v, ctx))
  })
  const accountInvalid = computed(() => (report.value?.violations ?? []).some((v) => v.field === 'account_id'))

  const loadAccounts = reloadOnRevision(['accounts', 'currencies'], async (): Promise<void> => {
    try {
      accounts.value = (await accountService.listAccounts({})).accounts
    } catch (err) {
      dialogs.showError(err)
    }
  })

  // Формирует отчет по текущим параметрам; при нечитаемой дате запрос не отправляется
  async function run(): Promise<void> {
    const request = toActivityRequest(params, shell.dateFormat.value, shell.timeFormat.value)
    if (!request) return
    const seq = ++loadSeq
    loading.value = true
    try {
      const res = await accountActivityService.getAccountActivity(request)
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
  // сохраненными; счет, заданный запросом сформировать отчет (кнопка окна счетов), важнее сохраненного
  async function loadParams(now: Date): Promise<void> {
    const gen = generation
    const preset = runRequest.value > 0 ? pendingPreset : {}
    pendingPreset = {}
    Object.assign(params, currentMonthRange(now, shell.dateFormat.value))
    let saved: Record<string, unknown> = {}
    try {
      saved = await loadReportParams(ACTIVITY_REPORT)
    } catch (err) {
      dialogs.showError(err)
    }
    if (gen !== generation) return
    applyActivityCodes(params, saved, shell.dateFormat.value, shell.timeFormat.value)
    const codes = toActivityCodes(params, shell.dateFormat.value, shell.timeFormat.value)
    if (codes) saver.remember(codes)
    Object.assign(params, preset)
    paramsLoaded = true
  }

  // Затем отчет формируется, если его запросили (кнопка окна счетов)
  async function init(now: Date = new Date()): Promise<void> {
    if (!paramsLoaded) await loadParams(now)
    await loadAccounts()
    if (takeActivityRunRequest()) await run()
  }

  return {params, report, shown, rows, totals, violations, accountInvalid, accountChoices, dateFromInvalid, dateToInvalid, loading, init, run, loadAccounts}
}
