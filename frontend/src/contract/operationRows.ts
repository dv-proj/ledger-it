import type {ContractBatch, ContractTerms} from '@/api/gen/contract'
import {formatMoney} from '@/format/scaled'
import {type MessageKey, t} from '@/i18n'
import {changedTerms, termLabelKey, VENDOR_KIND} from './amend'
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
// Операции договора с поставщиком: поставка (строки ТМЦ, склад, счет и сумма оплаты), платеж поставщику и возврат средств от него
// (у платежа тот же id, что у платежа по кредиту: диалог выбирается и по виду договора)
export const DELIVERY_OPERATION = 'delivery'
export const VENDOR_PAYMENT_OPERATION = 'payment'
export const REFUND_OPERATION = 'refund'
export const VENDOR_PAYMENT_OPERATIONS = [VENDOR_PAYMENT_OPERATION, REFUND_OPERATION] as const
export type VendorPaymentOperationId = (typeof VENDOR_PAYMENT_OPERATIONS)[number]
export const isVendorPaymentOperation = (id: string | undefined): id is VendorPaymentOperationId => (VENDOR_PAYMENT_OPERATIONS as readonly string[]).includes(id ?? '')

// Операции «сумма + счет» с общим диалогом: операции вклада и получение кредита
export type AmountOperationId = DepositOperationId | typeof DRAWDOWN_OPERATION
export const isAmountOperation = (id: string | undefined): id is AmountOperationId => isDepositOperation(id) || id === DRAWDOWN_OPERATION

// Операции смены состояния договора: их нельзя планировать правилами напоминаний и создавать черновиками
export const STATE_OPERATIONS: readonly string[] = ['open', 'close']
export const isStateOperation = (id: string | undefined): boolean => STATE_OPERATIONS.includes(id ?? '')

// Операции, которые нельзя планировать правилами напоминаний: смена состояния и изменение условий
export const isUnplannedOperation = (id: string | undefined): boolean => isStateOperation(id) || id === AMEND_OPERATION

// Операция с проводками ГК (ее можно дублировать и смотреть проводки): выплата, операции вклада, получение кредита, платеж, прочий платеж,
// поставка и возврат средств
const LEDGER_OPERATIONS: readonly string[] = [
  PAYOUT_OPERATION, ...DEPOSIT_OPERATIONS, DRAWDOWN_OPERATION, LOAN_PAYMENT_OPERATION, OTHER_PAYMENT_OPERATION, DELIVERY_OPERATION, REFUND_OPERATION,
]
export const isLedgerOperation = (id: string | undefined): boolean => LEDGER_OPERATIONS.includes(id ?? '')

// Строка таблицы операций договора: готовые к выводу тексты
export interface OperationRow {
  id: string
  dateTime: string
  operation: string
  isPayout: boolean
  // операция проведена (у любой операции)
  posted: boolean
  // сумма с валютой: у выплаты - к выплате (нетто), у операций вклада и кредита - сумма операции (у платежа - итог), у поставки - сумма строк;
  // у открытия, закрытия и изменения условий пусто.
  // У операций, меняющих остаток договора, впереди знак: "+" - остаток (вклад или долг) растет, "-" - уменьшается
  net: string
  // направление суммы относительно остатка договора (amountSign): по нему положительные и отрицательные суммы разводятся в таблице
  sign: AmountSign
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

// Направление суммы операции относительно остатка договора: 1 - увеличивает, -1 - уменьшает, 0 - не меняет (или у договора нет остатка)
export type AmountSign = 1 | -1 | 0

/**
 * Знак суммы операции относительно остатка договора: у вклада остаток - сумма на вкладе, у кредита - долг, у договора с поставщиком - баланс
 * (аванс со знаком плюс, долг - минус). Пополнение и получение кредита увеличивают остаток; снятие и платеж (гасит тело долга) уменьшают; проценты
 * вклада увеличивают остаток только при капитализации (иначе выплачиваются на счет зачисления). Платеж поставщику увеличивает баланс, возврат
 * средств уменьшает; поставка (оплата минус строки) направления не имеет. Выплата, прочий платеж и операции без суммы остаток не меняют.
 */
export function amountSign(operationId: string | undefined, capitalization: boolean, kind = ''): AmountSign {
  if (kind === VENDOR_KIND) return operationId === VENDOR_PAYMENT_OPERATION ? 1 : operationId === REFUND_OPERATION ? -1 : 0
  switch (operationId) {
    case 'topup':
    case DRAWDOWN_OPERATION:
      return 1
    case 'interest':
      return capitalization ? 1 : 0
    case 'withdraw':
    case LOAN_PAYMENT_OPERATION:
      return -1
    default:
      return 0
  }
}

/** Перечень измененных условий операции «Изменение условий» ('' - у других операций или если ничего не меняется). */
export function amendChanges(b: ContractBatch, current: ContractTerms | undefined): string {
  if (b.operation?.id !== AMEND_OPERATION || !b.amend) return ''
  const base = b.posted ? b.amend.old_terms : current
  if (!base) return ''
  const keys = changedTerms(b.kind_id, b.amend.new_terms, base)
  return keys.length === 0 ? '' : t('contract.amend.changes', {fields: keys.map((k) => t(termLabelKey(b.kind_id, k) as MessageKey)).join(', ')})
}

// Сумма строк поставки (минимальные единицы валюты договора)
const linesSum = (b: ContractBatch): string => b.vendor_lines.reduce((sum, l) => sum + BigInt(l.amount || '0'), 0n).toString()

/** Строки таблицы в порядке сервера. */
export function operationRows(batches: readonly ContractBatch[], fmt: OperationRowFormat): OperationRow[] {
  // Сумма со знаком направления: модуль форматируется общим форматтером, "+" добавляется впереди, "-" дает сам форматтер
  const signedMoney = (amount: string, sign: AmountSign, b: ContractBatch): string => {
    // нулевая сумма - без знака
    if (sign === 0 || /^-?0*$/.test(amount)) return formatMoney(amount, b.currency, fmt.decimalSeparator)
    const abs = amount.replace(/^-/, '')
    const text = formatMoney(sign < 0 ? `-${abs}` : abs, b.currency, fmt.decimalSeparator)
    return sign > 0 ? `+${text}` : text
  }
  return batches.map((b) => {
    const id = b.operation?.id
    const isPayout = id === PAYOUT_OPERATION
    const amount = isPayout ? b.net : id === DELIVERY_OPERATION ? linesSum(b) : isLedgerOperation(id) ? b.amount : ''
    const changes = amendChanges(b, fmt.terms)
    const sign = amount === '' ? 0 : amountSign(id, !!fmt.terms?.deposit?.capitalization, b.kind_id)
    return {
      id: b.id,
      dateTime: fmt.dateTime(b.date_time),
      operation: enumLabel('contract_operation', b.operation),
      isPayout,
      posted: b.posted,
      net: amount === '' ? '' : signedMoney(amount, sign, b),
      sign,
      note: [changes, b.note].filter(Boolean).join(' — '),
      changes,
    }
  })
}
