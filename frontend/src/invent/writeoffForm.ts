import {computed, reactive} from 'vue'
import type {Currency} from '@/api/gen/common'
import type {InventJournal} from '@/api/gen/invent'
import type {ItemStock} from '@/api/gen/itemstock'
import {itemStockService} from '@/api/rpc'
import type {PickerOption, PickerSource} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {formatScaled, parseScaled} from '@/format/scaled'
import {itemChoices} from '@/items/itemOptions'
import {CORRECTION_OPERATION, type InventGridLine, TRANSFER_OPERATION, useInventForm, WRITEOFF_OPERATION} from './inventForm'
import {accountStockOptions, itemStockOptions, proposeAmount, stockKey} from './writeoffStocks'

// Остатки, загруженные для выпадающих списков строки: номенклатура (по месту и счету строки) и счета (по номенклатуре и месту)
interface LineStocks {
  items: ItemStock[]
  accounts: ItemStock[]
}

// Состояние и отправка формы журнала, уменьшающего остаток (списание, перемещение): общая часть - useInventForm, здесь остатки (источники выбора)
// и автоподбор суммы строки. У перемещения счет строки - всегда счет источника шапки (effectiveAccount), собственного счета у строки нет
export function useStockOutForm(journal: InventJournal | undefined, operation: string) {
  const base = useInventForm(journal, operation)
  const transfer = (journal?.operation?.id || operation) === TRANSFER_OPERATION
  const correction = (journal?.operation?.id || operation) === CORRECTION_OPERATION
  const dialogs = useDialogs()
  const {location, viewOnly} = base

  // Остатки списков выбора по ключу строки
  const lineStocks = reactive<Record<number, LineStocks>>({})
  // Остатки (номенклатура + счет) для автоподбора суммы: ключ - место, номенклатура, счет
  const stockCache = new Map<string, ItemStock | undefined>()
  const seq = new Map<number, number>()

  async function fetchStocks(req: {item_id?: string; account_id?: string}): Promise<ItemStock[]> {
    if (location.value === '') return []
    try {
      const res = await itemStockService.listItemStocks({
        location_id: location.value, item_group_id: '0', item_id: req.item_id ?? '0', currency_id: '', search: '', hide_zero: true, account_id: req.account_id ?? '0',
      })
      return res.item_stocks
    } catch (err) {
      dialogs.showError(err)
      return []
    }
  }

  const slot = (line: InventGridLine): LineStocks => (lineStocks[line.key] ??= {items: [], accounts: []})

  // Открыт список номенклатуры строки: остатки места хранения (с учетом действующего счета строки, если он есть)
  async function loadItemStocks(line: InventGridLine): Promise<void> {
    const found = await fetchStocks({account_id: base.effectiveAccount(line) || '0'})
    slot(line).items = found
  }
  // Открыт список счетов строки: остатки ее номенклатуры в месте хранения
  async function loadAccountStocks(line: InventGridLine): Promise<void> {
    const found = line.item === '' ? [] : await fetchStocks({item_id: line.item})
    slot(line).accounts = found
  }

  // --- источники окон выбора ---
  const catalogItems = computed(() => itemChoices(base.itemInfos.value.filter((i) => !i.service), base.codeSeparator()))
  const itemSources = (line: InventGridLine): PickerSource[] => [
    {id: 'stocks', label: base.tr('picker.source.stocks'), options: itemStockOptions(lineStocks[line.key]?.items ?? [], base.codeSeparator(), base.separator())},
    {id: 'catalog', label: base.tr('picker.source.catalog'), options: catalogItems.value},
  ]
  const accountSources = (line: InventGridLine): PickerSource[] => [
    {id: 'stocks', label: base.tr('picker.source.stocks'), options: accountStockOptions(lineStocks[line.key]?.accounts ?? [], base.codeSeparator(), base.separator())},
    {id: 'catalog', label: base.tr('picker.source.catalog'), options: base.accountChoices.value},
  ]

  // --- автоподбор суммы ---
  async function stockOf(item: string, account: string): Promise<ItemStock | undefined> {
    const key = `${location.value}:${item}:${account}`
    if (stockCache.has(key)) return stockCache.get(key)
    const found = (await fetchStocks({item_id: item, account_id: account})).find((s) => stockKey(s) === `${item}:${account}`)
    stockCache.set(key, found)
    return found
  }

  /**
   * Подставляет в строку предлагаемую сумму: round(остаток.amount * qty / остаток.qty), при qty, равном всему остатку, - весь остаток.
   * Сумма, введенная пользователем, не затирается; без остатка или количества сумма очищается.
   */
  async function propose(line: InventGridLine): Promise<void> {
    if (viewOnly.value || line.amountManual) return
    const mine = (seq.get(line.key) ?? 0) + 1
    seq.set(line.key, mine)
    const item = line.item
    // Действующий счет: N/O счет остатка шапки или счет строки
    const account = base.effectiveAccount(line)
    const stock = item !== '' && account !== '' && line.qty.trim() !== '' && location.value !== '' ? await stockOf(item, account) : undefined
    // за время запроса строка изменилась или сумму ввели вручную
    if (seq.get(line.key) !== mine || line.amountManual || line.item !== item || base.effectiveAccount(line) !== account) return
    const qtyMinor = parseScaled(line.qty, base.itemInfoById(item)?.denom ?? 1, base.separator())
    // Корректировка: количество со знаком; предлагается только сумма недостачи (отрицательное количество) - со знаком минус, для излишка предложить нечего
    const shortage = correction && qtyMinor.startsWith('-')
    const amount = correction && !shortage ? undefined : proposeAmount(stock, shortage ? qtyMinor.slice(1) : qtyMinor)
    line.amount = amount !== undefined && stock?.currency ? formatScaled(shortage ? `-${amount}` : amount, stock.currency.denom, base.separator()) : ''
  }

  // --- правка полей: общая часть + автоподбор ---
  // Выбор строки из списка «По остаткам» номенклатуры подставляет и счет остатка (до обновления самого значения)
  // У перемещения выбор остатка подставляет в пустой счет источника счет этого остатка
  function onItemSelect(line: InventGridLine, option: PickerOption): void {
    if (transfer) {
      if (!option.meta || base.stockAccount.value !== '') return
      const stock = slot(line).items.find((s) => stockKey(s) === option.key)
      if (stock?.account) {
        base.seedAccount(stock.account, stock.currency ? ({id: stock.currency.id, symbol: stock.currency.symbol, name: '', denom: stock.currency.denom} satisfies Currency) : undefined)
      }
      setStockAccount(option.meta)
      return
    }
    if (!option.meta || line.account !== '') return
    const stock = slot(line).items.find((s) => stockKey(s) === option.key)
    if (stock?.account) {
      base.seedAccount(stock.account, stock.currency ? ({id: stock.currency.id, symbol: stock.currency.symbol, name: '', denom: stock.currency.denom} satisfies Currency) : undefined)
    }
    base.setAccount(line, option.meta)
  }

  async function setItem(line: InventGridLine, id: string): Promise<void> {
    if (line.item !== id) {
      line.amountManual = false
      line.amount = ''
    }
    await base.setItem(line, id)
    await propose(line)
  }
  function setQty(line: InventGridLine, v: string): void {
    base.setQty(line, v)
    void propose(line)
  }
  function setAccount(line: InventGridLine, id: string): void {
    base.setAccount(line, id)
    void propose(line)
  }
  // Смена N/O счета меняет действующий счет строк: предлагаемые суммы пересчитываются (введенные вручную не трогаются)
  function setStockAccount(id: string): void {
    base.setStockAccount(id)
    // у корректировки это парный счет излишков: действующий счет строк от него не зависит
    if (correction) return
    for (const line of base.lines.value) void propose(line)
  }
  function setLocation(id: string): void {
    stockCache.clear()
    base.setLocation(id)
  }

  return {
    ...base, itemSources, accountSources, loadItemStocks, loadAccountStocks, onItemSelect, setItem, setQty, setAccount, setLocation, setStockAccount,
  }
}

// Форма журнала списания
export const useWriteoffForm = (journal?: InventJournal) => useStockOutForm(journal, WRITEOFF_OPERATION)
