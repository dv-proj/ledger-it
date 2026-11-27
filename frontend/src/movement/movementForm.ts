import {computed, ref} from 'vue'
import {currencyLabel} from '@/format/refs'
import type {AccountMovement, AccountMovementInput, AccountMovementLine} from '@/api/gen/account_movement'
import type {Currency} from '@/api/gen/common'
import {accountMovementService} from '@/api/rpc'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {useDateTimeText} from '@/docform/dateTimeText'
import {minorText, refId} from '@/docform/fields'
import {useDocReferences} from '@/docform/refs'
import {useTrailingEmptyLine} from '@/docform/trailing'
import {useDocViolations} from '@/docform/violations'
import {formatScaled, parseScaled, scaledDigits} from '@/format/scaled'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {limitAmountInput} from '@/rates/amount'
import {useShell} from '@/shell/store'
import type {MovementCopy} from './movementList'

// Знаков дроби суммы, пока счет шапки не выбран
const DEFAULT_DIGITS = 2
// Параметр нарушения разноски с полем документа, которое нужно исправить (как purch_field у закупок)
export const MOVEMENT_FIELD_PARAM = 'account_movement_field'

// Поля шапки и строки, к которым привязываются нарушения backend (имена полей API)
export type MovementHeaderField = 'date_time' | 'account_id'
const HEADER_FIELDS: readonly MovementHeaderField[] = ['date_time', 'account_id']
export type MovementLineField = 'account_id' | 'amount' | 'counterparty_id'
const LINE_FIELDS: readonly MovementLineField[] = ['account_id', 'amount', 'counterparty_id']

// Строка сетки в редакторе: значения полей как их ввел пользователь
export interface MovementGridLine {
  key: number
  // id корреспондирующего счета; '' - не выбран
  account: string
  // суммы в целых единицах валюты документа; заполнено не более одного из полей
  income: string
  expense: string
  // id контрагента; '' - не выбран
  counterparty: string
  // контрагент подставлен по счету строки и пользователь его не менял: смена счета его заменяет
  counterpartyAuto: boolean
  note: string
}

export const emptyMovementLine = (key: number): MovementGridLine => ({key, account: '', income: '', expense: '', counterparty: '', counterpartyAuto: false, note: ''})
const isEmptyLine = (l: MovementGridLine): boolean =>
  l.account === '' && l.income.trim() === '' && l.expense.trim() === '' && l.counterparty === '' && l.note.trim() === ''

/** Сумма строки со знаком относительно счета шапки (минимальные единицы): приход положителен, расход отрицателен; обе пустые - "0". */
export function signedAmount(income: string, expense: string, denom: number, separator: string): string {
  if (income.trim() !== '') return parseScaled(income, denom, separator)
  if (expense.trim() === '') return '0'
  const value = parseScaled(expense, denom, separator)
  return value === '0' ? '0' : `-${value.replace(/^-/, '')}`
}

/** Обратное преобразование: сумма со знаком -> тексты полей «Приход»/«Расход» (нулевая - два пустых поля). */
export function splitAmount(amount: string, denom: number | undefined, separator: string): {income: string; expense: string} {
  if (amount.startsWith('-')) return {income: '', expense: minorText(amount.slice(1), denom, separator)}
  return {income: minorText(amount, denom, separator), expense: ''}
}

/**
 * Состояние и отправка формы документа «Движение по счету» (создание, если doc не задан, иначе изменение; copy - новый документ-копия образца);
 * без привязки к компоненту. Правила проверки живут на backend: форма отправляет значения и показывает нарушения.
 */
