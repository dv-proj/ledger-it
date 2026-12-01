import type {Batch, BatchInput} from '@/api/gen/batch'
import type {Violation} from '@/api/gen/common'
import type {Exchange, ExchangeInput} from '@/api/gen/exchange'
import type {InventJournal, InventJournalInput} from '@/api/gen/invent'
import type {PurchTable, PurchTableInput} from '@/api/gen/purch'
import type {SalesTable, SalesTableInput} from '@/api/gen/sales'
import {type MessageKey, type MessageParams, t} from '@/i18n'

// Дублирование документа из списка: копия создается обычным вызовом создания (новый, неразнесенный документ с текущим моментом)

// Разделитель сгенерированного текста и собственного примечания оригинала
export const NOTE_SEPARATOR = ' — '
// Время «0» - текущий момент на стороне backend
const NOW = '0'

export const DUPLICATE_VIOLATIONS_TITLE: MessageKey = 'doc.duplicate_violations_title'

export interface DuplicateSource {
  // Номер оригинала
  id: string
  // Дата и время оригинала в форматах пользователя (локальное время)
  dateTime: string
  // Собственное примечание оригинала
  note: string
  // Тип документа (название операции): задан только у проводок ГК
  type?: string
}

/** Примечание копии: «Дублирование операции <id> [(<тип>)] от <дата-время>»; собственное примечание оригинала добавляется после « — ». */
export function duplicateNote(src: DuplicateSource, tr: (key: MessageKey, params?: MessageParams) => string = t): string {
  const text = src.type === undefined
    ? tr('doc.duplicate_note', {id: src.id, datetime: src.dateTime})
    : tr('doc.duplicate_note_typed', {id: src.id, type: src.type, datetime: src.dateTime})
  const own = src.note.trim()
  return own === '' ? text : `${text}${NOTE_SEPARATOR}${own}`
}

// Поля копии - как у оригинала, кроме даты (текущий момент), примечания и связи с главной книгой (ее у входа создания нет)

export function inventDuplicateInput(j: InventJournal, note: string): InventJournalInput {
  return {
    date_time: NOW, note, operation_id: j.operation?.id || 'income', analytic_set_id: j.analytic_set?.id ?? '0',
    from_location_id: j.from_location?.id ?? '0', from_account_id: j.from_account?.id ?? '0',
    to_location_id: j.to_location?.id ?? '0', to_account_id: j.to_account?.id ?? '0', amount_sum: j.amount_sum, currency_id: j.currency?.id ?? '',
    lines: j.lines.map((l) => ({item_id: l.item?.id ?? '0', qty: l.qty, amount: l.amount, analytic_set_id: l.analytic_set?.id ?? '0'})),
  }
}

export function purchDuplicateInput(p: PurchTable, note: string): PurchTableInput {
  return {
    date_time: NOW, note, analytic_set_id: p.analytic_set?.id ?? '0', location_id: p.location?.id ?? '0', account_id: p.account?.id ?? '0', location_amount: p.location_amount,
    lines: p.lines.map((l) => ({item_id: l.item?.id ?? '0', qty: l.qty, amount: l.amount, expensed: l.expensed, analytic_set_id: l.analytic_set?.id ?? '0'})),
  }
}

export function salesDuplicateInput(s: SalesTable, note: string): SalesTableInput {
  return {
    date_time: NOW, note, analytic_set_id: s.analytic_set?.id ?? '0', location_id: s.location?.id ?? '0', account_id: s.account?.id ?? '0', location_amount: s.location_amount,
    lines: s.lines.map((l) => ({item_id: l.item?.id ?? '0', qty: l.qty, amount: l.amount})),
  }
}

export function exchangeDuplicateInput(e: Exchange, note: string): ExchangeInput {
  return {
    date_time: NOW, note, analytic_set_id: e.analytic_set?.id ?? '0',
    from_account_id: e.from_account?.id ?? '0', from_amount: e.from_amount, to_account_id: e.to_account?.id ?? '0', to_amount: e.to_amount,
  }
}

// Партии строк копируются как есть (копия хранит ровно то, что было в оригинале); новых партий копия не создает
export function batchDuplicateInput(b: Batch, note: string): BatchInput {
  return {
    id: '0', date_time: NOW, notes: note, operation_id: b.operation?.id ?? '',
    lines: b.lines.map((l) => ({
      account_id: l.account_id, amount: l.amount, analytic_set_id: l.analytic_set?.id ?? '0', location_id: l.location?.id ?? '0', item_id: l.item?.id ?? '0', qty: l.qty, note: l.note,
      item_lot_id: l.item_lot_id,
    })),
    create_lots: false,
  }
}

export interface DuplicateHandlers {
  // Нарушения backend показываются так же, как у остальных действий вкладки
  showViolations: (title: MessageKey, violations: readonly Violation[]) => void
  showError: (err: unknown) => void
  // Список перечитывается, выбирается новый документ
  reload: (id: string) => Promise<void>
}

/** Создает копию вызовом create; при успехе список перечитывается с выбором нового документа, нарушения и ошибки показываются. */
export async function runDuplicate(create: () => Promise<{id?: string; violations: readonly Violation[]}>, h: DuplicateHandlers): Promise<void> {
  let id: string | undefined
  try {
    const res = await create()
    if (res.violations.length > 0) {
      h.showViolations(DUPLICATE_VIOLATIONS_TITLE, res.violations)
      return
    }
    id = res.id
  } catch (err) {
    h.showError(err)
    return
  }
  if (id) await h.reload(id)
}
