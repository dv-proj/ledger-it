import {computed, ref} from 'vue'
import type {Account} from '@/api/gen/account'
import type {Batch, BatchLine} from '@/api/gen/batch'
import type {Violation} from '@/api/gen/common'
import type {Counterparty} from '@/api/gen/counterparty'
import type {Location} from '@/api/gen/location'
import {batchService, itemService, locationService} from '@/api/rpc'
import {reloadOnRevision} from '@/catalog/revisions'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {useDateTimeText} from '@/docform/dateTimeText'
import type {ViolationAction, ViolationItem} from '@/docform/violationReport'
import {counterpartyChoices as toCounterpartyChoices, counterpartyCode, counterpartyOptions, findCounterparty} from '@/counterparties/options'
import {formatScaled, limitQtyInput, parseScaled, scaledDigits} from '@/format/scaled'
import {itemChoices, itemInfoOf, itemInfoOfLine, type ItemInfo} from '@/items/itemOptions'
import {t, useI18n} from '@/i18n'
import {fractionDigits, formatMinor, limitAmountInput} from '@/rates/amount'
import {useShell} from '@/shell/store'
import {type AccountOption, accountChoices as toAccountChoices, accountOptions, findByCode} from './accounts'
import {useViolationContext} from './batchesList'
import {
  applyDefaultCounterparty, currencyTotals, emptyLine, ensureTrailingEmpty, fromSignedMinor, type GridLine, isEmptyLine, type LinePart, mapViolations, sentLines, toSignedMinor,
} from './lines'
import {lineAccountText} from './rows'
import {violationText} from './violationText'

// Тип операции: остался единственный, общая операция
export const DEFAULT_OPERATION = 'general'
// Знаков дроби, пока счет строки не выбран
const DEFAULT_DIGITS = 2
// id контрагента, которого нет: нераспознанный ввод backend отвергнет нарушением, а не молча сбросит выбор
const UNKNOWN_COUNTERPARTY_ID = '-1'

