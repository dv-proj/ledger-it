import {computed, ref} from 'vue'
import type {Currency} from '@/api/gen/common'
import type {SalesLine, SalesTable, SalesTableInput} from '@/api/gen/sales'
import {salesService} from '@/api/rpc'
import {minorText, refId} from '@/docform/fields'
import {useDocReferences} from '@/docform/refs'
import {useTrailingEmptyLine} from '@/docform/trailing'
import {useDocViolations} from '@/docform/violations'
import type {ItemStock} from '@/api/gen/itemstock'
import {itemStockService} from '@/api/rpc'
import type {PickerOption, PickerSource} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {parseDateTime, parseStamp, toStamp} from '@/format/datetime'
import {formatScaled, limitQtyInput, parseScaled, scaledDigits} from '@/format/scaled'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {itemStockOptions, stockKey} from '@/invent/writeoffStocks'
import {itemChoices, itemInfoOfLine} from '@/items/itemOptions'
import {useShell} from '@/shell/store'

// Дата, которую backend гарантированно отвергнет: нераспознанный ввод не должен превращаться в "сейчас"
const INVALID_STAMP = '1'
// Знаков дроби суммы, пока счет не выбран
const DEFAULT_DIGITS = 2

// Поля шапки и строки, к которым привязываются нарушения backend (имена полей API)
export type SalesHeaderField = 'date_time' | 'counterparty_id' | 'location_id' | 'account_id' | 'amount_sum'
const HEADER_FIELDS: readonly SalesHeaderField[] = ['date_time', 'counterparty_id', 'location_id', 'account_id', 'amount_sum']
export type SalesLineField = 'item_id' | 'qty' | 'amount' | 'account_id' | 'cost' | 'stock_account_id'
const LINE_FIELDS: readonly SalesLineField[] = ['item_id', 'qty', 'amount', 'account_id', 'cost', 'stock_account_id']

// Строка сетки в редакторе: значения полей как их ввел пользователь
export interface SalesGridLine {
  key: number
  // id номенклатуры; '' - не выбрана
  item: string
  // количество в единицах измерения номенклатуры
  qty: string
  // выручка в целых единицах валюты счета дохода
  amount: string
  // id счета дохода строки; '' - не выбран
  account: string
  // себестоимость в единицах валюты счета остатка (только у товара)
  cost: string
  // id счета остатка, с которого списывается товар; '' - не выбран (backend подставит по умолчанию); у услуги не используется
  stockAccount: string
  // себестоимость введена пользователем: подсказка backend ее не затирает
  costManual?: boolean
}

export const emptySalesLine = (key: number): SalesGridLine => ({key, item: '', qty: '', amount: '', account: '', cost: '', stockAccount: ''})
// Счет дохода сам по себе строку не делает: он наследуется от предыдущей строки
const isEmptyLine = (l: SalesGridLine): boolean => l.item === '' && l.qty.trim() === '' && l.amount.trim() === '' && l.cost.trim() === '' && l.stockAccount === ''

/**
 * Состояние и отправка формы продажи (создание, если sales не задана, иначе изменение); без привязки к компоненту.
 * Правила проверки живут на backend: форма отправляет значения и показывает нарушения.
 */
