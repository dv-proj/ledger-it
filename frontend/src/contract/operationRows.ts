import type {ContractBatch, ContractTerms} from '@/api/gen/contract'
import {formatMoney} from '@/format/scaled'
import {type MessageKey, t} from '@/i18n'
import {changedTerms, termLabelKey} from './amend'
import {enumLabel} from './labels'

// id операции договора - выплата (операция со строками и проводками ГК); открытие и закрытие - только дата, примечание и проведение
export const PAYOUT_OPERATION = 'payout'

// Операции вклада: дата, сумма, счет-корреспондент и примечание; проводки ГК при проведении
export const DEPOSIT_OPERATIONS = ['topup', 'withdraw', 'interest'] as const
export type DepositOperationId = (typeof DEPOSIT_OPERATIONS)[number]
export const isDepositOperation = (id: string | undefined): id is DepositOperationId => (DEPOSIT_OPERATIONS as readonly string[]).includes(id ?? '')

// Операции кредита: получение кредита (дата, сумма, счет оплаты, примечание - как операция вклада) и платеж (тело и проценты)
export const DRAWDOWN_OPERATION = 'drawdown'
export const LOAN_PAYMENT_OPERATION = 'payment'
// Прочий платеж (вклад и кредит): счет расхода и счет оплаты
export const OTHER_PAYMENT_OPERATION = 'other_payment'
// Изменение условий договора (все виды): без проводок ГК
export const AMEND_OPERATION = 'amend'

// Операции «сумма + счет» с общим диалогом: операции вклада и получение кредита
export type AmountOperationId = DepositOperationId | typeof DRAWDOWN_OPERATION
export const isAmountOperation = (id: string | undefined): id is AmountOperationId => isDepositOperation(id) || id === DRAWDOWN_OPERATION

// Операции смены состояния договора: их нельзя планировать правилами напоминаний и создавать черновиками
export const STATE_OPERATIONS: readonly string[] = ['open', 'close']
export const isStateOperation = (id: string | undefined): boolean => STATE_OPERATIONS.includes(id ?? '')

// Операции, которые нельзя планировать правилами напоминаний: смена состояния и изменение условий
export const isUnplannedOperation = (id: string | undefined): boolean => isStateOperation(id) || id === AMEND_OPERATION

// Операция с проводками ГК (ее можно дублировать и смотреть проводки): выплата, операции вклада, получение кредита, платеж, прочий платеж
const LEDGER_OPERATIONS: readonly string[] = [PAYOUT_OPERATION, ...DEPOSIT_OPERATIONS, DRAWDOWN_OPERATION, LOAN_PAYMENT_OPERATION, OTHER_PAYMENT_OPERATION]
export const isLedgerOperation = (id: string | undefined): boolean => LEDGER_OPERATIONS.includes(id ?? '')

// Строка таблицы операций договора: готовые к выводу тексты
export interface OperationRow {
  id: string
  dateTime: string
  operation: string
  isPayout: boolean
  // операция проведена (у любой операции)
  posted: boolean
  // сумма с валютой: у выплаты - к выплате (нетто), у операций вклада и кредита - сумма операции (у платежа - итог); у открытия, закрытия и изменения условий пусто
  net: string
  // примечание; у изменения условий впереди перечень измененных условий
  note: string
  // подсказка к примечанию: перечень измененных условий (у других операций пусто)
  changes: string
}

export interface OperationRowFormat {
  decimalSeparator: string
  dateTime: (stamp: string) => string
  // текущие условия договора: с ними сравнивается непроведенное изменение условий (у проведенного - прежние условия из операции)
  terms?: ContractTerms
}

/** Перечень измененных условий операции «Изменение условий» ('' - у других операций или если ничего не меняется). */
export function amendChanges(b: ContractBatch, current: ContractTerms | undefined): string {
  if (b.operation?.id !== AMEND_OPERATION || !b.amend) return ''
  const base = b.posted ? b.amend.old_terms : current
  if (!base) return ''
  const keys = changedTerms(b.kind_id, b.amend.new_terms, base)
  return keys.length === 0 ? '' : t('contract.amend.changes', {fields: keys.map((k) => t(termLabelKey(b.kind_id, k) as MessageKey)).join(', ')})
}

/** Строки таблицы в порядке сервера. */
export function operationRows(batches: readonly ContractBatch[], fmt: OperationRowFormat): OperationRow[] {
  return batches.map((b) => {
    const id = b.operation?.id
    const isPayout = id === PAYOUT_OPERATION
    const amount = isPayout ? b.net : isLedgerOperation(id) ? b.amount : ''
    const changes = amendChanges(b, fmt.terms)
    return {
      id: b.id,
      dateTime: fmt.dateTime(b.date_time),
      operation: enumLabel('contract_operation', b.operation),
      isPayout,
      posted: b.posted,
      net: amount === '' ? '' : formatMoney(amount, b.currency, fmt.decimalSeparator),
      note: [changes, b.note].filter(Boolean).join(' — '),
      changes,
    }
  })
}
