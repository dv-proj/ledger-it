import {formatDateNum, formatDateTimeNum} from './datefmt'
import {locale} from './i18n'

// Суммы и количества: API принимает и отдаёт целые в минимальных единицах (int64, в JSON — строки);
// число знаков после запятой (scale) задаёт единица учёта (commodity) счёта. Перевод «минимальные единицы ↔
// десятичный текст» — только здесь и без float (BigInt). Это единственная клиентская «обработка» сумм:
// проверки (знаки, диапазон, переполнение) остаются за API.

export type Minor = string | number | bigint

const NBSP = ' '

function toBig(minor: Minor): bigint {
  try {
    return BigInt(minor)
  } catch {
    return 0n
  }
}

// Раскладывает минимальные единицы на знак, целую и дробную части (дробная — ровно scale цифр).
function split(minor: Minor, scale: number): { neg: boolean, int: string, frac: string } {
  const v = toBig(minor)
  const neg = v < 0n
  const s = (neg ? -v : v).toString().padStart(scale + 1, '0')
  return {neg, int: s.slice(0, s.length - scale), frac: s.slice(s.length - scale)}
}

// Форматирует сумму для показа: «1 234,50» (разряды — неразрывный пробел, запятая по локали).
export function formatAmount(minor: Minor, scale: number): string {
  const {neg, int, frac} = split(minor, scale)
  const sep = (1.1).toLocaleString(locale()).charAt(1)
  const grouped = int.replace(/\B(?=(\d{3})+(?!\d))/g, NBSP)
  return (neg ? '−' : '') + grouped + (scale > 0 ? sep + frac : '')
}

// Сумма для поля ввода: без разделителей разрядов, с точкой («-1234.50»).
export function amountToInput(minor: Minor, scale: number): string {
  const {neg, int, frac} = split(minor, scale)
  return (neg ? '-' : '') + int + (scale > 0 ? '.' + frac : '')
}

// Разбирает введённый текст («1 234,5», «-1234.50») в минимальные единицы (строка целого).
// Возвращает null, если это не число или знаков после запятой больше scale.
export function parseAmount(text: string, scale: number): string | null {
  const s = text.replace(/[\s ]/g, '').replace(',', '.').replace('−', '-')
  const m = /^(-?)(\d+)(?:\.(\d*))?$/.exec(s)
  if (!m || (m[3] ?? '').length > scale) return null
  const digits = (m[2] + (m[3] ?? '').padEnd(scale, '0')).replace(/^0+(?=\d)/, '')
  return (digits !== '0' ? m[1] : '') + digits
}

// Дата API YYYYMMDD и момент YYYYMMDDhhmmss — по шаблонам из настроек БД (datefmt.ts); 0 — пустая строка.
export function formatDate(date: number): string {
  return formatDateNum(date)
}

export function formatDateTime(v: Minor): string {
  return toBig(v) === 0n ? '' : formatDateTimeNum(Number(v))
}

// Сегодняшняя дата в формате YYYYMMDD.
export function today(): number {
  const d = new Date()
  return d.getFullYear() * 10000 + (d.getMonth() + 1) * 100 + d.getDate()
}
