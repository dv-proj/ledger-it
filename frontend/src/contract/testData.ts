import type {Contract, ContractBatch, ContractLine} from '@/api/gen/contract'
import {SalaryDirection, type SalaryAccount} from '@/api/gen/contract_salary_account'
import {counterparties, exchangeAccounts, settings, usd, uzs, violation} from '@/exchanges/testData'

export {counterparties, exchangeAccounts, settings, usd, uzs, violation}

export const kinds = [{id: 'work', label: 'Work'}, {id: 'deposit', label: 'Deposit'}, {id: 'loan', label: 'Loan'}]
export const repaymentKinds = [{id: 'equal', label: 'Equal'}, {id: 'annuity', label: 'Annuity'}]
export const states = [{id: 'draft', label: 'Draft'}, {id: 'open', label: 'Open'}, {id: 'closed', label: 'Closed'}]

// Договор: контрагент Alpha, вид «Работа», валюта USD, даты 01.11.2026 - 31.12.2026
export const contract = (id: string, over: Partial<Contract> = {}): Contract => ({
  id, counterparty: {id: '1', full_code: 'A', name: 'Alpha'}, kind: kinds[0], state: states[1], currency: usd,
  date_start: '20261101', date_end: '20261231', note: 'note' + id, has_operations: false, deposit: undefined, balance: '0', remind_rules: [], work: undefined, loan: undefined, available: '0', ...over,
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
  account: {id: '4', full_code: '20', name: 'Bank'}, net: '87000', ledger_batch_id: '0', posted: false, amount: '0', amend: undefined, expense_account: undefined, body: '0', interest: '0',
  lines: [
    payoutLine('1'),
    payoutLine('2', {salary_account: {id: '2', name: 'Income tax', direction: SalaryDirection.SALARY_DIRECTION_DEDUCTION}, account: {id: '4', full_code: '20', name: 'Bank'}, amount: '13000', counterparty: {id: '3', full_code: 'B', name: 'Beta'}}),
  ], ...over,
})

// Запись истории: открытие договора (строк нет)
export const history = (id: string, over: Partial<ContractBatch> = {}): ContractBatch => payout(id, {
  operation: {id: 'open', label: 'Open'}, account: undefined, net: '0', lines: [], note: '', ...over,
})

// Операции видов договоров (contract_kind_operation); пустой вид - все операции (contract_operation)
export const operations = (kind: string): {id: string; label: string}[] => (kind === '' ? allOperations() : kind === 'deposit'
  ? [{id: 'open', label: 'Open'}, {id: 'topup', label: 'Top-up'}, {id: 'withdraw', label: 'Withdraw'}, {id: 'interest', label: 'Interest'}, {id: 'close', label: 'Close'}]
  : kind === 'loan'
    ? [{id: 'open', label: 'Open'}, {id: 'drawdown', label: 'Drawdown'}, {id: 'payment', label: 'Payment'}, {id: 'other_payment', label: 'Other payment'},
      {id: 'amend', label: 'Amend'}, {id: 'close', label: 'Close'}]
    : [{id: 'payout', label: 'Payout'}, {id: 'open', label: 'Open'}, {id: 'close', label: 'Close'}])

const allOperations = () => [...new Map(['work', 'deposit', 'loan'].flatMap(operations).map((o) => [o.id, o])).values()]

// Вклад: ставка 10,25 %, с капитализацией, счет вклада 10:01 (Cash), дохода 20 (Bank), зачисления 20 (Bank); остаток 1500,00
export const depositContract = (id: string, over: Partial<Contract> = {}): Contract => contract(id, {
  kind: kinds[1], balance: '150000',
  deposit: {rate: '1025', capitalization: true, deposit_account: {id: '2', full_code: '10~01', name: 'Cash'}, interest_account: {id: '4', full_code: '20', name: 'Bank'}, payout_account: {id: '4', full_code: '20', name: 'Bank'}},
  ...over,
})

// Операция вклада: пополнение 500,00 со счета 20 (Bank)
export const depositOp = (id: string, over: Partial<ContractBatch> = {}): ContractBatch => payout(id, {
  kind_id: 'deposit', operation: {id: 'topup', label: 'Top-up'}, net: '0', amount: '50000', lines: [], ...over,
})

// Кредит: ставка 12,00 %, сумма 10 000,00, 12 платежей аннуитетом, счет кредита 10:01 (Cash), процентов и оплаты 20 (Bank);
// периодичность платежей - 15-е число месяца; долг 8000,00
export const loanContract = (id: string, over: Partial<Contract> = {}): Contract => contract(id, {
  kind: kinds[2], balance: '800000',
  loan: {
    rate: '1200', amount: '1000000', payments_count: '12', repayment_kind_id: 'annuity', loan_account: {id: '2', full_code: '10~01', name: 'Cash'},
    interest_account: {id: '4', full_code: '20', name: 'Bank'}, payment_account: {id: '4', full_code: '20', name: 'Bank'}, revolving: false,
  },
  remind_rules: [{id: '1', operation_id: 'payment', period_kind: 'month', day_no: '15'}],
  ...over,
})

// Кредитная карта: возобновляемая линия с лимитом 10 000,00 (реквизиты loanContract), долг 8000,00, доступно 2000,00
export const revolvingContract = (id: string, over: Partial<Contract> = {}): Contract => {
  const c = loanContract(id, {available: '200000', ...over})
  return {...c, loan: {...c.loan!, revolving: true}}
}

// Платеж по кредиту: тело 700,00 и проценты 100,00 со счета 20 (Bank)
export const loanPayment = (id: string, over: Partial<ContractBatch> = {}): ContractBatch => payout(id, {
  kind_id: 'loan', operation: {id: 'payment', label: 'Payment'}, net: '0', amount: '80000', body: '70000', interest: '10000', lines: [], ...over,
})

// Прочий платеж: пени 50,00, счет расхода 10:01 (Cash), счет оплаты 20 (Bank)
export const otherPayment = (id: string, over: Partial<ContractBatch> = {}): ContractBatch => payout(id, {
  kind_id: 'loan', operation: {id: 'other_payment', label: 'Other payment'}, net: '0', amount: '5000', expense_account: {id: '2', full_code: '10~01', name: 'Cash'}, lines: [], ...over,
})

// Изменение условий кредита: новые ставка 11,00 % и число платежей 10 (old_terms - у проведенного)
export const amendOp = (id: string, c: Contract, over: Partial<ContractBatch> = {}): ContractBatch => {
  const l = c.loan!
  const old = {
    date_end: c.date_end, deposit: undefined, work: undefined,
    loan: {
      rate: l.rate, amount: l.amount, payments_count: l.payments_count, repayment_kind_id: l.repayment_kind_id, interest_account: l.interest_account,
      payment_account: l.payment_account, payment_period_kind: 'month', payment_day_no: '15',
    },
  }
  return payout(id, {
    kind_id: c.kind?.id ?? '', operation: {id: 'amend', label: 'Amend'}, account: undefined, net: '0', lines: [], note: '',
    amend: {new_terms: {...old, loan: {...old.loan, rate: '1100', payments_count: '10'}}, old_terms: over.posted ? old : undefined}, ...over,
  })
}