export function useSalesForm(sales?: SalesTable) {
  const {language} = useI18n()
  const shell = useShell()
  const dialogs = useDialogs()
  const separator = (): string => shell.decimalSeparator.value
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)
  const refs = useDocReferences()
  const {currencyOfAccount, itemInfoById} = refs

  const current = ref<SalesTable | undefined>(sales)
  const posted = ref(sales?.posted ?? false)
  const viewOnly = computed(() => posted.value)
  const dateValue = ref('')
  const timeValue = ref('')
  const note = ref('')
  const counterparty = ref('')
  const location = ref('')
  // Счет оплаты шапки (дебет); '' - не задан (backend подставит счет списания контрагента)
  const account = ref('')
  const amountSumText = ref('')
  const lines = ref<SalesGridLine[]>([])
  const busy = ref(false)
  let keyCounter = 0
  const nextKey = (): number => ++keyCounter
  let defaultsSeq = 0
  let lineDefaultsSeq = 0

  const v = useDocViolations({tr, headerFields: HEADER_FIELDS, lineFields: LINE_FIELDS, lineKeys: () => lines.value.map((l) => l.key)})
  const {headerError: headerErrorOf, lineError: lineErrorOf} = v
  const headerError = (field: SalesHeaderField): string => headerErrorOf(field)
  const lineError = (line: {key: number}, field: SalesLineField): string => lineErrorOf(line, field)

  // --- валюты и суммы ---
  const headerCurrency = computed(() => currencyOfAccount(account.value))
  const lineCurrency = (line: {account: string}): Currency | undefined => currencyOfAccount(line.account)
  const amountDigitsOf = (line: {account: string}): number => {
    const c = lineCurrency(line)
    return c ? scaledDigits(c.denom) : DEFAULT_DIGITS
  }
  const qtyDenomOf = (line: {item: string}): number => itemInfoById(line.item)?.denom ?? 1
  const qtyDigitsOf = (line: {item: string}): number => scaledDigits(itemInfoById(line.item)?.denom ?? 1)
  const unitCodeOf = (line: {item: string}): string => itemInfoById(line.item)?.unitCode ?? ''
  const isService = (line: {item: string}): boolean => itemInfoById(line.item)?.service === true
  const stockCurrency = (line: {stockAccount: string}): Currency | undefined => currencyOfAccount(line.stockAccount)
  const costDigitsOf = (line: {stockAccount: string}): number => {
    const c = stockCurrency(line)
    return c ? scaledDigits(c.denom) : DEFAULT_DIGITS
  }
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

  // --- заполнение формы из продажи ---
  const toGrid = (l: SalesLine): SalesGridLine => {
    refs.seedAccount(l.account, l.currency)
    const info = l.item ? {...itemInfoOfLine(l.item), service: l.item.type?.id === 'service'} : undefined
    refs.seedItem(info)
    refs.seedAccount(l.stock_account, l.stock_currency)
    return {
      key: nextKey(), item: info?.id ?? '', qty: info ? minorText(l.qty, info.denom, separator()) : '',
      amount: minorText(l.amount, l.currency?.denom, separator()), account: refId(l.account),
      cost: minorText(l.cost, l.stock_currency?.denom, separator()), stockAccount: refId(l.stock_account), costManual: true,
    }
  }

  // Заполняет форму значениями продажи (или текущим моментом и одной пустой строкой для новой)
  function load(t: SalesTable | undefined): void {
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
    lines.value = grid.length > 0 || posted.value ? grid : [emptySalesLine(nextKey())]
    v.violations.value = []
    v.sentKeys.value = grid.map((g) => g.key)
  }
  load(sales)
  refs.loadAll()
  useTrailingEmptyLine(lines, {isEmpty: isEmptyLine, create: newLine, enabled: () => !viewOnly.value})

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
  const setAccount = (id: string): void => {
    account.value = id
    v.clearHeader('account_id')
  }
  const setAmountSum = (value: string): void => {
    amountSumText.value = value
    v.clearHeader('amount_sum')
  }
  const setLineAccount = (line: SalesGridLine, id: string): void => {
    line.account = id
    v.clearLine(line, 'account_id')
    // пустые строки ниже наследуют счет дохода (так автодобавленная пустая строка получает счет введенной строки)
    for (const l of lines.value.slice(lines.value.indexOf(line) + 1)) if (l.account === '' && isEmptyLine(l)) l.account = id
  }
  const setStockAccount = (line: SalesGridLine, id: string): void => {
    line.stockAccount = id
    v.clearLine(line, 'stock_account_id')
  }
  function setCost(line: SalesGridLine, value: string): void {
    line.cost = value
    line.costManual = value.trim() !== ''
    v.clearLine(line, 'cost')
  }

  // Подсказки backend: счет дохода группы номенклатуры (в пустое поле, только при выборе номенклатуры - fillIncome); у
  // строк-товаров еще счет остатка (в пустое поле) и себестоимость (если не введена вручную); услуге остаток и себестоимость не подставляются
  async function applyDefaults(targets: readonly SalesGridLine[], fillIncome = false): Promise<void> {
    const withItem = targets.filter((l) => l.item !== '' && (fillIncome || !isService(l)))
    if (viewOnly.value || withItem.length === 0) return
    const seq = ++lineDefaultsSeq
    try {
      const res = await salesService.resolveSalesDefaults({
        counterparty_id: counterparty.value || '0', location_id: location.value || '0',
        items: withItem.map((l) => ({item_id: l.item, qty: parseScaled(l.qty, qtyDenomOf(l), separator())})),
      })
      if (seq !== lineDefaultsSeq) return
      for (const l of withItem) {
        const d = res.items.find((x) => x.item_id === l.item)
        if (!d || !lines.value.includes(l)) continue
        if (fillIncome && l.account === '' && d.income_account && d.income_account.id !== '0') {
          refs.seedAccount(d.income_account, d.income_currency)
          setLineAccount(l, d.income_account.id)
        }
        if (isService(l)) continue
        if (l.stockAccount === '' && d.stock_account && d.stock_account.id !== '0') {
          refs.seedAccount(d.stock_account, d.stock_currency)
          setStockAccount(l, d.stock_account.id)
        }
        if (!l.costManual) l.cost = minorText(d.cost, (stockCurrency(l) ?? d.stock_currency)?.denom, separator())
      }
    } catch (err) {
      dialogs.showError(err)
    }
  }

  // --- источники окна выбора номенклатуры: остатки выбранного склада и справочник (в нем и услуги) ---
  const itemStocks = ref<ItemStock[]>([])
  let stocksSeq = 0
  // Открыт список номенклатуры: остатки выбранного склада (без склада список пуст)
  async function loadItemStocks(): Promise<void> {
    const mine = ++stocksSeq
    if (location.value === '') {
      itemStocks.value = []
      return
    }
    try {
      const res = await itemStockService.listItemStocks({
        location_id: location.value, item_group_id: '0', item_id: '0', currency_id: '', search: '', hide_zero: true, account_id: '0',
      })
      if (mine === stocksSeq) itemStocks.value = res.item_stocks
    } catch (err) {
      dialogs.showError(err)
    }
  }
  const catalogItems = computed<PickerOption[]>(() => itemChoices(refs.itemInfos.value, shell.codeSeparator.value))
  const itemSources = (): PickerSource[] => [
    {id: 'stocks', label: tr('picker.source.stocks'), options: itemStockOptions(itemStocks.value, shell.codeSeparator.value, separator())},
    {id: 'catalog', label: tr('picker.source.catalog'), options: catalogItems.value},
  ]
  // Выбор остатка (у варианта есть meta - id счета остатка) подставляет счет остатка в пустое поле строки до обновления номенклатуры
  function onItemSelect(line: SalesGridLine, option: PickerOption): void {
    if (!option.meta || line.stockAccount !== '' || isService(line)) return
    const stock = itemStocks.value.find((s) => stockKey(s) === option.key)
    if (stock?.account) refs.seedAccount(stock.account, stock.currency ? {id: stock.currency.id, symbol: stock.currency.symbol, name: '', denom: stock.currency.denom} : undefined)
    setStockAccount(line, option.meta)
  }

  // Смена контрагента подставляет счет расчетов по умолчанию в пустой счет шапки (по ответу API; ввод пользователя не затирается)
  async function setCounterparty(id: string): Promise<void> {
    counterparty.value = id
    v.clearHeader('counterparty_id')
    if (viewOnly.value || id === '') return
    const seq = ++defaultsSeq
    try {
      const res = await salesService.resolveSalesDefaults({counterparty_id: id, location_id: location.value || '0', items: []})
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

  // Склад влияет на остаток, а значит на счет остатка и себестоимость строк-товаров
  const setLocation = (id: string): void => {
    location.value = id
    v.clearHeader('location_id')
    void applyDefaults(lines.value)
  }

  // Выбор номенклатуры: пустой счет дохода берется из группы номенклатуры, а без него - у предыдущей строки; у товара
  // подсказываются счет остатка и себестоимость, у услуги они очищаются
  async function setItem(line: SalesGridLine, id: string): Promise<void> {
    line.item = id
    v.clearLine(line, 'item_id')
    line.qty = limitQtyInput(line.qty, qtyDigitsOf(line), separator())
    if (isService(line)) {
      line.cost = ''
      line.costManual = false
      line.stockAccount = ''
    }
    if (viewOnly.value || id === '') return
    await applyDefaults([line], true)
    if (line.account === '') {
      const prev = lines.value[lines.value.indexOf(line) - 1]
      if (prev && prev.account !== '') setLineAccount(line, prev.account)
    }
  }
  function setQty(line: SalesGridLine, value: string): void {
    line.qty = limitQtyInput(value, qtyDigitsOf(line), separator())
    v.clearLine(line, 'qty')
    void applyDefaults([line])
  }
  function setAmount(line: SalesGridLine, value: string): void {
    line.amount = value
    v.clearLine(line, 'amount')
  }
  // Новая строка наследует счет дохода предыдущей
  function newLine(): SalesGridLine {
    const line = emptySalesLine(nextKey())
    line.account = lines.value[lines.value.length - 1]?.account ?? ''
    return line
  }
  const addLine = (): void => void lines.value.push(newLine())
  function removeLine(key: number): void {
    lines.value = lines.value.filter((l) => l.key !== key)
  }

  // Отправляемые значения: количество - в минимальных единицах единицы номенклатуры, суммы - валюты своего счета (BigInt)
  function buildInput(): {input: SalesTableInput; keys: number[]} {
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
          cost: isService(l) ? '0' : parseScaled(l.cost, stockCurrency(l)?.denom ?? 1, separator()),
          stock_account_id: isService(l) ? '0' : l.stockAccount || '0',
        })),
      },
    }
  }

  // Сохраненная продажа или undefined (нарушения показаны у полей либо показана ошибка); при нарушениях диалог остается открытым
  async function submit(): Promise<SalesTable | undefined> {
    if (busy.value || viewOnly.value) return undefined
    busy.value = true
    try {
      const {input, keys} = buildInput()
      const result = current.value ? await salesService.updateSalesTable({id: current.value.id, sales_table: input}) : await salesService.createSalesTable(input)
      if (result.violations.length > 0) {
        v.sentKeys.value = keys
        v.setViolations(result.violations, 'sales_field')
        return undefined
      }
      if (result.sales_table) load(result.sales_table)
      return result.sales_table
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  // Разноска/отмена разноски открытой продажи; при успехе форма обновляется результатом
  async function runPosted(post: boolean): Promise<boolean> {
    const t = current.value
    if (busy.value || !t) return false
    busy.value = true
    try {
      const result = post ? await salesService.postSalesTable({id: t.id}) : await salesService.unpostSalesTable({id: t.id})
      if (result.violations.length > 0) {
        v.setViolations(result.violations, 'sales_field')
        return false
      }
      if (result.sales_table) load(result.sales_table)
      return true
    } catch (err) {
      dialogs.showError(err)
      return false
    } finally {
      busy.value = false
    }
  }

  /**
   * "Сохранить и разнести": сохранение как в submit, затем PostSalesTable. id - сохраненная продажа (если сохранение удалось),
   * posted - разноска прошла. При нарушениях разноски продажа остается сохраненной (current), нарушения привязаны к полям.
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
    headerCurrency, sumDigits, sumEditable, computedSumText, linesSumMinor, lineCurrency, stockCurrency, costDigitsOf, currencyMark, amountDigitsOf, qtyDigitsOf, unitCodeOf, isService,
    headerError, lineError, generalErrors: v.generalErrors, violations: v.violations,
    setNote, setDate, setTime, setLocation, setAccount, setAmountSum, setCounterparty, setItem, itemSources, loadItemStocks, onItemSelect, setQty, setAmount, setLineAccount, setStockAccount, setCost, addLine, removeLine,
    loadCounterparties: refs.loadCounterparties, loadLocations: refs.loadLocations, loadItems: refs.loadItems, loadAccounts: refs.loadAccounts,
    buildInput, submit, submitAndPost, post: () => runPosted(true), unpost: () => runPosted(false),
  }
}

