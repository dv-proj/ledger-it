import {computed, ref} from 'vue'
import type {Account} from '@/api/gen/account'
import type {Currency, Violation} from '@/api/gen/common'
import type {Counterparty} from '@/api/gen/counterparty'
import type {InventJournal, InventJournalInput, InventLine, InventOperation} from '@/api/gen/invent'
import type {Location} from '@/api/gen/location'
import {accountFieldOptions} from '@/accounts/accountField'
import {accountService, counterpartyService, inventService, itemService, locationService} from '@/api/rpc'
import {accountOptions} from '@/batches/accounts'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {counterpartyCode, counterpartyOptions} from '@/counterparties/options'
import {useDialogs} from '@/dialogs/store'
import {parseDateTime, parseStamp, toStamp} from '@/format/datetime'
import {formatScaled, limitQtyInput, parseScaled, scaledDigits} from '@/format/scaled'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {type ItemInfo, itemChoices, itemInfoOf, itemInfoOfLine} from '@/items/itemOptions'
import {useShell} from '@/shell/store'

// Операции складских журналов: поступление (по умолчанию) и списание
export const DEFAULT_OPERATION = 'income'
export const WRITEOFF_OPERATION = 'writeoff'
// Дата, которую backend гарантированно отвергнет: нераспознанный ввод не должен превращаться в "сейчас"
const INVALID_STAMP = '1'
// Знаков дроби суммы, пока счет не выбран
const DEFAULT_DIGITS = 2

// Поля шапки в нарушениях backend
export type InventHeaderField = 'date_time' | 'operation_id' | 'counterparty_id' | 'location_id' | 'header_account_id' | 'amount_sum'
const HEADER_FIELDS: readonly string[] = ['date_time', 'operation_id', 'counterparty_id', 'location_id', 'header_account_id', 'amount_sum']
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

/**
 * Нарушения проведения строк операции главной книги несут в params["invent_field"] поле журнала, которое нужно исправить
 * (counterparty_id, header_account_id, lines[i].account_id): такое нарушение привязывается к этому полю формы.
 */
export function mapInventViolations(violations: readonly Violation[]): Violation[] {
  return violations.map((v) => {
    const field = v.params.invent_field
    return field ? {...v, field} : v
  })
}

const LINE_FIELD = /^lines\[(\d+)]\.(item_id|qty|amount|account_id)$/

