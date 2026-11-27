import {computed, ref, watch} from 'vue'
import type {Contract, ContractBatch, CreateRemindDraftsRequest} from '@/api/gen/contract'
import {contractService} from '@/api/rpc'
import {today} from '@/format/calendar'
import {parseTime} from '@/format/datetime'
import {useDialogs} from '@/dialogs/store'
import {useViolations} from '@/dialogs/violations'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {apiDateText, dateTextToApi} from './dates'
import {LOAN_KIND} from './amend'
import {enumLabel} from './labels'
import {isUnplannedOperation, LOAN_PAYMENT_OPERATION} from './operationRows'

// Режим создания черновиков: на период «с … по …» или N повторений, начиная с даты
export type RemindDraftsMode = 'period' | 'count'

// Предел повторений за один запуск (ограничение ввода; допустимость проверяет backend)
export const REMIND_DRAFTS_MAX = 120
const DEFAULT_COUNT = '12'
// Время, которое backend гарантированно отвергнет: нечитаемый ввод не должен превращаться в 00:00
const INVALID_TIME = '-1'

export type RemindDraftsField = 'date_from' | 'date_to' | 'count' | 'time_of_day'
// Соответствие поля нарушения (backend) полю формы; остальные (operation_id, sample_id, date_start, ...) - общие сообщения
const FIELD_MAP: Record<string, RemindDraftsField> = {date_from: 'date_from', date_to: 'date_to', count: 'count', time_of_day: 'time_of_day'}

// Итог создания: число созданных черновиков и пропущенные даты с причинами (готовые тексты)
export interface RemindDraftsSummary {
  createdIds: string[]
  skipped: {date: string; reason: string}[]
}

/**
 * Образец для «Создать черновики»: операция договора, по правилам напоминаний которой создаются черновики. Подходят операции,
 * у которых есть правила договора (кроме открытия, закрытия, изменения условий и платежа кредита - его создает расчет платежей).
 * Выбранная операция подходит - образец она; иначе - последняя подходящая операция списка (batches - в порядке сервера, по убыванию даты),
 * так что действие доступно и без выбора строки. undefined - подходящих операций нет. Остальные условия проверяет backend.
 */
export function draftsSample(contract: Contract | undefined, batches: readonly ContractBatch[], selected: ContractBatch | undefined): ContractBatch | undefined {
  if (!contract) return undefined
  const isLoan = contract.kind?.id === LOAN_KIND
  const planned = (b: ContractBatch | undefined): boolean => {
    const id = b?.operation?.id
    if (!id || isUnplannedOperation(id) || (isLoan && id === LOAN_PAYMENT_OPERATION)) return false
    return contract.remind_rules.some((r) => r.operation_id === id)
  }
  if (planned(selected)) return selected
  return batches.find(planned)
}

/**
 * Состояние и отправка формы «Создать черновики» по правилам напоминаний договора; образец - выбранная операция (sample),
 * ее операция - та, для которой берутся правила. Правила проверки и вычисление дат живут на backend.
 */
export function useRemindDraftsForm(contract: Contract, sample: ContractBatch) {
  const {language} = useI18n()
  const shell = useShell()
  const dialogs = useDialogs()
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)

  const operationId = sample.operation?.id ?? ''
  const operationLabel = computed(() => enumLabel('contract_operation', sample.operation))
  // Правила выбранной операции: показываются в диалоге как пояснение
  const rules = computed(() => contract.remind_rules.filter((r) => r.operation_id === operationId)
    .map((r) => `${tr(`contract_remind_period.${r.period_kind}`)}: ${r.day_no}`))

  const mode = ref<RemindDraftsMode>('period')
  const dateFromValue = ref(shell.formatDate(today()))
  const dateToValue = ref('')
  const countValue = ref(DEFAULT_COUNT)
  const midnight = new Date(2000, 0, 1, 0, 0, 0)
  const timeValue = ref(shell.formatTime(midnight))
  const busy = ref(false)
  const summary = ref<RemindDraftsSummary | null>(null)

  const {editable, errors, generalError, violations, clear} = useViolations(FIELD_MAP, () => language.value)
  const dateFrom = editable(dateFromValue, 'date_from')
  const dateTo = editable(dateToValue, 'date_to')
  const count = editable(countValue, 'count')
  const time = editable(timeValue, 'time_of_day')
  watch(mode, () => {
    clear('date_to')
    clear('count')
  })

  // Время суток hhmmss для API; нечитаемый текст - значение, которое отвергнет backend
  function timeOfDay(): string {
    const t = parseTime(timeValue.value, shell.timeFormat.value)
    return t ? String(t.hours * 10000 + t.minutes * 100 + t.seconds) : INVALID_TIME
  }

  function buildInput(): CreateRemindDraftsRequest {
    const period = mode.value === 'period'
    return {
      contract_id: contract.id, operation_id: operationId, mode: mode.value, sample_id: sample.id,
      date_from: dateTextToApi(dateFromValue.value, shell.dateFormat.value),
      date_to: period ? dateTextToApi(dateToValue.value, shell.dateFormat.value) : '0',
      count: period ? '0' : (countValue.value.trim() || '0'),
      time_of_day: timeOfDay(),
    }
  }

  // Причина пропуска даты: перевод по id, неизвестная причина - как есть
  const reasonText = (reason: string): string => {
    const key = `contract.remind_skip.${reason}`
    const text = tr(key)
    return text === key ? reason : text
  }

  // Создает черновики; при успехе запоминает итог (созданные и пропущенные даты), при нарушениях ничего не создано
  // Возвращает id созданных черновиков или undefined (нарушения либо ошибка)
  async function submit(): Promise<string[] | undefined> {
    if (busy.value || summary.value) return undefined
    busy.value = true
    try {
      const res = await contractService.createRemindDrafts(buildInput())
      violations.value = res.violations
      if (res.violations.length > 0) return undefined
      summary.value = {
        createdIds: res.created_ids,
        skipped: res.skipped.map((s) => ({date: apiDateText(s.date, shell.dateFormat.value), reason: reasonText(s.reason)})),
      }
      return res.created_ids
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  return {tr, operationLabel, rules, mode, dateFrom, dateTo, count, time, busy, summary, errors, generalError, buildInput, submit}
}