export function useMovementForm(doc?: AccountMovement, copy?: MovementCopy) {
  const {language} = useI18n()
  const shell = useShell()
  const dialogs = useDialogs()
  const separator = (): string => shell.decimalSeparator.value
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)
  const refs = useDocReferences()

  const current = ref<AccountMovement | undefined>(doc)
  const posted = ref(doc?.posted ?? false)
  const viewOnly = computed(() => posted.value)
  const dateTime = useDateTimeText()
  const note = ref('')
  // Счет шапки; '' - не выбран
  const account = ref('')
  const lines = ref<MovementGridLine[]>([])
  const busy = ref(false)
  let keyCounter = 0
  const nextKey = (): number => ++keyCounter

  const v = useDocViolations({tr, headerFields: HEADER_FIELDS, lineFields: LINE_FIELDS, lineKeys: () => lines.value.map((l) => l.key)})
  const headerError = (field: MovementHeaderField): string => v.headerError(field)
  const lineError = (line: {key: number}, field: MovementLineField): string => v.lineError(line, field)

  // --- валюта и суммы ---
  // Валюта документа - валюта счета шапки
  const currency = computed<Currency | undefined>(() => refs.currencyOfAccount(account.value))
  const denom = (): number => currency.value?.denom ?? 1
  const digits = computed(() => (currency.value ? scaledDigits(currency.value.denom) : DEFAULT_DIGITS))
  const currencyText = computed(() => currencyLabel(currency.value))
  const amountOf = (l: MovementGridLine): string => signedAmount(l.income, l.expense, denom(), separator())

  // Итоги документа (без остатков счета): приход, расход и сальдо в минимальных единицах (BigInt)
  const totalsMinor = computed(() => {
    let income = 0n
    let expense = 0n
    for (const l of lines.value) {
      const a = BigInt(amountOf(l))
      if (a > 0n) income += a
      else expense -= a
    }
    return {income: income.toString(), expense: expense.toString(), saldo: (income - expense).toString()}
  })
  const totals = computed(() => {
    const fmt = (raw: string): string => formatScaled(raw, denom(), separator(), true)
    const t = totalsMinor.value
    return {income: fmt(t.income), expense: fmt(t.expense), saldo: fmt(t.saldo)}
  })

  // --- варианты выбора счетов ---
  // Счет шапки: без виртуальных и торговых (предварительный фильтр; правило проверяет backend)
  const accountChoices = refs.accountChoices
  // Счет строки: только счета валюты документа, кроме счета шапки (виртуальные и торговые скрыты). Уже выбранный счет строки
  // остается в ее списке, даже если он другой валюты (подпись видна, у поля - предупреждение)
  const sameCurrencyChoices = computed<PickerOption[]>(() => {
    const cur = currency.value?.id
    return refs.accountChoices.value.filter((o) => o.value !== account.value && (cur === undefined || refs.currencyOfAccount(o.value)?.id === cur))
  })
  function lineAccountChoices(line: {account: string}): PickerOption[] {
    const list = sameCurrencyChoices.value
    if (line.account === '' || list.some((o) => o.value === line.account)) return list
    const own = refs.accountChoices.value.find((o) => o.value === line.account)
    return own ? [...list, own] : list
  }
  // Действующий признак «денежный счет» счета (по данным API)
  const isMoneyAccount = (id: string): boolean => refs.accounts.value.find((a) => a.id === id)?.money_account_effective ?? false
  // Предупреждение у поля счета строки (сохранение и разноску backend отвергнет нарушением): счет не в валюте документа
  // либо приход с денежного счета (перевод между денежными счетами вводится в документе счета-отправителя)
  function lineAccountWarning(line: {account: string; income: string; expense: string}): string {
    const cur = currency.value
    const lineCur = refs.currencyOfAccount(line.account)
    if (cur && lineCur && lineCur.id !== cur.id) return tr('account_movement.warning.currency', {currency: lineCur.id, doc_currency: cur.id})
    if (line.account !== '' && isMoneyAccount(line.account) && BigInt(signedAmount(line.income, line.expense, denom(), separator())) > 0n) {
      return tr('account_movement.warning.money_income')
    }
    return ''
  }

  // --- заполнение формы ---
  const toGrid = (l: AccountMovementLine, cur: Currency | undefined): MovementGridLine => {
    refs.seedAccount(l.account, cur)
    refs.seedCounterparty(l.counterparty)
    return {key: nextKey(), account: refId(l.account), ...splitAmount(l.amount, cur?.denom, separator()), counterparty: refId(l.counterparty), counterpartyAuto: false, note: l.note}
  }

  // Заполняет форму значениями документа (или текущим моментом и одной пустой строкой для нового)
  function load(d: AccountMovement | undefined): void {
    dateTime.set(d?.date_time)
    if (d) {
      current.value = d
      posted.value = d.posted
      note.value = d.note
      refs.seedAccount(d.account, d.currency)
      account.value = refId(d.account)
    }
    const grid = (d?.lines ?? []).map((l) => toGrid(l, d?.currency))
    lines.value = grid.length > 0 || posted.value ? grid : [emptyMovementLine(nextKey())]
    v.violations.value = []
    v.sentKeys.value = grid.map((g) => g.key)
  }
  // Копия («Дублировать»): новый документ со счетом и строками образца, текущим моментом и примечанием копии
  function loadCopy(c: MovementCopy): void {
    note.value = c.note
    refs.seedAccount(c.doc.account, c.doc.currency)
    account.value = refId(c.doc.account)
    const grid = c.doc.lines.map((l) => toGrid(l, c.doc.currency))
    if (grid.length > 0) lines.value = grid
  }
  load(doc)
  if (!doc && copy) loadCopy(copy)
  void Promise.all([refs.loadAccounts(), refs.loadCounterparties()])
  useTrailingEmptyLine(lines, {isEmpty: isEmptyLine, create: () => emptyMovementLine(nextKey()), enabled: () => !viewOnly.value})

  // --- правка полей ---
  const setNote = (value: string): void => void (note.value = value)
  const setDateTime = (value: string): void => {
    dateTime.text.value = value
    v.clearHeader('date_time')
  }
  // Смена счета шапки (валюты документа): введенные суммы обрезаются по знакам дроби новой валюты
  function setAccount(id: string): void {
    account.value = id
    v.clearHeader('account_id')
    for (const l of lines.value) {
      l.income = limitAmountInput(l.income, digits.value, separator())
      l.expense = limitAmountInput(l.expense, digits.value, separator())
    }
  }
  // Действующий контрагент по умолчанию счета (по справочнику счетов); '' - нет
  const defaultCounterpartyOf = (accountId: string): string => {
    const c = refs.accounts.value.find((a) => a.id === accountId)?.default_counterparty_effective
    if (!c || c.id === '0') return ''
    refs.seedCounterparty(c)
    return c.id
  }
  // Выбор счета строки подставляет его контрагента по умолчанию: в пустое поле или вместо подставленного ранее; выбор пользователя не трогается
  function setLineAccount(line: MovementGridLine, id: string): void {
    line.account = id
    v.clearLine(line, 'account_id')
    if (viewOnly.value || (line.counterparty !== '' && !line.counterpartyAuto)) return
    const def = defaultCounterpartyOf(id)
    line.counterparty = def
    line.counterpartyAuto = def !== ''
    v.clearLine(line, 'counterparty_id')
  }
  function setLineCounterparty(line: MovementGridLine, id: string): void {
    line.counterparty = id
    line.counterpartyAuto = false
    v.clearLine(line, 'counterparty_id')
  }
  // Ввод в одно из полей «Приход»/«Расход» очищает другое
  function setIncome(line: MovementGridLine, value: string): void {
    line.income = value
    if (value.trim() !== '') line.expense = ''
    v.clearLine(line, 'amount')
  }
  function setExpense(line: MovementGridLine, value: string): void {
    line.expense = value
    if (value.trim() !== '') line.income = ''
    v.clearLine(line, 'amount')
  }
  const setLineNote = (line: MovementGridLine, value: string): void => void (line.note = value)
  const addLine = (): void => void lines.value.push(emptyMovementLine(nextKey()))
  function removeLine(key: number): void {
    lines.value = lines.value.filter((l) => l.key !== key)
  }

  // Отправляемые значения: суммы со знаком в минимальных единицах валюты документа; пустые строки не отправляются
  function buildInput(): {input: AccountMovementInput; keys: number[]} {
    const sent = lines.value.filter((l) => !isEmptyLine(l))
    return {
      keys: sent.map((l) => l.key),
      input: {
        // нечитаемый текст до отправки не доходит: submit его блокирует
        date_time: dateTime.stamp.value ?? '0',
        note: note.value,
        account_id: account.value || '0',
        lines: sent.map((l) => ({account_id: l.account || '0', amount: amountOf(l), counterparty_id: l.counterparty || '0', note: l.note})),
      },
    }
  }

  // Сохраненный документ или undefined (нарушения показаны у полей либо показана ошибка); при нарушениях диалог остается открытым
  async function submit(): Promise<AccountMovement | undefined> {
    if (busy.value || viewOnly.value || !dateTime.valid.value) return undefined
    busy.value = true
    try {
      const {input, keys} = buildInput()
      const result = current.value
        ? await accountMovementService.updateAccountMovement({id: current.value.id, account_movement: input})
        : await accountMovementService.createAccountMovement(input)
      if (result.violations.length > 0) {
        v.sentKeys.value = keys
        v.setViolations(result.violations, MOVEMENT_FIELD_PARAM)
        return undefined
      }
      if (result.account_movement) load(result.account_movement)
      return result.account_movement
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  // Разноска/отмена разноски открытого документа; при успехе форма обновляется результатом
  async function runPosted(post: boolean): Promise<boolean> {
    const d = current.value
    if (busy.value || !d) return false
    busy.value = true
    try {
      const result = post ? await accountMovementService.postAccountMovement({id: d.id}) : await accountMovementService.unpostAccountMovement({id: d.id})
      if (result.violations.length > 0) {
        v.setViolations(result.violations, MOVEMENT_FIELD_PARAM)
        return false
      }
      if (result.account_movement) load(result.account_movement)
      return true
    } catch (err) {
      dialogs.showError(err)
      return false
    } finally {
      busy.value = false
    }
  }

  /** "Сохранить и разнести": сохранение как в submit, затем разноска; при нарушениях разноски документ остается сохраненным (current). */
  async function submitAndPost(): Promise<{id?: string; posted: boolean}> {
    if (busy.value) return {posted: false}
    const saved = await submit()
    if (!saved) return {posted: false}
    const ok = await runPosted(true)
    return {id: saved.id, posted: ok}
  }

  return {
    current, posted, viewOnly, busy, tr, dateTime: dateTime.text, dateTimeValid: dateTime.valid, dateTimeHint: dateTime.hint, note, account, lines,
    currency, currencyText, digits, totals, totalsMinor,
    accountChoices, lineAccountChoices, lineAccountWarning, counterpartyChoices: refs.counterpartyChoices, accountText: refs.accountText, counterpartyText: refs.counterpartyText,
    headerError, lineError, generalErrors: v.generalErrors, violations: v.violations, violationItems: v.items,
    setNote, setDateTime, setAccount, setLineAccount, setLineCounterparty, setIncome, setExpense, setLineNote, addLine, removeLine,
    loadAccounts: refs.loadAccounts, loadCounterparties: refs.loadCounterparties,
    buildInput, submit, submitAndPost, post: () => runPosted(true), unpost: () => runPosted(false),
  }
}
