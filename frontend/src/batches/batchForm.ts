import {computed, ref} from 'vue'
import type {Account, Batch, BatchLine, Counterparty, Violation} from '@/api/gen/ledger'
import {batchService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {parseDateTime, parseStamp, toStamp} from '@/format/datetime'
import {counterpartyCode, counterpartyOptions, counterpartySuggestions, findCounterparty} from '@/counterparties/options'
import {t, useI18n} from '@/i18n'
import {fractionDigits, formatMinor, limitAmountInput} from '@/rates/amount'
import {useShell} from '@/shell/store'
import {type AccountOption, accountOptions, findByCode, pickable, suggestions} from './accounts'
import {useViolationContext} from './batchesList'
import {
  applyDefaultCounterparty, currencyTotals, emptyLine, ensureTrailingEmpty, fromSignedMinor, type GridLine, isEmptyLine, mapViolations, sentLines, toSignedMinor,
} from './lines'
import {lineAccountText} from './rows'
import {violationText} from './violationText'

// Тип операции: остался единственный, общая операция
export const DEFAULT_OPERATION = 'general'
// Знаков дроби, пока счет строки не выбран
const DEFAULT_DIGITS = 2
// id контрагента, которого нет: нераспознанный ввод backend отвергнет нарушением, а не молча сбросит выбор
const UNKNOWN_COUNTERPARTY_ID = '-1'
// Дата, которую backend гарантированно отвергнет: нераспознанный ввод не должен превращаться в "сейчас"
const INVALID_STAMP = '1'

// Часть строки, к которой относится ошибка
type LinePart = 'account' | 'amount' | 'counterparty'

// Состояние и отправка редактора операции (создание, если batch не задан); без привязки к компоненту
export function useBatchForm(batch: Batch | undefined, accounts: () => readonly Account[], counterparties: () => readonly Counterparty[] = () => []) {
  const shell = useShell()
  const dialogs = useDialogs()
  const {language} = useI18n()
  const violationContext = useViolationContext(accounts)

  const options = computed(() => accountOptions(accounts(), shell.codeSeparator.value))
  const separator = (): string => shell.decimalSeparator.value
  const counterpartyOpts = computed(() => counterpartyOptions(counterparties(), shell.codeSeparator.value))

  const batchId = ref(batch?.id ?? '0')
  const posted = ref(batch?.posted ?? false)
  const dateValue = ref('')
  const timeValue = ref('')
  const operationId = ref(batch?.operation?.id ?? DEFAULT_OPERATION)
  const notes = ref(batch?.notes ?? '')
  const lines = ref<GridLine[]>([])
  const busy = ref(false)
  const violations = ref<Violation[]>([])
  // Ключи строк, отправленных в последнем запросе: lines[i] в нарушениях - это sentKeys[i]
  const sentKeys = ref<number[]>([])
  // Ошибки строк, которые пользователь уже поправил
  const dismissed = ref(new Set<string>())
  // Ключи строк и сторон, где контрагент подставлен автоматически и пользователь его не менял
  const autoCounterparty = new Set<number>()
  let keyCounter = 0
  const nextKey = (): number => ++keyCounter

  // Строки, у которых есть текст счета
  type WithAccount = {account: string}
  const accountOf = (line: WithAccount): AccountOption | undefined => findByCode(options.value, line.account)
  const digitsOf = (line: WithAccount): number => {
    const currency = accountOf(line)?.currency
    return currency ? fractionDigits(currency.denom) : DEFAULT_DIGITS
  }

  const toGrid = (l: BatchLine): GridLine => {
    const digits = l.currency ? fractionDigits(l.currency.denom) : DEFAULT_DIGITS
    const code = options.value.find((o) => o.id === l.account_id)?.code ?? lineAccountText(l.account_full_code, '', shell.codeSeparator.value)
    const counterparty = l.counterparty && l.counterparty.id !== '0'
      ? (counterpartyOpts.value.find((o) => o.id === l.counterparty?.id)?.code ?? counterpartyCode(l.counterparty.full_code, shell.codeSeparator.value))
      : ''
    return {key: nextKey(), account: l.account_id === '0' ? '' : code, counterparty, ...fromSignedMinor(l.amount, digits, separator())}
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
    const all = b?.lines ?? []
    const grid = all.map(toGrid)
    // в режиме просмотра пустая строка не нужна
    lines.value = posted.value ? grid : ensureTrailingEmpty(grid.length > 0 ? grid : [emptyLine(nextKey())], nextKey)
    violations.value = []
    sentKeys.value = []
    dismissed.value = new Set()
    autoCounterparty.clear()
  }
  load(batch)

  const touch = (): void => {
    if (!posted.value) lines.value = ensureTrailingEmpty(lines.value, nextKey)
  }
  const dismiss = (line: {key: number}, part: LinePart): void => {
    dismissed.value = new Set(dismissed.value).add(`${line.key}:${part}`)
  }

  // Контрагент по умолчанию выбранного счета; подставляется, только если счет требует контрагента (иначе backend его отвергнет)
  function defaultCounterpartyText(line: WithAccount): string {
    const account = accountOf(line)
    if (!account?.counterpartyRequired || account.defaultCounterpartyCode === '') return ''
    return counterpartyCode(account.defaultCounterpartyCode, shell.codeSeparator.value)
  }
  // Применяет подстановку после смены счета строки
  function fillCounterparty(line: WithAccount & {key: number; counterparty: string}): void {
    const r = applyDefaultCounterparty(line.counterparty, autoCounterparty.has(line.key), defaultCounterpartyText(line))
    line.counterparty = r.text
    if (r.auto) autoCounterparty.add(line.key)
    else autoCounterparty.delete(line.key)
  }

  function setAccount(line: GridLine, text: string): void {
    line.account = text
    // смена валюты может уменьшить число знаков дроби: введенная сумма обрезается
    const digits = digitsOf(line)
    line.debit = limitAmountInput(line.debit, digits, separator())
    line.credit = limitAmountInput(line.credit, digits, separator())
    fillCounterparty(line)
    dismiss(line, 'account')
    touch()
  }

  function setCounterparty(line: GridLine, text: string): void {
    line.counterparty = text
    autoCounterparty.delete(line.key)
    dismiss(line, 'counterparty')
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

  // Виртуальные счета в подсказки не попадают
  const accountSuggestions = (line: WithAccount) => suggestions(pickable(options.value), line.account)

  const counterpartyChoices = (line: {counterparty: string}) => counterpartySuggestions(counterpartyOpts.value, line.counterparty)
  // Выбор контрагента доступен после выбора счета
  const counterpartyEnabled = (line: WithAccount): boolean => accountOf(line) !== undefined
  // Предварительная подсказка по действующему признаку счета (проверку выполняет backend)
  function counterpartyHint(line: WithAccount): string {
    void language.value
    const account = accountOf(line)
    if (!account) return ''
    return t(account.counterpartyRequired ? 'batches.grid.counterparty_required' : 'batches.grid.counterparty_unused')
  }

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
  function rowError(line: {key: number}, part: LinePart): string {
    if (dismissed.value.has(`${line.key}:${part}`)) return ''
    return textOf(mapped.value.rows.get(line.key)?.[part] ?? [])
  }
  const generalErrors = computed(() => {
    // зависимость от языка: тексты пересчитываются при его смене
    void language.value
    return mapped.value.general.map((v) => violationText(v, violationContext()))
  })

  // id контрагента строки: '0' - не выбран; неизвестный текст - UNKNOWN_COUNTERPARTY_ID
  const counterpartyIdOf = (line: {counterparty: string}): string =>
    line.counterparty.trim() === '' ? '0' : (findCounterparty(counterpartyOpts.value, line.counterparty)?.id ?? UNKNOWN_COUNTERPARTY_ID)

  function buildInput() {
    const moment = parseDateTime(dateValue.value, timeValue.value, shell.dateFormat.value, shell.timeFormat.value)
    const sent = sentLines(lines.value, (line) => ({accountId: accountOf(line)?.id ?? '0', digits: digitsOf(line), counterpartyId: counterpartyIdOf(line)}), separator())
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
    if (ok && res.batch) {
      batchId.value = res.batch.id
    }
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
    batchId, posted, date: dateValue, time: timeValue, notes, lines, busy, totals,
    generalErrors, accountSuggestions, accountOf, digitsOf, rowError,
    setAccount, setCounterparty, counterpartyChoices, counterpartyEnabled, counterpartyHint, setDebit, setCredit, removeLine, save, post, unpost,
  }
}
