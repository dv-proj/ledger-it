import {computed, ref, watch} from 'vue'
import type {Account} from '@/api/gen/account'
import type {AnalyticSet} from '@/api/gen/analytic'
import type {AccountRef, AnalyticSetRef, Currency} from '@/api/gen/common'
import type {Contract, ContractBatch, ContractLine, ContractPayoutInput} from '@/api/gen/contract'
import {SalaryDirection, type SalaryAccount} from '@/api/gen/contract_salary_account'
import {accountService, contractSalaryAccountService, contractService} from '@/api/rpc'
import {accountFieldOptions} from '@/accounts/accountField'
import {accountOptions} from '@/batches/accounts'
import {reloadOnRevision} from '@/catalog/revisions'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {ANALYTIC_SET_REVISIONS, analyticSetCode, analyticSetIdChoices, listAllAnalyticSets} from '@/analytics/setOptions'
import {useDialogs} from '@/dialogs/store'
import {minorText, refId} from '@/docform/fields'
import {useTrailingEmptyLine} from '@/docform/trailing'
import {useDocViolations} from '@/docform/violations'
import {formatScaled, parseScaled, scaledDigits} from '@/format/scaled'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {directionLabel} from '@/salaryaccounts/options'
import {fullCodeText} from '@/items/groupOptions'
import {useShell} from '@/shell/store'
import {useDateTimeText} from './dateTimeText'
import type {OperationCopy} from './operationForm'

// Дата, которую backend гарантированно отвергнет: нераспознанный ввод не должен превращаться в "сейчас"
const INVALID_STAMP = '1'
// Знаков дроби суммы, пока валюта договора неизвестна
const DEFAULT_DIGITS = 2

// Поля шапки и строки, к которым привязываются нарушения backend (имена полей API)
export type PayoutHeaderField = 'date_time' | 'account_id'
const HEADER_FIELDS: readonly PayoutHeaderField[] = ['date_time', 'account_id']
export type PayoutLineField = 'salary_account_id' | 'account_id' | 'analytic_set_id' | 'amount'
const LINE_FIELDS: readonly PayoutLineField[] = ['salary_account_id', 'account_id', 'analytic_set_id', 'amount']

// Строка сетки в редакторе: значения полей как их ввел пользователь
export interface PayoutGridLine {
  key: number
  // id вида начисления/удержания; '' - не выбран
  salary: string
  // id счета строки; '' - не выбран (backend возьмет счет вида)
  account: string
  // счет изменен пользователем (или пришел из сохраненной строки): смена вида его не затирает
  accountManual: boolean
  // id набора аналитик строки; '' - не задан (backend возьмет набор аналитик договора)
  analyticSet: string
  // набор аналитик изменен пользователем (или пришел из сохраненной строки): смена вида его не затирает
  analyticSetManual: boolean
  // сумма (всегда положительная) в целых единицах валюты договора
  amount: string
}

export const emptyPayoutLine = (key: number): PayoutGridLine => ({key, salary: '', account: '', accountManual: false, analyticSet: '', analyticSetManual: false, amount: ''})
const isEmptyLine = (l: PayoutGridLine): boolean => l.salary === '' && l.account === '' && l.analyticSet === '' && l.amount.trim() === ''

// Вид строки выплаты: название, направление и счет по умолчанию (из справочника)
interface SalaryInfo {
  id: string
  name: string
  direction: SalaryDirection
  account?: AccountRef
  analyticSet?: AnalyticSetRef
}

/** Величина знаковой суммы строки API (начисление отрицательно, удержание положительно): строка без знака. */
export const magnitude = (amount: string): string => amount.replace(/^-/, '')

/**
 * Состояние и отправка формы выплаты (создание, если batch не задана, иначе изменение); без привязки к компоненту.
 * Правила проверки живут на backend: форма отправляет значения и показывает нарушения.
 */
