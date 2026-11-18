import type {Account} from '@/api/gen/account'
import type {Violation} from '@/api/gen/common'
import type {Exchange} from '@/api/gen/exchange'
import {acc} from '@/accounts/testData'
import {accounts, counterparties, settings, usd, uzs} from '@/batches/testData'

export {counterparties, settings, usd, uzs}

// Валюта с тремя знаками дроби (denom 1000)
export const kwd = {id: 'KWD', symbol: '', name: 'Dinar', denom: 1000}

// Счета обмена: 10:01 (USD), 10:02 (UZS), 20 (USD), 30 (KWD), а также торговый и виртуальный счета, которые выбирать нельзя
export const exchangeAccounts: Account[] = [
  ...accounts,
  acc('5', '0', 0, {code: '30', name: 'Dinar', currency: kwd}),
  acc('6', '0', 0, {code: '99', name: 'Trading', is_trading: true}),
  acc('7', '0', 0, {code: '98', name: 'Virtual', is_virtual: true}),
]

// Обмен: отдано 10,50 USD со счета 10:01, получено 130 000 UZS на счет 10:02
export const exchange = (id: string, over: Partial<Exchange> = {}): Exchange => ({
  id, date_time: '20261105103000', counterparty: undefined, note: 'note' + id, ledger_batch_id: '0', posted: false,
  from_account: {id: '2', full_code: '10~01', name: 'Cash', currency: usd}, from_amount: '1050',
  to_account: {id: '3', full_code: '10~02', name: 'Som', currency: uzs}, to_amount: '130000', ...over,
})

export const violation = (field: string, key: string, params: Record<string, string> = {}): Violation => ({field, key, params, message: key})
