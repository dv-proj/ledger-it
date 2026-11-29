import {computed, ref} from 'vue'
import type {AccountRef, Currency} from '@/api/gen/common'
import type {PurchLine, PurchTable, PurchTableInput} from '@/api/gen/purch'
import {purchService} from '@/api/rpc'
import {minorText, refId} from '@/docform/fields'
import {useDateTimeText} from '@/docform/dateTimeText'
import {useDocReferences} from '@/docform/refs'
import {useTrailingEmptyLine} from '@/docform/trailing'
import {useTwoSums} from '@/docform/twoSums'
import {counterpartyCode} from '@/counterparties/options'
import {useDocViolations} from '@/docform/violations'
import {useDialogs} from '@/dialogs/store'
import {formatScaled, limitQtyInput, parseScaled, scaledDigits} from '@/format/scaled'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {itemInfoOfLine} from '@/items/itemOptions'
import {useShell} from '@/shell/store'

// Знаков дроби суммы, пока счет не выбран
const DEFAULT_DIGITS = 2

// Поля шапки и строки, к которым привязываются нарушения backend (имена полей API)
export type PurchHeaderField = 'date_time' | 'counterparty_id' | 'location_id' | 'account_id' | 'location_amount'
const HEADER_FIELDS: readonly PurchHeaderField[] = ['date_time', 'counterparty_id', 'location_id', 'account_id', 'location_amount']
export type PurchLineField = 'item_id' | 'qty' | 'amount'
const LINE_FIELDS: readonly PurchLineField[] = ['item_id', 'qty', 'amount']

// Строка сетки в редакторе: значения полей как их ввел пользователь
export interface PurchGridLine {
  key: number
  // id номенклатуры; '' - не выбрана
  item: string
  // количество в единицах измерения номенклатуры
  qty: string
  // сумма в целых единицах валюты счета шапки
  amount: string
  // Строка сразу списывается в расход при разноске (у услуги всегда false)
  expensed: boolean
  // Счета строки, вычисленные backend (только чтение, из сохраненной закупки): счет строки и счет расходов; '' - не определены
  accountText: string
  expenseText: string
  // признак изменен пользователем: подсказка по группе номенклатуры его не затирает
  expensedManual?: boolean
}

export const emptyPurchLine = (key: number): PurchGridLine => ({key, item: '', qty: '', amount: '', expensed: false, accountText: '', expenseText: ''})
const isEmptyLine = (l: PurchGridLine): boolean => l.item === '' && l.qty.trim() === '' && l.amount.trim() === '' && !l.expensed

/**
 * Состояние и отправка формы закупки (создание, если purch не задана, иначе изменение); без привязки к компоненту.
 * Правила проверки живут на backend: форма отправляет значения и показывает нарушения. Суммы строк - в валюте счета шапки H;
 * сумма в валюте счета склада W (location_amount) - по общей логике двух сумм (docform/twoSums).
 */
