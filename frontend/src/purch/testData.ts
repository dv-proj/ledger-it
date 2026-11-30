import type {PurchLine, PurchTable} from '@/api/gen/purch'
import {analyticSets, exchangeAccounts, itemList, locationList, settings, usd, uzs, violation} from '@/invent/testData'

export {analyticSets, exchangeAccounts, itemList, locationList, settings, usd, uzs, violation}

// Строка закупки: молоко (l, denom 1000), 2,5 л на сумму 10,50 USD, счет остатка 10:01
export const purchLine = (id: string, over: Partial<PurchLine> = {}): PurchLine => ({
  id, item: {id: '5', sku: 'M-1', name: 'Milk', group_full_code: 'FOOD~DAIRY', type: undefined, unit: {id: 'u5', code: 'l', name: 'l', denom: 1000}},
  qty: '2500', amount: '1050', account: {id: '2', full_code: '10~01', name: 'Cash'}, currency: usd,
  expensed: false, expense_account: undefined, expense_currency: undefined, analytic_set: undefined, ...over,
})

// Закупка: поставщик Alpha, склад W1, счет расчетов 20 (Bank, USD), сумма 10,50 USD
export const purch = (id: string, over: Partial<PurchTable> = {}): PurchTable => ({
  id, date_time: '20261105103000', note: 'note' + id,
  analytic_set: {id: '1', code: 'A', name: 'Alpha'}, location: {id: '1', code: 'W1', name: 'Main warehouse'},
  account: {id: '4', full_code: '20', name: 'Bank'}, currency: usd, amount_sum: '1050', ledger_batch_id: '0', posted: false, lines: [purchLine('1')],
  location_account: {id: '2', full_code: '10~01', name: 'Cash'}, location_currency: usd, location_amount: '1050', ...over,
})
