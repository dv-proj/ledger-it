import {computed, nextTick, onScopeDispose, reactive, ref, shallowRef, watch} from 'vue'
import type {NearestContractOperation} from '@/api/gen/contract'
import {contractService} from '@/api/rpc'
import {lineAccountText} from '@/batches/rows'
import {apiDateText} from '@/contract/dates'
import {enumLabel} from '@/contract/labels'
import {useDialogs} from '@/dialogs/store'
import {useShell} from '@/shell/store'
import {boolFromCode, createParamsSaver, loadReportParams, type ReportParamCodes} from './reportParams'

// Идентификатор отчета в сохраненных параметрах (report_params)
export const CONTRACT_OPERATIONS_REPORT = 'contract_operations'

// Параметры отчета
export interface ContractOperationsParams {
  // только договоры, у которых ближайшая дата попадает в диапазон уведомления своего правила
  notifyOnly: boolean
}

export const defaultContractOperationsParams = (): ContractOperationsParams => ({notifyOnly: false})

/** Параметры -> коды для сохранения. */
export const toContractOperationsCodes = (p: ContractOperationsParams): ReportParamCodes => ({notify_only: p.notifyOnly})

/** Применяет сохраненные коды поверх параметров; неверные значения пропускаются. */
export function applyContractOperationsCodes(p: ContractOperationsParams, codes: Record<string, unknown>): void {
  const notifyOnly = boolFromCode(codes.notify_only)
  if (notifyOnly !== undefined) p.notifyOnly = notifyOnly
}

// Строка таблицы: значения готовы к показу
export interface ContractOperationRow {
  key: string
  contractId: string
  kind: string
  counterparty: string
  note: string
  date: string
  overdue: boolean
  // название операции даты
  operation: string
}

export function toContractOperationRow(o: NearestContractOperation, dateFormat: string, codeSeparator: string): ContractOperationRow {
  return {
    key: `${o.contract_id}/${o.operation_id}`,
    contractId: o.contract_id,
    kind: enumLabel('contract_kind', o.kind),
    counterparty: o.counterparty && o.counterparty.id !== '0' ? lineAccountText(o.counterparty.full_code, o.counterparty.name, codeSeparator) : '',
    note: o.note,
    date: apiDateText(o.date, dateFormat),
    overdue: o.overdue,
    operation: o.operation_id ? enumLabel('contract_operation', {id: o.operation_id, label: ''}) : '',
  }
}

// Состояние вкладки «Ближайшие операции договоров»: параметр, таблица с сервера в его порядке (только чтение)
export function useContractOperations() {
  const dialogs = useDialogs()
  const shell = useShell()

  const params = reactive<ContractOperationsParams>(defaultContractOperationsParams())
  const operations = shallowRef<NearestContractOperation[]>([])
  const loading = ref(false)
  const loaded = ref(false)
  let loadSeq = 0

  const rows = computed(() => operations.value.map((o) => toContractOperationRow(o, shell.dateFormat.value, shell.codeSeparator.value)))

  async function reload(): Promise<void> {
    const seq = ++loadSeq
    loading.value = true
    try {
      const res = await contractService.listNearestContractOperations({notify_only: params.notifyOnly})
      if (seq !== loadSeq) return
      operations.value = res.operations
      loaded.value = true
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  // Параметры заполнены (по умолчанию, затем сохраненными): до этого их правка таблицу не перечитывает
  let ready = false
  const saver = createParamsSaver(CONTRACT_OPERATIONS_REPORT, (err) => dialogs.showError(err))

  // При открытии параметры - значения по умолчанию, поверх них - сохраненные; затем таблица
  async function init(): Promise<void> {
    Object.assign(params, defaultContractOperationsParams())
    const saved = await loadReportParams(CONTRACT_OPERATIONS_REPORT).catch((err: unknown) => {
      dialogs.showError(err)
      return {}
    })
    applyContractOperationsCodes(params, saved)
    saver.remember(toContractOperationsCodes(params))
    await nextTick()
    ready = true
    await reload()
  }

  // Правка параметра перечитывает таблицу и сохраняется в БД (после паузы)
  watch(params, () => {
    if (!ready) return
    void reload()
    saver.schedule(toContractOperationsCodes(params))
  }, {deep: true})
  onScopeDispose(() => saver.flush())

  return {params, rows, loading, loaded, init, reload}
}
