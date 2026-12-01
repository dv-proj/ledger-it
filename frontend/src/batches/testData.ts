import type {Batch, BatchLine} from '@/api/gen/batch'
import type {AnalyticSet} from '@/api/gen/analytic'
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

// Наборы аналитик из одного значения аналитики 1: fullCode - полный код значения ('~' - разделитель от backend)
export const analyticSet = (id: string, fullCode: string, name: string): AnalyticSet => ({
  id, signature: `1:${id}`, items: [{analytic_id: '1', value: {id, analytic_id: '1', level: 0, has_children: false, parent_id: '0', code: fullCode.split('~').at(-1) ?? fullCode, full_code: fullCode, name}}],
})
// Наборы: A, A:1, B
export const analyticSets = [analyticSet('1', 'A', 'Alpha'), analyticSet('2', 'A~1', 'Alpha one'), analyticSet('3', 'B', 'Beta')]

export const line = (id: string, accountId: string, code: string, amount: string, currency = usd, accountIsTrading = false): BatchLine => ({
  id, account_id: accountId, account_full_code: code, account_name: 'n' + accountId, currency, amount, analytic_set: undefined, location: undefined, item: undefined, qty: '0', account_is_trading: accountIsTrading, note: '', item_lot_id: '0',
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
  unit: {id: 'u' + id, code: unit.code, name: unit.code, denom: unit.denom}, has_stocks: false, has_operations: false, cost_method_effective_id: 'average',
})
export const itemList: Item[] = [
  itemOf('5', 'M-1', 'Milk', 'FOOD~DAIRY', {code: 'l', denom: 1000}),
  itemOf('6', '', 'Pen', 'OFFICE', {code: 'pcs', denom: 1}),
  itemOf('7', '', 'Rope', 'OFFICE', {code: 'm', denom: 100}),
  itemOf('8', '', 'Cheese', 'FOOD~DAIRY', {code: 'kg', denom: 1000}),
]
