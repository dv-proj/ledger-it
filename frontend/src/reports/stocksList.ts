import {computed, onScopeDispose, reactive, ref, shallowRef, watch} from 'vue'
import {currencyOption, locationLabel} from '@/format/refs'
import type {Account} from '@/api/gen/account'
import type {Currency} from '@/api/gen/common'
import type {ItemGroup} from '@/api/gen/itemgroup'
import type {ItemStock} from '@/api/gen/itemstock'
import type {Location} from '@/api/gen/location'
import {accountService, databaseService, itemGroupService, itemStockService, locationService} from '@/api/rpc'
import {reloadOnRevision} from '@/catalog/revisions'
import {useDialogs} from '@/dialogs/store'
import {formatMoney, formatQuantity} from '@/format/scaled'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {accountOptions} from '@/batches/accounts'
import {fullCodeText, groupOptions} from '@/items/groupOptions'
import {useShell} from '@/shell/store'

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
}

export const emptyStockFilter = (): StockFilter => ({locationId: '', groupId: '', currencyId: '', accountId: '', search: '', hideZero: false})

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
}

/** Строка остатка -> строка таблицы: количество делится на denom единицы, сумма - на denom валюты; десятичный разделитель и разделитель кодов - из настроек БД. */
export function toStockRow(s: ItemStock, decimalSeparator: string, codeSeparator: string): StockRow {
  return {
    // ключ остатка - номенклатура и склад; счет - счет склада
    key: `${s.item?.id ?? ''}/${s.location?.id ?? ''}`,
    sku: s.item?.sku ?? '',
    name: s.item?.name ?? '',
    group: fullCodeText(s.item?.group_full_code ?? '', codeSeparator),
    type: s.type?.label ?? '',
    location: locationLabel(s.location),
    account: s.account ? [fullCodeText(s.account.full_code, codeSeparator), s.account.name].filter(Boolean).join(' ') : '',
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
  account_id: f.accountId || '0',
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
  const accounts = ref<Account[]>([])
  const loading = ref(false)
  const loaded = ref(false)
  let loadSeq = 0

  const rows = computed(() => stocks.value.map((s) => toStockRow(s, shell.decimalSeparator.value, shell.codeSeparator.value)))
  // Варианты фильтров без пункта «все»: его показывает сам выбор (emptyLabel)
  const locationOptions = computed<PickerOption[]>(() => locations.value.map((l) => ({value: l.id, label: l.code, detail: l.name})))
  const groupChoices = computed(() => groupOptions(groups.value, shell.codeSeparator.value))
  const currencyOptions = computed<PickerOption[]>(() => currencies.value.map(currencyOption))

  const accountChoices = computed<PickerOption[]>(() => accountOptions(accounts.value, shell.codeSeparator.value).map((o) => ({value: o.id, label: o.code, detail: o.name})))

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
  const loadFilters = reloadOnRevision(['locations', 'itemGroups', 'currencies', 'accounts'], async (): Promise<void> => {
    try {
      const [l, g, c, a] = await Promise.all([locationService.listLocations({}), itemGroupService.listItemGroups({}), databaseService.listDatabaseCurrencies({}), accountService.listAccounts({})])
      locations.value = l.locations
      groups.value = g.item_groups
      currencies.value = c.currencies
      accounts.value = a.accounts
    } catch (err) {
      dialogs.showError(err)
    }
  })

  async function init(): Promise<void> {
    await Promise.all([loadFilters(), reload()])
  }

  // Правка выбора и флажка перечитывает таблицу сразу, правка поиска - после паузы
  watch(() => [filter.locationId, filter.groupId, filter.currencyId, filter.accountId, filter.hideZero], () => void reload())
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

  return {filter, rows, loading, loaded, locationOptions, groupChoices, currencyOptions, accountChoices, init, reload, refresh, loadFilters}
}
