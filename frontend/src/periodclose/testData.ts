import type {Account} from '@/api/gen/account'
import type {PeriodClose, PeriodClosePreview, PeriodCloseTotal} from '@/api/gen/period_close'
import {acc} from '@/accounts/testData'
import {accounts, settings, usd, uzs} from '@/batches/testData'
import {violation} from '@/exchanges/testData'

export {settings, usd, uzs, violation}

// Счета: как у проводок, плюс капитал 80 (USD), 81 (USD), 82 (UZS), виртуальный капитал 83 (USD)
export const closeAccounts: Account[] = [
  ...accounts,
  acc('80', '0', 0, {code: '80', name: 'Retained', kind_id: 'equity'}),
  acc('81', '0', 0, {code: '81', name: 'Losses', kind_id: 'equity'}),
  acc('82', '0', 0, {code: '82', name: 'Retained som', kind_id: 'equity', currency: uzs}),
  acc('83', '0', 0, {code: '83', name: 'Virtual equity', kind_id: 'equity', is_virtual: true}),
]

export const total = (currency = usd, income = '100000', expense = '40000', result = '60000'): PeriodCloseTotal => ({currency, income, expense, result})

// Закрытие: итог 1 000,00 / 400,00 / 600,00 USD
export const periodClose = (id: string, over: Partial<PeriodClose> = {}): PeriodClose => ({
  id, close_date: '20261031', ledger_batch_id: '7' + id, created_at: '20261101100000', note: 'note' + id, totals: [total()], ...over,
})

// Предпросмотр на 31.10.2026: счета USD (доходы - 80, расходы не заданы) и UZS; доход 1 000,00 USD уходит на 80
export const preview = (over: Partial<PeriodClosePreview> = {}): PeriodClosePreview => ({
  close_date: '20261031',
  accounts: [
    {currency: usd, income_account: {id: '80', full_code: '80', name: 'Retained'}, expense_account: undefined},
    {currency: uzs, income_account: undefined, expense_account: undefined},
  ],
  lines: [
    {account: {id: '2', full_code: '10~01', name: 'Cash'}, counterparty: {id: '1', full_code: 'A', name: 'Alpha'}, currency: usd, amount: '100000'},
    {account: {id: '80', full_code: '80', name: 'Retained'}, counterparty: undefined, currency: usd, amount: '-100000'},
  ],
  totals: [total(usd, '100000', '0', '100000')],
  violations: [],
  ...over,
})
