import {computed, ref} from 'vue'
import type {Account} from '@/api/gen/account'
import type {Currency, Violation} from '@/api/gen/common'
import type {Counterparty} from '@/api/gen/counterparty'
import type {InventJournal, InventJournalInput, InventLine, InventOperation} from '@/api/gen/invent'
import type {Location} from '@/api/gen/location'
import {accountFieldOptions} from '@/accounts/accountField'
import {accountService, counterpartyService, inventService, itemService, locationService} from '@/api/rpc'
import {reloadOnRevision} from '@/catalog/revisions'
import {accountOptions} from '@/batches/accounts'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {counterpartyCode, counterpartyOptions} from '@/counterparties/options'
import {useDialogs} from '@/dialogs/store'
import {useDateTimeText} from '@/docform/dateTimeText'
import {useTrailingEmptyLine} from '@/docform/trailing'
import {minorText, refId} from '@/docform/fields'
import {locateViolations} from '@/docform/violationReport'
import {formatScaled, limitQtyInput, parseScaled, scaledDigits} from '@/format/scaled'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {type ItemInfo, itemChoices, itemInfoOf, itemInfoOfLine} from '@/items/itemOptions'
import {useShell} from '@/shell/store'

// Операции складских журналов: поступление (по умолчанию), списание, перемещение и корректировка остатков
export const DEFAULT_OPERATION = 'income'
export const WRITEOFF_OPERATION = 'writeoff'
export const TRANSFER_OPERATION = 'transfer'
export const CORRECTION_OPERATION = 'correction'
// Знаков дроби суммы, пока счет не выбран
const DEFAULT_DIGITS = 2

// Поля шапки формы, к которым привязываются нарушения backend: location_id - место хранения операции, pair_account_id - парный счет,
// stock_account_id - N/O счет остатка (для всех строк); to_location_id - место хранения получателя (только у перемещения; у него location_id -
// источник, stock_account_id - счет источника, pair_account_id - счет получателя); у корректировки location_id - единственный склад,
// stock_account_id - парный счет излишков (from_account_id), pair_account_id - парный счет недостач (to_account_id); unused_location_id - неиспользуемое операцией место хранения (поля в форме нет)
export type InventHeaderField = 'date_time' | 'operation_id' | 'counterparty_id' | 'location_id' | 'to_location_id' | 'pair_account_id' | 'stock_account_id' | 'amount_sum'
const HEADER_FIELDS: readonly string[] = ['date_time', 'operation_id', 'counterparty_id', 'location_id', 'to_location_id', 'pair_account_id', 'stock_account_id', 'amount_sum']
export type InventLineField = 'item_id' | 'qty' | 'amount' | 'account_id'

// Строка сетки в редакторе: значения полей как их ввел пользователь
export interface InventGridLine {
  key: number
  // id номенклатуры; '' - не выбрана
  item: string
  // количество в единицах измерения номенклатуры
  qty: string
  // сумма в целых единицах валюты счета строки
  amount: string
  // id счета строки; '' - не выбран
  account: string
  // Сумма введена пользователем (или взята из сохраненного журнала): автоподбор суммы ее не затирает
  amountManual?: boolean
}

export const emptyInventLine = (key: number): InventGridLine => ({key, item: '', qty: '', amount: '', account: ''})
const isEmptyLine = (l: InventGridLine): boolean => l.item === '' && l.qty.trim() === '' && l.amount.trim() === '' && l.account === ''

// Операция с местом хранения в from_location_id (списание, перемещение, корректировка): N/O счет (у перемещения - счет источника, у корректировки -
// парный счет излишков) - from_account_id, парный счет (у перемещения - счет получателя, у корректировки - парный счет недостач) - to_account_id;
// у поступления наоборот
const isWriteoff = (operation: string): boolean => operation === WRITEOFF_OPERATION || operation === TRANSFER_OPERATION || operation === CORRECTION_OPERATION
const isTransfer = (operation: string): boolean => operation === TRANSFER_OPERATION
const isCorrection = (operation: string): boolean => operation === CORRECTION_OPERATION

