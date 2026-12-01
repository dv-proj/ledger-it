import type {Account} from '@/api/gen/account'
import {PostedFilter} from '@/api/gen/batch'
import type {ViolationContext} from '@/batches/violationText'
import {formatStamp} from '@/format/datetime'
import {type MessageKey, type MessageParams, translate, useI18n} from '@/i18n'
import {useShell} from '@/shell/store'

/**
 * Настройки показа, с которыми сформирован отчет: язык, разделители, форматы даты и времени. Сформированные данные
 * (строки, итоги, шапка, нарушения, документ, диаграммы) строятся только из этого снимка, поэтому смена настроек
 * их не меняет - до нового формирования отчета пользователем.
 */
export interface ReportFormat {
  language: string
  decimalSeparator: string
  codeSeparator: string
  dateFormat: string
  timeFormat: string
  // перевод на языке снимка
  t: (key: MessageKey, params?: MessageParams) => string
  // момент (YYYYMMDDhhmmss) в форматах снимка
  formatDateTime: (stamp: string | number) => string
}

/** Снимок текущих настроек показа. */
export function captureReportFormat(): ReportFormat {
  const shell = useShell()
  const language = useI18n().language.value
  const dateFormat = shell.dateFormat.value
  const timeFormat = shell.timeFormat.value
  return {
    language,
    decimalSeparator: shell.decimalSeparator.value,
    codeSeparator: shell.codeSeparator.value,
    dateFormat,
    timeFormat,
    t: (key, params) => translate(language, key, params),
    formatDateTime: (stamp) => formatStamp(stamp, dateFormat, timeFormat),
  }
}

/** Контекст текстов нарушений по снимку; denom валют - из счетов на момент формирования. */
export function reportViolationContext(fmt: ReportFormat, accounts: readonly Account[] = []): ViolationContext {
  const list = [...accounts]
  return {
    language: fmt.language,
    decimalSeparator: fmt.decimalSeparator,
    denomOf: (id) => list.find((a) => a.currency?.id === id)?.currency?.denom,
    dateTime: (stamp) => fmt.formatDateTime(stamp),
    codeSeparator: fmt.codeSeparator,
  }
}

/** Период в шапке отчета: «с – по», «с …», «по …» или «весь период». */
export function reportPeriodText(dateFrom: string, dateTo: string, t: ReportFormat['t']): string {
  const from = dateFrom.trim()
  const to = dateTo.trim()
  if (from && to) return `${from} – ${to}`
  if (from) return t('activity.period.from', {date: from})
  if (to) return t('activity.period.to', {date: to})
  return t('activity.period.all')
}

// Названия фильтра по признаку проведения
const POSTED_LABELS: Record<PostedFilter, MessageKey> = {
  [PostedFilter.POSTED_FILTER_UNSPECIFIED]: 'batches.filter.posted_any',
  [PostedFilter.POSTED_FILTER_YES]: 'batches.filter.posted_yes',
  [PostedFilter.POSTED_FILTER_NO]: 'batches.filter.posted_no',
  [PostedFilter.UNRECOGNIZED]: 'batches.filter.posted_any',
}

/** Фильтр проведения в шапке отчета: «Проведение: …». */
export const postedSettingText = (posted: PostedFilter, t: ReportFormat['t']): string => `${t('activity.filter.posted')}: ${t(POSTED_LABELS[posted])}`
