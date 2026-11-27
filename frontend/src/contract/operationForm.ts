import {computed, ref, watch} from 'vue'
import type {Violation} from '@/api/gen/common'
import type {Contract, ContractBatch, ContractBatchResult} from '@/api/gen/contract'
import {contractService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {useViolations} from '@/dialogs/violations'
import {scaledDigits} from '@/format/scaled'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {useDateTimeText} from './dateTimeText'

// Дата, которую backend гарантированно отвергнет: нераспознанный ввод не должен превращаться в "сейчас"
export const INVALID_STAMP = '1'
// Знаков дроби суммы, пока валюта договора неизвестна
const DEFAULT_DIGITS = 2

/** Валюта договора для полей сумм: denom, число знаков дроби и знак (символ или код). */
export function contractMoney(contract: Contract) {
  const currency = contract.currency
  return {
    denom: currency?.denom ?? 1,
    digits: currency ? scaledDigits(currency.denom) : DEFAULT_DIGITS,
    mark: currency ? currency.symbol || currency.id : '',
  }
}

// Копия операции для «Дублировать»: новая несохраненная операция с полями образца, текущим моментом и примечанием копии
export interface OperationCopy {
  // операция-образец
  batch: ContractBatch
  // примечание копии
  note: string
}

// Параметры общей части формы операции договора
export interface OperationCoreOptions<F extends string> {
  // операция, переданная в диалог (не задана - новая)
  batch?: ContractBatch
  // соответствие поля нарушения (backend) полю формы; поле "date_time" обрабатывается общей частью
  fieldMap: Record<string, F | 'date_time'>
  // заполняет поля своего вида значениями операции (дата-время и примечание заполняет общая часть);
  // форма вызывает load(batch) сама, когда ее поля созданы
  fill: (b: ContractBatch) => void
  // создает (current не задана) или изменяет операцию; dateTime - момент для API
  save: (current: ContractBatch | undefined, dateTime: string) => Promise<ContractBatchResult>
}

/**
 * Общая часть формы операции договора с датой-временем и примечанием: создание, если batch не задана, иначе изменение
 * непроведенной операции; проведенная - только просмотр. Сохранение, «Сохранить и провести», отмена проведения;
 * нарушения backend показываются у полей (поле из params.contract_field у нарушений проведения), остальные - общим текстом.
 */
export function useOperationCore<F extends string>(opts: OperationCoreOptions<F>) {
  const {language} = useI18n()
  const dialogs = useDialogs()
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)

  const current = ref<ContractBatch | undefined>(opts.batch)
  const posted = ref(opts.batch?.posted ?? false)
  const viewOnly = computed(() => posted.value)
  const dateTime = useDateTimeText(opts.batch?.date_time)
  const note = ref('')
  const busy = ref(false)

  const {clear, errors, generalError, violations} = useViolations<F | 'date_time'>(opts.fieldMap, () => language.value)
  watch(dateTime.text, () => clear('date_time'))
  // Нечитаемый текст даты: подсказка о формате (блокирует сохранение); иначе нарушение backend
  const dateError = computed(() => (dateTime.invalid.value ? dateTime.hint.value : errors.value.date_time))

  // Нарушения проведения несут в params.contract_field поле операции, которое нужно исправить
  const setViolations = (list: readonly Violation[]): void => {
    violations.value = list.map((v) => ({...v, field: v.params.contract_field || v.field}))
  }

  // Заполняет форму значениями операции
  function load(b: ContractBatch): void {
    current.value = b
    posted.value = b.posted
    dateTime.load(b.date_time)
    note.value = b.note
    opts.fill(b)
    violations.value = []
  }

  // Заполняет новую операцию полями образца: дата-время - текущий момент, примечание - примечание копии
  function copy(c: OperationCopy): void {
    dateTime.load()
    note.value = c.note
    opts.fill(c.batch)
  }

  // Сохраненная операция или undefined (нарушения показаны либо показана ошибка); при нарушениях диалог остается открытым
  async function submit(): Promise<ContractBatch | undefined> {
    if (busy.value || viewOnly.value || dateTime.invalid.value) return undefined
    busy.value = true
    try {
      const result = await opts.save(current.value, dateTime.stamp() ?? INVALID_STAMP)
      setViolations(result.violations)
      if (result.violations.length > 0 || !result.batch) return undefined
      load(result.batch)
      return result.batch
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  // Проведение/отмена проведения сохраненной операции; при успехе форма обновляется результатом
  async function runPosted(post: boolean): Promise<boolean> {
    const b = current.value
    if (busy.value || !b) return false
    busy.value = true
    try {
      const result = post ? await contractService.postContractBatch({id: b.id}) : await contractService.unpostContractBatch({id: b.id})
      setViolations(result.violations)
      if (result.violations.length > 0) return false
      if (result.batch) load(result.batch)
      return true
    } catch (err) {
      dialogs.showError(err)
      return false
    } finally {
      busy.value = false
    }
  }

  /** "Сохранить и провести": сохранение как в submit, затем PostContractBatch; при нарушениях проведения операция остается сохраненной (current). */
  async function submitAndPost(): Promise<{id?: string; posted: boolean}> {
    if (busy.value) return {posted: false}
    const saved = await submit()
    if (!saved) return {posted: false}
    const ok = await runPosted(true)
    return {id: saved.id, posted: ok}
  }

  return {
    current, posted, viewOnly, busy, tr, dateTime, dateError, note, errors, generalError, clear, violations, load, copy,
    submit, submitAndPost, post: () => runPosted(true), unpost: () => runPosted(false),
  }
}

// То, что общий каркас диалога операции (OperationDialog) берет из формы
export type OperationCore = Pick<ReturnType<typeof useOperationCore>, 'current' | 'viewOnly' | 'busy' | 'tr' | 'generalError' | 'submit' | 'submitAndPost' | 'unpost'>
