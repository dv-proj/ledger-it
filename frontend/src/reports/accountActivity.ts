import {computed, reactive, ref, shallowRef, watch} from 'vue'
import type {Account} from '@/api/gen/account'
import type {AccountActivityLine, AccountActivityReport, AccountActivityRequest, AccountActivityTotal} from '@/api/gen/account_activity'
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
import {formatScaled} from '@/format/scaled'
import {bound, isBoundValid} from '@/rates/filter'
import {useShell} from '@/shell/store'

// Параметры отчета «Движение по счету» в том виде, как их вводит пользователь
export interface ActivityParams {
  // даты в формате БД (дата или дата со временем); пусто - без границы
  dateFrom: string
  dateTo: string
  // id счета; пусто - не выбран
  accountId: string
  excludeSubaccounts: boolean
  includeUnposted: boolean
}

export const emptyActivityParams = (): ActivityParams => ({dateFrom: '', dateTo: '', accountId: '', excludeSubaccounts: false, includeUnposted: false})

/** Период по умолчанию - текущий месяц (с первого по последний день) в формате даты БД. */
export function currentMonthRange(now: Date, dateFormat: string): {dateFrom: string; dateTo: string} {
  const first = new Date(now.getFullYear(), now.getMonth(), 1)
  const last = new Date(now.getFullYear(), now.getMonth() + 1, 0)
  return {dateFrom: formatDate(first, dateFormat), dateTo: formatDate(last, dateFormat)}
}

/** Параметры -> запрос отчета; undefined, если непустая дата не читается. Дата без времени в "по" - до конца дня. */
export function toActivityRequest(p: ActivityParams, dateFormat: string, timeFormat = ''): AccountActivityRequest | undefined {
  const dateFrom = bound(p.dateFrom, dateFormat, false, timeFormat)
  const dateTo = bound(p.dateTo, dateFormat, true, timeFormat)
  if (dateFrom === undefined || dateTo === undefined) return undefined
  return {account_id: p.accountId || '0', date_from: dateFrom, date_to: dateTo, exclude_subaccounts: p.excludeSubaccounts, include_unposted: p.includeUnposted}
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
  account: string
  counterparty: string
  notes: string
  debit: string
  credit: string
  currency: string
  posted: boolean
}

const absRaw = (raw: string): string => raw.replace(/^-/, '')
const isNegativeRaw = (raw: string): boolean => raw.startsWith('-')
const isZeroRaw = (raw: string): boolean => /^-?0*$/.test(raw)

/** Проводка -> строка таблицы: amount > 0 - дебет, amount < 0 - кредит (без знака); сумма по denom валюты. */
export function activityRow(l: AccountActivityLine, fmt: ActivityFormat): ActivityRow {
  const denom = l.currency?.denom ?? 1
  const amount = formatScaled(absRaw(l.amount), denom, fmt.decimalSeparator, true)
  const zero = isZeroRaw(l.amount)
  const credit = !zero && isNegativeRaw(l.amount)
  return {
    key: l.trans_id,
    batchId: l.batch_id,
    dateTime: fmt.dateTime(l.date_time),
    operation: l.operation?.label ?? '',
    account: l.account ? lineAccountText(l.account.full_code, l.account.name, fmt.codeSeparator) : '',
    counterparty: l.counterparty && l.counterparty.id !== '0' ? lineAccountText(l.counterparty.full_code, l.counterparty.name, fmt.codeSeparator) : '',
    // примечание операции, затем примечание проводки
    notes: [l.batch_notes.trim(), l.note.trim()].filter(Boolean).join(' / '),
    debit: credit || zero ? '' : amount,
    credit: credit ? amount : '',
    currency: l.currency?.id ?? '',
    posted: l.posted,
  }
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
// Запрос сформировать отчет (например, из окна счетов): вкладка забирает его после загрузки
const runRequest = ref(0)
let rangeSet = false

export function resetAccountActivity(): void {
  Object.assign(params, emptyActivityParams())
  report.value = null
  runRequest.value = 0
  rangeSet = false
}

watch(useShell().dbPath, resetAccountActivity)
// Даты следуют за форматом даты и времени БД
reformatFilterDatesOnFormatChange(params)

/** Задает счет отчета и просит вкладку сформировать отчет. */
export function presetActivityAccount(accountId: string): void {
  params.accountId = accountId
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
  const rows = computed(() => (report.value?.lines ?? []).map((l) => activityRow(l, fmt.value)))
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
      if (seq === loadSeq) report.value = res
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  // При первом открытии период - текущий месяц; затем отчет формируется, если его запросили (кнопка окна счетов)
  async function init(now: Date = new Date()): Promise<void> {
    if (!rangeSet) {
      Object.assign(params, currentMonthRange(now, shell.dateFormat.value))
      rangeSet = true
    }
    await loadAccounts()
    if (takeActivityRunRequest()) await run()
  }

  return {params, report, rows, totals, violations, accountInvalid, accountChoices, dateFromInvalid, dateToInvalid, loading, init, run, loadAccounts}
}
