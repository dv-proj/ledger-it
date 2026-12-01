import {computed, onScopeDispose, reactive, ref, shallowRef, watch} from 'vue'
import type {ItemLot, ItemLotEntry, ListItemLotsRequest} from '@/api/gen/itemlot'
import type {StockCurrency} from '@/api/gen/itemstock'
import {itemLotService, itemService} from '@/api/rpc'
import {reloadOnRevision} from '@/catalog/revisions'
import {violationText} from '@/catalog/violationText'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {useEnums} from '@/enums/store'
import {useI18n} from '@/i18n'
import {locationLabel} from '@/format/refs'
import {formatMoney, formatQuantity} from '@/format/scaled'
import {fullCodeText} from '@/items/groupOptions'
import {itemChoices, itemInfoOf, type ItemInfo, itemLabelText} from '@/items/itemOptions'
import {useShell} from '@/shell/store'

// Пауза после правки фильтра перед повторным запросом
export const ITEM_LOTS_FILTER_DEBOUNCE_MS = 250

// Фильтр списка партий: пустые значения - без ограничения
export interface ItemLotFilter {
  // номенклатура партии (id)
  itemId: string
  // типы операций-источников (множественный выбор)
  operationIds: string[]
}

const emptyFilter = (): ItemLotFilter => ({itemId: '', operationIds: []})

// Фильтр живет вместе с приложением (вкладка пересоздается при активации) и сбрасывается при смене БД
const filter = reactive<ItemLotFilter>(emptyFilter())

export function resetItemLotFilter(): void {
  Object.assign(filter, emptyFilter())
}

watch(useShell().dbPath, resetItemLotFilter)

/** Фильтр -> запрос списка партий. */
export const toItemLotsRequest = (f: ItemLotFilter): ListItemLotsRequest => ({item_ids: f.itemId ? [f.itemId] : [], operation_ids: [...f.operationIds], newest_first: false, location_id: '0'})

// Настройки показа строк: разделители, формат даты и времени, название типа операции
export interface LotRowFormat {
  decimalSeparator: string
  codeSeparator: string
  formatDateTime: (stamp: string) => string
  operationLabel: (id: string) => string
}

// Строка таблицы партий: значения готовы к показу
export interface ItemLotRow {
  id: string
  date: string
  item: string
  operation: string
  batchId: string
  batchDate: string
  batchNotes: string
  posted: boolean
  quantity: string
  amount: string
  // единица измерения номенклатуры: по ней показываются количества проводок партии
  unit: ItemLot['unit']
}

// Валюта суммы: пустой код - валюты нет (сумма не показывается)
const knownCurrency = (c: StockCurrency | undefined): StockCurrency | undefined => (c?.id ? c : undefined)

/** Партия -> строка таблицы; сумма остатка показывается только при известной валюте. */
export function toItemLotRow(l: ItemLot, fmt: LotRowFormat): ItemLotRow {
  const currency = knownCurrency(l.currency)
  const item: ItemInfo = {id: l.item?.id ?? '', sku: l.item?.sku ?? '', name: l.item?.name ?? '', groupCode: l.item?.group_full_code ?? '', unitCode: '', denom: 1}
  return {
    id: l.id,
    date: fmt.formatDateTime(l.date_time),
    item: itemLabelText(item, fmt.codeSeparator),
    operation: fmt.operationLabel(l.operation?.id ?? ''),
    batchId: l.batch_id,
    batchDate: fmt.formatDateTime(l.batch_date_time),
    batchNotes: l.batch_notes,
    posted: l.posted,
    quantity: formatQuantity(l.qty, l.unit, fmt.decimalSeparator),
    amount: currency ? formatMoney(l.amount, currency, fmt.decimalSeparator) : '',
    unit: l.unit,
  }
}

/**
 * Запрос партий номенклатуры для выбора в строке операции: сначала новые; остаток считается по складу строки
 * (locationId; '0' или пусто - без склада, остаток по всем складам, в выборе он не показывается).
 */
export const itemLotsOfItemRequest = (itemId: string, locationId = '0'): ListItemLotsRequest =>
  ({item_ids: [itemId], operation_ids: [], newest_first: true, location_id: locationId || '0'})

