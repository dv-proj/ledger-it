import type {SalesLine, SalesTable} from '@/api/gen/sales'
import {counterparties, exchangeAccounts, itemList, locationList, settings, usd, uzs, violation} from '@/invent/testData'

export {counterparties, exchangeAccounts, itemList, locationList, settings, usd, uzs, violation}

// Строка продажи: молоко (l, denom 1000), 2,5 л, выручка 10,50 USD на счет дохода 10:01, себестоимость 6,00 USD со счета остатка 10:02
export const salesLine = (id: string, over: Partial<SalesLine> = {}): SalesLine => ({
  id, item: {id: '5', sku: 'M-1', name: 'Milk', group_full_code: 'FOOD~DAIRY', type: undefined, unit: {id: 'u5', code: 'l', name: 'l', denom: 1000}},
  qty: '2500', amount: '1050', account: {id: '2', full_code: '10~01', name: 'Cash'}, currency: usd,
  cost: '600', stock_account: {id: '4', full_code: '20', name: 'Bank'}, stock_currency: usd,
  cost_account: undefined, cost_currency: undefined, ...over,
})

// Продажа: покупатель Alpha, склад W1, счет расчетов 20 (Bank, USD), сумма 10,50 USD
export const sales = (id: string, over: Partial<SalesTable> = {}): SalesTable => ({
  id, date_time: '20261105103000', note: 'note' + id,
  counterparty: {id: '1', full_code: 'A', name: 'Alpha'}, location: {id: '1', code: 'W1', name: 'Main warehouse'},
  account: {id: '4', full_code: '20', name: 'Bank'}, currency: usd, amount_sum: '1050', ledger_batch_id: '0', posted: false, lines: [salesLine('1')],
  location_account: {id: '2', full_code: '10~01', name: 'Cash'}, location_currency: usd, location_amount: '1050', ...over,
})