/** Имя поля журнала в API (from_/to_) -> поле формы по операции; прочие поля (lines[i].*, amount_sum и др.) остаются как есть. */
export function formFieldOf(field: string, operation: string): string {
  const out = isWriteoff(operation)
  switch (field) {
    // у корректировки склад один: error.invent_location_mismatch показывается у него
    case 'to_location_id': return isTransfer(operation) ? 'to_location_id' : isCorrection(operation) ? 'location_id' : out ? 'unused_location_id' : 'location_id'
    case 'from_location_id': return out ? 'location_id' : 'unused_location_id'
    case 'from_account_id': return out ? 'stock_account_id' : 'pair_account_id'
    case 'to_account_id': return out ? 'pair_account_id' : 'stock_account_id'
    default: return field
  }
}

/**
 * Нарушения проведения строк операции главной книги несут в params["invent_field"] поле журнала, которое нужно исправить
 * (counterparty_id, from_account_id / to_account_id, lines[i].account_id): такое нарушение привязывается к этому полю формы.
 * Имена полей API (from_/to_) переводятся в поля формы по операции.
 */
export function mapInventViolations(violations: readonly Violation[], operation: string = DEFAULT_OPERATION): Violation[] {
  return violations.map((v) => ({...v, field: formFieldOf(v.params.invent_field || v.field, operation)}))
}

const LINE_FIELD = /^lines\[(\d+)]\.(item_id|qty|amount|account_id)$/