export function usePurchForm(purch?: PurchTable) {
  const {language} = useI18n()
  const shell = useShell()
  const dialogs = useDialogs()
  const separator = (): string => shell.decimalSeparator.value
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)
  const refs = useDocReferences()
  const {currencyOfAccount, itemInfoById} = refs

  const current = ref<PurchTable | undefined>(purch)
  const posted = ref(purch?.posted ?? false)
  const viewOnly = computed(() => posted.value)
  const dateTime = useDateTimeText()
  const note = ref('')
  const counterparty = ref('')
  const location = ref('')
  // Счет оплаты шапки (кредит); '' - не задан (backend подставит счет контрагента)
  const account = ref('')
  const lines = ref<PurchGridLine[]>([])
  const busy = ref(false)
  let keyCounter = 0
  const nextKey = (): number => ++keyCounter
  let defaultsSeq = 0

  const v = useDocViolations({tr, headerFields: HEADER_FIELDS, lineFields: LINE_FIELDS, lineKeys: () => lines.value.map((l) => l.key)})
  const {headerError: headerErrorOf, lineError: lineErrorOf} = v
  const headerError = (field: PurchHeaderField): string => headerErrorOf(field)
  const lineError = (line: {key: number}, field: PurchLineField): string => lineErrorOf(line, field)

  // --- валюты и суммы ---
  const headerCurrency = computed(() => currencyOfAccount(account.value))
  const locationCurrency = computed(() => refs.currencyOfLocation(location.value))
  const amountDenom = (): number => headerCurrency.value?.denom ?? 100
  const amountDigits = computed(() => (headerCurrency.value ? scaledDigits(headerCurrency.value.denom) : DEFAULT_DIGITS))
  const qtyDigitsOf = (line: {item: string}): number => scaledDigits(itemInfoById(line.item)?.denom ?? 1)
  const unitCodeOf = (line: {item: string}): string => itemInfoById(line.item)?.unitCode ?? ''
  const isService = (line: {item: string}): boolean => itemInfoById(line.item)?.service === true
  const currencyMark = (c: Currency | undefined): string => (c ? c.symbol || c.id : '')
  // Сумма строк в минимальных единицах валюты шапки (BigInt, без чисел с плавающей точкой)
  const linesSumMinor = computed(() =>
    lines.value.reduce((sum, l) => sum + BigInt(parseScaled(l.amount, amountDenom(), separator())), 0n).toString())
  const linesSumText = computed(() => formatScaled(linesSumMinor.value, amountDenom(), separator(), true))
  const sums = useTwoSums({
    primary: () => headerCurrency.value, second: () => locationCurrency.value, linesSum: () => linesSumMinor.value, dateTime: () => dateTime.stamp.value,
    editable: () => !viewOnly.value, decimalSeparator: separator, onError: (err) => dialogs.showError(err),
  })

  // --- заполнение формы из закупки ---
  const accountRefText = (a: AccountRef | undefined): string => (a && a.id !== '0' ? `${counterpartyCode(a.full_code, shell.codeSeparator.value)} ${a.name}`.trim() : '')
  const toGrid = (l: PurchLine, currency: Currency | undefined): PurchGridLine => {
    const info = l.item ? {...itemInfoOfLine(l.item), service: l.item.type?.id === 'service'} : undefined
    refs.seedItem(info)
    return {
      key: nextKey(), item: info?.id ?? '', qty: info ? minorText(l.qty, info.denom, separator()) : '',
      amount: minorText(l.amount, currency?.denom, separator()), expensed: l.expensed && !info?.service, expensedManual: true,
      accountText: accountRefText(l.account), expenseText: accountRefText(l.expense_account),
    }
  }

  // Заполняет форму значениями закупки (или текущим моментом и одной пустой строкой для новой)
  function load(t: PurchTable | undefined): void {
    dateTime.set(t?.date_time)
    if (t) {
      current.value = t
      posted.value = t.posted
      note.value = t.note
      counterparty.value = refId(t.counterparty)
      refs.seedCounterparty(t.counterparty)
      location.value = refId(t.location)
      refs.seedLocation(t.location, t.location_account, t.location_currency)
      refs.seedAccount(t.account, t.currency)
      account.value = refId(t.account)
    }
    const grid = (t?.lines ?? []).map((l) => toGrid(l, t?.currency))
    lines.value = grid.length > 0 || posted.value ? grid : [emptyPurchLine(nextKey())]
    if (t) sums.load(t.location_amount, t.amount_sum, t.currency?.id ?? '', t.location_currency?.id ?? '')
    v.violations.value = []
    v.sentKeys.value = grid.map((g) => g.key)
  }
  load(purch)
  refs.loadAll()
  useTrailingEmptyLine(lines, {isEmpty: isEmptyLine, create: () => emptyPurchLine(nextKey()), enabled: () => !viewOnly.value})

  // --- правка полей ---
  const setNote = (value: string): void => void (note.value = value)
  const setDateTime = (value: string): void => {
    dateTime.text.value = value
    v.clearHeader('date_time')
  }
  const setLocation = (id: string): void => {
    location.value = id
    v.clearHeader('location_id')
    v.clearHeader('location_amount')
  }
  const setAccount = (id: string): void => {
    account.value = id
    v.clearHeader('account_id')
    v.clearHeader('location_amount')
  }
  const setLocationAmount = (value: string): void => {
    sums.set(value)
    v.clearHeader('location_amount')
  }

  // Смена контрагента подставляет счет расчетов по умолчанию в пустой счет шапки (по ответу API; ввод пользователя не затирается)
  async function setCounterparty(id: string): Promise<void> {
    counterparty.value = id
    v.clearHeader('counterparty_id')
    if (viewOnly.value || id === '') return
    const seq = ++defaultsSeq
    try {
      const res = await purchService.resolvePurchDefaults({counterparty_id: id, item_ids: []})
      if (seq !== defaultsSeq || counterparty.value !== id || account.value !== '') return
      const a = res.account
      if (a && a.id !== '0') {
        refs.seedAccount(a, res.currency)
        setAccount(a.id)
      }
    } catch (err) {
      dialogs.showError(err)
    }
  }

  // Выбор номенклатуры подставляет начальное значение признака "в расход" (если пользователь его не менял); у услуги признак всегда сброшен.
  // Счета строки, вычисленные для прежней номенклатуры, больше не показываются (их вычислит backend при сохранении)
  async function setItem(line: PurchGridLine, id: string): Promise<void> {
    if (line.item !== id) {
      line.accountText = ''
      line.expenseText = ''
    }
    line.item = id
    v.clearLine(line, 'item_id')
    line.qty = limitQtyInput(line.qty, qtyDigitsOf(line), separator())
    if (isService(line)) line.expensed = false
    if (viewOnly.value || id === '') return
    try {
      const res = await purchService.resolvePurchDefaults({counterparty_id: counterparty.value || '0', item_ids: [id]})
      const a = res.items.find((i) => i.item_id === id)
      if (line.item !== id || !a) return
      if (!line.expensedManual) line.expensed = a.expense_on_purchase && !isService(line)
    } catch (err) {
      dialogs.showError(err)
    }
  }
  function setExpensed(line: PurchGridLine, value: boolean): void {
    line.expensed = value && !isService(line)
    line.expensedManual = true
  }
  function setQty(line: PurchGridLine, value: string): void {
    line.qty = limitQtyInput(value, qtyDigitsOf(line), separator())
    v.clearLine(line, 'qty')
  }
  function setAmount(line: PurchGridLine, value: string): void {
    line.amount = value
    v.clearLine(line, 'amount')
  }
  const addLine = (): void => void lines.value.push(emptyPurchLine(nextKey()))
  function removeLine(key: number): void {
    lines.value = lines.value.filter((l) => l.key !== key)
  }

  // Счета строки для показа: счет строки, у товара "сразу в расход" - еще счет расходов
  const lineAccountText = (line: PurchGridLine): string =>
    line.expensed && line.expenseText !== '' && line.expenseText !== line.accountText ? [line.accountText, line.expenseText].filter(Boolean).join(' → ') : line.accountText

  // Отправляемые значения: количество - в минимальных единицах единицы номенклатуры, суммы - валюты счета шапки, вторая сумма - валюты склада (BigInt)
  function buildInput(): {input: PurchTableInput; keys: number[]} {
    const sent = lines.value.filter((l) => !isEmptyLine(l))
    return {
      keys: sent.map((l) => l.key),
      input: {
        // нечитаемый текст до отправки не доходит: submit его блокирует
        date_time: dateTime.stamp.value ?? '0',
        note: note.value,
        counterparty_id: counterparty.value || '0',
        location_id: location.value || '0',
        account_id: account.value || '0',
        location_amount: sums.minor(),
        lines: sent.map((l) => ({
          item_id: l.item || '0',
          qty: parseScaled(l.qty, itemInfoById(l.item)?.denom ?? 1, separator()),
          amount: parseScaled(l.amount, amountDenom(), separator()),
          expensed: l.expensed && !isService(l),
        })),
      },
    }
  }

  // Сохраненная закупка или undefined (нарушения показаны у полей либо показана ошибка); при нарушениях диалог остается открытым
  async function submit(): Promise<PurchTable | undefined> {
    if (busy.value || viewOnly.value || !dateTime.valid.value) return undefined
    busy.value = true
    try {
      const {input, keys} = buildInput()
      const result = current.value ? await purchService.updatePurchTable({id: current.value.id, purch_table: input}) : await purchService.createPurchTable(input)
      if (result.violations.length > 0) {
        v.sentKeys.value = keys
        v.setViolations(result.violations, 'purch_field')
        return undefined
      }
      if (result.purch_table) load(result.purch_table)
      return result.purch_table
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  // Разноска/отмена разноски открытой закупки; при успехе форма обновляется результатом
  async function runPosted(post: boolean): Promise<boolean> {
    const t = current.value
    if (busy.value || !t) return false
    busy.value = true
    try {
      const result = post ? await purchService.postPurchTable({id: t.id}) : await purchService.unpostPurchTable({id: t.id})
      if (result.violations.length > 0) {
        v.setViolations(result.violations, 'purch_field')
        return false
      }
      if (result.purch_table) load(result.purch_table)
      return true
    } catch (err) {
      dialogs.showError(err)
      return false
    } finally {
      busy.value = false
    }
  }

  /**
   * "Сохранить и разнести": сохранение как в submit, затем PostPurchTable. id - сохраненная закупка (если сохранение удалось),
   * posted - разноска прошла. При нарушениях разноски закупка остается сохраненной (current), нарушения привязаны к полям.
   */
  async function submitAndPost(): Promise<{id?: string; posted: boolean}> {
    if (busy.value) return {posted: false}
    const saved = await submit()
    if (!saved) return {posted: false}
    const ok = await runPosted(true)
    return {id: saved.id, posted: ok}
  }

  return {
    current, posted, viewOnly, busy, tr, dateTime: dateTime.text, dateTimeValid: dateTime.valid, dateTimeHint: dateTime.hint, note, counterparty, location, account, lines,
    accountChoices: refs.accountChoices, counterpartyChoices: refs.counterpartyChoices, locationChoices: refs.locationChoices, itemChoiceList: refs.itemChoiceList,
    accountText: refs.accountText, counterpartyText: refs.counterpartyText, locationText: refs.locationText, itemText: refs.itemText,
    locationAccountText: computed(() => refs.locationAccountText(location.value)), lineAccountText,
    headerCurrency, locationCurrency, linesSumMinor, linesSumText, sums, currencyMark, amountDigits, qtyDigitsOf, unitCodeOf, isService,
    headerError, lineError, generalErrors: v.generalErrors, violations: v.violations, violationItems: v.items,
    setNote, setDateTime, setLocation, setAccount, setLocationAmount, setCounterparty, setItem, setQty, setAmount, setExpensed, addLine, removeLine,
    loadCounterparties: refs.loadCounterparties, loadLocations: refs.loadLocations, loadItems: refs.loadItems, loadAccounts: refs.loadAccounts,
    buildInput, submit, submitAndPost, post: () => runPosted(true), unpost: () => runPosted(false),
  }
}

