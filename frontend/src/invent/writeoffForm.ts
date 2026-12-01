import {computed, reactive} from 'vue'
import type {InventJournal} from '@/api/gen/invent'
import type {ItemStock} from '@/api/gen/itemstock'
import {itemStockService} from '@/api/rpc'
import type {PickerSource} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {formatScaled, parseScaled} from '@/format/scaled'
import {itemChoices} from '@/items/itemOptions'
import {CORRECTION_OPERATION, type InventGridLine, TRANSFER_OPERATION, useInventForm, WRITEOFF_OPERATION} from './inventForm'
import {itemStockOptions, proposeAmount} from './writeoffStocks'

// Состояние и отправка формы журнала, уменьшающего остаток (списание, перемещение, корректировка): общая часть - useInventForm, здесь
// остатки склада-источника (источник выбора номенклатуры) и автоподбор суммы строки по остатку (в валюте склада - валюте журнала)
export function useStockOutForm(journal: InventJournal | undefined, operation: string) {
  const base = useInventForm(journal, operation)
  const correction = (journal?.operation?.id || operation) === CORRECTION_OPERATION
  const dialogs = useDialogs()
  const {location, viewOnly} = base

  // Остатки списков выбора номенклатуры по ключу строки
  const lineStocks = reactive<Record<number, ItemStock[]>>({})
  // Остатки для автоподбора суммы: ключ - склад и номенклатура
  const stockCache = new Map<string, ItemStock | undefined>()
  const seq = new Map<number, number>()

  async function fetchStocks(itemId = '0'): Promise<ItemStock[]> {
    if (location.value === '') return []
    try {
      const res = await itemStockService.listItemStocks({
        location_id: location.value, item_group_id: '0', item_id: itemId, currency_id: '', search: '', hide_zero: true, account_id: '0', by_lots: false,
      })
      return res.item_stocks
    } catch (err) {
      dialogs.showError(err)
      return []
    }
  }

  // Открыт список номенклатуры строки: остатки склада
  async function loadItemStocks(line: InventGridLine): Promise<void> {
    lineStocks[line.key] = await fetchStocks()
  }

  // --- источники окна выбора ---
  const catalogItems = computed(() => itemChoices(base.itemInfos.value.filter((i) => !i.service), base.codeSeparator()))
  const itemSources = (line: InventGridLine): PickerSource[] => [
    {id: 'stocks', label: base.tr('picker.source.stocks'), options: itemStockOptions(lineStocks[line.key] ?? [], base.codeSeparator(), base.separator())},
    {id: 'catalog', label: base.tr('picker.source.catalog'), options: catalogItems.value},
  ]

  /**
   * Сумма строки вычисляется при разноске (номенклатура с оценкой FIFO): у списания и перемещения - любая строка, у корректировки -
   * недостача (отрицательное количество). Такую сумму пользователь не вводит: введенная разноской не учитывается.
   */
  const amountComputed = (line: InventGridLine): boolean =>
    !!base.itemInfoById(line.item)?.fifo && (!correction || line.qty.trim().startsWith('-'))

  // --- автоподбор суммы ---
  async function stockOf(item: string): Promise<ItemStock | undefined> {
    const key = `${location.value}:${item}`
    if (stockCache.has(key)) return stockCache.get(key)
    const found = (await fetchStocks(item)).find((s) => s.item?.id === item)
    stockCache.set(key, found)
    return found
  }

  /**
   * Подставляет в строку предлагаемую сумму: round(остаток.amount * qty / остаток.qty), при qty, равном всему остатку, - весь остаток.
   * Сумма, введенная пользователем, не затирается; без остатка или количества сумма очищается.
   */
  async function propose(line: InventGridLine): Promise<void> {
    if (viewOnly.value) return
    // сумма FIFO-строки - только расчетная: введенное ранее очищается
    if (amountComputed(line)) {
      line.amount = ''
      line.amountManual = false
      return
    }
    if (line.amountManual) return
    const mine = (seq.get(line.key) ?? 0) + 1
    seq.set(line.key, mine)
    const item = line.item
    const where = location.value
    const stock = item !== '' && line.qty.trim() !== '' && where !== '' ? await stockOf(item) : undefined
    // за время запроса строка изменилась или сумму ввели вручную
    if (seq.get(line.key) !== mine || line.amountManual || line.item !== item || location.value !== where || amountComputed(line)) return
    const qtyMinor = parseScaled(line.qty, base.itemInfoById(item)?.denom ?? 1, base.separator())
    // Корректировка: количество со знаком; предлагается только сумма недостачи (отрицательное количество) - со знаком минус, для излишка предложить нечего
    const shortage = correction && qtyMinor.startsWith('-')
    const amount = correction && !shortage ? undefined : proposeAmount(stock, shortage ? qtyMinor.slice(1) : qtyMinor)
    line.amount = amount !== undefined && stock?.currency ? formatScaled(shortage ? `-${amount}` : amount, stock.currency.denom, base.separator()) : ''
  }

  // --- правка полей: общая часть + автоподбор ---
  async function setItem(line: InventGridLine, id: string): Promise<void> {
    if (line.item !== id) {
      line.amountManual = false
      line.amount = ''
    }
    base.setItem(line, id)
    await propose(line)
  }
  function setQty(line: InventGridLine, v: string): void {
    base.setQty(line, v)
    void propose(line)
  }
  // Смена склада меняет остатки: предлагаемые суммы пересчитываются (введенные вручную не трогаются)
  function setLocation(id: string): void {
    stockCache.clear()
    base.setLocation(id)
    for (const line of base.lines.value) void propose(line)
  }

  return {...base, itemSources, loadItemStocks, amountComputed, setItem, setQty, setLocation}
}

// Форма журнала списания
export const useWriteoffForm = (journal?: InventJournal) => useStockOutForm(journal, WRITEOFF_OPERATION)
// Форма журнала перемещения: источник и получатель - склады (их счета - счета остатков); вторая валюта - валюта получателя
export const useTransferForm = (journal?: InventJournal) => useStockOutForm(journal, TRANSFER_OPERATION)
