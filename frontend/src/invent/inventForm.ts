import {computed, ref} from 'vue'
import type {Currency, Violation} from '@/api/gen/common'
import type {InventJournal, InventJournalInput, InventLine, InventOperation} from '@/api/gen/invent'
import {databaseService, inventService} from '@/api/rpc'
import {reloadOnRevision} from '@/catalog/revisions'
import {useDialogs} from '@/dialogs/store'
import {useDateTimeText} from '@/docform/dateTimeText'
import {minorText, refId} from '@/docform/fields'
import {useDocReferences} from '@/docform/refs'
import {useTrailingEmptyLine} from '@/docform/trailing'
import {useTwoSums} from '@/docform/twoSums'
import {useDocViolations} from '@/docform/violations'
import {currencyOption} from '@/format/refs'
import {formatScaled, limitQtyInput, parseScaled, scaledDigits} from '@/format/scaled'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {itemInfoOfLine} from '@/items/itemOptions'
import {useShell} from '@/shell/store'

// Операции складских журналов: поступление (по умолчанию), списание, перемещение и корректировка остатков
export const DEFAULT_OPERATION = 'income'
export const WRITEOFF_OPERATION = 'writeoff'
export const TRANSFER_OPERATION = 'transfer'
export const CORRECTION_OPERATION = 'correction'
// Знаков дроби суммы, пока валюта журнала не известна
const DEFAULT_DIGITS = 2

// Поля шапки формы, к которым привязываются нарушения backend: location_id - склад операции (у перемещения - источник), to_location_id -
// склад-получатель перемещения, pair_account_id - парный счет (у корректировки - парный счет недостач), surplus_account_id - парный счет
// излишков корректировки, currency_id - валюта журнала (вводится у поступления), amount_sum - сумма во второй валюте; unused_* - поля,
// не используемые операцией (в форме их нет, нарушение показывается общим)
export type InventHeaderField = 'date_time' | 'operation_id' | 'counterparty_id' | 'location_id' | 'to_location_id' | 'pair_account_id' | 'surplus_account_id' | 'currency_id' | 'amount_sum'
const HEADER_FIELDS: readonly InventHeaderField[] = ['date_time', 'operation_id', 'counterparty_id', 'location_id', 'to_location_id', 'pair_account_id', 'surplus_account_id', 'currency_id', 'amount_sum']
export type InventLineField = 'item_id' | 'qty' | 'amount'
const LINE_FIELDS: readonly InventLineField[] = ['item_id', 'qty', 'amount']

// Строка сетки в редакторе: значения полей как их ввел пользователь; счет строки - счет склада (в форме не вводится)
export interface InventGridLine {
  key: number
  // id номенклатуры; '' - не выбрана
  item: string
  // количество в единицах измерения номенклатуры
  qty: string
  // сумма в целых единицах валюты журнала
  amount: string
  // Сумма введена пользователем (или взята из сохраненного журнала): автоподбор суммы ее не затирает
  amountManual?: boolean
}

export const emptyInventLine = (key: number): InventGridLine => ({key, item: '', qty: '', amount: ''})
const isEmptyLine = (l: InventGridLine): boolean => l.item === '' && l.qty.trim() === '' && l.amount.trim() === ''

// Операция со складом в from_location_id (списание, перемещение, корректировка); у поступления склад - to_location_id
const isOut = (operation: string): boolean => operation === WRITEOFF_OPERATION || operation === TRANSFER_OPERATION || operation === CORRECTION_OPERATION
const isTransfer = (operation: string): boolean => operation === TRANSFER_OPERATION
const isCorrection = (operation: string): boolean => operation === CORRECTION_OPERATION
const isIncome = (operation: string): boolean => !isOut(operation)

/** Имя поля журнала в API (from_/to_) -> поле формы по операции; прочие поля (lines[i].*, amount_sum и др.) остаются как есть. */
export function formFieldOf(field: string, operation: string): string {
  switch (field) {
    // у корректировки склад один: error.invent_location_mismatch показывается у него
    case 'to_location_id': return isTransfer(operation) ? 'to_location_id' : isCorrection(operation) ? 'location_id' : isOut(operation) ? 'unused_location_id' : 'location_id'
    case 'from_location_id': return isOut(operation) ? 'location_id' : 'unused_location_id'
    case 'from_account_id': return isIncome(operation) ? 'pair_account_id' : isCorrection(operation) ? 'surplus_account_id' : 'unused_account_id'
    case 'to_account_id': return operation === WRITEOFF_OPERATION || isCorrection(operation) ? 'pair_account_id' : 'unused_account_id'
    default: return field
  }
}

