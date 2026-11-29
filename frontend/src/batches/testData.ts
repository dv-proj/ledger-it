import type {Batch, BatchLine} from '@/api/gen/batch'
import type {Counterparty} from '@/api/gen/counterparty'
import type {Item} from '@/api/gen/item'
import type {Location} from '@/api/gen/location'
import {acc, usd, uzs} from '@/accounts/testData'

export {usd, uzs}

// Счета: 10 (с субсчетами) -> 10:01 (USD), 10:02 (UZS), 20 (USD)
export const accounts = [
  acc('1', '0', 0, {code: '10', has_children: true}),
  acc('2', '1', 1, {code: '01', name: 'Cash'}),
  acc('3', '1', 1, {code: '02', name: 'Som', currency: uzs}),
  acc('4', '0', 0, {code: '20', name: 'Bank'}),
]

// Контрагенты: A (группа) -> A:1; B
export const counterparty = (id: string, parent: string, level: number, over: Partial<Counterparty> = {}): Counterparty => ({
  id, level, has_children: false, parent_id: parent, code: id, full_code: id, name: `c${id}`, has_operations: false, income_account: undefined, income_account_effective: undefined, writeoff_account: undefined, writeoff_account_effective: undefined, ...over,
})
export const counterparties = [
  counterparty('1', '0', 0, {code: 'A', full_code: 'A', name: 'Alpha', has_children: true}),
  counterparty('2', '1', 1, {code: '1', full_code: 'A:1', name: 'Alpha one'}),
  counterparty('3', '0', 0, {code: 'B', full_code: 'B', name: 'Beta'}),
]

export const line = (id: string, accountId: string, code: string, amount: string, currency = usd, accountIsTrading = false): BatchLine => ({
  id, account_id: accountId, account_full_code: code, account_name: 'n' + accountId, currency, amount, counterparty: undefined, location: undefined, item: undefined, qty: '0', account_is_trading: accountIsTrading, note: '',
})

export const batch = (id: string, over: Partial<Batch> = {}): Batch => ({
  id, date_time: '20261105103000', notes: 'note' + id, operation: {id: 'general', label: 'General operation', is_auto: false}, posted: false, is_auto: false,
  lines: [line('1', '2', '10~01', '1050'), line('2', '4', '20', '-1050')], ...over,
})

export const settings = {
  created_at: '20261115102030', title: 'Home', default_currency_id: 'USD', language: 'en_US', code_separator: ':',
  date_format: 'DD.MM.YYYY', time_format: 'hh:mm', decimal_separator: ',',
}

// Места хранения (W1 - счет 10:01 в USD, W2 - счет 10:02 в UZS) и номенклатура для выбора в строках: молоко в литрах (denom 1000),
// штучный товар (denom 1), товар в сотых долях (denom 100)
export const locationList: Location[] = [
  {id: '1', code: 'W1', name: 'Main warehouse', has_stocks: false, has_operations: false, account: {id: '2', full_code: '10~01', name: 'Cash'}, currency: usd},
  {id: '2', code: 'W2', name: 'Shop', has_stocks: false, has_operations: false, account: {id: '3', full_code: '10~02', name: 'Som'}, currency: uzs},
]
const itemOf = (id: string, sku: string, name: string, group: string, unit: {code: string; denom: number}, type = 'item'): Item => ({
  id, sku, name, group: {id: 'g' + id, full_code: group, name: group}, type: {id: type, label: type},
  unit: {id: 'u' + id, code: unit.code, name: unit.code, denom: unit.denom}, has_stocks: false, has_operations: false,
})
export const itemList: Item[] = [
  itemOf('5', 'M-1', 'Milk', 'FOOD~DAIRY', {code: 'l', denom: 1000}),
  itemOf('6', '', 'Pen', 'OFFICE', {code: 'pcs', denom: 1}),
  itemOf('7', '', 'Rope', 'OFFICE', {code: 'm', denom: 100}),
  itemOf('8', '', 'Cheese', 'FOOD~DAIRY', {code: 'kg', denom: 1000}),
]
