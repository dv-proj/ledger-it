import {computed, ref, watch} from 'vue'
import type {Contract, ContractBatch} from '@/api/gen/contract'
import {contractService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {useViolations} from '@/dialogs/violations'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {apiDate} from './dates'
import {useDateTimeText} from './dateTimeText'
import {enumLabel} from './labels'

// Операции состояния договора: открытие и закрытие
export type StateOperationId = 'open' | 'close'

export type StateOperationField = 'date_time'
// Соответствие поля нарушения (backend) полю формы; остальные нарушения (id, operation_id) - общие сообщения
const FIELD_MAP: Record<string, StateOperationField> = {date_time: 'date_time'}

/**
 * Состояние и отправка формы открытия/закрытия договора (создание, если batch не задана, иначе изменение непроведенной операции); без привязки к компоненту.
 * Правила проверки живут на backend: форма отправляет значения и показывает нарушения.
 */
export function useStateOperationForm(contract: Contract, operationId: StateOperationId, batch?: ContractBatch) {
  const {language} = useI18n()
  const dialogs = useDialogs()
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)

  const current = ref<ContractBatch | undefined>(batch)
  const posted = ref(batch?.posted ?? false)
  const viewOnly = computed(() => posted.value)
  const dateTime = useDateTimeText(batch?.date_time)
  // Новое открытие: по умолчанию - дата начала договора (местная полночь); без даты начала - текущий момент
  const start = !batch && operationId === 'open' ? apiDate(contract.date_start) : undefined
  if (start) dateTime.loadMoment(start)
  const note = ref(batch?.note ?? '')
  const busy = ref(false)
  const {clear, errors, generalError, violations} = useViolations(FIELD_MAP, () => language.value)
  watch(dateTime.text, () => clear('date_time'))

  const operationLabel = computed(() => enumLabel('contract_operation', batch?.operation ?? {id: operationId, label: operationId}))

  // Заполняет форму значениями операции
  function load(b: ContractBatch): void {
    current.value = b
    posted.value = b.posted
    dateTime.load(b.date_time)
    note.value = b.note
    violations.value = []
  }

  // Сохраненная операция или undefined (нарушения показаны либо показана ошибка); при нарушениях диалог остается открытым
  async function submit(): Promise<ContractBatch | undefined> {
    if (busy.value || viewOnly.value || dateTime.invalid.value) return undefined
    busy.value = true
    try {
      // Нечитаемую дату backend отвергнет: сюда она не доходит (invalid), "1" - страховка
      const date_time = dateTime.stamp() ?? '1'
      const result = current.value
        ? await contractService.updateStateOperation({id: current.value.id, date_time, note: note.value})
        : await contractService.createStateOperation({contract_id: contract.id, operation_id: operationId, date_time, note: note.value})
      violations.value = result.violations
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
      violations.value = result.violations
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
    current, posted, viewOnly, busy, tr, dateTime, note, operationLabel, errors, generalError,
    submit, submitAndPost, post: () => runPosted(true), unpost: () => runPosted(false),
  }
}