// Параметры окна выбора партии (PickRequest.context - строка): номенклатура и склад строки, операция строки
export interface LotPickContext {
  itemId: string
  // склад строки; пусто - не выбран (остаток партий не показывается)
  locationId: string
  // операция, которой принадлежит строка; пусто - еще не сохранена (партию нельзя создать)
  batchId: string
}

export const encodeLotPickContext = (c: LotPickContext): string => JSON.stringify(c)

export function decodeLotPickContext(s: string | undefined): LotPickContext {
  try {
    const c = JSON.parse(s ?? '') as Partial<LotPickContext>
    return {itemId: String(c.itemId ?? ''), locationId: String(c.locationId ?? ''), batchId: String(c.batchId ?? '')}
  } catch {
    return {itemId: s ?? '', locationId: '', batchId: ''}
  }
}

/**
 * Вариант выбора партии в строке операции: номер и дата партии в подписи; в пояснении - остаток на складе строки
 * (количество и сумма; withStock = false - склад не выбран, остаток не показывается) и операция-источник (тип, номер,
 * дата, примечание). Фильтр выбора ищет и по подписи, и по пояснению.
 */
export function itemLotOption(l: ItemLot, fmt: LotRowFormat, withStock = true): PickerOption {
  const r = toItemLotRow(l, fmt)
  const rest = withStock ? [r.quantity, r.amount].filter(Boolean).join(' / ') : ''
  const source = [r.operation, '№' + r.batchId, r.batchDate, r.batchNotes].filter(Boolean).join(' ')
  return {value: l.id, label: `№${l.id} ${r.date}`, detail: [rest, source].filter(Boolean).join(' · ')}
}

// Строка таблицы проводок партии
export interface LotEntryRow {
  id: string
  batchId: string
  date: string
  operation: string
  account: string
  location: string
  quantity: string
  amount: string
  note: string
}

/** Проводка партии -> строка таблицы; количество - в единице номенклатуры партии. */
export function toLotEntryRow(e: ItemLotEntry, unit: ItemLot['unit'], fmt: LotRowFormat): LotEntryRow {
  const currency = knownCurrency(e.currency)
  return {
    id: e.id,
    batchId: e.batch_id,
    date: fmt.formatDateTime(e.batch_date_time),
    operation: fmt.operationLabel(e.operation?.id ?? ''),
    account: e.account && e.account.id !== '0' ? [fullCodeText(e.account.full_code, fmt.codeSeparator), e.account.name].filter(Boolean).join(' ') : '',
    location: e.location && e.location.id !== '0' ? locationLabel(e.location) : '',
    quantity: formatQuantity(e.qty, unit, fmt.decimalSeparator),
    amount: currency ? formatMoney(e.amount, currency, fmt.decimalSeparator) : '',
    note: e.note,
  }
}

/** Текущие настройки показа: из настроек БД и справочника типов операций. */
export function useLotRowFormat(): () => LotRowFormat {
  const shell = useShell()
  const enums = useEnums()
  return () => ({
    decimalSeparator: shell.decimalSeparator.value,
    codeSeparator: shell.codeSeparator.value,
    formatDateTime: shell.formatDateTime,
    operationLabel: enums.operationLabel,
  })
}

