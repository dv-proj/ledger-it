import type {Contract} from '@/api/gen/contract'
import {lineAccountText} from '@/batches/rows'
import {apiDateText} from './dates'
import {enumLabel} from './labels'

// Строка таблицы договоров: готовые к выводу тексты
export interface ContractRow {
  id: string
  kind: string
  state: string
  // id состояния: по нему доступны действия "Открыть" и "Закрыть"
  stateId: string
  counterparty: string
  currency: string
  dateStart: string
  dateEnd: string
  note: string
}

export interface ContractRowFormat {
  codeSeparator: string
  dateFormat: string
}

/** Строки таблицы в порядке сервера. */
export function contractRows(contracts: readonly Contract[], fmt: ContractRowFormat): ContractRow[] {
  return contracts.map((c) => ({
    id: c.id,
    kind: enumLabel('contract_kind', c.kind),
    state: enumLabel('contract_state', c.state),
    stateId: c.state?.id ?? '',
    counterparty: c.counterparty && c.counterparty.id !== '0' ? lineAccountText(c.counterparty.full_code, c.counterparty.name, fmt.codeSeparator) : '',
    currency: c.currency?.id ?? '',
    dateStart: apiDateText(c.date_start, fmt.dateFormat),
    dateEnd: apiDateText(c.date_end, fmt.dateFormat),
    note: c.note,
  }))
}
