import type {AccountMovement, AccountMovementLine} from '@/api/gen/account_movement'
import {acc} from '@/accounts/testData'
import {counterparties, exchangeAccounts, kwd, settings, usd, uzs} from '@/exchanges/testData'
import {violation} from '@/invent/testData'

export {counterparties, kwd, settings, usd, uzs, violation}

// Счета: как у обмена (10:01 и 20 - USD, 10:02 - UZS, 30 - KWD, торговый 99 и виртуальный 98) и 40 (USD, денежный счет) с
// контрагентом по умолчанию Beta
export const movementAccounts = [
  ...exchangeAccounts,
  acc('8', '0', 0, {code: '40', name: 'Card', default_counterparty_effective: {id: '3', full_code: 'B', name: 'Beta'}, money_account_effective: true}),
]

// Строка: приход 10,50 USD со счета 10:01 (Cash)
export const movementLine = (id: string, over: Partial<AccountMovementLine> = {}): AccountMovementLine => ({
  id, account: {id: '2', full_code: '10~01', name: 'Cash'}, amount: '1050', counterparty: undefined, note: 'line' + id, ...over,
})

// Документ по счету 20 (Bank, USD): приход 10,50 и расход 3,00; сальдо 7,50
export const movement = (id: string, over: Partial<AccountMovement> = {}): AccountMovement => ({
  id, date_time: '20261105103000', note: 'note' + id, account: {id: '4', full_code: '20', name: 'Bank'}, currency: usd,
  income_sum: '1050', expense_sum: '300', saldo: '750', ledger_batch_id: '0', posted: false,
  lines: [movementLine('1'), movementLine('2', {amount: '-300', counterparty: {id: '1', full_code: 'A', name: 'Alpha'}})], ...over,
})