export function usePayoutForm(contract: Contract, batch?: ContractBatch, copy?: OperationCopy) {
  const {language} = useI18n()
  const shell = useShell()
  const dialogs = useDialogs()
  const separator = (): string => shell.decimalSeparator.value
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)

  const currency = contract.currency
  const denom = currency?.denom ?? 1
  const digits = currency ? scaledDigits(currency.denom) : DEFAULT_DIGITS
  const markOf = (c: Currency | undefined): string => (c ? c.symbol || c.id : '')

  const current = ref<ContractBatch | undefined>(batch)
  const posted = ref(batch?.posted ?? false)
  const viewOnly = computed(() => posted.value)
  // Дата и время одним текстом (DateTimeField): пустой текст - текущий момент, нечитаемый блокирует сохранение
  const dateTime = useDateTimeText(batch?.date_time)
  const note = ref('')
  // Счет выплаты (дебет, сумма нетто); '' - не выбран
  const account = ref('')
  const lines = ref<PayoutGridLine[]>([])
  const busy = ref(false)
  let keyCounter = 0
  const nextKey = (): number => ++keyCounter

  // --- справочники ---
  const accounts = ref<Account[]>([])
  const salaryList = ref<SalaryAccount[]>([])
  const seededAccounts = ref<PickerOption[]>([])
  const seededSalary = ref<SalaryInfo[]>([])
  const analyticSets = ref<AnalyticSet[]>([])
  const seededAnalyticSets = ref<PickerOption[]>([])

  const seedAccount = (a: AccountRef | undefined): void => {
    if (!a || a.id === '0' || seededAccounts.value.some((o) => o.value === a.id)) return
    seededAccounts.value = [...seededAccounts.value, {value: a.id, label: fullCodeText(a.full_code, shell.codeSeparator.value), detail: a.name}]
  }
  const seedAnalyticSet = (c: AnalyticSetRef | undefined): void => {
    if (!c || c.id === '0' || seededAnalyticSets.value.some((o) => o.value === c.id)) return
    seededAnalyticSets.value = [...seededAnalyticSets.value, {value: c.id, label: analyticSetCode(c.code, shell.codeSeparator.value), detail: c.name}]
  }
  const seedSalary = (s: SalaryInfo | undefined): void => {
    if (s && !seededSalary.value.some((x) => x.id === s.id)) seededSalary.value = [...seededSalary.value, s]
  }

  // Выбирать можно счета валюты договора (предварительный фильтр; правило проверяет backend); уже стоящие в документе счета остаются видны
  const accountChoices = computed<PickerOption[]>(() => {
    const sameCurrency = new Set(accountOptions(accounts.value, shell.codeSeparator.value).filter((o) => o.currency?.id === currency?.id).map((o) => o.id))
    const list = accountFieldOptions(accounts.value, shell.codeSeparator.value).filter((o) => sameCurrency.has(o.value))
    return [...list, ...seededAccounts.value.filter((s) => !list.some((o) => o.value === s.value))]
  })
  const analyticSetChoices = computed<PickerOption[]>(() => {
    const list = analyticSetIdChoices(analyticSets.value, shell.codeSeparator.value)
    return [...list, ...seededAnalyticSets.value.filter((s) => !list.some((o) => o.value === s.value))]
  })
  const salaryInfos = computed<SalaryInfo[]>(() => {
    const byId = new Map(seededSalary.value.map((s) => [s.id, s]))
    for (const s of salaryList.value) byId.set(s.id, {id: s.id, name: s.name, direction: s.direction, account: s.account, analyticSet: s.analytic_set})
    return [...byId.values()]
  })
  const salaryInfoById = (id: string): SalaryInfo | undefined => salaryInfos.value.find((s) => s.id === id)
  const salaryChoices = computed<PickerOption[]>(() => salaryInfos.value.map((s) => ({value: s.id, label: s.name, detail: directionLabel(s.direction)})))
  const directionOf = (line: {salary: string}): string => {
    const s = salaryInfoById(line.salary)
    return s ? directionLabel(s.direction) : ''
  }
  const labelOf = (choices: readonly PickerOption[], id: string): string => {
    const o = choices.find((c) => c.value === id)
    return o ? [o.label, o.detail].filter(Boolean).join(' ') : ''
  }
  const accountText = (id: string): string => labelOf(accountChoices.value, id)
  const analyticSetText = (id: string): string => labelOf(analyticSetChoices.value, id)
  // Символ валюты счета (из справочника счетов); пока справочник не загружен или счет не выбран - пусто
  const accountMark = (id: string): string => markOf(id ? accounts.value.find((a) => a.id === id)?.currency : undefined)
  const salaryText = (id: string): string => salaryInfoById(id)?.name ?? ''

  async function guarded(task: () => Promise<void>): Promise<void> {
    try {
      await task()
    } catch (err) {
      dialogs.showError(err)
    }
  }
  const loadAccounts = reloadOnRevision(['accounts', 'currencies'], (): Promise<void> => guarded(async () => void (accounts.value = (await accountService.listAccounts({})).accounts)))
  const loadSalaryAccounts = reloadOnRevision('salaryAccounts', (): Promise<void> => guarded(async () => void (salaryList.value = (await contractSalaryAccountService.listSalaryAccounts({})).salary_accounts)))
  const loadAnalyticSets = reloadOnRevision(ANALYTIC_SET_REVISIONS, (): Promise<void> => guarded(async () => void (analyticSets.value = await listAllAnalyticSets())))
  const loadAll = (): void => void Promise.all([loadAccounts(), loadSalaryAccounts(), loadAnalyticSets()])

  const v = useDocViolations({tr, headerFields: HEADER_FIELDS, lineFields: LINE_FIELDS, lineKeys: () => lines.value.map((l) => l.key)})
  const headerError = (field: PayoutHeaderField): string => v.headerError(field)
  const lineError = (line: {key: number}, field: PayoutLineField): string => v.lineError(line, field)

  // --- итог ---
  // Нетто = начисления - удержания в минимальных единицах (BigInt, без чисел с плавающей точкой)
  const netMinor = computed(() =>
    lines.value.reduce((sum, l) => {
      const dir = salaryInfoById(l.salary)?.direction
      const amount = BigInt(parseScaled(l.amount, denom, separator()))
      if (dir === SalaryDirection.SALARY_DIRECTION_ACCRUAL) return sum + amount
      if (dir === SalaryDirection.SALARY_DIRECTION_DEDUCTION) return sum - amount
      return sum
    }, 0n).toString())
  const netText = computed(() => formatScaled(netMinor.value, denom, separator(), true))
  // Нетто выплачивается со счета выплаты: его валюта; счет не выбран - валюта договора
  const netMark = computed(() => accountMark(account.value) || markOf(currency))

  // --- заполнение формы из выплаты ---
  const toGrid = (l: ContractLine): PayoutGridLine => {
    seedAccount(l.account)
    seedAnalyticSet(l.analytic_set)
    if (l.salary_account) seedSalary({id: l.salary_account.id, name: l.salary_account.name, direction: l.salary_account.direction})
    return {key: nextKey(), salary: l.salary_account?.id ?? '', account: refId(l.account), accountManual: true, analyticSet: refId(l.analytic_set), analyticSetManual: true, amount: minorText(magnitude(l.amount), denom, separator())}
  }

  // Заполняет форму значениями выплаты (или текущим моментом и одной пустой строкой для новой)
  function load(b: ContractBatch | undefined): void {
    dateTime.load(b?.date_time)
    if (b) {
      current.value = b
      posted.value = b.posted
      note.value = b.note
      seedAccount(b.account)
      account.value = refId(b.account)
    }
    const grid = (b?.lines ?? []).map(toGrid)
    lines.value = grid.length > 0 || posted.value ? grid : [emptyPayoutLine(nextKey())]
    v.violations.value = []
    v.sentKeys.value = grid.map((g) => g.key)
  }
  // Копия выплаты («Дублировать»): новая выплата с полями и строками образца, текущим моментом и примечанием копии
  function loadCopy(c: OperationCopy): void {
    note.value = c.note
    seedAccount(c.batch.account)
    account.value = refId(c.batch.account)
    const grid = c.batch.lines.map(toGrid)
    if (grid.length > 0) lines.value = grid
  }
  load(batch)
  if (!batch && copy) loadCopy(copy)
  loadAll()
  useTrailingEmptyLine(lines, {isEmpty: isEmptyLine, create: () => emptyPayoutLine(nextKey()), enabled: () => !viewOnly.value})

  // --- правка полей ---
  const setNote = (value: string): void => void (note.value = value)
  // Правка даты снимает нарушение backend по ней
  watch(dateTime.text, () => v.clearHeader('date_time'))
  const setAccount = (id: string): void => {
    account.value = id
    v.clearHeader('account_id')
  }
  // Счет строки по умолчанию: у начисления - счет доходов договора (если задан), иначе счет вида; у удержания - счет вида
  const incomeAccount = contract.work?.income_account
  const defaultLineAccount = (info: SalaryInfo | undefined): AccountRef | undefined =>
    (info?.direction === SalaryDirection.SALARY_DIRECTION_ACCRUAL && refId(incomeAccount) ? incomeAccount : info?.account)

  // Выбор вида подставляет счет по умолчанию в строку (пока пользователь не менял счет сам)
  function setSalary(line: PayoutGridLine, id: string): void {
    line.salary = id
    v.clearLine(line, 'salary_account_id')
    const info = salaryInfoById(id)
    if (!line.accountManual) {
      const acc = defaultLineAccount(info)
      seedAccount(acc)
      line.account = refId(acc)
      v.clearLine(line, 'account_id')
    }
    // Набор аналитик подставляется так же: у вида его нет - поле пустое (backend возьмет набор аналитик договора)
    if (!line.analyticSetManual) {
      seedAnalyticSet(info?.analyticSet)
      line.analyticSet = refId(info?.analyticSet)
      v.clearLine(line, 'analytic_set_id')
    }
  }
  function setLineAnalyticSet(line: PayoutGridLine, id: string): void {
    line.analyticSet = id
    line.analyticSetManual = true
    v.clearLine(line, 'analytic_set_id')
  }
  function setLineAccount(line: PayoutGridLine, id: string): void {
    line.account = id
    line.accountManual = true
    v.clearLine(line, 'account_id')
  }
  function setAmount(line: PayoutGridLine, value: string): void {
    line.amount = value
    v.clearLine(line, 'amount')
  }
  const addLine = (): void => void lines.value.push(emptyPayoutLine(nextKey()))
  function removeLine(key: number): void {
    lines.value = lines.value.filter((l) => l.key !== key)
  }

  // Отправляемые значения: суммы положительные в минимальных единицах валюты договора (знак по направлению вида задает backend)
  function buildInput(): {input: ContractPayoutInput; keys: number[]} {
    const sent = lines.value.filter((l) => !isEmptyLine(l))
    return {
      keys: sent.map((l) => l.key),
      input: {
        date_time: dateTime.stamp() ?? INVALID_STAMP,
        note: note.value,
        account_id: account.value || '0',
        lines: sent.map((l) => ({salary_account_id: l.salary || '0', account_id: l.account || '0', analytic_set_id: l.analyticSet || '0', amount: parseScaled(l.amount, denom, separator())})),
      },
    }
  }

  // Сохраненная выплата или undefined (нарушения показаны у полей либо показана ошибка); при нарушениях диалог остается открытым
  async function submit(): Promise<ContractBatch | undefined> {
    if (busy.value || viewOnly.value || dateTime.invalid.value) return undefined
    busy.value = true
    try {
      const {input, keys} = buildInput()
      const result = current.value
        ? await contractService.updatePayout({id: current.value.id, payout: input})
        : await contractService.createPayout({contract_id: contract.id, payout: input})
      if (result.violations.length > 0) {
        v.sentKeys.value = keys
        v.setViolations(result.violations, 'contract_field')
        return undefined
      }
      if (result.batch) load(result.batch)
      return result.batch
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  // Разноска/отмена разноски открытой выплаты; при успехе форма обновляется результатом
  async function runPosted(post: boolean): Promise<boolean> {
    const b = current.value
    if (busy.value || !b) return false
    busy.value = true
    try {
      const result = post ? await contractService.postContractBatch({id: b.id}) : await contractService.unpostContractBatch({id: b.id})
      if (result.violations.length > 0) {
        v.setViolations(result.violations, 'contract_field')
        return false
      }
      if (result.batch) load(result.batch)
      return true
    } catch (err) {
      dialogs.showError(err)
      return false
    } finally {
      busy.value = false
    }
  }

  /** "Сохранить и разнести": сохранение как в submit, затем PostContractBatch; при нарушениях разноски выплата остается сохраненной (current). */
  async function submitAndPost(): Promise<{id?: string; posted: boolean}> {
    if (busy.value) return {posted: false}
    const saved = await submit()
    if (!saved) return {posted: false}
    const ok = await runPosted(true)
    return {id: saved.id, posted: ok}
  }

  return {
    current, posted, viewOnly, busy, tr, dateTime, note, account, lines, digits, netMark, accountMark,
    accountChoices, salaryChoices, analyticSetChoices, accountText, analyticSetText, salaryText, directionOf, netText, netMinor,
    headerError, lineError, generalErrors: v.generalErrors, violations: v.violations, violationItems: v.items,
    setNote, setAccount, setSalary, setLineAccount, setLineAnalyticSet, setAmount, addLine, removeLine,
    loadAccounts, loadSalaryAccounts, loadAnalyticSets, buildInput, submit, submitAndPost, post: () => runPosted(true), unpost: () => runPosted(false),
  }
}
