import {formatDate} from '@/format/datetime'

// Диапазон дат фильтра в виде текста по формату даты БД
export interface DateRangeText {
  dateFrom: string
  dateTo: string
}

// Сдвиг на целое число лет; 29 февраля и конец месяца не переходят в следующий месяц (29.02.2028 + 1 год = 28.02.2029)
function addYears(date: Date, years: number): Date {
  const year = date.getFullYear() + years
  const lastDay = new Date(2000, 0, 1)
  lastDay.setFullYear(year, date.getMonth() + 1, 0)
  const result = new Date(2000, 0, 1)
  result.setFullYear(year, date.getMonth(), Math.min(date.getDate(), lastDay.getDate()))
  return result
}

/** Диапазон по умолчанию для окна курсов: от «сегодня минус год» до «сегодня плюс год». now подставляется снаружи. */
export function defaultDateRange(now: Date, dateFormat: string): DateRangeText {
  return {
    dateFrom: formatDate(addYears(now, -1), dateFormat),
    dateTo: formatDate(addYears(now, 1), dateFormat),
  }
}
