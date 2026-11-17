import {computed, ref} from 'vue'
import type {Account, Batch, BatchLine, Counterparty, Currency, Violation} from '@/api/gen/ledger'
import {batchService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {parseDateTime, parseStamp, toStamp} from '@/format/datetime'
import {counterpartyCode, counterpartyOptions, counterpartySuggestions, findCounterparty} from '@/counterparties/options'
import {t, useI18n} from '@/i18n'
import {fractionDigits, formatMinor, limitAmountInput} from '@/rates/amount'
import {useEnums} from '@/enums/store'
import {useShell} from '@/shell/store'
import {type AccountOption, accountOptions, findByCode, pickable, suggestions} from './accounts'
import {
  EXCHANGE_OPERATION, emptyExchange, type ExchangeForm, type ExchangeSide, exchangeRatePreview, exchangeSendLines, exchangeToLines, linesToExchange,
} from './exchange'
import {useViolationContext} from './batchesList'
import {
  applyDefaultCounterparty, currencyTotals, emptyLine, ensureTrailingEmpty, fromSignedMinor, type GridLine, isEmptyLine, mapViolations, sentLines, toSignedMinor,
} from './lines'
import {lineAccountText} from './rows'
import {RATE_CONFLICT_KEY, violationText} from './violationText'

// Тип операции по умолчанию
export const DEFAULT_OPERATION = 'money_move'
// Знаков дроби, пока счет строки не выбран
const DEFAULT_DIGITS = 2
// id контрагента, которого нет: нераспознанный ввод backend отвергнет нарушением, а не молча сбросит выбор
const UNKNOWN_COUNTERPARTY_ID = '-1'
// Дата, которую backend гарантированно отвергнет: нераспознанный ввод не должен превращаться в "сейчас"
const INVALID_STAMP = '1'

// Служебная строка (по торговому счету), показывается только для чтения
export interface ServiceLine {
  key: number
  account: string
  name: string
  currency: string
  debit: string
  credit: string
}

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
  const operationId = ref(batch?.operation?.id ?? '')
  const notes = ref(batch?.notes ?? '')
  // Типы операций берутся из кэша справочников, повторно не запрашиваются
  const {operations} = useEnums()
  const lines = ref<GridLine[]>([])
  // Форма обмена: используется вместо сетки, пока операция - обмен валюты нужной формы
  const exchange = ref<ExchangeForm>(emptyExchange())
  const exchangeMode = ref(false)
  const service = ref<ServiceLine[]>([])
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

  // Строки и стороны обмена, у которых есть текст счета
  type WithAccount = {account: string}
  const accountOf = (line: WithAccount): AccountOption | undefined => findByCode(options.value, line.account)
  const digitsOf = (line: WithAccount): number => {
    const currency = accountOf(line)?.currency
    return currency ? fractionDigits(currency.denom) : DEFAULT_DIGITS
  }

  const isTradingLine = (l: BatchLine): boolean => accounts().find((a) => a.id === l.account_id)?.is_trading ?? false
  const toGrid = (l: BatchLine): GridLine => {
    const digits = l.currency ? fractionDigits(l.currency.denom) : DEFAULT_DIGITS
    const code = options.value.find((o) => o.id === l.account_id)?.code ?? lineAccountText(l.account_full_code, '', shell.codeSeparator.value)
    const counterparty = l.counterparty && l.counterparty.id !== '0'
      ? (counterpartyOpts.value.find((o) => o.id === l.counterparty?.id)?.code ?? counterpartyCode(l.counterparty.full_code, shell.codeSeparator.value))
      : ''
    return {key: nextKey(), account: l.account_id === '0' ? '' : code, counterparty, ...fromSignedMinor(l.amount, digits, separator())}
  }
  // Служебные строки (по торговым счетам) из строк операции
  const serviceLinesOf = (all: readonly BatchLine[]): ServiceLine[] =>
    all.filter(isTradingLine).map((l) => {
      const g = toGrid(l)
      return {key: g.key, account: g.account, name: l.account_name, currency: l.currency?.id ?? '', debit: g.debit, credit: g.credit}
    })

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
    // строки торговых счетов редактору не отдаются: они служебные и показываются отдельно
    service.value = serviceLinesOf(all)
    const grid = all.filter((l) => !isTradingLine(l)).map(toGrid)
    const asExchange = operationId.value === EXCHANGE_OPERATION ? linesToExchange(grid, (l) => accountOf(l)?.currency?.id) : undefined
    exchangeMode.value = asExchange !== undefined
    exchange.value = asExchange ?? emptyExchange()
    // в режиме просмотра пустая строка не нужна
    lines.value = posted.value && !asExchange ? grid : ensureTrailingEmpty(grid.length > 0 ? grid : [emptyLine(nextKey())], nextKey)
    violations.value = []
    sentKeys.value = []
    dismissed.value = new Set()
    autoCounterparty.clear()
  }
  load(batch)

  // Операция по умолчанию для новой формы (если не задана операцией из БД)
  if (!operationId.value) {
    operationId.value = operations.value.some((o) => o.id === DEFAULT_OPERATION) ? DEFAULT_OPERATION : (operations.value[0]?.id ?? '')
  }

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
  // Применяет подстановку после смены счета строки или стороны обмена
  function fillCounterparty(line: WithAccount & {key: number; counterparty: string}): void {
    const r = applyDefaultCounterparty(line.counterparty, autoCounterparty.has(line.key), defaultCounterpartyText(line))
    line.counterparty = r.text
    if (r.auto) autoCounterparty.add(line.key)
    else autoCounterparty.delete(line.key)
  }

  function clearViolations(): void {
    violations.value = []
    sentKeys.value = []
    dismissed.value = new Set()
  }

  // Смена типа операции: строки переносятся между сеткой и формой обмена, если подходят; иначе остается сетка
  function setOperation(id: string): void {
    const previous = operationId.value
    operationId.value = id
    if (id === previous || posted.value) return
    if (id === EXCHANGE_OPERATION && !exchangeMode.value) {
      const converted = linesToExchange(lines.value, (l) => accountOf(l)?.currency?.id)
      if (!converted) return
      exchange.value = converted
      exchangeMode.value = true
      autoCounterparty.clear()
      clearViolations()
    } else if (id !== EXCHANGE_OPERATION && exchangeMode.value) {
      lines.value = ensureTrailingEmpty(exchangeToLines(exchange.value, nextKey), nextKey)
      exchangeMode.value = false
      autoCounterparty.clear()
      clearViolations()
    }
  }

  function setSideAccount(side: ExchangeSide, text: string): void {
    side.account = text
    // смена валюты может уменьшить число знаков дроби: введенная сумма обрезается
    side.amount = limitAmountInput(side.amount, digitsOf(side), separator())
    fillCounterparty(side)
    dismiss(side, 'account')
  }

  function setSideCounterparty(side: ExchangeSide, text: string): void {
    side.counterparty = text
    autoCounterparty.delete(side.key)
    dismiss(side, 'counterparty')
  }

  function setSideAmount(side: ExchangeSide, text: string): void {
    side.amount = text
    dismiss(side, 'amount')
  }

  // Предварительный курс по введенным суммам
  const ratePreview = computed(() => {
    const part = (s: ExchangeSide) => ({currency: accountOf(s)?.currency as Currency | undefined, amount: s.amount, digits: digitsOf(s)})
    return exchangeRatePreview(part(exchange.value.give), part(exchange.value.receive), separator())
  })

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

  // Торговые счета в подсказки не попадают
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
  const rateConflict = computed(() => violations.value.some((v) => v.key === RATE_CONFLICT_KEY))

  // id контрагента строки: '0' - не выбран; неизвестный текст - UNKNOWN_COUNTERPARTY_ID
  const counterpartyIdOf = (line: {counterparty: string}): string =>
    line.counterparty.trim() === '' ? '0' : (findCounterparty(counterpartyOpts.value, line.counterparty)?.id ?? UNKNOWN_COUNTERPARTY_ID)

  function buildInput() {
    const moment = parseDateTime(dateValue.value, timeValue.value, shell.dateFormat.value, shell.timeFormat.value)
    const sent = sentLines(exchangeMode.value ? exchangeSendLines(exchange.value) : lines.value, (line) => ({accountId: accountOf(line)?.id ?? '0', digits: digitsOf(line), counterpartyId: counterpartyIdOf(line)}), separator())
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
      // сохранение заменяет строки целиком: служебные строки берутся из ответа
      service.value = serviceLinesOf(res.batch.lines)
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
    batchId, posted, date: dateValue, time: timeValue, operationId, notes, operations, lines, busy, totals,
    exchange, exchangeMode, service, ratePreview, setOperation, setSideAccount, setSideAmount,
    generalErrors, rateConflict, accountSuggestions, accountOf, digitsOf, rowError,
    setAccount, setCounterparty, setSideCounterparty, counterpartyChoices, counterpartyEnabled, counterpartyHint, setDebit, setCredit, removeLine, save, post, unpost,
  }
}
