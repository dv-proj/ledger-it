import {computed, ref} from 'vue'
import type {Account, Batch, Violation} from '@/api/gen/ledger'
import {batchService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {parseDateTime, parseStamp, toStamp} from '@/format/datetime'
import {useI18n} from '@/i18n'
import {fractionDigits, formatMinor, limitAmountInput} from '@/rates/amount'
import {useEnums} from '@/enums/store'
import {useShell} from '@/shell/store'
import {type AccountOption, accountOptions, findByCode, suggestions} from './accounts'
import {useViolationContext} from './batchesList'
import {
  currencyTotals, emptyLine, ensureTrailingEmpty, fromSignedMinor, type GridLine, isEmptyLine, mapViolations, sentLines, toSignedMinor,
} from './lines'
import {lineAccountText} from './rows'
import {RATE_CONFLICT_KEY, violationText} from './violationText'

// Тип операции по умолчанию
export const DEFAULT_OPERATION = 'money_move'
// Знаков дроби, пока счет строки не выбран
const DEFAULT_DIGITS = 2
// Дата, которую backend гарантированно отвергнет: нераспознанный ввод не должен превращаться в "сейчас"
const INVALID_STAMP = '1'

// Состояние и отправка редактора операции (создание, если batch не задан); без привязки к компоненту
export function useBatchForm(batch: Batch | undefined, accounts: () => readonly Account[]) {
  const shell = useShell()
  const dialogs = useDialogs()
  const {language} = useI18n()
  const violationContext = useViolationContext(accounts)

  const options = computed(() => accountOptions(accounts(), shell.codeSeparator.value))
  const separator = (): string => shell.decimalSeparator.value

  const batchId = ref(batch?.id ?? '0')
  const posted = ref(batch?.posted ?? false)
  const dateValue = ref('')
  const timeValue = ref('')
  const operationId = ref(batch?.operation?.id ?? '')
  const notes = ref(batch?.notes ?? '')
  // Типы операций берутся из кэша справочников, повторно не запрашиваются
  const {operations} = useEnums()
  const lines = ref<GridLine[]>([])
  const busy = ref(false)
  const violations = ref<Violation[]>([])
  // Ключи строк, отправленных в последнем запросе: lines[i] в нарушениях - это sentKeys[i]
  const sentKeys = ref<number[]>([])
  // Ошибки строк, которые пользователь уже поправил
  const dismissed = ref(new Set<string>())
  let keyCounter = 0
  const nextKey = (): number => ++keyCounter

  const accountOf = (line: GridLine): AccountOption | undefined => findByCode(options.value, line.account)
  const digitsOf = (line: GridLine): number => {
    const currency = accountOf(line)?.currency
    return currency ? fractionDigits(currency.denom) : DEFAULT_DIGITS
  }

  // Заполняет форму значениями операции (или текущим моментом и пустой таблицей для новой)
  function load(b: Batch | undefined): void {
    const moment = parseStamp(b?.date_time ?? '') ?? new Date()
    dateValue.value = shell.formatDate(moment)
    timeValue.value = shell.formatTime(moment)
    if (b) {
      batchId.value = b.id
      posted.value = b.posted
      notes.value = b.notes
      operationId.value = b.operation?.id ?? operationId.value
    }
    lines.value = (b?.lines ?? []).map((l) => {
      const digits = l.currency ? fractionDigits(l.currency.denom) : DEFAULT_DIGITS
      const code = options.value.find((o) => o.id === l.account_id)?.code ?? lineAccountText(l.account_full_code, '', shell.codeSeparator.value)
      return {key: nextKey(), account: l.account_id === '0' ? '' : code, ...fromSignedMinor(l.amount, digits, separator())}
    })
    // в режиме просмотра пустая строка не нужна
    lines.value = posted.value ? lines.value : ensureTrailingEmpty(lines.value.length > 0 ? lines.value : [emptyLine(nextKey())], nextKey)
    violations.value = []
    sentKeys.value = []
    dismissed.value = new Set()
  }
  load(batch)

  // Операция по умолчанию для новой формы (если не задана операцией из БД)
  if (!operationId.value) {
    operationId.value = operations.value.some((o) => o.id === DEFAULT_OPERATION) ? DEFAULT_OPERATION : (operations.value[0]?.id ?? '')
  }

  const touch = (): void => {
    if (!posted.value) lines.value = ensureTrailingEmpty(lines.value, nextKey)
  }
  const dismiss = (line: GridLine, part: 'account' | 'amount'): void => {
    dismissed.value = new Set(dismissed.value).add(`${line.key}:${part}`)
  }

  function setAccount(line: GridLine, text: string): void {
    line.account = text
    // смена валюты может уменьшить число знаков дроби: введенная сумма обрезается
    const digits = digitsOf(line)
    line.debit = limitAmountInput(line.debit, digits, separator())
    line.credit = limitAmountInput(line.credit, digits, separator())
    dismiss(line, 'account')
    touch()
  }

  // Ввод в одно из полей Дт/Кт очищает другое
  function setDebit(line: GridLine, text: string): void {
    line.debit = text
    if (text.trim() !== '') line.credit = ''
    dismiss(line, 'amount')
    touch()
  }

  function setCredit(line: GridLine, text: string): void {
    line.credit = text
    if (text.trim() !== '') line.debit = ''
    dismiss(line, 'amount')
    touch()
  }

  function removeLine(key: number): void {
    lines.value = lines.value.filter((l) => l.key !== key)
    touch()
    if (lines.value.length === 0) lines.value = [emptyLine(nextKey())]
  }

  const accountSuggestions = (line: GridLine) => suggestions(options.value, line.account)

  // Итоги по валютам - только подсказка; правила баланса проверяет backend
  const totals = computed(() => {
    const entries = lines.value.flatMap((l) => {
      const currency = accountOf(l)?.currency
      if (!currency || isEmptyLine(l)) return []
      return [{currency, amount: toSignedMinor(l.debit, l.credit, fractionDigits(currency.denom), separator())}]
    })
    return currencyTotals(entries).map((t) => {
      const digits = fractionDigits(t.currency.denom)
      const fmt = (v: string): string => formatMinor(v, digits, separator())
      return {currency: t.currency.id, debit: fmt(t.debit), credit: fmt(t.credit), difference: fmt(t.difference), balanced: t.difference === '0'}
    })
  })

  const mapped = computed(() => mapViolations(violations.value, sentKeys.value))
  const textOf = (vs: readonly Violation[]): string => vs.map((v) => violationText(v, violationContext())).join(' ')
  // Ошибка поля строки (счет или сумма); пусто, если ошибки нет или строка уже правилась
  function rowError(line: GridLine, part: 'account' | 'amount'): string {
    if (dismissed.value.has(`${line.key}:${part}`)) return ''
    return textOf(mapped.value.rows.get(line.key)?.[part] ?? [])
  }
  const generalErrors = computed(() => {
    // зависимость от языка: тексты пересчитываются при его смене
    void language.value
    return mapped.value.general.map((v) => violationText(v, violationContext()))
  })
  const rateConflict = computed(() => violations.value.some((v) => v.key === RATE_CONFLICT_KEY))

  function buildInput() {
    const moment = parseDateTime(dateValue.value, timeValue.value, shell.dateFormat.value, shell.timeFormat.value)
    const sent = sentLines(lines.value, (line) => ({accountId: accountOf(line)?.id ?? '0', digits: digitsOf(line)}), separator())
    return {
      keys: sent.keys,
      input: {id: batchId.value, date_time: moment ? toStamp(moment) : INVALID_STAMP, notes: notes.value, operation_id: operationId.value, lines: sent.inputs},
    }
  }

  function setViolations(list: Violation[], keys: number[]): boolean {
    violations.value = list
    sentKeys.value = keys
    dismissed.value = new Set()
    return list.length === 0
  }

  // Сохранение без проверки полноты; при успехе id операции запоминается, повторное сохранение изменяет ту же операцию
  async function persist(): Promise<boolean> {
    const {input, keys} = buildInput()
    const res = await batchService.saveBatch(input)
    const ok = setViolations(res.violations, keys)
    if (ok && res.batch) batchId.value = res.batch.id
    return ok
  }

  async function guard(action: () => Promise<boolean>): Promise<boolean> {
    if (busy.value) return false
    busy.value = true
    try {
      return await action()
    } catch (err) {
      dialogs.showError(err)
      return false
    } finally {
      busy.value = false
    }
  }

  const save = (): Promise<boolean> => guard(persist)

  // Сохранение, затем проведение; true - операция проведена
  const post = (): Promise<boolean> =>
    guard(async () => {
      if (!(await persist())) return false
      const res = await batchService.postBatch({id: batchId.value})
      return setViolations(res.violations, sentKeys.value)
    })

  // Снятие проведения: та же форма переходит в режим редактирования с возвращенной операцией
  const unpost = (): Promise<boolean> =>
    guard(async () => {
      const res = await batchService.unpostBatch({id: batchId.value})
      if (res.violations.length > 0 || !res.batch) return setViolations(res.violations, [])
      load(res.batch)
      return true
    })

  return {
    batchId, posted, date: dateValue, time: timeValue, operationId, notes, operations, lines, busy, totals,
    generalErrors, rateConflict, accountSuggestions, accountOf, digitsOf, rowError,
    setAccount, setDebit, setCredit, removeLine, save, post, unpost,
  }
}
