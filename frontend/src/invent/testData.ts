import type {Violation} from '@/api/gen/common'
import type {InventJournal, InventLine} from '@/api/gen/invent'
import type {ItemStock} from '@/api/gen/itemstock'
import {exchangeAccounts, counterparties, settings, usd, uzs, kwd} from '@/exchanges/testData'
import {itemList, locationList} from '@/batches/testData'

export {exchangeAccounts, counterparties, settings, usd, uzs, kwd, itemList, locationList}

// Строка журнала: молоко (l, denom 1000), 2,5 л на сумму 10,50 USD, счет 10:01
export const inventLine = (id: string, over: Partial<InventLine> = {}): InventLine => ({
  id, item: {id: '5', sku: 'M-1', name: 'Milk', group_full_code: 'FOOD~DAIRY', type: undefined, unit: {id: 'u5', code: 'l', name: 'l', denom: 1000}},
  qty: '2500', amount: '1050', account: {id: '2', full_code: '10~01', name: 'Cash'}, currency: usd, ...over,
})

// Журнал: контрагент Alpha, место W1, счет шапки 20 (USD), сумма 10,50 USD
export const journal = (id: string, over: Partial<InventJournal> = {}): InventJournal => ({
  id, date_time: '20261105103000', note: 'note' + id, operation: {id: 'income', label: 'Receipt'},
  counterparty: {id: '1', full_code: 'A', name: 'Alpha'}, location: {id: '1', code: 'W1', name: 'Main warehouse'},
  header_account: {id: '4', full_code: '20', name: 'Bank'}, header_currency: usd, amount_sum: '1050', ledger_batch_id: '0', posted: false,
  lines: [inventLine('1')], ...over,
})

export const violation = (field: string, key: string, params: Record<string, string> = {}): Violation => ({field, key, params, message: key})

// Остаток молока (l, denom 1000) в месте W1 на счете: по умолчанию 2,5 л на 10,50 USD на счете 10:01
export const stockRow = (accountId = '2', qty = '2500', amount = '1050', over: Partial<ItemStock> = {}): ItemStock => ({
  item: {id: '5', sku: 'M-1', name: 'Milk', group_full_code: 'FOOD~DAIRY'}, type: {id: 'item', label: 'Item'},
  location: {id: '1', code: 'W1', name: 'Main warehouse'}, currency: {id: 'USD', denom: 100, symbol: '$'},
  unit: {id: 'u5', code: 'l', name: 'l', denom: 1000}, qty, amount,
  account: accountId === '2' ? {id: '2', full_code: '10~01', name: 'Cash'} : {id: '4', full_code: '20', name: 'Bank'}, ...over,
})

// Журнал списания: тот же контент, что у поступления, другая операция
export const writeoffJournal = (id: string, over: Partial<InventJournal> = {}): InventJournal => journal(id, {operation: {id: 'writeoff', label: 'Writeoff'}, ...over})
