import type {ContractBatch} from '@/api/gen/contract'
import {formatMoney} from '@/format/scaled'
import {enumLabel} from './labels'

// id операции договора - выплата (единственная операция со строками и проводками ГК); открытие и закрытие - только дата, примечание и проведение
export const PAYOUT_OPERATION = 'payout'

// Строка таблицы операций договора: готовые к выводу тексты
export interface OperationRow {
  id: string
  dateTime: string
  operation: string
  isPayout: boolean
  // операция проведена (у любой операции)
  posted: boolean
  // сумма к выплате (нетто) с валютой; у открытия и закрытия пусто
  net: string
  note: string
}

export interface OperationRowFormat {
  decimalSeparator: string
  dateTime: (stamp: string) => string
}

/** Строки таблицы в порядке сервера. */
export function operationRows(batches: readonly ContractBatch[], fmt: OperationRowFormat): OperationRow[] {
  return batches.map((b) => {
    const isPayout = b.operation?.id === PAYOUT_OPERATION
    return {
      id: b.id,
      dateTime: fmt.dateTime(b.date_time),
      operation: enumLabel('contract_operation', b.operation),
      isPayout,
      posted: b.posted,
      net: isPayout ? formatMoney(b.net, b.currency, fmt.decimalSeparator) : '',
      note: b.note,
    }
  })
}
