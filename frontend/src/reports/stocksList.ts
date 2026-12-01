import {createReportInstances} from './reportInstances'
import {computed, nextTick, onScopeDispose, reactive, ref, shallowRef, watch} from 'vue'
import {currencyOption, locationLabel} from '@/format/refs'
import type {Account} from '@/api/gen/account'
import type {Currency} from '@/api/gen/common'
import type {ItemGroup} from '@/api/gen/itemgroup'
import type {ItemStock} from '@/api/gen/itemstock'
import type {Location} from '@/api/gen/location'
import {accountService, databaseService, itemGroupService, itemStockService, locationService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {formatMoney, formatQuantity} from '@/format/scaled'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {accountOptions} from '@/batches/accounts'
import {fullCodeText, groupOptions} from '@/items/groupOptions'
import {useShell} from '@/shell/store'
import {captureReportFormat, type ReportFormat} from './reportFormat'
import {boolFromCode, createParamsSaver, idCode, idFromCode, loadReportParams, type ReportParamCodes, stringFromCode} from './reportParams'

// Пауза после правки строки поиска перед повторным запросом
export const STOCK_SEARCH_DEBOUNCE_MS = 250

// Фильтры отчета: пустая строка - без ограничения
export interface StockFilter {
  locationId: string
  groupId: string
  currencyId: string
  accountId: string
  search: string
  hideZero: boolean
  // По партиям: строка на партию FIFO с датой партии и документом
  byLots: boolean
}

export const emptyStockFilter = (): StockFilter => ({locationId: '', groupId: '', currencyId: '', accountId: '', search: '', hideZero: false, byLots: false})

// Идентификатор отчета в сохраненных параметрах (report_params)
export const STOCKS_REPORT = 'item_stocks'

/** Фильтры -> коды для сохранения: id числами, валюта - кодом. */
export const toStockCodes = (f: StockFilter): ReportParamCodes => ({
  location_id: idCode(f.locationId),
  item_group_id: idCode(f.groupId),
  currency_id: f.currencyId || null,
  account_id: idCode(f.accountId),
  search: f.search,
  hide_zero: f.hideZero,
  by_lots: f.byLots,
})

/** Применяет сохраненные коды поверх фильтров; отсутствующие и неверные значения оставляют фильтр как есть. */
export function applyStockCodes(f: StockFilter, codes: Record<string, unknown>): void {
  const set = <K extends keyof StockFilter>(key: K, v: StockFilter[K] | undefined): void => {
    if (v !== undefined) f[key] = v
  }
  set('locationId', idFromCode(codes.location_id))
  set('groupId', idFromCode(codes.item_group_id))
  set('currencyId', stringFromCode(codes.currency_id))
  set('accountId', idFromCode(codes.account_id))
  set('search', stringFromCode(codes.search))
  set('hideZero', boolFromCode(codes.hide_zero))
  set('byLots', boolFromCode(codes.by_lots))
}

// Строка таблицы: значения готовы к показу
export interface StockRow {
  key: string
  sku: string
  name: string
  group: string
  type: string
  location: string
  account: string
  currency: string
  quantity: string
  amount: string
  // Дата партии и ее источник (документ либо операция без документа); пусто - строка без партии
  lotDate: string
  document: string
}

// Настройки показа строки остатка из снимка отчета
export type StockRowFormat = Pick<ReportFormat, 'decimalSeparator' | 'codeSeparator' | 'formatDateTime' | 't'>

/** Источник партии: документ ее операции («Закупка № 4») либо сама операция без документа. */
export function lotSourceText(lot: NonNullable<ItemStock['lot']>, t: ReportFormat['t']): string {
  const operation = lot.operation?.label ?? ''
  return lot.doc_id !== '0'
    ? t('stocks.lot.document', {operation, number: lot.doc_id})
    : t('stocks.lot.batch', {operation, number: lot.batch_id})
}

/** Строка остатка -> строка таблицы: количество делится на denom единицы, сумма - на denom валюты; разделители, формат даты и язык - из снимка настроек отчета. */
export function toStockRow(s: ItemStock, fmt: StockRowFormat): StockRow {
  const {decimalSeparator, codeSeparator} = fmt
  return {
    // ключ остатка - номенклатура, склад и партия (0 - без партии); счет - счет склада
    key: `${s.item?.id ?? ''}/${s.location?.id ?? ''}/${s.lot?.id ?? '0'}`,
    sku: s.item?.sku ?? '',
    name: s.item?.name ?? '',
    group: fullCodeText(s.item?.group_full_code ?? '', codeSeparator),
    type: s.type?.label ?? '',
    location: locationLabel(s.location),
    account: s.account ? [fullCodeText(s.account.full_code, codeSeparator), s.account.name].filter(Boolean).join(' ') : '',
    currency: s.currency?.id ?? '',
    quantity: formatQuantity(s.qty, s.unit, decimalSeparator),
    amount: formatMoney(s.amount, s.currency, decimalSeparator),
    lotDate: s.lot ? fmt.formatDateTime(s.lot.date_time) : '',
    document: s.lot ? lotSourceText(s.lot, fmt.t) : '',
  }
}

/** Запрос остатков: пустые значения фильтра уходят как "0" (любое). */
export const toStockRequest = (f: StockFilter) => ({
  location_id: f.locationId || '0',
  item_group_id: f.groupId || '0',
  item_id: '0',
  currency_id: f.currencyId,
  account_id: f.accountId || '0',
  search: f.search.trim(),
  hide_zero: f.hideZero,
  by_lots: f.byLots,
})

// Состояние вкладки остатков: фильтры, справочники для них, таблица с сервера (только чтение)
function createStocksList() {
  const dialogs = useDialogs()
  const shell = useShell()

  const filter = reactive<StockFilter>(emptyStockFilter())
  // Строки строятся при чтении таблицы по настройкам на этот момент: сформированный отчет не меняется до обновления пользователем
  const rows = shallowRef<StockRow[]>([])
  // Колонки партий показываются по режиму, в котором прочитана таблица (не по текущему флажку)
  const lotColumns = ref(false)
  const locations = ref<Location[]>([])
  const groups = ref<ItemGroup[]>([])
  const currencies = ref<Currency[]>([])
  const accounts = ref<Account[]>([])
  const loading = ref(false)
  const loaded = ref(false)
  let loadSeq = 0

  // Варианты фильтров без пункта «все»: его показывает сам выбор (emptyLabel)
  const locationOptions = computed<PickerOption[]>(() => locations.value.map((l) => ({value: l.id, label: l.code, detail: l.name})))
  const groupChoices = computed(() => groupOptions(groups.value, shell.codeSeparator.value))
  const currencyOptions = computed<PickerOption[]>(() => currencies.value.map(currencyOption))

  const accountChoices = computed<PickerOption[]>(() => accountOptions(accounts.value, shell.codeSeparator.value).map((o) => ({value: o.id, level: o.level, label: o.code, detail: o.name})))

  async function reload(): Promise<void> {
    const seq = ++loadSeq
    loading.value = true
    try {
      const byLots = filter.byLots
      const res = await itemStockService.listItemStocks(toStockRequest(filter))
      if (seq !== loadSeq) return
      const fmt = captureReportFormat()
      rows.value = res.item_stocks.map((s) => toStockRow(s, fmt))
      lotColumns.value = byLots
      loaded.value = true
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  // Справочники фильтров; при ошибке показывается сообщение, фильтр остается «все»
  // Справочники не отслеживаются: перечитываются по F5 (кнопке обновления) и после окна выбора
  async function loadFilters(): Promise<void> {
    try {
      const [l, g, c, a] = await Promise.all([locationService.listLocations({}), itemGroupService.listItemGroups({}), databaseService.listDatabaseCurrencies({}), accountService.listAccounts({})])
      locations.value = l.locations
      groups.value = g.item_groups
      currencies.value = c.currencies
      accounts.value = a.accounts
    } catch (err) {
      dialogs.showError(err)
    }
  }


  // Фильтры заполнены (по умолчанию, затем сохраненными): до этого правка фильтров таблицу не перечитывает
  let ready = false
  // Первое открытие вкладки уже загрузило данные
  let initialized = false
  // БД, для которой заполнены параметры: отложенная правка при закрытии вкладки сохраняется только в нее
  const dbPath = shell.dbPath.value
  const saver = createParamsSaver(STOCKS_REPORT, (err) => dialogs.showError(err))

  // При открытии фильтры - значения по умолчанию, поверх них - сохраненные; затем таблица
  async function init(): Promise<void> {
    if (initialized) return
    initialized = true
    Object.assign(filter, emptyStockFilter())
    const [saved] = await Promise.all([
      loadReportParams(STOCKS_REPORT).catch((err: unknown) => {
        dialogs.showError(err)
        return {}
      }),
      loadFilters(),
    ])
    applyStockCodes(filter, saved)
    saver.remember(toStockCodes(filter))
    // наблюдатели фильтров отрабатывают заполнение до готовности: таблица читается один раз ниже
    await nextTick()
    ready = true
    await reload()
  }

  // Правка выбора и флажка перечитывает таблицу сразу, правка поиска - после паузы
  watch(() => [filter.locationId, filter.groupId, filter.currencyId, filter.accountId, filter.hideZero, filter.byLots], () => {
    if (ready) void reload()
  })
  let timer: ReturnType<typeof setTimeout> | undefined
  const stopTimer = (): void => {
    if (timer !== undefined) clearTimeout(timer)
    timer = undefined
  }
  watch(() => filter.search, () => {
    if (!ready) return
    stopTimer()
    timer = setTimeout(() => void reload(), STOCK_SEARCH_DEBOUNCE_MS)
  })
  // Правка фильтров сохраняется в БД (после паузы)
  watch(filter, () => {
    if (ready) saver.schedule(toStockCodes(filter))
  }, {deep: true})
  onScopeDispose(() => {
    stopTimer()
    if (shell.dbPath.value === dbPath) saver.flush()
    else saver.cancel()
  })

  // F5 и Enter в строке поиска: справочники фильтров тоже перечитываются
  async function refresh(): Promise<void> {
    stopTimer()
    await Promise.all([loadFilters(), reload()])
  }

  return {filter, rows, lotColumns, loading, loaded, locationOptions, groupChoices, currencyOptions, accountChoices, init, reload, refresh, loadFilters}
}

// Состояние вкладки живет вместе с экземпляром отчета (до закрытия вкладки): при переключении вкладок ничего не перечитывается
const views = createReportInstances(createStocksList)

export const useStocksList = (instanceId: string): ReturnType<typeof createStocksList> => views.get(instanceId)

/** Освобождает состояние экземпляра отчета (закрытие вкладки). */
export const disposeStocksList = (instanceId: string): void => views.dispose(instanceId)
