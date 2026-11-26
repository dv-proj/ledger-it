import {type MessageKey, t} from '@/i18n'

// Справочные значения договора приходят с подписью на языке backend, но язык интерфейса может смениться позже:
// подпись берется из переводов по id (ключи contract_kind.*, contract_state.*, contract_operation.*), подпись backend - запасной вариант
export type ContractEnumPrefix = 'contract_kind' | 'contract_state' | 'contract_operation' | 'contract_repayment_kind'

export function enumLabel(prefix: ContractEnumPrefix, value: {id: string; label: string} | undefined): string {
  if (!value) return ''
  const key = `${prefix}.${value.id}` as MessageKey
  const text = t(key)
  return text === key ? value.label : text
}
