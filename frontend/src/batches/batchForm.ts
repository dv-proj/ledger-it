import {computed, ref, watch} from 'vue'
import type {Account} from '@/api/gen/account'
import type {Batch, BatchLine} from '@/api/gen/batch'
import type {Violation} from '@/api/gen/common'
import type {AnalyticSet} from '@/api/gen/analytic'
import type {ItemLot} from '@/api/gen/itemlot'
import type {Location} from '@/api/gen/location'
import {batchService, itemLotService, itemService, locationService} from '@/api/rpc'
import {reloadOnRevision} from '@/catalog/revisions'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {useDateTimeText} from '@/docform/dateTimeText'
import type {ViolationAction, ViolationItem} from '@/docform/violationReport'
import {analyticSetChoices as toAnalyticSetChoices, analyticSetCode, analyticSetOptions, findAnalyticSet} from '@/analytics/setOptions'
import {formatScaled, limitQtyInput, parseScaled, scaledDigits} from '@/format/scaled'
import {itemChoices, itemInfoOf, itemInfoOfLine, type ItemInfo} from '@/items/itemOptions'
import {itemLotOption, itemLotsOfItemRequest, useLotRowFormat} from '@/itemlots/itemLotsList'
import {lotNumberText} from './rows'
import {useI18n} from '@/i18n'
import {fractionDigits, formatMinor, limitAmountInput} from '@/rates/amount'
import {useShell} from '@/shell/store'
import {type AccountOption, accountChoices as toAccountChoices, accountOptions, findByCode} from './accounts'
import {useViolationContext} from './batchesList'
import {
  applyDefaultAnalyticSet, currencyTotals, emptyLine, ensureTrailingEmpty, fromSignedMinor, type GridLine, isEmptyLine, type LinePart, mapViolations, sentLines, toSignedMinor,
} from './lines'
import {lineAccountText} from './rows'
import {violationText} from './violationText'

// Тип операции: остался единственный, общая операция
export const DEFAULT_OPERATION = 'general'
// Знаков дроби, пока счет строки не выбран
const DEFAULT_DIGITS = 2
// id набора аналитик, которого нет: нераспознанный ввод backend отвергнет нарушением, а не молча сбросит выбор
const UNKNOWN_ANALYTIC_SET_ID = '-1'

