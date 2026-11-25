import type {InventJournal, InventLine} from '@/api/gen/invent'
import {lineAccountText} from '@/batches/rows'
import {formatMoney, formatQuantity} from '@/format/scaled'

// Строка таблицы журналов: готовые к выводу тексты
export interface InventRow {
  id: string
  dateTime: string
  operation: string
  counterparty: string
  location: string
  account: string
  amount: string
  posted: boolean
  note: string
}

// Строка дерева: журнал (разворачивается в свои строки) или строка журнала
export interface InventJournalRow extends InventRow {
  kind: 'journal'
  key: string
  expandable: boolean
  collapsed: boolean
}

export interface InventLineRow {
  kind: 'line'
  key: string
  // id журнала, которому принадлежит строка
  id: string
  // номенклатура, количество с единицей, счет и сумма с валютой счета строки
  item: string
  qty: string
  account: string
  amount: string
}

export type InventTreeRow = InventJournalRow | InventLineRow

export interface InventRowFormat {
  decimalSeparator: string
  codeSeparator: string
  dateTime: (stamp: string) => string
}

export const journalKey = (id: string): string => `j${id}`

const TRANSFER = 'transfer'
const CORRECTION = 'correction'
// Списание, перемещение и корректировка держат место хранения в from_location: N/O счет - from_*, парный счет (у перемещения - счет получателя) - to_*
const isOut = (j: InventJournal): boolean => j.operation?.id === 'writeoff' || j.operation?.id === TRANSFER || j.operation?.id === CORRECTION
const isTransfer = (j: InventJournal): boolean => j.operation?.id === TRANSFER
const isCorrection = (j: InventJournal): boolean => j.operation?.id === CORRECTION
const hasAccount = (a: {id: string} | undefined): boolean => !!a && a.id !== '0'

// Парный счет журнала: у списания и перемещения to_account, иначе from_account (у поступления); валюта - соответствующая
// У корректировки - парный счет излишков (from_account), если задан, иначе недостач (to_account): в его валюте сумма изменений
const pairOf = (j: InventJournal) => {
  if (isCorrection(j)) return hasAccount(j.from_account) ? {account: j.from_account, currency: j.from_currency} : {account: j.to_account, currency: j.to_currency}
  return isOut(j) ? {account: j.to_account, currency: j.to_currency} : {account: j.from_account, currency: j.from_currency}
}
// Место хранения журнала: у списания, перемещения (источник) и корректировки from_location, иначе to_location
const locationOf = (j: InventJournal) => (isOut(j) ? j.from_location : j.to_location)
const locationCode = (l: {id: string; code: string} | undefined): string => (l && l.id !== '0' ? l.code : '')

// Источник и получатель перемещения через стрелку; обе части пусты - пустая строка
const route = (from: string, to: string): string => (from === '' && to === '' ? '' : `${from} → ${to}`)

// Корректировка: парные счета излишков и недостач через « / » (заданные)
const correctionAccounts = (j: InventJournal, text: (a: InventJournal['from_account']) => string): string =>
  [text(j.from_account), text(j.to_account)].filter((t) => t !== '').join(' / ')

/** Строки таблицы в порядке сервера (дата по убыванию). Счет - парный, сумма - в его валюте. */
export function inventRows(journals: readonly InventJournal[], fmt: InventRowFormat): InventRow[] {
  return journals.map((j) => {
    const pair = pairOf(j)
    const loc = locationOf(j)
    // Перемещение: в колонках места и счета - источник и получатель через стрелку
    const transfer = isTransfer(j)
    const accountText = (a: typeof pair.account): string => (a && a.id !== '0' ? lineAccountText(a.full_code, a.name, fmt.codeSeparator) : '')
    return {
      id: j.id,
      dateTime: fmt.dateTime(j.date_time),
      operation: j.operation?.label ?? '',
      counterparty: j.counterparty && j.counterparty.id !== '0' ? lineAccountText(j.counterparty.full_code, j.counterparty.name, fmt.codeSeparator) : '',
      location: transfer ? route(locationCode(j.from_location), locationCode(j.to_location)) : locationCode(loc),
      account: transfer ? route(accountText(j.from_account), accountText(j.to_account)) : isCorrection(j) ? correctionAccounts(j, accountText) : accountText(pair.account),
      amount: formatMoney(j.amount_sum, pair.currency, fmt.decimalSeparator),
      posted: j.posted,
      note: j.note,
    }
  })
}

// N/O счет остатка журнала и его валюта: у списания и перемещения (счет источника) from_account, иначе to_account (у поступления)
const overrideOf = (j: InventJournal) => (isCorrection(j) ? {account: undefined, currency: undefined} : isOut(j) ? {account: j.from_account, currency: j.from_currency} : {account: j.to_account, currency: j.to_currency})

// Строка журнала показывает действующий счет: N/O счет шапки, если он задан, иначе счет самой строки
function lineRow(j: InventJournal, l: InventLine, fmt: InventRowFormat): InventLineRow {
  const o = overrideOf(j)
  const hasOverride = !!o.account && o.account.id !== '0'
  // У перемещения счета строки нет: колонка счета пуста, сумма - в валюте счета источника
  const account = isTransfer(j) ? undefined : hasOverride ? o.account : l.account
  return {
    kind: 'line', key: `l${j.id}-${l.id}`, id: j.id,
    item: l.item?.name ?? '',
    qty: l.item ? formatQuantity(l.qty, l.item.unit, fmt.decimalSeparator) : '',
    account: account && account.id !== '0' ? lineAccountText(account.full_code, account.name, fmt.codeSeparator) : '',
    amount: formatMoney(l.amount, hasOverride ? o.currency : l.currency, fmt.decimalSeparator),
  }
}

/** Дерево строк: журнал, затем его строки (если журнал не свернут). Порядок сервера сохраняется. */
export function inventTreeRows(journals: readonly InventJournal[], collapsed: ReadonlySet<string>, fmt: InventRowFormat): InventTreeRow[] {
  const heads = inventRows(journals, fmt)
  const rows: InventTreeRow[] = []
  journals.forEach((j, i) => {
    const isCollapsed = collapsed.has(j.id)
    rows.push({...heads[i]!, kind: 'journal', key: journalKey(j.id), expandable: j.lines.length > 0, collapsed: isCollapsed})
    if (!isCollapsed) for (const l of j.lines) rows.push(lineRow(j, l, fmt))
  })
  return rows
}
