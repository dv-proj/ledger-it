import {computed, ref} from 'vue'
import type {AccountRef, Currency} from '@/api/gen/common'
import type {SalesLine, SalesTable, SalesTableInput} from '@/api/gen/sales'
import {salesService} from '@/api/rpc'
import {minorText, refId} from '@/docform/fields'
import {useDateTimeText} from '@/docform/dateTimeText'
import {useDocReferences} from '@/docform/refs'
import {useTrailingEmptyLine} from '@/docform/trailing'
import {useTwoSums} from '@/docform/twoSums'
import {counterpartyCode} from '@/counterparties/options'
import {useDocViolations} from '@/docform/violations'
import type {ItemStock} from '@/api/gen/itemstock'
import {itemStockService} from '@/api/rpc'
import type {PickerOption, PickerSource} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {formatMoney, formatScaled, limitQtyInput, parseScaled, scaledDigits} from '@/format/scaled'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {itemStockOptions} from '@/invent/writeoffStocks'
import {itemChoices, itemInfoOfLine} from '@/items/itemOptions'
import {useShell} from '@/shell/store'

// Знаков дроби суммы, пока счет не выбран
const DEFAULT_DIGITS = 2

// Поля шапки и строки, к которым привязываются нарушения backend (имена полей API)
export type SalesHeaderField = 'date_time' | 'counterparty_id' | 'location_id' | 'account_id' | 'location_amount'
const HEADER_FIELDS: readonly SalesHeaderField[] = ['date_time', 'counterparty_id', 'location_id', 'account_id', 'location_amount']
export type SalesLineField = 'item_id' | 'qty' | 'amount'
const LINE_FIELDS: readonly SalesLineField[] = ['item_id', 'qty', 'amount']

// Строка сетки в редакторе: значения полей как их ввел пользователь
export interface SalesGridLine {
  key: number
  // id номенклатуры; '' - не выбрана
  item: string
  // количество в единицах измерения номенклатуры
  qty: string
  // выручка в целых единицах валюты счета шапки
  amount: string
  // Вычислено backend (только чтение, из сохраненной продажи): счет дохода, себестоимость с валютой (до разноски пусто), счет себестоимости
  incomeText: string
  costText: string
  costAccountText: string
}

export const emptySalesLine = (key: number): SalesGridLine => ({key, item: '', qty: '', amount: '', incomeText: '', costText: '', costAccountText: ''})
const isEmptyLine = (l: SalesGridLine): boolean => l.item === '' && l.qty.trim() === '' && l.amount.trim() === ''