// Состояние и отправка редактора операции (создание, если batch не задан); без привязки к компоненту
export function useBatchForm(batch: Batch | undefined, accounts: () => readonly Account[], analyticSets: () => readonly AnalyticSet[] = () => []) {
  const shell = useShell()
  const dialogs = useDialogs()
  const {language} = useI18n()
  const violationContext = useViolationContext(accounts)

  const options = computed(() => accountOptions(accounts(), shell.codeSeparator.value))
  const separator = (): string => shell.decimalSeparator.value
  const analyticSetOpts = computed(() => analyticSetOptions(analyticSets(), shell.codeSeparator.value))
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
  // Ключи строк и сторон, где набор аналитик подставлен автоматически и пользователь его не менял
  const autoAnalyticSet = new Set<number>()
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
  // Подпись партии FIFO строки в режиме просмотра
  const lotText = (line: {lot: string}): string => lotNumberText(line.lot)

  // Партия FIFO строки: выбирается только у номенклатуры с действующим способом FIFO (правила проверяет backend)
  const lotEnabled = (line: {item: string}): boolean => !!itemInfoById(line.item)?.fifo
  // Партии номенклатуры для выбора (сначала новые) с остатком по складу строки: читаются при появлении в строках
  // FIFO-номенклатуры (или смене ее склада) и после окна партий. Ключ - номенклатура и склад строки (склад не выбран -
  // остаток не показывается)
  const itemLots = ref(new Map<string, ItemLot[]>())
  const lotRowFormat = useLotRowFormat()
  const lotKey = (line: {item: string; location: string}): string => `${line.item}|${line.location}`
  async function loadLots(targets: readonly {item: string; location: string}[]): Promise<void> {
    if (targets.length === 0) return
    try {
      const loaded = await Promise.all(targets.map(async (tg) => [lotKey(tg), (await itemLotService.listItemLots(itemLotsOfItemRequest(tg.item, tg.location))).item_lots] as const))
      const next = new Map(itemLots.value)
      for (const [key, list] of loaded) next.set(key, list)
      itemLots.value = next
    } catch (err) {
      dialogs.showError(err)
    }
  }
  // Варианты партии строки; выбранная партия, которой нет в списке, показывается номером
  function lotChoices(line: GridLine): PickerOption[] {
    const fmt = lotRowFormat()
    const options = (itemLots.value.get(lotKey(line)) ?? []).map((l) => itemLotOption(l, fmt, line.location !== ''))
    if (line.lot !== '' && !options.some((o) => o.value === line.lot)) options.unshift({value: line.lot, label: lotNumberText(line.lot)})
    return options
  }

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
    const analyticSet = l.analytic_set && l.analytic_set.id !== '0'
      ? (analyticSetOpts.value.find((o) => o.id === l.analytic_set?.id)?.code ?? analyticSetCode(l.analytic_set.code, shell.codeSeparator.value))
      : ''
    const item = l.item && l.item.id !== '0' ? l.item : undefined
    const info = item ? itemInfoOfLine(item) : undefined
    if (info && !seededItems.value.some((i) => i.id === info.id)) seededItems.value = [...seededItems.value, info]
    const loc = l.location && l.location.id !== '0' ? l.location : undefined
    if (loc && !seededLocations.value.some((x) => x.id === loc.id)) seededLocations.value = [...seededLocations.value, {...loc, has_stocks: false, has_operations: true, account: undefined, currency: undefined}]
    return {
      key: nextKey(), account: l.account_id === '0' ? '' : code, analyticSet, ...fromSignedMinor(l.amount, digits, separator()),
      location: loc?.id ?? '', item: info?.id ?? '', // нулевое количество (переоценка) показывается пустым полем: пустое поле отправляется как 0
      qty: info && /[1-9]/.test(l.qty) ? formatScaled(l.qty, info.denom, separator()) : '',
      note: l.note,
      lot: info && l.item_lot_id !== '0' ? l.item_lot_id : '',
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
    autoAnalyticSet.clear()
  }
  load(batch)
  void loadLocations()
  void loadItems()
  // FIFO-номенклатура и склады строк редактируемой операции: партии новой пары (номенклатура, склад) читаются сразу
  const fifoLotTargets = computed(() => {
    const byKey = new Map<string, {item: string; location: string}>()
    if (!viewOnly.value) for (const l of lines.value) if (l.item !== '' && lotEnabled(l)) byKey.set(lotKey(l), {item: l.item, location: l.location})
    return byKey
  })
  watch(fifoLotTargets, (targets) => void loadLots([...targets].filter(([key]) => !itemLots.value.has(key)).map(([, tg]) => tg)), {immediate: true})
  // Создать партии автоматически при сохранении: состояние формы, в БД не хранится; по умолчанию выключено
  const createLots = ref(false)

  const touch = (): void => {
    if (!viewOnly.value) lines.value = ensureTrailingEmpty(lines.value, nextKey)
  }
  const dismiss = (line: {key: number}, part: LinePart): void => {
    dismissed.value = new Set(dismissed.value).add(`${line.key}:${part}`)
  }

  // Действующий набор аналитик по умолчанию выбранного счета (подставляется в строку при выборе счета)
  function defaultAnalyticSetText(line: WithAccount): string {
    const account = accountOf(line)
    if (!account || account.defaultAnalyticSetCode === '') return ''
    return analyticSetCode(account.defaultAnalyticSetCode, shell.codeSeparator.value)
  }
  // Применяет подстановку после смены счета строки
  function fillAnalyticSet(line: WithAccount & {key: number; analyticSet: string}): void {
    const r = applyDefaultAnalyticSet(line.analyticSet, autoAnalyticSet.has(line.key), defaultAnalyticSetText(line))
    line.analyticSet = r.text
    if (r.auto) autoAnalyticSet.add(line.key)
    else autoAnalyticSet.delete(line.key)
  }

  function setAccount(line: GridLine, text: string): void {
    line.account = text
    // смена валюты может уменьшить число знаков дроби: введенная сумма обрезается
    const digits = digitsOf(line)
    line.debit = limitAmountInput(line.debit, digits, separator())
    line.credit = limitAmountInput(line.credit, digits, separator())
    fillAnalyticSet(line)
    dismiss(line, 'account')
    touch()
  }

  function setAnalyticSet(line: GridLine, text: string): void {
    line.analyticSet = text
    autoAnalyticSet.delete(line.key)
    dismiss(line, 'analyticSet')
    touch()
  }

  function setLocation(line: GridLine, id: string): void {
    line.location = id
    dismiss(line, 'location')
    touch()
  }

  // Смена номенклатуры: количество обрезается по знакам дроби новой единицы, при очистке номенклатуры сбрасывается;
  // партия прежней номенклатуры сбрасывается
  function setItem(line: GridLine, id: string): void {
    if (id !== line.item) line.lot = ''
    line.item = id
    line.qty = id === '' ? '' : limitQtyInput(line.qty, qtyDigitsOf(line), separator())
    dismiss(line, 'item')
    dismiss(line, 'qty')
    touch()
  }

  function setLot(line: GridLine, id: string): void {
    line.lot = id
    dismiss(line, 'lot')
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

  const analyticSetChoices = computed(() => toAnalyticSetChoices(analyticSetOpts.value))
  // Код набора аналитик по id (после выбора в окне справочника); пусто, если такого нет
  const analyticSetCodeOf = (id: string): string => analyticSetOpts.value.find((o) => o.id === id)?.code ?? ''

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
  // Ошибка поля строки (счет, сумма, набор аналитик, место хранения, номенклатура, количество); пусто, если ошибки нет или строка уже правилась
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

  // id набора аналитик строки: '0' - не выбран; неизвестный текст - UNKNOWN_ANALYTIC_SET_ID
  const analyticSetIdOf = (line: {analyticSet: string}): string =>
    line.analyticSet.trim() === '' ? '0' : (findAnalyticSet(analyticSetOpts.value, line.analyticSet)?.id ?? UNKNOWN_ANALYTIC_SET_ID)

  function buildInput() {
    const sent = sentLines(lines.value, (line) => ({
      accountId: accountOf(line)?.id ?? '0', digits: digitsOf(line), analyticSetId: analyticSetIdOf(line),
      locationId: line.location || '0', itemId: line.item || '0',
      // без номенклатуры количества нет; единица неизвестна только пока справочник не загружен - тогда qty уходит как целое
      qty: line.item === '' ? '0' : parseScaled(line.qty, itemInfoById(line.item)?.denom ?? 1, separator()),
      lotId: line.item === '' || line.lot === '' ? '0' : line.lot,
    }), separator())
    return {
      keys: sent.keys,
      input: {
        id: batchId.value, date_time: dateTime.stamp.value ?? '0', notes: notes.value, operation_id: operationId.value, lines: sent.inputs,
        create_lots: createLots.value,
      },
    }
  }

  function setViolations(list: Violation[], keys: number[]): boolean {
    violations.value = list
    sentKeys.value = keys
    dismissed.value = new Set()
    return list.length === 0
  }

  // После сохранения с create_lots строки операции получили новые партии: они подставляются в строки таблицы (сохраненные
  // строки идут в порядке отправленных) и список партий перечитывается
  async function applyCreatedLots(saved: Batch, keys: readonly number[]): Promise<void> {
    if (saved.lines.length !== keys.length) {
      load(saved)
    } else {
      keys.forEach((key, i) => {
        const line = lines.value.find((l) => l.key === key)
        const lot = saved.lines[i]!.item_lot_id
        if (line && line.item !== '' && lot !== '0') line.lot = lot
      })
    }
    await loadLots([...fifoLotTargets.value.values()])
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
      if (input.create_lots) await applyCreatedLots(res.batch, keys)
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
    setAccount, setAnalyticSet, analyticSetChoices, analyticSetCodeOf, setDebit, setCredit, removeLine, save, post, unpost,
    locationChoices, itemChoiceList, locationText, itemText, setLocation, setItem, setQty, setNote, qtyDigitsOf, unitCodeOf, loadLocations, loadItems,
    lotText, lotEnabled, lotChoices, setLot, loadLots, createLots,
  }
}
