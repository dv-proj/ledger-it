import type {MessageKey} from '@/i18n'

// Коды перечислений (имена таблиц), которые правятся окном перечисления (EnumService); порядок - порядок пунктов меню
export const ENUM_CODES = [
  'account_kind',
  'ledger_operation',
  'invent_operation',
  'item_type',
  'cost_method',
  'contract_kind',
  'contract_state',
  'contract_operation',
  'contract_repayment_kind',
] as const

export type EnumCode = (typeof ENUM_CODES)[number]

/** Ключ i18n названия перечисления: подпись пункта меню и заголовок окна. */
export const enumTitleKey = (code: EnumCode): MessageKey => `menu.references.enums.${code}`
