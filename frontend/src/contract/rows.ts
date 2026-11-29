import type {Contract} from '@/api/gen/contract'
import {lineAccountText} from '@/batches/rows'
import {formatMoney} from '@/format/scaled'
import {rateText} from './rate'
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
  // незакрытый договор с датой окончания раньше сегодняшней: дата окончания выделяется
  overdue: boolean
  // остаток вклада, долг по кредиту или баланс договора с поставщиком (больше 0 - аванс, меньше 0 - долг) с символом валюты;
  // у договоров других видов пусто
  balance: string
  // долг перед поставщиком (отрицательный баланс договора с поставщиком): остаток выделяется
  debt: boolean
  // доступный остаток возобновляемой кредитной линии (лимит минус долг) с символом валюты; у других договоров пусто
  available: string
  // доступный остаток отрицателен: долг сверх лимита
  overLimit: boolean
  // ставка вклада или кредита в процентах ("10,25 %"); у договоров других видов пусто
  rate: string
  note: string
  // «Ближайшая операция»: дата ближайшей операции по правилам напоминаний в диапазоне уведомления; пусто - нет
  notifyDate: string
  // название операции даты notifyDate; пусто - даты нет
  notifyOperation: string
  // ближайшая операция просрочена: дата выделяется как просроченная, иначе - как предстоящая
  notifyOverdue: boolean
}

export interface ContractRowFormat {
  codeSeparator: string
  dateFormat: string
  decimalSeparator: string
  // сегодняшний день (YYYYMMDD): с ним сравнивается дата окончания
  today: string
}

/** Строки таблицы в порядке сервера. */
export function contractRows(contracts: readonly Contract[], fmt: ContractRowFormat): ContractRow[] {
  return contracts.map((c) => contractRow(c, c.deposit?.rate ?? c.loan?.rate, fmt))
}

// rate - ставка вклада или кредита (у других видов не задана)
function contractRow(c: Contract, rate: string | undefined, fmt: ContractRowFormat): ContractRow {
  return {
    id: c.id,
    kind: enumLabel('contract_kind', c.kind),
    state: enumLabel('contract_state', c.state),
    stateId: c.state?.id ?? '',
    counterparty: c.counterparty && c.counterparty.id !== '0' ? lineAccountText(c.counterparty.full_code, c.counterparty.name, fmt.codeSeparator) : '',
    currency: c.currency?.id ?? '',
    dateStart: apiDateText(c.date_start, fmt.dateFormat),
    dateEnd: apiDateText(c.date_end, fmt.dateFormat),
    overdue: isOverdue(c, fmt.today),
    balance: rate !== undefined || c.vendor ? formatMoney(c.balance, c.currency, fmt.decimalSeparator) : '',
    debt: !!c.vendor && c.balance.startsWith('-'),
    available: c.loan?.revolving ? formatMoney(c.available, c.currency, fmt.decimalSeparator) : '',
    overLimit: !!c.loan?.revolving && c.available.startsWith('-'),
    rate: rate !== undefined ? `${rateText(rate, fmt.decimalSeparator)} %` : '',
    note: c.note,
    notifyDate: c.notify_date && c.notify_date !== '0' ? apiDateText(c.notify_date, fmt.dateFormat) : '',
    notifyOverdue: c.notify_overdue,
    notifyOperation: c.notify_operation_id ? enumLabel('contract_operation', {id: c.notify_operation_id, label: ''}) : '',
  }
}

// Договор просрочен: не закрыт, дата окончания задана и раньше сегодняшней (даты YYYYMMDD сравниваются как числа)
function isOverdue(c: Contract, today: string): boolean {
  const end = Number(c.date_end)
  return c.state?.id !== 'closed' && end > 0 && end < Number(today)
}
