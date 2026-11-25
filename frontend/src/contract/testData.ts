import type {Contract, ContractBatch, ContractLine} from '@/api/gen/contract'
import {SalaryDirection, type SalaryAccount} from '@/api/gen/contract_salary_account'
import {counterparties, exchangeAccounts, settings, usd, uzs, violation} from '@/exchanges/testData'

export {counterparties, exchangeAccounts, settings, usd, uzs, violation}

export const kinds = [{id: 'work', label: 'Work'}]
export const states = [{id: 'draft', label: 'Draft'}, {id: 'open', label: 'Open'}, {id: 'closed', label: 'Closed'}]

// Договор: контрагент Alpha, вид «Работа», валюта USD, даты 01.11.2026 - 31.12.2026
export const contract = (id: string, over: Partial<Contract> = {}): Contract => ({
  id, counterparty: {id: '1', full_code: 'A', name: 'Alpha'}, kind: kinds[0], state: states[1], currency: usd,
  date_start: '20261101', date_end: '20261231', note: 'note' + id, has_operations: false, ...over,
})

// Виды начислений и удержаний: Оклад (начисление, счет 10:01), НДФЛ (удержание, счет 20)
export const wage: SalaryAccount = {
  id: '1', name: 'Wage', account: {id: '2', full_code: '10~01', name: 'Cash'}, currency: usd, direction: SalaryDirection.SALARY_DIRECTION_ACCRUAL, in_use: true, counterparty: undefined,
}
export const tax: SalaryAccount = {
  id: '2', name: 'Income tax', account: {id: '4', full_code: '20', name: 'Bank'}, currency: usd, direction: SalaryDirection.SALARY_DIRECTION_DEDUCTION, in_use: false,
  counterparty: {id: '3', full_code: 'B', name: 'Beta'},
}
export const salaryAccounts = [wage, tax]

// Строка выплаты: сумма знаковая (начисление отрицательно, удержание положительно)
export const payoutLine = (id: string, over: Partial<ContractLine> = {}): ContractLine => ({
  id, salary_account: {id: '1', name: 'Wage', direction: SalaryDirection.SALARY_DIRECTION_ACCRUAL}, account: {id: '2', full_code: '10~01', name: 'Cash'}, amount: '-100000', counterparty: undefined, ...over,
})

// Выплата: счет выплаты 20 (Bank, USD), начисление 1000,00 и удержание 130,00, нетто 870,00
export const payout = (id: string, over: Partial<ContractBatch> = {}): ContractBatch => ({
  id, contract_id: '1', kind_id: 'work', currency: usd, operation: {id: 'payout', label: 'Payout'}, date_time: '20261105103000', note: 'note' + id,
  account: {id: '4', full_code: '20', name: 'Bank'}, net: '87000', ledger_batch_id: '0', posted: false,
  lines: [
    payoutLine('1'),
    payoutLine('2', {salary_account: {id: '2', name: 'Income tax', direction: SalaryDirection.SALARY_DIRECTION_DEDUCTION}, account: {id: '4', full_code: '20', name: 'Bank'}, amount: '13000', counterparty: {id: '3', full_code: 'B', name: 'Beta'}}),
  ], ...over,
})

// Запись истории: открытие договора (строк нет)
export const history = (id: string, over: Partial<ContractBatch> = {}): ContractBatch => payout(id, {
  operation: {id: 'open', label: 'Open'}, account: undefined, net: '0', lines: [], note: '', ...over,
})