/**
 * Нарушения проведения строк операции главной книги несут в params["invent_field"] поле журнала, которое нужно исправить
 * (counterparty_id, from_account_id / to_account_id): такое нарушение привязывается к этому полю формы. Имена полей API (from_/to_)
 * переводятся в поля формы по операции.
 */
export function mapInventViolations(violations: readonly Violation[], operation: string = DEFAULT_OPERATION): Violation[] {
  return violations.map((v) => ({...v, field: formFieldOf(v.params.invent_field || v.field, operation)}))
}

// Состояние и отправка формы складского журнала (создание, если journal не задан, иначе изменение); без привязки к компоненту.
// operation - тип создаваемого журнала (у существующего берется из него): общая часть всех операций.
// Суммы строк - в валюте журнала H (у поступления выбирается, иначе - валюта склада-источника); сумма во второй валюте X - docform/twoSums
export function useInventForm(journal?: InventJournal, operation: string = DEFAULT_OPERATION) {
  const {language} = useI18n()
  const shell = useShell()
  const dialogs = useDialogs()
  const separator = (): string => shell.decimalSeparator.value
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)
  const refs = useDocReferences()
  const {currencyOfAccount, itemInfoById} = refs

  const operations = ref<InventOperation[]>([])
  const currencies = ref<Currency[]>([])
  const seededCurrencies = ref<Currency[]>([])

  const current = ref<InventJournal | undefined>(journal)
  const posted = ref(journal?.posted ?? false)
  const viewOnly = computed(() => posted.value)
  const dateTime = useDateTimeText()
  const note = ref('')
  const operationId = ref(journal?.operation?.id || operation)
  const counterparty = ref('')
  // Склад операции (у поступления - to_location_id, у остальных - from_location_id)
  const location = ref('')
  // Склад-получатель (только у перемещения - to_location_id)
  const toLocation = ref('')
  // Парный счет: у поступления from_account_id, у списания to_account_id, у корректировки - счет недостач (to_account_id)
  const pairAccount = ref('')
  // Парный счет излишков корректировки (from_account_id)
  const surplusAccount = ref('')
  // Валюта журнала поступления (у остальных операций - валюта склада); '' - не выбрана
  const currencyId = ref(journal ? '' : shell.defaultCurrencyId.value)
  const lines = ref<InventGridLine[]>([])
  const busy = ref(false)
  let keyCounter = 0
  const nextKey = (): number => ++keyCounter
  let defaultsSeq = 0

  const v = useDocViolations({tr, headerFields: HEADER_FIELDS, lineFields: LINE_FIELDS, lineKeys: () => lines.value.map((l) => l.key)})
  const headerError = (field: InventHeaderField): string => v.headerError(field)
  const lineError = (line: {key: number}, field: InventLineField): string => v.lineError(line, field)
  const clearHeader = (field: InventHeaderField): void => v.clearHeader(field)

  // --- варианты выбора ---
  const allCurrencies = computed(() => [...currencies.value, ...seededCurrencies.value.filter((s) => !currencies.value.some((c) => c.id === s.id))])
  const currencyById = (id: string): Currency | undefined => (id === '' ? undefined : allCurrencies.value.find((c) => c.id === id))
  const currencyChoices = computed(() => allCurrencies.value.map(currencyOption))
  const operationChoices = computed(() => {
    const list = operations.value.map((o) => ({id: o.id, label: o.label}))
    return list.some((o) => o.id === operationId.value) ? list : [...list, {id: operationId.value, label: tr(`invent_operation.${operationId.value}`)}]
  })
  const operationText = computed(() => operationChoices.value.find((o) => o.id === operationId.value)?.label ?? '')

  // --- валюты и суммы ---
  // Валюта склада операции W и склада-получателя
  const locationCurrency = computed(() => refs.currencyOfLocation(location.value))
  const toLocationCurrency = computed(() => refs.currencyOfLocation(toLocation.value))
  // Валюта журнала H: у поступления выбранная, иначе валюта склада-источника
  const journalCurrency = computed(() => (isIncome(operationId.value) ? currencyById(currencyId.value) : locationCurrency.value))
  // Валюта парных проводок P: у корректировки - заданного парного счета излишков, иначе недостач
  const pairCurrency = computed(() =>
    isCorrection(operationId.value) ? (currencyOfAccount(surplusAccount.value) ?? currencyOfAccount(pairAccount.value)) : currencyOfAccount(pairAccount.value))
  // Вторая валюта X: поступление - та из {W, P}, что отличается от H; списание и корректировка - P; перемещение - валюта получателя
  const secondCurrency = computed(() => {
    const op = operationId.value
    if (isTransfer(op)) return toLocationCurrency.value
    if (isOut(op)) return pairCurrency.value
    const h = journalCurrency.value
    return [locationCurrency.value, pairCurrency.value].find((c) => !!c && c.id !== h?.id) ?? h
  })
  const amountDenom = (): number => journalCurrency.value?.denom ?? 100
  const amountDigits = computed(() => (journalCurrency.value ? scaledDigits(journalCurrency.value.denom) : DEFAULT_DIGITS))
  const qtyDigitsOf = (line: {item: string}): number => scaledDigits(itemInfoById(line.item)?.denom ?? 1)
  const unitCodeOf = (line: {item: string}): string => itemInfoById(line.item)?.unitCode ?? ''
  const currencyMark = (c: Currency | undefined): string => (c ? c.symbol || c.id : '')
  const currencyText = (c: Currency | undefined): string => (c ? [c.id, c.name].filter(Boolean).join(' ') : '')
  // Сумма строк в минимальных единицах валюты журнала (BigInt, без чисел с плавающей точкой)
  const linesSumMinor = computed(() =>
    lines.value.reduce((sum, l) => sum + BigInt(parseScaled(l.amount, amountDenom(), separator())), 0n).toString())
  const linesSumText = computed(() => formatScaled(linesSumMinor.value, amountDenom(), separator(), true))
  const sums = useTwoSums({
    primary: () => journalCurrency.value, second: () => secondCurrency.value, linesSum: () => linesSumMinor.value, dateTime: () => dateTime.stamp.value,
    editable: () => !viewOnly.value, decimalSeparator: separator, onError: (err) => dialogs.showError(err),
  })

  // Корректировка: валюты парных счетов излишков и недостач различны - нарушение при сохранении, до него только предупреждение
  const pairCurrencyMismatch = computed(() => {
    if (!isCorrection(operationId.value)) return false
    const a = currencyOfAccount(surplusAccount.value)
    const b = currencyOfAccount(pairAccount.value)
    return !!a && !!b && a.id !== b.id
  })
  // Перемещение в тот же склад бессмысленно (не запрещено, только предупреждение)
  const sameEndpoints = computed(() => isTransfer(operationId.value) && location.value !== '' && location.value === toLocation.value)
  // Подсказка у склада: его счет (счет остатка строк)
  const locationHint = (id: string): string | undefined => {
    const text = refs.locationAccountText(id)
    return text ? tr('doc.location_account', {account: text}) : undefined
  }

  // --- загрузка справочников ---
  async function guarded(task: () => Promise<void>): Promise<void> {
    try {
      await task()
    } catch (err) {
      dialogs.showError(err)
    }
  }
  const loadOperations = (): Promise<void> => guarded(async () => void (operations.value = (await inventService.listInventOperations({})).operations))
  const loadCurrencies = reloadOnRevision('currencies', (): Promise<void> => guarded(async () => void (currencies.value = (await databaseService.listDatabaseCurrencies({})).currencies)))

  // --- заполнение формы из журнала ---
  const toGrid = (l: InventLine, currency: Currency | undefined): InventGridLine => {
    const info = l.item ? itemInfoOfLine(l.item) : undefined
    refs.seedItem(info)
    return {key: nextKey(), item: info?.id ?? '', qty: info ? minorText(l.qty, info.denom, separator()) : '', amount: minorText(l.amount, currency?.denom, separator()), amountManual: true}
  }

  // Заполняет форму значениями журнала (или текущим моментом и одной пустой строкой для нового)
  function load(j: InventJournal | undefined): void {
    dateTime.set(j?.date_time)
    if (j) {
      current.value = j
      posted.value = j.posted
      note.value = j.note
      operationId.value = j.operation?.id || operationId.value
      const op = operationId.value
      counterparty.value = refId(j.counterparty)
      refs.seedCounterparty(j.counterparty)
      // Склады со счетами и валютами - из журнала (до загрузки справочника складов)
      const out = isOut(op)
      const where = out ? j.from_location : j.to_location
      location.value = refId(where)
      refs.seedLocation(where, out ? j.from_location_account : j.to_location_account,
        out ? j.from_location_currency : j.to_location_currency)
      if (isTransfer(op)) {
        toLocation.value = refId(j.to_location)
        refs.seedLocation(j.to_location, j.to_location_account, j.to_location_currency)
      }
      if (isCorrection(op)) {
        refs.seedAccount(j.from_account, j.from_currency)
        surplusAccount.value = refId(j.from_account)
      }
      const pair = isIncome(op) ? j.from_account : j.to_account
      refs.seedAccount(pair, isIncome(op) ? j.from_currency : j.to_currency)
      pairAccount.value = isTransfer(op) ? '' : refId(pair)
      if (j.currency && !seededCurrencies.value.some((c) => c.id === j.currency!.id)) seededCurrencies.value = [...seededCurrencies.value, j.currency]
      currencyId.value = j.currency?.id ?? ''
    }
    const grid = (j?.lines ?? []).map((l) => toGrid(l, j?.currency))
    lines.value = grid.length > 0 || posted.value ? grid : [emptyInventLine(nextKey())]
    if (j) sums.load(j.amount_sum, j.lines_sum, j.currency?.id ?? '', (j.amount_currency ?? j.currency)?.id ?? '')
    v.violations.value = []
    v.sentKeys.value = grid.map((g) => g.key)
  }
  load(journal)
  useTrailingEmptyLine(lines, {isEmpty: isEmptyLine, create: () => emptyInventLine(nextKey()), enabled: () => !viewOnly.value})
  refs.loadAll()
  void loadOperations()
  if (isIncome(operationId.value)) void loadCurrencies()

  // --- правка полей ---
  const setNote = (value: string): void => void (note.value = value)
  const setDateTime = (value: string): void => {
    dateTime.text.value = value
    clearHeader('date_time')
  }
  const setOperation = (value: string): void => {
    operationId.value = value
    clearHeader('operation_id')
  }
  // Выбор склада поступления подставляет его валюту в валюту журнала (пользователь может ее сменить)
  const setLocation = (id: string): void => {
    location.value = id
    clearHeader('location_id')
    clearHeader('amount_sum')
    const c = refs.currencyOfLocation(id)
    if (isIncome(operationId.value) && c) setCurrency(c.id)
  }
  const setToLocation = (id: string): void => {
    toLocation.value = id
    clearHeader('to_location_id')
    clearHeader('amount_sum')
  }
  const setPairAccount = (id: string): void => {
    pairAccount.value = id
    clearHeader('pair_account_id')
    clearHeader('amount_sum')
  }
  const setSurplusAccount = (id: string): void => {
    surplusAccount.value = id
    clearHeader('surplus_account_id')
    clearHeader('amount_sum')
  }
  function setCurrency(id: string): void {
    currencyId.value = id
    clearHeader('currency_id')
    clearHeader('amount_sum')
  }
  const setAmountSum = (value: string): void => {
    sums.set(value)
    clearHeader('amount_sum')
  }

  // Смена контрагента подставляет его парный счет (подобранный по валюте журнала и склада) в пустой парный счет; ввод пользователя не затирается
  async function setCounterparty(id: string): Promise<void> {
    counterparty.value = id
    clearHeader('counterparty_id')
    // у корректировки и перемещения парного счета по умолчанию нет
    if (viewOnly.value || id === '' || isCorrection(operationId.value) || isTransfer(operationId.value)) return
    const seq = ++defaultsSeq
    try {
      const res = await inventService.resolveInventDefaults({
        counterparty_id: id, operation_id: operationId.value, location_id: location.value || '0', currency_id: isIncome(operationId.value) ? currencyId.value : '',
      })
      if (seq !== defaultsSeq || counterparty.value !== id || pairAccount.value !== '') return
      const a = res.pair_account
      if (a && a.id !== '0') {
        refs.seedAccount(a, res.pair_currency)
        setPairAccount(a.id)
      }
    } catch (err) {
      dialogs.showError(err)
    }
  }

  function setItem(line: InventGridLine, id: string): void {
    line.item = id
    v.clearLine(line, 'item_id')
    line.qty = limitQtyInput(line.qty, qtyDigitsOf(line), separator())
  }
  function setQty(line: InventGridLine, value: string): void {
    line.qty = limitQtyInput(value, qtyDigitsOf(line), separator())
    v.clearLine(line, 'qty')
  }
  function setAmount(line: InventGridLine, value: string): void {
    line.amount = value
    // пустая сумма снова отдается автоподбору
    line.amountManual = value.trim() !== ''
    v.clearLine(line, 'amount')
  }
  const addLine = (): void => void lines.value.push(emptyInventLine(nextKey()))
  function removeLine(key: number): void {
    lines.value = lines.value.filter((l) => l.key !== key)
  }

  // Отправляемые значения: количество - в минимальных единицах единицы номенклатуры, суммы строк - валюты журнала, вторая сумма - ее валюты (BigInt)
  function buildInput(): {input: InventJournalInput; keys: number[]} {
    const sent = lines.value.filter((l) => !isEmptyLine(l))
    const op = operationId.value
    const where = location.value || '0'
    const pair = pairAccount.value || '0'
    return {
      keys: sent.map((l) => l.key),
      input: {
        // нечитаемый текст до отправки не доходит: submit его блокирует
        date_time: dateTime.stamp.value ?? '0',
        note: note.value,
        operation_id: op,
        counterparty_id: isTransfer(op) ? '0' : counterparty.value || '0',
        from_location_id: isOut(op) ? where : '0',
        to_location_id: isTransfer(op) ? toLocation.value || '0' : isOut(op) ? '0' : where,
        from_account_id: isIncome(op) ? pair : isCorrection(op) ? surplusAccount.value || '0' : '0',
        to_account_id: op === WRITEOFF_OPERATION || isCorrection(op) ? pair : '0',
        currency_id: isIncome(op) ? currencyId.value : '',
        amount_sum: sums.minor(),
        lines: sent.map((l) => ({
          item_id: l.item || '0',
          qty: parseScaled(l.qty, itemInfoById(l.item)?.denom ?? 1, separator()),
          amount: parseScaled(l.amount, amountDenom(), separator()),
        })),
      },
    }
  }

  const setViolations = (list: readonly Violation[]): void => void (v.violations.value = mapInventViolations(list, operationId.value))

  // Сохраненный журнал или undefined (нарушения показаны у полей либо показана ошибка); при нарушениях диалог остается открытым
  async function submit(): Promise<InventJournal | undefined> {
    if (busy.value || viewOnly.value || !dateTime.valid.value) return undefined
    busy.value = true
    try {
      const {input, keys} = buildInput()
      const result = current.value ? await inventService.updateInventJournal({id: current.value.id, journal: input}) : await inventService.createInventJournal(input)
      if (result.violations.length > 0) {
        v.sentKeys.value = keys
        setViolations(result.violations)
        return undefined
      }
      if (result.journal) load(result.journal)
      return result.journal
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  // Разноска/отмена разноски открытого журнала; при успехе форма обновляется результатом
  async function setPosted(post: boolean): Promise<boolean> {
    const j = current.value
    if (busy.value || !j) return false
    busy.value = true
    try {
      const result = post ? await inventService.postInventJournal({id: j.id}) : await inventService.unpostInventJournal({id: j.id})
      if (result.violations.length > 0) {
        setViolations(result.violations)
        return false
      }
      if (result.journal) load(result.journal)
      return true
    } catch (err) {
      dialogs.showError(err)
      return false
    } finally {
      busy.value = false
    }
  }

  /**
   * "Сохранить и разнести": сохранение как в submit, затем PostInventJournal. id - сохраненный журнал (если сохранение удалось),
   * posted - разноска прошла. При нарушениях разноски журнал остается сохраненным (current), нарушения привязаны к полям.
   */
  async function submitAndPost(): Promise<{id?: string; posted: boolean}> {
    if (busy.value) return {posted: false}
    const saved = await submit()
    if (!saved) return {posted: false}
    const ok = await setPosted(true)
    return {id: saved.id, posted: ok}
  }

  return {
    current, posted, viewOnly, busy, tr, dateTime: dateTime.text, dateTimeValid: dateTime.valid, dateTimeHint: dateTime.hint, note, operationId, counterparty, location, toLocation,
    pairAccount, surplusAccount, currencyId, lines,
    accountChoices: refs.accountChoices, counterpartyChoices: refs.counterpartyChoices, locationChoices: refs.locationChoices, itemChoiceList: refs.itemChoiceList,
    currencyChoices, operationChoices, operationText,
    accountText: refs.accountText, counterpartyText: refs.counterpartyText, locationText: refs.locationText, itemText: refs.itemText, locationHint,
    sameEndpoints, pairCurrencyMismatch, journalCurrency, secondCurrency, pairCurrency, locationCurrency, currencyMark, currencyText,
    amountDigits, qtyDigitsOf, unitCodeOf, linesSumMinor, linesSumText, sums,
    headerError, lineError, generalErrors: v.generalErrors, violations: v.violations, violationItems: v.items,
    setNote, setDateTime, setOperation, setLocation, setToLocation, setPairAccount, setSurplusAccount, setCurrency, setAmountSum, setCounterparty,
    setItem, setQty, setAmount, addLine, removeLine,
    loadCounterparties: refs.loadCounterparties, loadLocations: refs.loadLocations, loadItems: refs.loadItems, loadAccounts: refs.loadAccounts, loadCurrencies,
    itemInfos: refs.itemInfos, itemInfoById, separator, codeSeparator: (): string => shell.codeSeparator.value, nextKey,
    buildInput, submit, submitAndPost, post: () => setPosted(true), unpost: () => setPosted(false),
  }
}
