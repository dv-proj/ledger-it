import type {Violation} from '@/api/gen/common'
import type {InventJournal, InventLine} from '@/api/gen/invent'
import type {ItemStock} from '@/api/gen/itemstock'
import {exchangeAccounts, analyticSets, settings, usd, uzs, kwd} from '@/exchanges/testData'
import {itemList, locationList} from '@/batches/testData'

export {exchangeAccounts, analyticSets, settings, usd, uzs, kwd, itemList, locationList}

// Строка журнала: молоко (l, denom 1000), 2,5 л на сумму 10,50 USD, счет остатка 10:01 (счет склада W1)
export const inventLine = (id: string, over: Partial<InventLine> = {}): InventLine => ({
  id, item: {id: '5', sku: 'M-1', name: 'Milk', group_full_code: 'FOOD~DAIRY', type: undefined, unit: {id: 'u5', code: 'l', name: 'l', denom: 1000}},
  qty: '2500', amount: '1050', account: {id: '2', full_code: '10~01', name: 'Cash'}, currency: usd, analytic_set: undefined, ...over,
})

// Счета складов: W1 - 10:01 (USD), W2 - 10:02 (UZS)
const cashAccount = {id: '2', full_code: '10~01', name: 'Cash'}
const shopAccount = {id: '3', full_code: '10~02', name: 'Shop stock'}

// Журнал поступления: набор аналитик Alpha, место хранения W1 (to_location, счет 10:01, USD), парный счет 20 (from_account, USD), валюта журнала
// USD, сумма строк 10,50 USD; второй валюты нет; неиспользуемые поля пусты
export const journal = (id: string, over: Partial<InventJournal> = {}): InventJournal => ({
  id, date_time: '20261105103000', note: 'note' + id, operation: {id: 'income', label: 'Receipt'},
  analytic_set: {id: '1', code: 'A', name: 'Alpha'}, from_location: undefined, to_location: {id: '1', code: 'W1', name: 'Main warehouse'},
  from_account: {id: '4', full_code: '20', name: 'Bank'}, from_currency: usd, to_account: undefined, to_currency: undefined,
  amount_sum: '1050', ledger_batch_id: '0', posted: false, lines: [inventLine('1')], currency: usd, lines_sum: '1050', amount_currency: undefined,
  from_location_account: undefined, from_location_currency: undefined, to_location_account: cashAccount, to_location_currency: usd, ...over,
})

export const violation = (field: string, key: string, params: Record<string, string> = {}): Violation => ({field, key, params, message: key})

// Остаток молока (l, denom 1000) в месте W1 (счет склада 10:01): по умолчанию 2,5 л на 10,50 USD
export const stockRow = (accountId = '2', qty = '2500', amount = '1050', over: Partial<ItemStock> = {}): ItemStock => ({
  item: {id: '5', sku: 'M-1', name: 'Milk', group_full_code: 'FOOD~DAIRY'}, type: {id: 'item', label: 'Item'},
  location: {id: '1', code: 'W1', name: 'Main warehouse'}, currency: {id: 'USD', denom: 100, symbol: '$'},
  unit: {id: 'u5', code: 'l', name: 'l', denom: 1000}, qty, amount,
  account: accountId === '2' ? {id: '2', full_code: '10~01', name: 'Cash'} : {id: '4', full_code: '20', name: 'Bank'}, lot: undefined, ...over,
})

// Журнал списания: место хранения W1 - from_location, парный счет 20 - to_account
export const writeoffJournal = (id: string, over: Partial<InventJournal> = {}): InventJournal => journal(id, {
  operation: {id: 'writeoff', label: 'Writeoff'}, from_location: {id: '1', code: 'W1', name: 'Main warehouse'}, to_location: undefined,
  from_account: undefined, from_currency: undefined, to_account: {id: '4', full_code: '20', name: 'Bank'}, to_currency: usd,
  from_location_account: cashAccount, from_location_currency: usd, to_location_account: undefined, to_location_currency: undefined, ...over,
})

// Журнал перемещения: источник - склад W1 (счет 10:01, USD), получатель - склад W2 (счет 10:02, UZS); сумма строк 10,50 USD, сумма в UZS 136 500;
// набора аналитик и парных счетов нет
export const transferJournal = (id: string, over: Partial<InventJournal> = {}): InventJournal => journal(id, {
  operation: {id: 'transfer', label: 'Transfer'}, analytic_set: undefined, from_location: {id: '1', code: 'W1', name: 'Main warehouse'},
  to_location: {id: '2', code: 'W2', name: 'Shop'}, from_account: undefined, from_currency: undefined, to_account: undefined, to_currency: undefined,
  amount_currency: uzs, amount_sum: '136500',
  from_location_account: cashAccount, from_location_currency: usd, to_location_account: shopAccount, to_location_currency: uzs, ...over,
})

// Журнал корректировки остатков: склад W1 (from_location), парный счет излишков 20 (from_account, USD), парного счета недостач нет;
// строка - недостача 2,5 л на 10,50 USD со счета 10:01 (количество и сумма отрицательные), сумма строк и сумма изменений -10,50 USD
export const correctionJournal = (id: string, over: Partial<InventJournal> = {}): InventJournal => journal(id, {
  operation: {id: 'correction', label: 'Correction'}, analytic_set: undefined, from_location: {id: '1', code: 'W1', name: 'Main warehouse'}, to_location: undefined,
  from_account: {id: '4', full_code: '20', name: 'Bank'}, from_currency: usd, to_account: undefined, to_currency: undefined, amount_sum: '-1050', lines_sum: '-1050',
  lines: [inventLine('1', {qty: '-2500', amount: '-1050'})],
  from_location_account: cashAccount, from_location_currency: usd, to_location_account: undefined, to_location_currency: undefined, ...over,
})
