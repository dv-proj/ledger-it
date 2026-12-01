import type {BatchLineInput} from '@/api/gen/batch'
import type {Currency, Violation} from '@/api/gen/common'
import {formatMinor, parseMinor} from '@/rates/amount'

// Строка таблицы проводок в редакторе: значения полей как их ввел пользователь
export interface GridLine {
  key: number
  // текст поля счета (полный код)
  account: string
  // текст поля набора аналитик (полный код); пусто - набор аналитик не выбран
  analyticSet: string
  // суммы в целых единицах валюты счета; заполнено не более одного из полей
  debit: string
  credit: string
  // id места хранения; '' - не выбрано
  location: string
  // id номенклатуры; '' - не выбрана
  item: string
  // количество в целых единицах единицы номенклатуры, со знаком (как ввел пользователь); без номенклатуры пусто
  qty: string
  // примечание проводки; пусто - нет
  note: string
  // id партии FIFO строки; '' - не выбрана (приходу FIFO без партии сохранение создает новую)
  lot: string
}

export const emptyLine = (key: number): GridLine => ({key, account: '', analyticSet: '', debit: '', credit: '', location: '', item: '', qty: '', note: '', lot: ''})

export const isEmptyLine = (l: GridLine): boolean =>
  l.account.trim() === '' && l.analyticSet.trim() === '' && l.debit.trim() === '' && l.credit.trim() === '' && l.location === '' && l.item === '' && l.qty.trim() === '' && l.note.trim() === ''

/**
 * Сумма проводки в минимальных единицах со знаком: дебет положительный, кредит отрицательный.
 * Пустые поля дают "0". Вся арифметика - на строках и BigInt.
 */
export function toSignedMinor(debit: string, credit: string, digits: number, separator: string): string {
  const credited = parseMinor(credit, digits, separator)
  if (credited !== '0') return `-${credited}`
  return parseMinor(debit, digits, separator)
}

/** Обратное преобразование: сумма со знаком -> тексты полей Дт/Кт (нулевая сумма даёт два пустых поля). */
export function fromSignedMinor(amount: string, digits: number, separator: string): {debit: string; credit: string} {
  if (!/^-?\d+$/.test(amount) || BigInt(amount) === 0n) return {debit: '', credit: ''}
  if (amount.startsWith('-')) return {debit: '', credit: formatMinor(amount.slice(1), digits, separator)}
  return {debit: formatMinor(amount, digits, separator), credit: ''}
}

/** Таблица всегда заканчивается ровно одной пустой строкой: лишние пустые в конце убираются, недостающая добавляется. */
export function ensureTrailingEmpty(lines: readonly GridLine[], nextKey: () => number): GridLine[] {
  const result = [...lines]
  while (result.length > 1 && isEmptyLine(result[result.length - 1]!) && isEmptyLine(result[result.length - 2]!)) result.pop()
  const last = result[result.length - 1]
  if (!last || !isEmptyLine(last)) result.push(emptyLine(nextKey()))
  return result
}

// Что нужно знать о счете строки, чтобы отправить ее на сервер
export interface ResolvedAccount {
  accountId: string
  digits: number
  // id выбранного набора аналитик; '0' - не выбран
  analyticSetId: string
  // id места хранения и номенклатуры; '0' - не выбраны
  locationId: string
  itemId: string
  // количество строки в минимальных единицах единицы номенклатуры со знаком; '0' - нет
  qty: string
  // id партии FIFO; '0' - не выбрана
  lotId: string
}

// Отправляемые строки: пустые не отправляются; keys[i] - ключ строки таблицы для i-й отправленной
export interface SentLines {
  inputs: BatchLineInput[]
  keys: number[]
}

export function sentLines(lines: readonly GridLine[], resolve: (line: GridLine) => ResolvedAccount, separator: string): SentLines {
  const sent: SentLines = {inputs: [], keys: []}
  for (const line of lines) {
    if (isEmptyLine(line)) continue
    const {accountId, digits, analyticSetId, locationId, itemId, qty, lotId} = resolve(line)
    sent.inputs.push({
      account_id: accountId, amount: toSignedMinor(line.debit, line.credit, digits, separator), analytic_set_id: analyticSetId,
      location_id: locationId, item_id: itemId, qty, note: line.note, item_lot_id: lotId,
    })
    sent.keys.push(line.key)
  }
  return sent
}

// Нарушения, разнесенные по строкам таблицы (ключ строки) и общие
export type LinePart = 'account' | 'amount' | 'analyticSet' | 'location' | 'item' | 'qty' | 'lot'

export interface MappedViolations {
  rows: Map<number, Record<LinePart, Violation[]>>
  general: Violation[]
}

const LINE_FIELD = /^lines\[(\d+)]\.(account_id|amount|analytic_set_id|location_id|item_id|qty|item_lot_id)$/
const FIELD_PART: Record<string, LinePart> = {
  account_id: 'account', amount: 'amount', analytic_set_id: 'analyticSet', location_id: 'location', item_id: 'item', qty: 'qty', item_lot_id: 'lot',
}

/** Нарушения "lines[i].<поле>" (счет, сумма, набор аналитик, место хранения, номенклатура, количество, партия) привязываются к строке по номеру в отправленном списке; остальные - общие. */
export function mapViolations(violations: readonly Violation[], keys: readonly number[]): MappedViolations {
  const mapped: MappedViolations = {rows: new Map(), general: []}
  for (const v of violations) {
    const m = LINE_FIELD.exec(v.field)
    const key = m ? keys[Number(m[1])] : undefined
    if (!m || key === undefined) {
      mapped.general.push(v)
      continue
    }
    const entry = mapped.rows.get(key) ?? {account: [], amount: [], analyticSet: [], location: [], item: [], qty: [], lot: []}
    entry[FIELD_PART[m[2]!]!].push(v)
    mapped.rows.set(key, entry)
  }
  return mapped
}

// Итоги по валюте: суммы в минимальных единицах (строки)
export interface CurrencyTotal {
  currency: Currency
  debit: string
  credit: string
  difference: string
}

/** Итоги по валютам в порядке первого появления; amount - со знаком (дебет положительный). */
export function currencyTotals(entries: readonly {currency: Currency; amount: string}[]): CurrencyTotal[] {
  const sums = new Map<string, {currency: Currency; debit: bigint; credit: bigint}>()
  for (const {currency, amount} of entries) {
    if (!/^-?\d+$/.test(amount)) continue
    const sum = sums.get(currency.id) ?? {currency, debit: 0n, credit: 0n}
    const value = BigInt(amount)
    if (value > 0n) sum.debit += value
    else sum.credit -= value
    sums.set(currency.id, sum)
  }
  return [...sums.values()].map((s) => ({
    currency: s.currency, debit: s.debit.toString(), credit: s.credit.toString(), difference: (s.debit - s.credit).toString(),
  }))
}

/**
 * Подстановка набора аналитик по умолчанию при выборе счета строки.
 * current - текст поля набора аналитик, auto - он был подставлен автоматически и пользователь его не менял,
 * defaultText - набор аналитик по умолчанию нового счета ('' - подставлять нечего).
 * Пустое поле заполняется; подставленное ранее значение заменяется; введенное пользователем не трогается.
 */
export function applyDefaultAnalyticSet(current: string, auto: boolean, defaultText: string): {text: string; auto: boolean} {
  if (current.trim() === '' || auto) return {text: defaultText, auto: defaultText !== ''}
  return {text: current, auto: false}
}
