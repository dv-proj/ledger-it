import {computed, ref} from 'vue'
import type {Currency} from '@/api/gen/common'
import type {PurchLine, PurchTable, PurchTableInput} from '@/api/gen/purch'
import {purchService} from '@/api/rpc'
import {minorText, refId} from '@/docform/fields'
import {useDocReferences} from '@/docform/refs'
import {useTrailingEmptyLine} from '@/docform/trailing'
import {useDocViolations} from '@/docform/violations'
import {useDialogs} from '@/dialogs/store'
import {parseDateTime, parseStamp, toStamp} from '@/format/datetime'
import {formatScaled, limitQtyInput, parseScaled, scaledDigits} from '@/format/scaled'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {itemInfoOfLine} from '@/items/itemOptions'
import {useShell} from '@/shell/store'

// Дата, которую backend гарантированно отвергнет: нераспознанный ввод не должен превращаться в "сейчас"
const INVALID_STAMP = '1'
// Знаков дроби суммы, пока счет не выбран
const DEFAULT_DIGITS = 2

// Поля шапки и строки, к которым привязываются нарушения backend (имена полей API)
export type PurchHeaderField = 'date_time' | 'counterparty_id' | 'location_id' | 'account_id' | 'amount_sum'
const HEADER_FIELDS: readonly PurchHeaderField[] = ['date_time', 'counterparty_id', 'location_id', 'account_id', 'amount_sum']
export type PurchLineField = 'item_id' | 'qty' | 'amount' | 'account_id'
const LINE_FIELDS: readonly PurchLineField[] = ['item_id', 'qty', 'amount', 'account_id']

// Строка сетки в редакторе: значения полей как их ввел пользователь
export interface PurchGridLine {
  key: number
  // id номенклатуры; '' - не выбрана
  item: string
  // количество в единицах измерения номенклатуры
  qty: string
  // сумма в целых единицах валюты счета строки
  amount: string
  // id счета строки (у товара - счет остатка, у услуги - счет расходов); '' - не выбран (backend подставит по умолчанию)
  account: string
  // Строка сразу списывается в расход при разноске (у услуги всегда false)
  expensed: boolean
  // признак изменен пользователем: подсказка по группе номенклатуры его не затирает
  expensedManual?: boolean
  amountManual?: boolean
}

export const emptyPurchLine = (key: number): PurchGridLine => ({key, item: '', qty: '', amount: '', account: '', expensed: false})
const isEmptyLine = (l: PurchGridLine): boolean => l.item === '' && l.qty.trim() === '' && l.amount.trim() === '' && l.account === '' && !l.expensed

