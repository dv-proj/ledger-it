import {useEnums} from '@/enums/store'

// Справочные значения договора показываются с названием из БД (contract_kind.label и т. п. на языке БД), как остальные
// перечисления: переименование в БД сразу видно в интерфейсе
export type ContractEnumPrefix = 'contract_kind' | 'contract_state' | 'contract_operation' | 'contract_repayment_kind'

const lookups: Record<ContractEnumPrefix, (id: string) => string> = {
  contract_kind: (id) => useEnums().contractKindLabel(id),
  contract_state: (id) => useEnums().contractStateLabel(id),
  contract_operation: (id) => useEnums().contractOperationLabel(id),
  contract_repayment_kind: (id) => useEnums().contractRepaymentKindLabel(id),
}

/** Название значения: подпись из ответа backend, а если ее нет (подставлен id) - из кэша перечислений открытой БД. */
export function enumLabel(prefix: ContractEnumPrefix, value: {id: string; label: string} | undefined): string {
  if (!value) return ''
  if (value.label && value.label !== value.id) return value.label
  return lookups[prefix](value.id)
}