/**
 * Состояние и отправка формы продажи (создание, если sales не задана, иначе изменение); без привязки к компоненту.
 * Правила проверки живут на backend: форма отправляет значения и показывает нарушения. Строка - номенклатура, количество и выручка в
 * валюте счета шапки H; счета и себестоимость вычисляет backend. Сумма в валюте счета склада (location_amount) - docform/twoSums.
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
  const dateTime = useDateTimeText()
  const note = ref('')
  const counterparty = ref('')
  const location = ref('')
  // Счет оплаты шапки (дебет); '' - не задан (backend подставит счет списания контрагента)
  const account = ref('')
  const lines = ref<SalesGridLine[]>([])
  const busy = ref(false)
  let keyCounter = 0
  const nextKey = (): number => ++keyCounter
  let defaultsSeq = 0

  const v = useDocViolations({tr, headerFields: HEADER_FIELDS, lineFields: LINE_FIELDS, lineKeys: () => lines.value.map((l) => l.key)})
  const {headerError: headerErrorOf, lineError: lineErrorOf} = v
  const headerError = (field: SalesHeaderField): string => headerErrorOf(field)
  const lineError = (line: {key: number}, field: SalesLineField): string => lineErrorOf(line, field)

  // --- валюты и суммы ---
  const headerCurrency = computed(() => currencyOfAccount(account.value))
  const locationCurrency = computed(() => refs.currencyOfLocation(location.value))
  const amountDenom = (): number => headerCurrency.value?.denom ?? 100
  const amountDigits = computed(() => (headerCurrency.value ? scaledDigits(headerCurrency.value.denom) : DEFAULT_DIGITS))
  const qtyDigitsOf = (line: {item: string}): number => scaledDigits(itemInfoById(line.item)?.denom ?? 1)
  const unitCodeOf = (line: {item: string}): string => itemInfoById(line.item)?.unitCode ?? ''
  const isService = (line: {item: string}): boolean => itemInfoById(line.item)?.service === true
  const currencyMark = (c: Currency | undefined): string => (c ? c.symbol || c.id : '')
  // Сумма выручки строк в минимальных единицах валюты шапки (BigInt, без чисел с плавающей точкой)
  const linesSumMinor = computed(() =>
    lines.value.reduce((sum, l) => sum + BigInt(parseScaled(l.amount, amountDenom(), separator())), 0n).toString())
  const linesSumText = computed(() => formatScaled(linesSumMinor.value, amountDenom(), separator(), true))
  const sums = useTwoSums({
    primary: () => headerCurrency.value, second: () => locationCurrency.value, linesSum: () => linesSumMinor.value, dateTime: () => dateTime.stamp.value,
    editable: () => !viewOnly.value, decimalSeparator: separator, onError: (err) => dialogs.showError(err),
  })

  // --- заполнение формы из продажи ---
  const accountRefText = (a: AccountRef | undefined): string => (a && a.id !== '0' ? `${counterpartyCode(a.full_code, shell.codeSeparator.value)} ${a.name}`.trim() : '')
  const toGrid = (l: SalesLine, currency: Currency | undefined): SalesGridLine => {
    const info = l.item ? {...itemInfoOfLine(l.item), service: l.item.type?.id === 'service'} : undefined
    refs.seedItem(info)
    return {
      key: nextKey(), item: info?.id ?? '', qty: info ? minorText(l.qty, info.denom, separator()) : '',
      amount: minorText(l.amount, currency?.denom, separator()),
      // себестоимость до разноски (0) показывается пустой
      incomeText: accountRefText(l.account), costText: /[1-9]/.test(l.cost) ? formatMoney(l.cost, l.stock_currency, separator()) : '', costAccountText: accountRefText(l.cost_account),
    }
  }

  // Заполняет форму значениями продажи (или текущим моментом и одной пустой строкой для новой)
  function load(t: SalesTable | undefined): void {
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
    lines.value = grid.length > 0 || posted.value ? grid : [emptySalesLine(nextKey())]
    if (t) sums.load(t.location_amount, t.amount_sum, t.currency?.id ?? '', t.location_currency?.id ?? '')
    v.violations.value = []
    v.sentKeys.value = grid.map((g) => g.key)
  }
  load(sales)
  refs.loadAll()
  useTrailingEmptyLine(lines, {isEmpty: isEmptyLine, create: () => emptySalesLine(nextKey()), enabled: () => !viewOnly.value})

  // --- правка полей ---
  const setNote = (value: string): void => void (note.value = value)
  const setDateTime = (value: string): void => {
    dateTime.text.value = value
    v.clearHeader('date_time')
  }
  const setAccount = (id: string): void => {
    account.value = id
    v.clearHeader('account_id')
    v.clearHeader('location_amount')
  }
  const setLocation = (id: string): void => {
    location.value = id
    v.clearHeader('location_id')
    v.clearHeader('location_amount')
  }
  const setLocationAmount = (value: string): void => {
    sums.set(value)
    v.clearHeader('location_amount')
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

  // Смена контрагента подставляет счет расчетов по умолчанию в пустой счет шапки (по ответу API; ввод пользователя не затирается)
  async function setCounterparty(id: string): Promise<void> {
    counterparty.value = id
    v.clearHeader('counterparty_id')
    if (viewOnly.value || id === '') return
    const seq = ++defaultsSeq
    try {
      const res = await salesService.resolveSalesDefaults({counterparty_id: id})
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

  // Выбор номенклатуры: значения, вычисленные для прежней номенклатуры, больше не показываются (их вычислит backend)
  function setItem(line: SalesGridLine, id: string): void {
    if (line.item !== id) {
      line.incomeText = ''
      line.costText = ''
      line.costAccountText = ''
    }
    line.item = id
    v.clearLine(line, 'item_id')
    line.qty = limitQtyInput(line.qty, qtyDigitsOf(line), separator())
  }
  function setQty(line: SalesGridLine, value: string): void {
    line.qty = limitQtyInput(value, qtyDigitsOf(line), separator())
    v.clearLine(line, 'qty')
  }
  function setAmount(line: SalesGridLine, value: string): void {
    line.amount = value
    v.clearLine(line, 'amount')
  }
  const addLine = (): void => void lines.value.push(emptySalesLine(nextKey()))
  function removeLine(key: number): void {
    lines.value = lines.value.filter((l) => l.key !== key)
  }

  // Отправляемые значения: количество - в минимальных единицах единицы номенклатуры, выручка - валюты счета шапки, вторая сумма - валюты склада (BigInt)
  function buildInput(): {input: SalesTableInput; keys: number[]} {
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
        })),
      },
    }
  }

  // Сохраненная продажа или undefined (нарушения показаны у полей либо показана ошибка); при нарушениях диалог остается открытым
  async function submit(): Promise<SalesTable | undefined> {
    if (busy.value || viewOnly.value || !dateTime.valid.value) return undefined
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
    current, posted, viewOnly, busy, tr, dateTime: dateTime.text, dateTimeValid: dateTime.valid, dateTimeHint: dateTime.hint, note, counterparty, location, account, lines,
    accountChoices: refs.accountChoices, counterpartyChoices: refs.counterpartyChoices, locationChoices: refs.locationChoices, itemChoiceList: refs.itemChoiceList,
    accountText: refs.accountText, counterpartyText: refs.counterpartyText, locationText: refs.locationText, itemText: refs.itemText,
    locationAccountText: computed(() => refs.locationAccountText(location.value)),
    headerCurrency, locationCurrency, linesSumMinor, linesSumText, sums, currencyMark, amountDigits, qtyDigitsOf, unitCodeOf, isService,
    headerError, lineError, generalErrors: v.generalErrors, violations: v.violations, violationItems: v.items,
    setNote, setDateTime, setLocation, setAccount, setLocationAmount, setCounterparty, setItem, itemSources, loadItemStocks, setQty, setAmount, addLine, removeLine,
    loadCounterparties: refs.loadCounterparties, loadLocations: refs.loadLocations, loadItems: refs.loadItems, loadAccounts: refs.loadAccounts,
    buildInput, submit, submitAndPost, post: () => runPosted(true), unpost: () => runPosted(false),
  }
}