// Показываемое значение из поля API: пустое/нулевое -> ''
const refId = (r: {id: string} | undefined): string => (r && r.id !== '0' ? r.id : '')
const minorText = (raw: string, denom: number | undefined, separator: string): string =>
  denom !== undefined && /[1-9]/.test(raw) ? formatScaled(raw, denom, separator) : ''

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
  const dateValue = ref('')
  const timeValue = ref('')
  const note = ref('')
  const operationId = ref(journal?.operation?.id || operation)
  const counterparty = ref('')
  const location = ref('')
  const headerAccount = ref('')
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
  const itemText = (id: string): string => itemChoiceList.value.find((o) => o.value === id)?.label ?? ''
  const operationText = computed(() => operationChoices.value.find((o) => o.id === operationId.value)?.label ?? '')

  // --- валюты и суммы ---
  const headerCurrency = computed(() => currencyOfAccount(headerAccount.value))
  const lineCurrency = (line: {account: string}): Currency | undefined => currencyOfAccount(line.account)
  const amountDigitsOf = (line: {account: string}): number => {
    const c = lineCurrency(line)
    return c ? scaledDigits(c.denom) : DEFAULT_DIGITS
  }
  const qtyDigitsOf = (line: {item: string}): number => scaledDigits(itemInfoById(line.item)?.denom ?? 1)
  const unitCodeOf = (line: {item: string}): string => itemInfoById(line.item)?.unitCode ?? ''
  const currencyMark = (c: Currency | undefined): string => (c ? c.symbol || c.id : '')
  const headerDigits = computed(() => (headerCurrency.value ? scaledDigits(headerCurrency.value.denom) : DEFAULT_DIGITS))
  // Валюта счета шапки и счетов строк различны: сумма шапки вводится вручную (иначе вычисляется; окончательно решает backend)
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

  // --- загрузка справочников ---
  async function guarded(task: () => Promise<void>): Promise<void> {
    try {
      await task()
    } catch (err) {
      dialogs.showError(err)
    }
  }
  const loadAccounts = (): Promise<void> => guarded(async () => void (accounts.value = (await accountService.listAccounts({})).accounts))
  const loadCounterparties = (): Promise<void> => guarded(async () => void (counterparties.value = (await counterpartyService.listCounterparties({})).counterparties))
  const loadLocations = (): Promise<void> => guarded(async () => void (locations.value = (await locationService.listLocations({})).locations))
  const loadItems = (): Promise<void> =>
    guarded(async () => void (items.value = (await itemService.listItems({item_group_id: '0', include_subgroups: true, search: ''})).items.map(itemInfoOf)))
  const loadOperations = (): Promise<void> => guarded(async () => void (operations.value = (await inventService.listInventOperations({})).operations))

  // --- заполнение формы из журнала ---
  function seedAccount(a: {id: string; full_code: string; name: string} | undefined, currency: Currency | undefined): void {
    if (!a || a.id === '0') return
    if (currency) seededCurrencies.value = new Map(seededCurrencies.value).set(a.id, currency)
    if (!seededAccounts.value.some((o) => o.value === a.id)) {
      seededAccounts.value = [...seededAccounts.value, {value: a.id, label: counterpartyCode(a.full_code, shell.codeSeparator.value), detail: a.name}]
    }
  }

  const toGrid = (l: InventLine): InventGridLine => {
    seedAccount(l.account, l.currency)
    const info = l.item ? itemInfoOfLine(l.item) : undefined
    if (info && !seededItems.value.some((i) => i.id === info.id)) seededItems.value = [...seededItems.value, info]
    return {
      key: nextKey(), item: info?.id ?? '', qty: info ? minorText(l.qty, info.denom, separator()) : '',
      amount: minorText(l.amount, l.currency?.denom, separator()), account: refId(l.account), amountManual: true,
    }
  }

  // Заполняет форму значениями журнала (или текущим моментом и одной пустой строкой для нового)
  function load(j: InventJournal | undefined): void {
    const moment = parseStamp(j?.date_time ?? '') ?? new Date()
    dateValue.value = shell.formatDate(moment)
    timeValue.value = shell.formatTime(moment)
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
      const l = j.location
      location.value = refId(l)
      if (l && l.id !== '0' && !seededLocations.value.some((o) => o.value === l.id)) seededLocations.value = [...seededLocations.value, {value: l.id, label: l.code, detail: l.name}]
      seedAccount(j.header_account, j.header_currency)
      headerAccount.value = refId(j.header_account)
      amountSumText.value = minorText(j.amount_sum, j.header_currency?.denom, separator())
    }
    const grid = (j?.lines ?? []).map(toGrid)
    lines.value = grid.length > 0 || posted.value ? grid : [emptyInventLine(nextKey())]
    violations.value = []
    sentKeys.value = grid.map((g) => g.key)
  }
  load(journal)
  void loadAccounts()
  void loadCounterparties()
  void loadLocations()
  void loadItems()
  void loadOperations()

  // --- правка полей ---
  const setNote = (v: string): void => void (note.value = v)
  const setDate = (v: string): void => {
    dateValue.value = v
    clearHeader('date_time')
  }
  const setTime = (v: string): void => {
    timeValue.value = v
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
  const setHeaderAccount = (id: string): void => {
    headerAccount.value = id
    clearHeader('header_account_id')
  }
  const setAmountSum = (v: string): void => {
    amountSumText.value = v
    clearHeader('amount_sum')
  }

  // Смена контрагента подставляет его счет источника в пустой счет шапки (по ответу API; ввод пользователя не затирается)
  async function setCounterparty(id: string): Promise<void> {
    counterparty.value = id
    clearHeader('counterparty_id')
    if (viewOnly.value || id === '') return
    const seq = ++defaultsSeq
    try {
      const res = await inventService.resolveInventDefaults({counterparty_id: id, item_ids: [], operation_id: operationId.value, location_id: location.value || '0'})
      if (seq !== defaultsSeq || counterparty.value !== id || headerAccount.value !== '') return
      const a = res.header_account
      if (a && a.id !== '0') {
        seedAccount(a, res.header_currency)
        setHeaderAccount(a.id)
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
    if (viewOnly.value || id === '' || line.account !== '') return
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
    const moment = parseDateTime(dateValue.value, timeValue.value, shell.dateFormat.value, shell.timeFormat.value)
    const sent = lines.value.filter((l) => !isEmptyLine(l))
    return {
      keys: sent.map((l) => l.key),
      input: {
        date_time: moment ? toStamp(moment) : INVALID_STAMP,
        note: note.value,
        operation_id: operationId.value,
        counterparty_id: counterparty.value || '0',
        location_id: location.value || '0',
        header_account_id: headerAccount.value || '0',
        amount_sum: sumEditable.value ? parseScaled(amountSumText.value, headerCurrency.value?.denom ?? 1, separator()) : linesSumMinor.value,
        lines: sent.map((l) => ({
          item_id: l.item || '0',
          qty: parseScaled(l.qty, itemInfoById(l.item)?.denom ?? 1, separator()),
          amount: parseScaled(l.amount, lineCurrency(l)?.denom ?? 1, separator()),
          account_id: l.account || '0',
        })),
      },
    }
  }

  // Сохраненный журнал или undefined (нарушения показаны у полей либо показана ошибка); при нарушениях диалог остается открытым
  async function submit(): Promise<InventJournal | undefined> {
    if (busy.value || viewOnly.value) return undefined
    busy.value = true
    try {
      const {input, keys} = buildInput()
      const result = current.value ? await inventService.updateInventJournal({id: current.value.id, journal: input}) : await inventService.createInventJournal(input)
      if (result.violations.length > 0) {
        sentKeys.value = keys
        violations.value = mapInventViolations(result.violations)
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
        violations.value = mapInventViolations(result.violations)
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
        violations.value = mapInventViolations(result.violations)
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
    current, posted, viewOnly, busy, tr, date: dateValue, time: timeValue, note, operationId, counterparty, location, headerAccount, amountSumText, lines,
    accountChoices, counterpartyChoices, locationChoices, itemChoiceList, operationChoices, operationText,
    accountText, counterpartyText, locationText, itemText, headerCurrency, headerDigits, headerMark: computed(() => currencyMark(headerCurrency.value)),
    lineCurrency, currencyMark, amountDigitsOf, qtyDigitsOf, unitCodeOf, sumEditable, computedSumText, linesSumMinor,
    headerError, lineError, generalErrors, setNote, setDate, setTime, setOperation, setLocation, setHeaderAccount, setAmountSum, setCounterparty,
    setItem, setQty, setAmount, setAccount, addLine, removeLine, loadCounterparties, loadLocations, loadItems, loadAccounts,
    accounts, accountOpts, itemInfos, itemInfoById, seedAccount, separator, codeSeparator: (): string => shell.codeSeparator.value, nextKey,
    buildInput, submit, submitAndPost, post: () => setPosted(true), unpost: () => setPosted(false),
  }
}
