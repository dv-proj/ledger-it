import type {Batch} from '@/api/gen/batch'
import {locationLabel} from '@/format/refs'
import {formatBalance} from '@/accounts/tree'
import {formatQuantity} from '@/format/scaled'
import {currencyTotals} from './lines'

/** Номер партии FIFO для показа ("№12"); '' и '0' - нет партии. */
export const lotNumberText = (id: string): string => (id === '' || id === '0' ? '' : '№' + id)

// Строка заголовка операции в дереве
export interface BatchRow {
  kind: 'batch'
  key: string
  batchId: string
  dateTime: string
  notes: string
  // название типа операции (ledger_operation.label); общий столбец с счетом строк проводок
  operation: string
  posted: boolean
  expandable: boolean
  collapsed: boolean
  // итоги по валютам, например "1.00 $; 5 UZS"
  debit: string
  credit: string
}

// Строка проводки внутри операции
export interface LineRow {
  kind: 'line'
  key: string
  batchId: string
  account: string
  currency: string
  // полный код и название набора аналитик; пусто, если не выбран
  analyticSet: string
  // место хранения ("код название"), номенклатура (название) и количество с кодом единицы ("1,500 kg"); пусто, если не выбраны
  location: string
  item: string
  qty: string
  // партия FIFO ("№12"); пусто - нет
  lot: string
  debit: string
  credit: string
  // примечание проводки
  note: string
}

export type TreeRow = BatchRow | LineRow

export interface RowFormat {
  decimalSeparator: string
  codeSeparator: string
  dateTime: (stamp: string) => string
}

export const batchKey = (id: string): string => `b${id}`

/** Полный код счета проводки: сервер отдает коды предков через "~", в тексте они разделяются знаком БД. */
export const lineAccountText = (code: string, name: string, codeSeparator: string): string =>
  [code.split('~').join(codeSeparator), name].filter(Boolean).join(' ')

/** Дерево строк: операция, затем её проводки (если не свернута). Порядок сервера сохраняется. */
export function batchRows(batches: readonly Batch[], collapsed: ReadonlySet<string>, fmt: RowFormat): TreeRow[] {
  const rows: TreeRow[] = []
  for (const b of batches) {
    const isCollapsed = collapsed.has(b.id)
    // в многовалютной операции торговые счета только балансируют валюты и в итоги заголовка не входят
    const withCurrency = b.lines.filter((l) => l.currency)
    const multiCurrency = new Set(withCurrency.map((l) => l.currency!.id)).size > 1
    const totals = currencyTotals(withCurrency.filter((l) => !(multiCurrency && l.account_is_trading)).map((l) => ({currency: l.currency!, amount: l.amount})))
    const sum = (pick: 'debit' | 'credit'): string => totals.filter((t) => t[pick] !== '0').map((t) => formatBalance(t[pick], t.currency, fmt.decimalSeparator)).join('; ')
    rows.push({
      kind: 'batch', key: batchKey(b.id), batchId: b.id, dateTime: fmt.dateTime(b.date_time),
      notes: b.notes, operation: b.operation?.label ?? '', posted: b.posted, expandable: b.lines.length > 0, collapsed: isCollapsed, debit: sum('debit'), credit: sum('credit'),
    })
    if (isCollapsed) continue
    for (const l of b.lines) {
      const negative = l.amount.startsWith('-')
      const abs = negative ? l.amount.slice(1) : l.amount
      const zero = !/[1-9]/.test(l.amount)
      rows.push({
        kind: 'line', key: `l${b.id}-${l.id}`, batchId: b.id,
        account: l.account_id === '0' ? '' : lineAccountText(l.account_full_code, l.account_name, fmt.codeSeparator),
        currency: l.currency?.id ?? '',
        analyticSet: l.analytic_set && l.analytic_set.id !== '0' ? lineAccountText(l.analytic_set.code, l.analytic_set.name, fmt.codeSeparator) : '',
        location: locationLabel(l.location),
        item: l.item && l.item.id !== '0' ? l.item.name : '',
        // количество показывается только при номенклатуре: без нее оно всегда 0
        qty: l.item && l.item.id !== '0' ? formatQuantity(l.qty, l.item.unit, fmt.decimalSeparator) : '',
        lot: lotNumberText(l.item_lot_id),
        debit: !negative && !zero ? formatBalance(abs, l.currency, fmt.decimalSeparator) : '',
        credit: negative && !zero ? formatBalance(abs, l.currency, fmt.decimalSeparator) : '',
        note: l.note,
      })
    }
  }
  return rows
}
