import {computed, ref} from 'vue'
import type {Contract, LoanPaymentsRequest, LoanPaymentsResponse} from '@/api/gen/contract'
import {contractService} from '@/api/rpc'
import {minorText} from '@/docform/fields'
import {parseTime} from '@/format/datetime'
import {formatMoney, parseScaled} from '@/format/scaled'
import {useDialogs} from '@/dialogs/store'
import {useViolations} from '@/dialogs/violations'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {apiDateText} from './dates'
import {contractMoney} from './operationForm'

// Предел числа периодов за один расчет (ограничение ввода; допустимость проверяет backend)
export const LOAN_PERIODS_MAX = 120
const DEFAULT_PERIODS = '12'
// Время, которое backend гарантированно отвергнет: нечитаемый ввод не должен превращаться в 00:00
const INVALID_TIME = '-1'
// Вид погашения «аннуитет»: поправляется платеж целиком; у «равными долями» - тело платежа
const ANNUITY = 'annuity'

export type LoanPaymentsField = 'periods' | 'value' | 'time_of_day'
const FIELD_MAP: Record<string, LoanPaymentsField> = {periods: 'periods', value: 'value', time_of_day: 'time_of_day'}

// Строка предварительной таблицы: готовые тексты
export interface LoanPaymentsPreviewRow {
  date: string
  body: string
  interest: string
  total: string
  debtAfter: string
}

// Итог расчета: исходная точка, рассчитанное значение, строки и пропущенные даты (готовые тексты)
export interface LoanPaymentsPreview {
  startDate: string
  debt: string
  remaining: string
  computedValue: string
  // рассчитанное значение в минимальных единицах (для подстановки в поле)
  computedRaw: string
  rows: LoanPaymentsPreviewRow[]
  skipped: {date: string; reason: string}[]
}

/**
 * Форма «Рассчитать платежи» по кредиту: число периодов, «Учитывать черновики», платеж (аннуитет) или тело (равными долями) - пусто означает
 * рассчитанное значение, время суток. «Рассчитать» показывает предварительную таблицу, «Создать» создает черновики платежей. Расчет - на backend.
 */
export function useLoanPaymentsForm(contract: Contract) {
  const {language} = useI18n()
  const shell = useShell()
  const dialogs = useDialogs()
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)
  const separator = (): string => shell.decimalSeparator.value
  const {denom, digits, mark: currencyMark} = contractMoney(contract)

  const annuity = contract.loan?.repayment_kind_id === ANNUITY
  const valueLabel = computed(() => tr(annuity ? 'contract.loan_payments.field.value_annuity' : 'contract.loan_payments.field.value_equal'))

  const periodsValue = ref(DEFAULT_PERIODS)
  const includeDrafts = ref(true)
  const valueText = ref('')
  const midnight = new Date(2000, 0, 1, 0, 0, 0)
  const timeValue = ref(shell.formatTime(midnight))
  const busy = ref(false)
  const preview = ref<LoanPaymentsPreview | null>(null)
  // Создано черновиков (после «Создать»): null - еще не создавали
  const createdIds = ref<string[] | null>(null)

  const {editable, clear, errors, generalError, violations} = useViolations(FIELD_MAP, () => language.value)
  // Правка параметров делает предварительную таблицу устаревшей
  const stale = <T>(source: {value: T}, field: LoanPaymentsField) => {
    const e = editable(source, field)
    return computed({
      get: () => e.value,
      set: (v: T) => {
        e.value = v
        preview.value = null
      },
    })
  }
  const periods = stale(periodsValue, 'periods')
  const value = stale(valueText, 'value')
  const time = stale(timeValue, 'time_of_day')
  const drafts = computed({
    get: () => includeDrafts.value,
    set: (v: boolean) => {
      includeDrafts.value = v
      preview.value = null
    },
  })

  // Время суток hhmmss для API; нечитаемый текст - значение, которое отвергнет backend
  function timeOfDay(): string {
    const t = parseTime(timeValue.value, shell.timeFormat.value)
    return t ? String(t.hours * 10000 + t.minutes * 100 + t.seconds) : INVALID_TIME
  }

  function buildInput(): LoanPaymentsRequest {
    return {
      contract_id: contract.id, periods: periodsValue.value.trim() || '0', include_drafts: includeDrafts.value,
      value: parseScaled(valueText.value, denom, separator()), time_of_day: timeOfDay(),
    }
  }

  const money = (v: string): string => formatMoney(v, contract.currency, separator())
  const dateText = (v: string): string => apiDateText(v, shell.dateFormat.value)
  // Причина пропуска даты: перевод по id, неизвестная причина - как есть
  const reasonText = (reason: string): string => {
    const key = `contract.remind_skip.${reason}`
    const text = tr(key)
    return text === key ? reason : text
  }

  function toPreview(res: LoanPaymentsResponse): LoanPaymentsPreview {
    return {
      startDate: dateText(res.start_date), debt: money(res.debt), remaining: res.remaining, computedValue: money(res.computed_value), computedRaw: res.computed_value,
      rows: res.rows.map((r) => ({date: dateText(r.date), body: money(r.body), interest: money(r.interest), total: money(r.total), debtAfter: money(r.debt_after)})),
      skipped: res.skipped.map((s) => ({date: dateText(s.date), reason: reasonText(s.reason)})),
    }
  }

  // Запрос расчета (предпросмотр или создание); при нарушениях результат не показывается
  async function run(create: boolean): Promise<LoanPaymentsResponse | undefined> {
    if (busy.value) return undefined
    busy.value = true
    try {
      const req = buildInput()
      const res = create ? await contractService.createLoanPayments(req) : await contractService.previewLoanPayments(req)
      violations.value = res.violations
      if (res.violations.length > 0) {
        preview.value = null
        return undefined
      }
      preview.value = toPreview(res)
      return res
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  /** «Рассчитать»: предварительная таблица без создания. */
  const calculate = async (): Promise<boolean> => !!(await run(false))

  /** «Создать»: черновики платежей одной транзакцией; возвращает id созданных или undefined. */
  async function create(): Promise<string[] | undefined> {
    if (createdIds.value) return undefined
    const res = await run(true)
    if (!res) return undefined
    createdIds.value = res.created_ids
    return res.created_ids
  }

  // Подставляет рассчитанное значение в поле для правки (например, округления до банковского); таблица остается - значение то же
  function applyComputed(): void {
    if (!preview.value) return
    valueText.value = minorText(preview.value.computedRaw, denom, separator())
    clear('value')
  }

  return {
    tr, annuity, valueLabel, periods, drafts, value, time, digits, currencyMark, busy, preview, createdIds, errors, generalError,
    buildInput, calculate, create, applyComputed,
  }
}