/**
 * Состояние и отправка формы закупки (создание, если purch не задана, иначе изменение); без привязки к компоненту.
 * Правила проверки живут на backend: форма отправляет значения и показывает нарушения.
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
  const dateValue = ref('')
  const timeValue = ref('')
  const note = ref('')
  const counterparty = ref('')
  const location = ref('')
  // Счет оплаты шапки (кредит); '' - не задан (backend подставит счет контрагента)
  const account = ref('')
  const amountSumText = ref('')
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
  const lineCurrency = (line: {account: string}): Currency | undefined => currencyOfAccount(line.account)
  const amountDigitsOf = (line: {account: string}): number => {
    const c = lineCurrency(line)
    return c ? scaledDigits(c.denom) : DEFAULT_DIGITS
  }
  const qtyDigitsOf = (line: {item: string}): number => scaledDigits(itemInfoById(line.item)?.denom ?? 1)
  const unitCodeOf = (line: {item: string}): string => itemInfoById(line.item)?.unitCode ?? ''
  const isService = (line: {item: string}): boolean => itemInfoById(line.item)?.service === true
  const currencyMark = (c: Currency | undefined): string => (c ? c.symbol || c.id : '')
  const sumDigits = computed(() => (headerCurrency.value ? scaledDigits(headerCurrency.value.denom) : DEFAULT_DIGITS))
  // Валюты счета шапки и счета какой-либо строки различны: общая сумма вводится вручную (иначе вычисляется; окончательно решает backend)
  const sumEditable = computed(() => {
    const h = headerCurrency.value
    return !!h && lines.value.some((l) => {
      const c = lineCurrency(l)
      return !!c && c.id !== h.id
    })
  })
  // Сумма строк в минимальных единицах (BigInt, без чисел с плавающей точкой)
  const linesSumMinor = computed(() =>
    lines.value.reduce((sum, l) => sum + BigInt(parseScaled(l.amount, lineCurrency(l)?.denom ?? 1, separator())), 0n).toString())
  const sumDenom = computed(() => headerCurrency.value?.denom ?? lines.value.map(lineCurrency).find((c) => !!c)?.denom ?? 100)
  const computedSumText = computed(() => formatScaled(linesSumMinor.value, sumDenom.value, separator()))

  // --- заполнение формы из закупки ---
  const toGrid = (l: PurchLine): PurchGridLine => {
    refs.seedAccount(l.account, l.currency)
    const info = l.item ? {...itemInfoOfLine(l.item), service: l.item.type?.id === 'service'} : undefined
    refs.seedItem(info)
    return {
      key: nextKey(), item: info?.id ?? '', qty: info ? minorText(l.qty, info.denom, separator()) : '',
      amount: minorText(l.amount, l.currency?.denom, separator()), account: refId(l.account), expensed: l.expensed && !info?.service, expensedManual: true, amountManual: true,
    }
  }

  // Заполняет форму значениями закупки (или текущим моментом и одной пустой строкой для новой)
  function load(t: PurchTable | undefined): void {
    const moment = parseStamp(t?.date_time ?? '') ?? new Date()
    dateValue.value = shell.formatDate(moment)
    timeValue.value = shell.formatTime(moment)
    if (t) {
      current.value = t
      posted.value = t.posted
      note.value = t.note
      counterparty.value = refId(t.counterparty)
      refs.seedCounterparty(t.counterparty)
      location.value = refId(t.location)
      refs.seedLocation(t.location)
      refs.seedAccount(t.account, t.currency)
      account.value = refId(t.account)
      amountSumText.value = minorText(t.amount_sum, t.currency?.denom, separator())
    }
    const grid = (t?.lines ?? []).map(toGrid)
    lines.value = grid.length > 0 || posted.value ? grid : [emptyPurchLine(nextKey())]
    v.violations.value = []
    v.sentKeys.value = grid.map((g) => g.key)
  }
  load(purch)
  refs.loadAll()
  useTrailingEmptyLine(lines, {isEmpty: isEmptyLine, create: () => emptyPurchLine(nextKey()), enabled: () => !viewOnly.value})

  // --- правка полей ---
  const setNote = (value: string): void => void (note.value = value)
  const setDate = (value: string): void => {
    dateValue.value = value
    v.clearHeader('date_time')
  }
  const setTime = (value: string): void => {
    timeValue.value = value
    v.clearHeader('date_time')
  }
  const setLocation = (id: string): void => {
    location.value = id
    v.clearHeader('location_id')
  }
  const setAccount = (id: string): void => {
    account.value = id
    v.clearHeader('account_id')
  }
  const setAmountSum = (value: string): void => {
    amountSumText.value = value
    v.clearHeader('amount_sum')
  }
  const setLineAccount = (line: PurchGridLine, id: string): void => {
    line.account = id
    v.clearLine(line, 'account_id')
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

  // Выбор номенклатуры подставляет счет по умолчанию в пустой счет строки (у товара - счет остатка группы, у услуги - счет расходов)
  // и начальное значение признака "в расход" (если пользователь его не менял); у услуги признак всегда сброшен
  async function setItem(line: PurchGridLine, id: string): Promise<void> {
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
      if (line.account !== '' || !a.account || a.account.id === '0') return
      refs.seedAccount(a.account, a.currency)
      setLineAccount(line, a.account.id)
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
    line.amountManual = value.trim() !== ''
    v.clearLine(line, 'amount')
  }
  const addLine = (): void => void lines.value.push(emptyPurchLine(nextKey()))
  function removeLine(key: number): void {
    lines.value = lines.value.filter((l) => l.key !== key)
  }

  // Отправляемые значения: количество - в минимальных единицах единицы номенклатуры, суммы - валюты своего счета (BigInt)
  function buildInput(): {input: PurchTableInput; keys: number[]} {
    const moment = parseDateTime(dateValue.value, timeValue.value, shell.dateFormat.value, shell.timeFormat.value)
    const sent = lines.value.filter((l) => !isEmptyLine(l))
    return {
      keys: sent.map((l) => l.key),
      input: {
        date_time: moment ? toStamp(moment) : INVALID_STAMP,
        note: note.value,
        counterparty_id: counterparty.value || '0',
        location_id: location.value || '0',
        account_id: account.value || '0',
        amount_sum: sumEditable.value ? parseScaled(amountSumText.value, headerCurrency.value?.denom ?? 1, separator()) : linesSumMinor.value,
        lines: sent.map((l) => ({
          item_id: l.item || '0',
          qty: parseScaled(l.qty, itemInfoById(l.item)?.denom ?? 1, separator()),
          amount: parseScaled(l.amount, lineCurrency(l)?.denom ?? 1, separator()),
          account_id: l.account || '0',
          expensed: l.expensed && !isService(l),
        })),
      },
    }
  }

  // Сохраненная закупка или undefined (нарушения показаны у полей либо показана ошибка); при нарушениях диалог остается открытым
  async function submit(): Promise<PurchTable | undefined> {
    if (busy.value || viewOnly.value) return undefined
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
    current, posted, viewOnly, busy, tr, date: dateValue, time: timeValue, note, counterparty, location, account, amountSumText, lines,
    accountChoices: refs.accountChoices, counterpartyChoices: refs.counterpartyChoices, locationChoices: refs.locationChoices, itemChoiceList: refs.itemChoiceList,
    accountText: refs.accountText, counterpartyText: refs.counterpartyText, locationText: refs.locationText, itemText: refs.itemText,
    headerCurrency, sumDigits, sumEditable, computedSumText, linesSumMinor, lineCurrency, currencyMark, amountDigitsOf, qtyDigitsOf, unitCodeOf, isService,
    headerError, lineError, generalErrors: v.generalErrors, violations: v.violations,
    setNote, setDate, setTime, setLocation, setAccount, setAmountSum, setCounterparty, setItem, setQty, setAmount, setLineAccount, setExpensed, addLine, removeLine,
    loadCounterparties: refs.loadCounterparties, loadLocations: refs.loadLocations, loadItems: refs.loadItems, loadAccounts: refs.loadAccounts,
    buildInput, submit, submitAndPost, post: () => runPosted(true), unpost: () => runPosted(false),
  }
}

