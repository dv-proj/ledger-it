import {reportParamsService} from '@/api/rpc'
import {formatDate, formatTime, parseMoment} from '@/format/datetime'

// Сохраненные параметры отчета: плоский объект "ключ: значение" с кодами (id и даты - числа, флаги - bool,
// перечисления - строковые коды); null - значение не задано. Хранятся в БД (таблица report_params).
export type ReportParamCodes = Record<string, string | number | boolean | null>

// Пауза после правки параметров перед сохранением
export const REPORT_PARAMS_SAVE_DELAY_MS = 500

/** Читает сохраненные параметры отчета; нет сохраненных - пустой объект. */
export async function loadReportParams(report: string): Promise<Record<string, unknown>> {
  const res = await reportParamsService.getReportParams({report})
  return res.params ?? {}
}

/** Дата периода -> код: пусто - null; только дата - YYYYMMDD; дата со временем - YYYYMMDDhhmmss (местное время);
 * нечитаемый текст - undefined (не сохраняется). */
export function dateCode(text: string, dateFormat: string, timeFormat: string): number | null | undefined {
  if (!text.trim()) return null
  const m = parseMoment(text, dateFormat, timeFormat)
  if (!m) return undefined
  const d = m.date
  const ymd = d.getFullYear() * 10000 + (d.getMonth() + 1) * 100 + d.getDate()
  return m.hasTime ? ymd * 1000000 + d.getHours() * 10000 + d.getMinutes() * 100 + d.getSeconds() : ymd
}

/** Код даты -> текст в форматах БД; null - пусто; неверный код - undefined. */
export function dateFromCode(code: unknown, dateFormat: string, timeFormat: string): string | undefined {
  if (code === null) return ''
  if (typeof code !== 'number' || !Number.isInteger(code) || code <= 0) return undefined
  const digits = String(code)
  if (digits.length !== 8 && digits.length !== 14) return undefined
  const part = (from: number, to: number): number => Number(digits.slice(from, to))
  const date = new Date(part(0, 4), part(4, 6) - 1, part(6, 8), part(8, 10) || 0, part(10, 12) || 0, part(12, 14) || 0)
  if (date.getMonth() !== part(4, 6) - 1 || date.getDate() !== part(6, 8)) return undefined
  const text = formatDate(date, dateFormat)
  return digits.length === 14 ? [text, formatTime(date, timeFormat)].filter(Boolean).join(' ') : text
}

/** Код id (число) -> строка id как в API; null или 0 - пусто; неверный код - undefined. */
export function idFromCode(code: unknown): string | undefined {
  if (code === null || code === 0) return ''
  return typeof code === 'number' && Number.isInteger(code) && code > 0 ? String(code) : undefined
}

/** Строка id как в API -> код: пусто или "0" - null. */
export const idCode = (id: string): number | null => (id && id !== '0' ? Number(id) : null)

/** Значение заданного типа или undefined (сохраненное значение иного типа не применяется). */
export const boolFromCode = (code: unknown): boolean | undefined => (typeof code === 'boolean' ? code : undefined)
export const stringFromCode = (code: unknown): string | undefined => (typeof code === 'string' ? code : code === null ? '' : undefined)

/** Отложенное сохранение параметров отчета: повторный вызов откладывает запись, одинаковые наборы не пишутся. */
export function createParamsSaver(report: string, onError: (err: unknown) => void, delay = REPORT_PARAMS_SAVE_DELAY_MS) {
  let timer: ReturnType<typeof setTimeout> | undefined
  let pending: ReportParamCodes | undefined
  let last = ''

  const cancel = (): void => {
    if (timer !== undefined) clearTimeout(timer)
    timer = undefined
    pending = undefined
  }

  async function write(params: ReportParamCodes): Promise<void> {
    const text = JSON.stringify(params)
    if (text === last) return
    last = text
    try {
      await reportParamsService.saveReportParams({report, params})
    } catch (err) {
      last = ''
      onError(err)
    }
  }

  return {
    /** Запоминает набор как уже сохраненный (например, только что прочитанный). */
    remember(params: ReportParamCodes): void {
      last = JSON.stringify(params)
    },
    schedule(params: ReportParamCodes): void {
      cancel()
      pending = params
      timer = setTimeout(() => {
        timer = undefined
        pending = undefined
        void write(params)
      }, delay)
    },
    /** Сохраняет отложенный набор сразу (закрытие окна отчета). */
    flush(): void {
      const params = pending
      cancel()
      if (params) void write(params)
    },
    cancel,
    /** Сбрасывает запомненный набор (смена БД). */
    reset(): void {
      cancel()
      last = ''
    },
  }
}
