import type {Batch, BatchLine} from '@/api/gen/ledger'
import {acc, usd, uzs} from '@/accounts/testData'

export {usd, uzs}

// Счета: 10 (с субсчетами) -> 10:01 (USD), 10:02 (UZS), 20 (USD)
export const accounts = [
  acc('1', '0', 0, {code: '10', has_children: true}),
  acc('2', '1', 1, {code: '01', name: 'Cash'}),
  acc('3', '1', 1, {code: '02', name: 'Som', currency: uzs}),
  acc('4', '0', 0, {code: '20', name: 'Bank'}),
]

export const line = (id: string, accountId: string, code: string, amount: string, currency = usd): BatchLine => ({
  id, account_id: accountId, account_full_code: code, account_name: 'n' + accountId, currency, amount,
})

export const batch = (id: string, over: Partial<Batch> = {}): Batch => ({
  id, date_time: '20261105103000', notes: 'note' + id, operation: {id: 'money_move', label: 'Money movement'}, posted: false,
  lines: [line('1', '2', '10~01', '1050'), line('2', '4', '20', '-1050')], ...over,
})

export const settings = {
  created_at: '20261115102030', title: 'Home', default_currency_id: 'USD', language: 'en_US', code_separator: ':',
  date_format: 'DD.MM.YYYY', time_format: 'hh:mm', decimal_separator: ',',
}