// Состояние вкладки партий: фильтр, список с сервера (только чтение), выбор строки, варианты номенклатуры для фильтра
export function useItemLotsList() {
  const shell = useShell()
  const dialogs = useDialogs()
  const enums = useEnums()
  const {t} = useI18n()
  const rowFormat = useLotRowFormat()

  const lots = ref<ItemLot[]>([])
  const items = ref<ItemInfo[]>([])
  const selectedId = ref('')
  const loading = ref(false)
  const loaded = ref(false)
  let loadSeq = 0
  let loadedKey = ''

  // Строки пересчитываются при смене настроек и названий типов операций (вкладка справочника следит за ними)
  const rows = computed<ItemLotRow[]>(() => lots.value.map((l) => toItemLotRow(l, rowFormat())))
  const selected = computed(() => rows.value.find((r) => r.id === selectedId.value))
  const itemOptions = computed<PickerOption[]>(() => itemChoices(items.value, shell.codeSeparator.value))
  // Номенклатура с действующим способом FIFO: только для нее создаются партии (правило проверяет backend)
  const fifoItemOptions = computed<PickerOption[]>(() => itemChoices(items.value.filter((i) => i.fifo), shell.codeSeparator.value))
  // Типы операций фильтра - из справочника перечислений
  const operations = computed(() => enums.operations.value)

  async function reload(): Promise<void> {
    const seq = ++loadSeq
    const key = JSON.stringify(filter)
    loading.value = true
    try {
      const res = await itemLotService.listItemLots(toItemLotsRequest(filter))
      if (seq !== loadSeq) return
      lots.value = res.item_lots
      loadedKey = key
      loaded.value = true
      if (!lots.value.some((l) => l.id === selectedId.value)) selectedId.value = lots.value[0]?.id ?? ''
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  // Номенклатура для фильтра; перечитывается при изменении справочников номенклатуры
  const loadItems = reloadOnRevision(['items', 'itemGroups', 'units'], async (): Promise<void> => {
    try {
      items.value = (await itemService.listItems({item_group_id: '0', include_subgroups: true, search: ''})).items.map(itemInfoOf)
    } catch (err) {
      dialogs.showError(err)
    }
  })

  // Вкладка создается при каждой активации: номенклатура и партии читаются заново
  async function init(): Promise<void> {
    await Promise.all([loadItems(), reload()])
  }

  async function refresh(): Promise<void> {
    await Promise.all([loadItems(), reload()])
  }

  const select = (id: string): void => {
    selectedId.value = id
  }

  // Удаление выбранной партии непроведенной операции после подтверждения; нарушения (партию используют строки и т. п.) показываются окном
  async function removeSelected(): Promise<void> {
    const lot = selected.value
    if (!lot || lot.posted) return
    if (!(await dialogs.askConfirm(t('item_lots.delete.title'), t('item_lots.delete.text', {id: lot.id, item: lot.item}), t('dialog.delete')))) return
    try {
      const res = await itemLotService.deleteItemLot({id: lot.id})
      if (res.violations.length > 0) {
        dialogs.showMessage(t('item_lots.delete.violations_title'), res.violations.map(violationText).join('\n'))
        return
      }
    } catch (err) {
      dialogs.showError(err)
      return
    }
    await reload()
  }

  function move(delta: number): void {
    const list = rows.value
    if (list.length === 0) return
    const index = list.findIndex((r) => r.id === selectedId.value)
    const next = index < 0 ? (delta > 0 ? 0 : list.length - 1) : Math.min(Math.max(index + delta, 0), list.length - 1)
    selectedId.value = list[next]!.id
  }

  // Возвращает true, если клавиша обработана (Enter обрабатывает компонент)
  function onKey(key: string): boolean {
    if (key === 'ArrowDown') move(1)
    else if (key === 'ArrowUp') move(-1)
    else if (key === 'Home') selectedId.value = rows.value[0]?.id ?? ''
    else if (key === 'End') selectedId.value = rows.value[rows.value.length - 1]?.id ?? ''
    else return false
    return true
  }

  // Правка фильтра перезапрашивает список с небольшой задержкой
  let timer: ReturnType<typeof setTimeout> | undefined
  watch(filter, () => {
    clearTimeout(timer)
    if (JSON.stringify(filter) === loadedKey) return
    timer = setTimeout(() => void reload(), ITEM_LOTS_FILTER_DEBOUNCE_MS)
  })
  onScopeDispose(() => clearTimeout(timer))

  return {filter, rows, selected, selectedId, loading, loaded, itemOptions, fifoItemOptions, operations, init, reload, refresh, loadItems, select, onKey, removeSelected}
}

// Проводки партии для окна просмотра
export function useLotEntries(lotId: () => string, unit: () => ItemLot['unit']) {
  const dialogs = useDialogs()
  const rowFormat = useLotRowFormat()
  const entries = shallowRef<ItemLotEntry[]>([])
  const loaded = ref(false)
  const rows = computed<LotEntryRow[]>(() => entries.value.map((e) => toLotEntryRow(e, unit(), rowFormat())))

  async function load(): Promise<boolean> {
    try {
      entries.value = (await itemLotService.listItemLotEntries({lot_id: lotId()})).entries
      loaded.value = true
      return true
    } catch (err) {
      dialogs.showError(err)
      return false
    }
  }

  return {rows, loaded, load}
}