// Состояние и отправка редактора операции (создание, если batch не задан); без привязки к компоненту
export function useBatchForm(batch: Batch | undefined, accounts: () => readonly Account[], counterparties: () => readonly Counterparty[] = () => []) {
  const shell = useShell()
  const dialogs = useDialogs()
  const {language} = useI18n()
  const violationContext = useViolationContext(accounts)

  const options = computed(() => accountOptions(accounts(), shell.codeSeparator.value))
  const separator = (): string => shell.decimalSeparator.value
  const counterpartyOpts = computed(() => counterpartyOptions(counterparties(), shell.codeSeparator.value))
  // Места хранения и номенклатура для выбора в строках: загружаются один раз при открытии редактора и после работы с окнами справочников.
  // Записи, уже стоящие в строках операции, добавляются сразу: подпись видна и до окончания загрузки
  const locations = ref<Location[]>([])
  const items = ref<ItemInfo[]>([])
  const seededLocations = ref<Location[]>([])
  const seededItems = ref<ItemInfo[]>([])

  const batchId = ref(batch?.id ?? '0')
  const posted = ref(batch?.posted ?? false)
  // Автоматическая операция (is_auto): только просмотр, как у проведенной, но снять проведение нельзя
  const auto = batch?.is_auto ?? false
  const viewOnly = computed(() => posted.value || auto)
  const dateTime = useDateTimeText()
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

  const itemInfos = computed(() => {
    const byId = new Map(seededItems.value.map((i) => [i.id, i]))
    for (const i of items.value) byId.set(i.id, i)
    return [...byId.values()]
  })
  const itemInfoById = (id: string): ItemInfo | undefined => itemInfos.value.find((i) => i.id === id)
  // Знаков дроби количества: по единице номенклатуры строки
  const qtyDigitsOf = (line: {item: string}): number => scaledDigits(itemInfoById(line.item)?.denom ?? 1)
  const unitCodeOf = (line: {item: string}): string => itemInfoById(line.item)?.unitCode ?? ''
  const itemChoiceList = computed(() => itemChoices(itemInfos.value, shell.codeSeparator.value))
  const locationChoices = computed<PickerOption[]>(() => {
    const byId = new Map(seededLocations.value.map((l) => [l.id, l]))
    for (const l of locations.value) byId.set(l.id, l)
    return [...byId.values()].map((l) => ({value: l.id, label: l.code, detail: l.name}))
  })

  // Подписи для режима просмотра (проведенная операция показывается текстом)
  const locationText = (line: {location: string}): string => {
    const l = locationChoices.value.find((o) => o.value === line.location)
    return l ? [l.label, l.detail].filter(Boolean).join(' ') : ''
  }
  const itemText = (line: {item: string}): string => itemChoiceList.value.find((o) => o.value === line.item)?.label ?? ''

  const loadLocations = reloadOnRevision('locations', async (): Promise<void> => {
    try {
      locations.value = (await locationService.listLocations({})).locations
    } catch (err) {
      dialogs.showError(err)
    }
  })
  const loadItems = reloadOnRevision(['items', 'itemGroups', 'units'], async (): Promise<void> => {
    try {
      items.value = (await itemService.listItems({item_group_id: '0', include_subgroups: true, search: ''})).items.map(itemInfoOf)
    } catch (err) {
      dialogs.showError(err)
    }
  })

  const toGrid = (l: BatchLine): GridLine => {
    const digits = l.currency ? fractionDigits(l.currency.denom) : DEFAULT_DIGITS
    const code = options.value.find((o) => o.id === l.account_id)?.code ?? lineAccountText(l.account_full_code, '', shell.codeSeparator.value)
    const counterparty = l.counterparty && l.counterparty.id !== '0'
      ? (counterpartyOpts.value.find((o) => o.id === l.counterparty?.id)?.code ?? counterpartyCode(l.counterparty.full_code, shell.codeSeparator.value))
      : ''
    const item = l.item && l.item.id !== '0' ? l.item : undefined
    const info = item ? itemInfoOfLine(item) : undefined
    if (info && !seededItems.value.some((i) => i.id === info.id)) seededItems.value = [...seededItems.value, info]
    const loc = l.location && l.location.id !== '0' ? l.location : undefined
    if (loc && !seededLocations.value.some((x) => x.id === loc.id)) seededLocations.value = [...seededLocations.value, {...loc, has_stocks: false, has_operations: true, account: undefined, currency: undefined}]
    return {
      key: nextKey(), account: l.account_id === '0' ? '' : code, counterparty, ...fromSignedMinor(l.amount, digits, separator()),
      location: loc?.id ?? '', item: info?.id ?? '', // нулевое количество (переоценка) показывается пустым полем: пустое поле отправляется как 0
      qty: info && /[1-9]/.test(l.qty) ? formatScaled(l.qty, info.denom, separator()) : '',
      note: l.note,
    }
  }
  // Заполняет форму значениями операции (или текущим моментом и пустой таблицей для новой)
  function load(b: Batch | undefined): void {
    dateTime.set(b?.date_time)
    if (b) {
      batchId.value = b.id
      posted.value = b.posted
      notes.value = b.notes
      operationId.value = b.operation?.id ?? operationId.value
    }
    const all = b?.lines ?? []
    const grid = all.map(toGrid)
    // в режиме просмотра пустая строка не нужна
    lines.value = viewOnly.value ? grid : ensureTrailingEmpty(grid.length > 0 ? grid : [emptyLine(nextKey())], nextKey)
    violations.value = []
    sentKeys.value = []
    dismissed.value = new Set()
    autoCounterparty.clear()
  }
  load(batch)
  void loadLocations()
  void loadItems()

  const touch = (): void => {
    if (!viewOnly.value) lines.value = ensureTrailingEmpty(lines.value, nextKey)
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

  function setLocation(line: GridLine, id: string): void {
    line.location = id
    dismiss(line, 'location')
    touch()
  }

  // Смена номенклатуры: количество обрезается по знакам дроби новой единицы, при очистке номенклатуры сбрасывается
  function setItem(line: GridLine, id: string): void {
    line.item = id
    line.qty = id === '' ? '' : limitQtyInput(line.qty, qtyDigitsOf(line), separator())
    dismiss(line, 'item')
    dismiss(line, 'qty')
    touch()
  }

  function setQty(line: GridLine, text: string): void {
    line.qty = text
    dismiss(line, 'qty')
    touch()
  }

  // Примечание проводки (нарушений по нему нет)
  function setNote(line: GridLine, text: string): void {
    line.note = text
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

  // Варианты выбора счета: виртуальные видны, но недоступны (правило проверяет backend)
  const accountChoices = computed(() => toAccountChoices(options.value))
  // Полный код счета по id (после создания счета); пусто, если такого нет
  const accountCodeOf = (id: string): string => options.value.find((o) => o.id === id)?.code ?? ''

  const counterpartyChoices = computed(() => toCounterpartyChoices(counterpartyOpts.value))
  // Полный код контрагента по id (после выбора в окне справочника); пусто, если такого нет
  const counterpartyCodeOf = (id: string): string => counterpartyOpts.value.find((o) => o.id === id)?.code ?? ''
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
      const fmt = (v: string): string => formatMinor(v, digits, separator(), true)
      return {currency: t.currency.id, debit: fmt(t.debit), credit: fmt(t.credit), difference: fmt(t.difference), balanced: t.difference === '0'}
    })
  })

  const mapped = computed(() => mapViolations(violations.value, sentKeys.value))
  const textOf = (vs: readonly Violation[]): string => vs.map((v) => violationText(v, violationContext())).join(' ')
  // Ошибка поля строки (счет, сумма, контрагент, место хранения, номенклатура, количество); пусто, если ошибки нет или строка уже правилась
  function rowError(line: {key: number}, part: LinePart): string {
    if (dismissed.value.has(`${line.key}:${part}`)) return ''
    return textOf(mapped.value.rows.get(line.key)?.[part] ?? [])
  }
  const generalErrors = computed(() => {
    // зависимость от языка: тексты пересчитываются при его смене
    void language.value
    return mapped.value.general.map((v) => violationText(v, violationContext()))
  })

  // Нарушения с местом в форме (номер видимой строки, поле - часть строки) для окна сводки
  const violationItems = computed<ViolationItem[]>(() => {
    const ctx = violationContext()
    const rows = lines.value.flatMap((line, i) => {
      const entry = mapped.value.rows.get(line.key)
      if (!entry) return []
      return (Object.keys(entry) as LinePart[]).flatMap((part) =>
        dismissed.value.has(`${line.key}:${part}`) ? [] : entry[part].map((v) => ({text: violationText(v, ctx), field: part, line: i + 1})))
    })
    return [...rows, ...mapped.value.general.map((v) => ({text: violationText(v, ctx)}))]
  })
  // Действие, нарушения которого показаны: сохранение, проведение или снятие проведения
  const violationAction = ref<ViolationAction>('save')

  // id контрагента строки: '0' - не выбран; неизвестный текст - UNKNOWN_COUNTERPARTY_ID
  const counterpartyIdOf = (line: {counterparty: string}): string =>
    line.counterparty.trim() === '' ? '0' : (findCounterparty(counterpartyOpts.value, line.counterparty)?.id ?? UNKNOWN_COUNTERPARTY_ID)

  function buildInput() {
    const sent = sentLines(lines.value, (line) => ({
      accountId: accountOf(line)?.id ?? '0', digits: digitsOf(line), counterpartyId: counterpartyIdOf(line),
      locationId: line.location || '0', itemId: line.item || '0',
      // без номенклатуры количества нет; единица неизвестна только пока справочник не загружен - тогда qty уходит как целое
      qty: line.item === '' ? '0' : parseScaled(line.qty, itemInfoById(line.item)?.denom ?? 1, separator()),
    }), separator())
    return {
      keys: sent.keys,
      input: {id: batchId.value, date_time: dateTime.stamp.value ?? '0', notes: notes.value, operation_id: operationId.value, lines: sent.inputs},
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
    // нечитаемая дата не отправляется: поле помечено неверным
    if (!dateTime.valid.value) return false
    violationAction.value = 'save'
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
      violationAction.value = 'post'
      const res = await batchService.postBatch({id: batchId.value})
      return setViolations(res.violations, sentKeys.value)
    })

  // Снятие проведения: та же форма переходит в режим редактирования с возвращенной операцией
  const unpost = (): Promise<boolean> =>
    guard(async () => {
      violationAction.value = 'unpost'
      const res = await batchService.unpostBatch({id: batchId.value})
      if (res.violations.length > 0 || !res.batch) return setViolations(res.violations, [])
      load(res.batch)
      return true
    })

  return {
    batchId, posted, auto, viewOnly, dateTime: dateTime.text, dateTimeValid: dateTime.valid, dateTimeHint: dateTime.hint, notes, lines, busy, totals,
    generalErrors, violations, violationItems, violationAction, accountChoices, accountCodeOf, accountOf, digitsOf, rowError,
    setAccount, setCounterparty, counterpartyChoices, counterpartyCodeOf, counterpartyHint, setDebit, setCredit, removeLine, save, post, unpost,
    locationChoices, itemChoiceList, locationText, itemText, setLocation, setItem, setQty, setNote, qtyDigitsOf, unitCodeOf, loadLocations, loadItems,
  }
}
