import {watch} from 'vue'
import {formatDate, formatTime, parseMoment} from '@/format/datetime'
import {useShell} from '@/shell/store'

// Поля фильтра с текстом даты (или даты со временем) в формате БД
export interface DateRangeFields {
  dateFrom: string
  dateTo: string
}

/**
 * Текст даты text, введенный по прежним форматам, в новых форматах; пустой или нечитаемый текст возвращается без
 * изменений. Время сохраняется, только если оно было в тексте.
 */
export function reformatDateText(text: string, from: {date: string; time: string}, to: {date: string; time: string}): string {
  if (!text.trim()) return text
  const moment = parseMoment(text, from.date, from.time)
  if (!moment) return text
  const date = formatDate(moment.date, to.date)
  return moment.hasTime && to.time ? `${date} ${formatTime(moment.date, to.time)}` : date
}

/**
 * Переводит даты фильтра в новый формат при смене форматов даты или времени БД. Нужно, потому что даты по умолчанию
 * подставляются при открытии вкладки, а вкладки восстанавливаются до загрузки настроек БД (и формат можно сменить в
 * настройках при открытой вкладке). Вызывать один раз на объект фильтра.
 */
export function reformatFilterDatesOnFormatChange(filter: DateRangeFields): void {
  const shell = useShell()
  watch([shell.dateFormat, shell.timeFormat], ([date, time], [oldDate, oldTime]) => {
    const from = {date: oldDate, time: oldTime}
    const to = {date, time}
    filter.dateFrom = reformatDateText(filter.dateFrom, from, to)
    filter.dateTo = reformatDateText(filter.dateTo, from, to)
  })
}