// Состояние и отправка формы складского журнала (создание, если journal не задан, иначе изменение); без привязки к компоненту.
// operation - тип создаваемого журнала (у существующего берется из него): общая часть для поступления и списания
export function useInventForm(journal?: InventJournal, operation: string = DEFAULT_OPERATION) {
  const {language} = useI18n()
  const shell = useShell()
  const dialogs = useDialogs()
  const separator = (): string => shell.decimalSeparator.value
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)

  // Справочники для выбора: загружаются при открытии редактора. Записи, уже стоящие в журнале, добавляются сразу: подпись видна и до окончания загрузки
  const accounts = ref<Account[]>([])
  const counterparties = ref<Counterparty[]>([])
  const locations = ref<Location[]>([])
  const items = ref<ItemInfo[]>([])
  const operations = ref<InventOperation[]>([])
  const seededAccounts = ref<PickerOption[]>([])
  const seededCurrencies = ref(new Map<string, Currency>())
  const seededCounterparties = ref<PickerOption[]>([])
  const seededLocations = ref<PickerOption[]>([])
  const seededItems = ref<ItemInfo[]>([])

  const current = ref<InventJournal | undefined>(journal)
  const posted = ref(journal?.posted ?? false)
  const viewOnly = computed(() => posted.value)
  const dateTime = useDateTimeText()
  const note = ref('')
  const operationId = ref(journal?.operation?.id || operation)
  const counterparty = ref('')
  // Место хранения операции (у поступления - to_location_id, у списания - from_location_id)
  const location = ref('')
  // Место хранения получателя (только у перемещения - to_location_id)
  const toLocation = ref('')
  // Парный счет (у поступления - from_account_id, у списания - to_account_id)
  const pairAccount = ref('')
  // N/O: счет остатка для всех строк (у поступления - to_account_id, у списания - from_account_id); '' - не задан
  const stockAccount = ref('')
  const amountSumText = ref('')
  const lines = ref<InventGridLine[]>([])
  const busy = ref(false)
  const violations = ref<Violation[]>([])
  // Ключи строк, отправленных в последнем запросе: lines[i] в нарушениях - это sentKeys[i]
  const sentKeys = ref<number[]>([])
  let keyCounter = 0
  const nextKey = (): number => ++keyCounter
  let defaultsSeq = 0

  // --- варианты выбора ---
  const accountOpts = computed(() => accountOptions(accounts.value, shell.codeSeparator.value))
  const accountChoices = computed<PickerOption[]>(() => {
    const list = accountFieldOptions(accounts.value, shell.codeSeparator.value)
    return [...list, ...seededAccounts.value.filter((s) => !list.some((o) => o.value === s.value))]
  })
  const currencyOfAccount = (id: string): Currency | undefined =>
    id === '' ? undefined : (accountOpts.value.find((o) => o.id === id)?.currency ?? seededCurrencies.value.get(id))
  const counterpartyChoices = computed<PickerOption[]>(() => {
    const list = counterpartyOptions(counterparties.value, shell.codeSeparator.value).map((o) => ({value: o.id, label: o.code, detail: o.name}))
    return [...list, ...seededCounterparties.value.filter((s) => !list.some((o) => o.value === s.value))]
  })
  const locationChoices = computed<PickerOption[]>(() => {
    const list = locations.value.map((l) => ({value: l.id, label: l.code, detail: l.name}))
    return [...list, ...seededLocations.value.filter((s) => !list.some((o) => o.value === s.value))]
  })
  const itemInfos = computed(() => {
    const byId = new Map(seededItems.value.map((i) => [i.id, i]))
    for (const i of items.value) byId.set(i.id, i)
    return [...byId.values()]
  })
  const itemInfoById = (id: string): ItemInfo | undefined => itemInfos.value.find((i) => i.id === id)
  const itemChoiceList = computed(() => itemChoices(itemInfos.value, shell.codeSeparator.value))
  const operationChoices = computed(() => {
    const list = operations.value.map((o) => ({id: o.id, label: o.label}))
    return list.some((o) => o.id === operationId.value) ? list : [...list, {id: operationId.value, label: tr(`invent_operation.${operationId.value}`)}]
  })

  // Подписи выбранных значений для режима просмотра
  const labelOf = (choices: readonly PickerOption[], id: string): string => {
    const o = choices.find((c) => c.value === id)
    return o ? [o.label, o.detail].filter(Boolean).join(' ') : ''
  }
  const accountText = (id: string): string => labelOf(accountChoices.value, id)
  const counterpartyText = (id: string): string => labelOf(counterpartyChoices.value, id)
  const locationText = (id: string): string => labelOf(locationChoices.value, id)
  // Перемещение: источник и получатель совпадают по месту хранения и счету - такое перемещение бессмысленно (не запрещено, только предупреждение)
  // Корректировка: валюты парных счетов излишков и недостач различны - нарушение при сохранении, до него только предупреждение
  const pairCurrencyMismatch = computed(() => {
    if (!isCorrection(operationId.value)) return false
    const a = currencyOfAccount(stockAccount.value)
    const b = currencyOfAccount(pairAccount.value)
    return !!a && !!b && a.id !== b.id
  })
  const sameEndpoints = computed(() =>
    isTransfer(operationId.value) && location.value !== '' && stockAccount.value !== '' && location.value === toLocation.value && stockAccount.value === pairAccount.value)
  const itemText = (id: string): string => itemChoiceList.value.find((o) => o.value === id)?.label ?? ''
  const operationText = computed(() => operationChoices.value.find((o) => o.id === operationId.value)?.label ?? '')

  // --- валюты и суммы ---
  // Валюта парных проводок: у корректировки - валюта заданного парного счета (излишков, иначе недостач)
  const pairCurrency = computed(() =>
    isCorrection(operationId.value) ? (currencyOfAccount(stockAccount.value) ?? currencyOfAccount(pairAccount.value)) : currencyOfAccount(pairAccount.value))
  // Действующий счет строки: N/O счет остатка шапки, если задан, иначе собственный счет строки; у корректировки N/O нет, счет всегда свой
  const effectiveAccount = (line: {account: string}): string => (isCorrection(operationId.value) ? line.account : stockAccount.value || line.account)
  const lineCurrency = (line: {account: string}): Currency | undefined => currencyOfAccount(effectiveAccount(line))
  const amountDigitsOf = (line: {account: string}): number => {
    const c = lineCurrency(line)
    return c ? scaledDigits(c.denom) : DEFAULT_DIGITS
  }
  const qtyDigitsOf = (line: {item: string}): number => scaledDigits(itemInfoById(line.item)?.denom ?? 1)
  const unitCodeOf = (line: {item: string}): string => itemInfoById(line.item)?.unitCode ?? ''
  const currencyMark = (c: Currency | undefined): string => (c ? c.symbol || c.id : '')
  const pairDigits = computed(() => (pairCurrency.value ? scaledDigits(pairCurrency.value.denom) : DEFAULT_DIGITS))
  // Валюта парного счета и действующих счетов строк различны: сумма вводится вручную (иначе вычисляется; окончательно решает backend)
  const sumEditable = computed(() => {
    const h = pairCurrency.value
    return !!h && lines.value.some((l) => {
      const c = lineCurrency(l)
      return !!c && c.id !== h.id
    })
  })
  // Сумма строк в минимальных единицах (BigInt, без чисел с плавающей точкой)
  const linesSumMinor = computed(() =>
    lines.value.reduce((sum, l) => sum + BigInt(parseScaled(l.amount, lineCurrency(l)?.denom ?? 1, separator())), 0n).toString())
  const sumDenom = computed(() => pairCurrency.value?.denom ?? lines.value.map(lineCurrency).find((c) => !!c)?.denom ?? 100)
  const computedSumText = computed(() => formatScaled(linesSumMinor.value, sumDenom.value, separator(), true))

  // --- нарушения ---
  const text = (v: Violation): string => {
    const res = tr(v.key, v.params)
    return res === v.key ? v.message : res
  }
  const headerError = (field: InventHeaderField): string => {
    const v = violations.value.find((x) => x.field === field)
    return v ? text(v) : ''
  }
  const lineIndexOf = (line: {key: number}): number => sentKeys.value.indexOf(line.key)
  const lineError = (line: {key: number}, field: InventLineField): string => {
    const i = lineIndexOf(line)
    if (i < 0) return ''
    const v = violations.value.find((x) => x.field === `lines[${i}].${field}`)
    return v ? text(v) : ''
  }
  const clearHeader = (field: InventHeaderField): void => {
    violations.value = violations.value.filter((v) => v.field !== field)
  }
  const clearLine = (line: {key: number}, field: InventLineField): void => {
    const i = lineIndexOf(line)
    if (i >= 0) violations.value = violations.value.filter((v) => v.field !== `lines[${i}].${field}`)
  }
  // Нарушения без поля формы ("lines", "id", строки, которых уже нет): список для области сообщений
  const generalErrors = computed(() =>
    violations.value.filter((v) => {
      if (HEADER_FIELDS.includes(v.field)) return false
      const m = LINE_FIELD.exec(v.field)
      return !m || sentKeys.value[Number(m[1])] === undefined || !lines.value.some((l) => l.key === sentKeys.value[Number(m[1])])
    }).map(text))

  // Нарушения с местом в форме (номер видимой строки) для окна сводки
  const violationItems = computed(() => locateViolations(violations.value, {
    headerFields: HEADER_FIELDS, lineFields: ['item_id', 'qty', 'amount', 'account_id'], sentKeys: sentKeys.value, lineKeys: lines.value.map((l) => l.key), text,
  }))

  // --- загрузка справочников ---
  async function guarded(task: () => Promise<void>): Promise<void> {
    try {
      await task()
    } catch (err) {
      dialogs.showError(err)
    }
  }
  const loadAccounts = reloadOnRevision(['accounts', 'currencies'], (): Promise<void> => guarded(async () => void (accounts.value = (await accountService.listAccounts({})).accounts)))
  const loadCounterparties = reloadOnRevision('counterparties', (): Promise<void> => guarded(async () => void (counterparties.value = (await counterpartyService.listCounterparties({})).counterparties)))
  const loadLocations = reloadOnRevision('locations', (): Promise<void> => guarded(async () => void (locations.value = (await locationService.listLocations({})).locations)))
  const loadItems = reloadOnRevision(['items', 'itemGroups', 'units'], (): Promise<void> =>
    guarded(async () => void (items.value = (await itemService.listItems({item_group_id: '0', include_subgroups: true, search: ''})).items.map(itemInfoOf))))
  const loadOperations = (): Promise<void> => guarded(async () => void (operations.value = (await inventService.listInventOperations({})).operations))

  // --- заполнение формы из журнала ---
  function seedAccount(a: {id: string; full_code: string; name: string} | undefined, currency: Currency | undefined): void {
    if (!a || a.id === '0') return
    if (currency) seededCurrencies.value = new Map(seededCurrencies.value).set(a.id, currency)
    if (!seededAccounts.value.some((o) => o.value === a.id)) {
      seededAccounts.value = [...seededAccounts.value, {value: a.id, label: counterpartyCode(a.full_code, shell.codeSeparator.value), detail: a.name}]
    }
  }

  function seedLocation(l: {id: string; code: string; name: string} | undefined): void {
    if (l && l.id !== '0' && !seededLocations.value.some((o) => o.value === l.id)) seededLocations.value = [...seededLocations.value, {value: l.id, label: l.code, detail: l.name}]
  }

  // override - валюта N/O счета остатка журнала: сумма строки хранится в валюте действующего счета
  const toGrid = (l: InventLine, override?: Currency): InventGridLine => {
    seedAccount(l.account, l.currency)
    const info = l.item ? itemInfoOfLine(l.item) : undefined
    // у перемещения счета строки нет: действует счет источника шапки
    if (info && !seededItems.value.some((i) => i.id === info.id)) seededItems.value = [...seededItems.value, info]
    return {
      key: nextKey(), item: info?.id ?? '', qty: info ? minorText(l.qty, info.denom, separator()) : '',
      amount: minorText(l.amount, (override ?? l.currency)?.denom, separator()), account: isTransfer(operationId.value) ? '' : refId(l.account), amountManual: true,
    }
  }

  // Заполняет форму значениями журнала (или текущим моментом и одной пустой строкой для нового)
  function load(j: InventJournal | undefined): void {
    dateTime.set(j?.date_time)
    if (j) {
      current.value = j
      posted.value = j.posted
      note.value = j.note
      operationId.value = j.operation?.id || operationId.value
      const c = j.counterparty
      counterparty.value = refId(c)
      if (c && c.id !== '0' && !seededCounterparties.value.some((o) => o.value === c.id)) {
        seededCounterparties.value = [...seededCounterparties.value, {value: c.id, label: counterpartyCode(c.full_code, shell.codeSeparator.value), detail: c.name}]
      }
      // Поля журнала по операции: у списания место и N/O счет - from_*, парный счет - to_*; у поступления наоборот
      const out = isWriteoff(operationId.value)
      const l = out ? j.from_location : j.to_location
      location.value = refId(l)
      seedLocation(l)
      if (isTransfer(operationId.value)) {
        toLocation.value = refId(j.to_location)
        seedLocation(j.to_location)
      }
      const pair = out ? j.to_account : j.from_account
      // у корректировки сумма изменений - в валюте заданного парного счета (излишков, иначе недостач)
      const surplusSet = isCorrection(operationId.value) && refId(j.from_account) !== ''
      const pairCur = surplusSet ? j.from_currency : out ? j.to_currency : j.from_currency
      const stock = out ? j.from_account : j.to_account
      seedAccount(pair, pairCur)
      seedAccount(stock, out ? j.from_currency : j.to_currency)
      pairAccount.value = refId(pair)
      stockAccount.value = refId(stock)
      amountSumText.value = minorText(j.amount_sum, pairCur?.denom, separator())
    }
    const out = isWriteoff(operationId.value)
    const overrideCur = j && !isCorrection(operationId.value) && refId(out ? j.from_account : j.to_account) !== '' ? (out ? j.from_currency : j.to_currency) : undefined
    const grid = (j?.lines ?? []).map((l) => toGrid(l, overrideCur))
    lines.value = grid.length > 0 || posted.value ? grid : [emptyInventLine(nextKey())]
    violations.value = []
    sentKeys.value = grid.map((g) => g.key)
  }
  load(journal)
  useTrailingEmptyLine(lines, {isEmpty: isEmptyLine, create: () => emptyInventLine(nextKey()), enabled: () => !viewOnly.value})
  void loadAccounts()
  void loadCounterparties()
  void loadLocations()
  void loadItems()
  void loadOperations()

  // --- правка полей ---
  const setNote = (v: string): void => void (note.value = v)
  const setDateTime = (value: string): void => {
    dateTime.text.value = value
    clearHeader('date_time')
  }
  const setOperation = (v: string): void => {
    operationId.value = v
    clearHeader('operation_id')
  }
  const setLocation = (id: string): void => {
    location.value = id
    clearHeader('location_id')
  }
  const setToLocation = (id: string): void => {
    toLocation.value = id
    clearHeader('to_location_id')
  }
  const setPairAccount = (id: string): void => {
    pairAccount.value = id
    clearHeader('pair_account_id')
  }
  const setStockAccount = (id: string): void => {
    stockAccount.value = id
    clearHeader('stock_account_id')
  }
  const setAmountSum = (v: string): void => {
    amountSumText.value = v
    clearHeader('amount_sum')
  }

  // Смена контрагента подставляет его парный счет в пустой парный счет (по ответу API; ввод пользователя не затирается)
  async function setCounterparty(id: string): Promise<void> {
    counterparty.value = id
    clearHeader('counterparty_id')
    // у корректировки парные счета по умолчанию не подставляются
    if (viewOnly.value || id === '' || isCorrection(operationId.value)) return
    const seq = ++defaultsSeq
    try {
      const res = await inventService.resolveInventDefaults({counterparty_id: id, item_ids: [], operation_id: operationId.value, location_id: location.value || '0'})
      if (seq !== defaultsSeq || counterparty.value !== id || pairAccount.value !== '') return
      const a = res.pair_account
      if (a && a.id !== '0') {
        seedAccount(a, res.pair_currency)
        setPairAccount(a.id)
      }
    } catch (err) {
      dialogs.showError(err)
    }
  }

  // Выбор номенклатуры подставляет счет по умолчанию ее группы в пустой счет строки
  async function setItem(line: InventGridLine, id: string): Promise<void> {
    line.item = id
    clearLine(line, 'item_id')
    line.qty = limitQtyInput(line.qty, qtyDigitsOf(line), separator())
    // у перемещения счета строки нет: подставлять нечего
    if (viewOnly.value || id === '' || line.account !== '' || isTransfer(operationId.value)) return
    try {
      const res = await inventService.resolveInventDefaults({counterparty_id: counterparty.value || '0', item_ids: [id], operation_id: operationId.value, location_id: location.value || '0'})
      const a = res.items.find((i) => i.item_id === id)
      if (line.item !== id || line.account !== '' || !a?.account || a.account.id === '0') return
      seedAccount(a.account, a.currency)
      setAccount(line, a.account.id)
    } catch (err) {
      dialogs.showError(err)
    }
  }
  function setQty(line: InventGridLine, v: string): void {
    line.qty = limitQtyInput(v, qtyDigitsOf(line), separator())
    clearLine(line, 'qty')
  }
  function setAmount(line: InventGridLine, v: string): void {
    line.amount = v
    // пустая сумма снова отдается автоподбору
    line.amountManual = v.trim() !== ''
    clearLine(line, 'amount')
  }
  function setAccount(line: InventGridLine, id: string): void {
    line.account = id
    clearLine(line, 'account_id')
  }
  const addLine = (): void => void lines.value.push(emptyInventLine(nextKey()))
  function removeLine(key: number): void {
    lines.value = lines.value.filter((l) => l.key !== key)
  }

  // Отправляемые значения: количество - в минимальных единицах единицы номенклатуры, суммы - валюты своего счета (BigInt)
  function buildInput(): {input: InventJournalInput; keys: number[]} {
    const sent = lines.value.filter((l) => !isEmptyLine(l))
    // Место хранения и счета по операции; неиспользуемое место хранения - 0
    const out = isWriteoff(operationId.value)
    const where = location.value || '0'
    const pair = pairAccount.value || '0'
    const stock = stockAccount.value || '0'
    return {
      keys: sent.map((l) => l.key),
      input: {
        // нечитаемый текст до отправки не доходит: submit его блокирует
        date_time: dateTime.stamp.value ?? '0',
        note: note.value,
        operation_id: operationId.value,
        counterparty_id: counterparty.value || '0',
        from_location_id: out ? where : '0',
        to_location_id: isTransfer(operationId.value) ? toLocation.value || '0' : out ? '0' : where,
        from_account_id: out ? stock : pair,
        to_account_id: out ? pair : stock,
        amount_sum: sumEditable.value ? parseScaled(amountSumText.value, pairCurrency.value?.denom ?? 1, separator()) : linesSumMinor.value,
        lines: sent.map((l) => ({
          item_id: l.item || '0',
          qty: parseScaled(l.qty, itemInfoById(l.item)?.denom ?? 1, separator()),
          amount: parseScaled(l.amount, lineCurrency(l)?.denom ?? 1, separator()),
          account_id: isTransfer(operationId.value) ? '0' : l.account || '0',
        })),
      },
    }
  }

  // Сохраненный журнал или undefined (нарушения показаны у полей либо показана ошибка); при нарушениях диалог остается открытым
  async function submit(): Promise<InventJournal | undefined> {
    if (busy.value || viewOnly.value || !dateTime.valid.value) return undefined
    busy.value = true
    try {
      const {input, keys} = buildInput()
      const result = current.value ? await inventService.updateInventJournal({id: current.value.id, journal: input}) : await inventService.createInventJournal(input)
      if (result.violations.length > 0) {
        sentKeys.value = keys
        violations.value = mapInventViolations(result.violations, operationId.value)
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

  /**
   * "Сохранить и разнести": сохранение как в submit, затем PostInventJournal. id - сохраненный журнал (если сохранение удалось),
   * posted - разноска прошла. При нарушениях разноски журнал остается сохраненным (current), нарушения привязаны к полям.
   */
  async function submitAndPost(): Promise<{id?: string; posted: boolean}> {
    if (busy.value) return {posted: false}
    const saved = await submit()
    if (!saved) return {posted: false}
    busy.value = true
    try {
      const result = await inventService.postInventJournal({id: saved.id})
      if (result.violations.length > 0) {
        violations.value = mapInventViolations(result.violations, operationId.value)
        return {id: saved.id, posted: false}
      }
      if (result.journal) load(result.journal)
      return {id: saved.id, posted: true}
    } catch (err) {
      dialogs.showError(err)
      return {id: saved.id, posted: false}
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
        violations.value = mapInventViolations(result.violations, operationId.value)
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

  return {
    current, posted, viewOnly, busy, tr, dateTime: dateTime.text, dateTimeValid: dateTime.valid, dateTimeHint: dateTime.hint, note, operationId, counterparty, location, toLocation, pairAccount, stockAccount, amountSumText, lines,
    accountChoices, counterpartyChoices, locationChoices, itemChoiceList, operationChoices, operationText,
    accountText, counterpartyText, locationText, sameEndpoints, pairCurrencyMismatch, itemText, pairCurrency, pairDigits, pairMark: computed(() => currencyMark(pairCurrency.value)),
    lineCurrency, effectiveAccount, currencyMark, amountDigitsOf, qtyDigitsOf, unitCodeOf, sumEditable, computedSumText, linesSumMinor,
    headerError, lineError, generalErrors, violations, violationItems, setNote, setDateTime, setOperation, setLocation, setToLocation, setPairAccount, setStockAccount, setAmountSum, setCounterparty,
    setItem, setQty, setAmount, setAccount, addLine, removeLine, loadCounterparties, loadLocations, loadItems, loadAccounts,
    accounts, accountOpts, itemInfos, itemInfoById, seedAccount, separator, codeSeparator: (): string => shell.codeSeparator.value, nextKey,
    buildInput, submit, submitAndPost, post: () => setPosted(true), unpost: () => setPosted(false),
  }
}
