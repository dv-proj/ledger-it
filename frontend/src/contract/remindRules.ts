import {computed, ref} from 'vue'
import type {Violation} from '@/api/gen/common'
import type {ContractRemindRule, ContractRemindRuleInput} from '@/api/gen/contract'
import {useTrailingEmptyLine} from '@/docform/trailing'
import {useDocViolations} from '@/docform/violations'
import type {MessageParams} from '@/i18n'

// Виды периода правила напоминаний и пределы числа (day_no) - только для ограничения ввода; допустимость проверяет backend
export const REMIND_PERIODS = ['days', 'week', 'month', 'quarter', 'half_year', 'year'] as const
export type RemindPeriod = (typeof REMIND_PERIODS)[number]
export const REMIND_DAY_MAX: Record<string, number | undefined> = {days: undefined, week: 7, month: 31, quarter: 92, half_year: 184, year: 366}

export type RemindRuleField = 'operation_id' | 'period_kind' | 'day_no' | 'notify_days'
const RULE_FIELDS: readonly RemindRuleField[] = ['operation_id', 'period_kind', 'day_no', 'notify_days']
// Уведомлять в диапазоне дней у нового правила (значение по умолчанию)
export const REMIND_NOTIFY_DAYS_DEFAULT = '3'

// Строка таблицы правил в диалоге договора: значения как их ввел пользователь
export interface RemindRuleRow {
  key: number
  // id операции; '' - не выбрана
  operation: string
  // вид периода; '' - не выбран
  period: string
  // число (смысл зависит от вида периода)
  day: string
  // уведомлять в диапазоне дней; '' - не уведомлять
  notify: string
}

// Пустая строка - без операции, периода и числа (диапазон уведомления заполнен по умолчанию и не считается)
const isEmptyRow = (r: RemindRuleRow): boolean => r.operation === '' && r.period === '' && r.day.trim() === ''

const toRow = (r: ContractRemindRule, key: number): RemindRuleRow => ({
  key, operation: r.operation_id, period: r.period_kind, day: r.day_no === '0' ? '' : r.day_no, notify: r.notify_days ?? '',
})

/**
 * Правила напоминаний в диалоге договора: строки с пустой строкой в конце (как строки выплаты), удаление строк, нарушения backend по строкам.
 * Правила сохраняются отдельно от договора (ReplaceContractRemindRules): нарушения rules[i].поле привязываются к отправленным строкам.
 */
export function useRemindRules(initial: readonly ContractRemindRule[], tr: (key: string, params?: MessageParams) => string) {
  let keyCounter = 0
  const nextKey = (): number => ++keyCounter
  const empty = (): RemindRuleRow => ({key: nextKey(), operation: '', period: '', day: '', notify: REMIND_NOTIFY_DAYS_DEFAULT})

  const rows = ref<RemindRuleRow[]>(initial.map((r) => toRow(r, nextKey())))
  useTrailingEmptyLine(rows, {isEmpty: isEmptyRow, create: empty, enabled: () => true})

  const v = useDocViolations({tr, headerFields: [], lineFields: RULE_FIELDS, lineKeys: () => rows.value.map((r) => r.key)})
  const rowError = (row: {key: number}, field: RemindRuleField): string => v.lineError(row, field)

  function setField(row: RemindRuleRow, field: RemindRuleField, value: string): void {
    if (field === 'operation_id') row.operation = value
    else if (field === 'period_kind') row.period = value
    else if (field === 'day_no') row.day = value
    else row.notify = value
    v.clearLine(row, field)
  }

  function removeRow(key: number): void {
    rows.value = rows.value.filter((r) => r.key !== key)
  }

  // Отправляемые правила (без пустых строк) и ключи их строк
  function buildInput(): {rules: ContractRemindRuleInput[]; keys: number[]} {
    const sent = rows.value.filter((r) => !isEmptyRow(r))
    return {
      keys: sent.map((r) => r.key),
      rules: sent.map((r) => {
        const rule: ContractRemindRuleInput = {operation_id: r.operation, period_kind: r.period, day_no: r.day.trim() === '' ? '0' : r.day.trim()}
        // пустой диапазон - не уведомлять: поле не отправляется
        if (r.notify.trim() !== '') rule.notify_days = r.notify.trim()
        return rule
      }),
    }
  }

  // Нарушения замены правил: поля rules[i].поле приводятся к виду строк документа lines[i].поле
  function setViolations(list: readonly Violation[], keys: number[]): void {
    v.sentKeys.value = keys
    v.violations.value = list.map((x) => ({...x, field: x.field.replace(/^rules\[/, 'lines[')}))
  }

  // Заполняет строки сохраненными правилами
  function load(rules: readonly ContractRemindRule[]): void {
    rows.value = rules.map((r) => toRow(r, nextKey()))
    v.violations.value = []
  }

  const generalErrors = computed(() => v.generalErrors.value)

  return {rows, rowError, setField, removeRow, buildInput, setViolations, load, generalErrors}
}
