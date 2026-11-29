import {computed, ref} from 'vue'
import type {Violation} from '@/api/gen/common'
import type {MessageParams} from '@/i18n'
import {useShell} from '@/shell/store'
import {locateViolations} from './violationReport'

// Параметры нарушений с полным кодом счета: backend отдает коды предков через '~'
const CODE_PARAMS = ['account', 'full_code']

/**
 * Параметры нарушения для показа: в полных кодах счетов (account, full_code) разделитель '~' заменяется разделителем кодов БД,
 * список валют (currencies) приводится к виду "A, B".
 */
export function displayParams(params: Readonly<Record<string, string>>, codeSeparator: string): Record<string, string> {
  const p = {...params}
  for (const name of CODE_PARAMS) if (p[name] !== undefined) p[name] = p[name].split('~').join(codeSeparator)
  if (p.currencies !== undefined) p.currencies = p.currencies.split(',').map((c) => c.trim()).filter(Boolean).join(', ')
  return p
}

/**
 * Нарушения backend для формы документа «шапка + строки»: привязка к полям шапки и строк (lines[i].поле), очистка при правке,
 * общие сообщения. Правила проверки живут на backend, здесь только показ. headerFields/lineFields - имена полей API.
 */
export function useDocViolations(opts: {
  tr: (key: string, params?: MessageParams) => string
  headerFields: readonly string[]
  lineFields: readonly string[]
  // Ключи строк в текущей форме
  lineKeys: () => number[]
}) {
  const shell = useShell()
  const violations = ref<Violation[]>([])
  // Ключи строк, отправленных в последнем запросе: lines[i] в нарушениях - это sentKeys[i]
  const sentKeys = ref<number[]>([])
  const lineRe = new RegExp(`^lines\\[(\\d+)]\\.(${opts.lineFields.join('|')})$`)

  const text = (v: Violation): string => {
    const res = opts.tr(v.key, displayParams(v.params, shell.codeSeparator.value))
    return res === v.key ? v.message : res
  }
  const headerError = (field: string): string => {
    const v = violations.value.find((x) => x.field === field)
    return v ? text(v) : ''
  }
  const lineIndexOf = (line: {key: number}): number => sentKeys.value.indexOf(line.key)
  const lineError = (line: {key: number}, field: string): string => {
    const i = lineIndexOf(line)
    if (i < 0) return ''
    const v = violations.value.find((x) => x.field === `lines[${i}].${field}`)
    return v ? text(v) : ''
  }
  const clearHeader = (field: string): void => {
    violations.value = violations.value.filter((v) => v.field !== field)
  }
  const clearLine = (line: {key: number}, field: string): void => {
    const i = lineIndexOf(line)
    if (i >= 0) violations.value = violations.value.filter((v) => v.field !== `lines[${i}].${field}`)
  }
  // Нарушения без поля формы ("lines", "id", строки, которых уже нет): список для области сообщений
  const generalErrors = computed(() =>
    violations.value.filter((v) => {
      if (opts.headerFields.includes(v.field)) return false
      const m = lineRe.exec(v.field)
      return !m || sentKeys.value[Number(m[1])] === undefined || !opts.lineKeys().includes(sentKeys.value[Number(m[1])]!)
    }).map(text))

  // Нарушения с местом в форме (номер видимой строки) для окна сводки
  const items = computed(() => locateViolations(violations.value, {
    headerFields: opts.headerFields, lineFields: opts.lineFields, sentKeys: sentKeys.value, lineKeys: opts.lineKeys(), text,
  }))

  /** Нарушения проведения несут в params[paramName] поле документа, которое нужно исправить: такое нарушение привязывается к нему. */
  function setViolations(list: readonly Violation[], paramName: string): void {
    violations.value = list.map((v) => ({...v, field: v.params[paramName] || v.field}))
  }

  return {violations, sentKeys, headerError, lineError, clearHeader, clearLine, generalErrors, items, setViolations}
}
