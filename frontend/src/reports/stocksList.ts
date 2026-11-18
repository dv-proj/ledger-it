import {computed, onScopeDispose, reactive, ref, shallowRef, watch} from 'vue'
import type {Currency, ItemGroup, ItemStock, Location} from '@/api/gen/ledger'
import {databaseService, itemGroupService, itemStockService, locationService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {formatMoney, formatQuantity} from '@/format/scaled'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {fullCodeText, groupOptions} from '@/items/groupOptions'
import {useShell} from '@/shell/store'

// Пауза после правки строки поиска перед повторным запросом
export const STOCK_SEARCH_DEBOUNCE_MS = 250

// Фильтры отчета: пустая строка - без ограничения
export interface StockFilter {
  locationId: string
  groupId: string
  currencyId: string
  search: string
  hideZero: boolean
}

export const emptyStockFilter = (): StockFilter => ({locationId: '', groupId: '', currencyId: '', search: '', hideZero: false})

// Строка таблицы: значения готовы к показу
export interface StockRow {
  key: string
  sku: string
  name: string
  group: string
  type: string
  location: string
  currency: string
  quantity: string
  amount: string
}

/** Строка остатка -> строка таблицы: количество делится на denom единицы, сумма - на denom валюты; десятичный разделитель и разделитель кодов - из настроек БД. */
export function toStockRow(s: ItemStock, decimalSeparator: string, codeSeparator: string): StockRow {
  return {
    key: `${s.item?.id ?? ''}/${s.location?.id ?? ''}/${s.currency?.id ?? ''}`,
    sku: s.item?.sku ?? '',
    name: s.item?.name ?? '',
    group: fullCodeText(s.item?.group_full_code ?? '', codeSeparator),
    type: s.type?.label ?? '',
    location: s.location ? [s.location.code, s.location.name].filter(Boolean).join(' ') : '',
    currency: s.currency?.id ?? '',
    quantity: formatQuantity(s.qty, s.unit, decimalSeparator),
    amount: formatMoney(s.amount, s.currency, decimalSeparator),
  }
}

/** Запрос остатков: пустые значения фильтра уходят как "0" (любое). */
export const toStockRequest = (f: StockFilter) => ({
  location_id: f.locationId || '0',
  item_group_id: f.groupId || '0',
  item_id: '0',
  currency_id: f.currencyId,
  search: f.search.trim(),
  hide_zero: f.hideZero,
})

// Состояние вкладки остатков: фильтры, справочники для них, таблица с сервера (только чтение)
export function useStocksList() {
  const dialogs = useDialogs()
  const shell = useShell()

  const filter = reactive<StockFilter>(emptyStockFilter())
  const stocks = shallowRef<ItemStock[]>([])
  const locations = ref<Location[]>([])
  const groups = ref<ItemGroup[]>([])
  const currencies = ref<Currency[]>([])
  const loading = ref(false)
  const loaded = ref(false)
  let loadSeq = 0

  const rows = computed(() => stocks.value.map((s) => toStockRow(s, shell.decimalSeparator.value, shell.codeSeparator.value)))
  // Варианты фильтров без пункта «все»: его показывает сам выбор (emptyLabel)
  const locationOptions = computed<PickerOption[]>(() => locations.value.map((l) => ({value: l.id, label: l.code, detail: l.name})))
  const groupChoices = computed(() => groupOptions(groups.value, shell.codeSeparator.value))
  const currencyOptions = computed<PickerOption[]>(() => currencies.value.map((c) => ({value: c.id, label: c.id, detail: c.name})))

  async function reload(): Promise<void> {
    const seq = ++loadSeq
    loading.value = true
    try {
      const res = await itemStockService.listItemStocks(toStockRequest(filter))
      if (seq !== loadSeq) return
      stocks.value = res.item_stocks
      loaded.value = true
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  // Справочники фильтров; при ошибке показывается сообщение, фильтр остается «все»
  async function loadFilters(): Promise<void> {
    try {
      const [l, g, c] = await Promise.all([locationService.listLocations({}), itemGroupService.listItemGroups({}), databaseService.listDatabaseCurrencies({})])
      locations.value = l.locations
      groups.value = g.item_groups
      currencies.value = c.currencies
    } catch (err) {
      dialogs.showError(err)
    }
  }

  async function init(): Promise<void> {
    await Promise.all([loadFilters(), reload()])
  }

  // Правка выбора и флажка перечитывает таблицу сразу, правка поиска - после паузы
  watch(() => [filter.locationId, filter.groupId, filter.currencyId, filter.hideZero], () => void reload())
  let timer: ReturnType<typeof setTimeout> | undefined
  const stopTimer = (): void => {
    if (timer !== undefined) clearTimeout(timer)
    timer = undefined
  }
  watch(() => filter.search, () => {
    stopTimer()
    timer = setTimeout(() => void reload(), STOCK_SEARCH_DEBOUNCE_MS)
  })
  onScopeDispose(stopTimer)

  // F5 и Enter в строке поиска: справочники фильтров тоже перечитываются
  async function refresh(): Promise<void> {
    stopTimer()
    await Promise.all([loadFilters(), reload()])
  }

  return {filter, rows, loading, loaded, locationOptions, groupChoices, currencyOptions, init, reload, refresh, loadFilters}
}
