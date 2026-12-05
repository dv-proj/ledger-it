import {computed, ref, watch} from 'vue'
import type {Violation} from '@/api/gen/common'
import type {Contract, ContractBatch} from '@/api/gen/contract'
import {contractService} from '@/api/rpc'
import {useViolationContext, type ViolationsView} from '@/batches/batchesList'
import {violationText} from '@/batches/violationText'
import {useDialogs} from '@/dialogs/store'
import {duplicateNote} from '@/docform/duplicate'
import {type MessageKey, t} from '@/i18n'
import {useShell} from '@/shell/store'
import {contractTerms} from './amend'
import type {OperationCopy} from './operationForm'
import {isLedgerOperation, operationRows} from './operationRows'
import {contractsPosition} from './contractsPosition'

// Состояние нижней части вкладки договоров: операции выбранного договора - список с сервера, выбор, действия над выбранной операцией.
// contract - выбранный договор (undefined - не выбран); список перечитывается при смене договора.
// onChanged - операции изменились так, что мог измениться договор (проведение, отмена, удаление): верхний список перечитывается
export function useOperationsList(contract: () => Contract | undefined, onChanged: () => void = () => undefined) {
  const shell = useShell()
  const dialogs = useDialogs()

  const batches = ref<ContractBatch[]>([])
  const selectedId = ref('')
  watch(selectedId, (id) => {
    const c = contract()
    if (id && c) Object.assign(contractsPosition, {operationId: id, operationContractId: c.id})
  }, {flush: 'sync'})
  const loading = ref(false)
  const loaded = ref(false)
  const violationsView = ref<ViolationsView | null>(null)
  let loadSeq = 0

  const rows = computed(() => {
    const c = contract()
    return operationRows(batches.value, {decimalSeparator: shell.decimalSeparator.value, dateTime: shell.formatDateTime, terms: c ? contractTerms(c) : undefined})
  })
  const selected = computed(() => batches.value.find((b) => b.id === selectedId.value))
  // Операция с проводками ГК (выплата, операции вклада и кредита, прочий платеж): ее можно дублировать и смотреть проводки
  const selectedLedger = computed(() => (isLedgerOperation(selected.value?.operation?.id) ? selected.value : undefined))
  const violationContext = useViolationContext(() => [])

  // Загружает операции договора; выбор сохраняется, если строка осталась в списке; preferId - выбрать эту операцию
  async function reload(preferId?: string): Promise<void> {
    const seq = ++loadSeq
    const c = contract()
    if (!c) {
      batches.value = []
      selectedId.value = ''
      loaded.value = false
      loading.value = false
      return
    }
    loading.value = true
    try {
      const res = await contractService.listContractBatches({contract_id: c.id, number: ''})
      if (seq !== loadSeq) return
      batches.value = res.batches
      loaded.value = true
      const remembered = contractsPosition.operationContractId === c.id ? contractsPosition.operationId : ''
      const want = preferId ?? (selectedId.value || remembered)
      // Если прежнего выбора нет, выделяется первая строка (для команд по горячим клавишам)
      selectedId.value = res.batches.some((b) => b.id === want) ? want : (rows.value[0]?.id ?? '')
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  const select = (id: string): void => {
    selectedId.value = id
  }

  function move(delta: number): void {
    if (rows.value.length === 0) return
    const index = rows.value.findIndex((r) => r.id === selectedId.value)
    const next = index < 0 ? (delta > 0 ? 0 : rows.value.length - 1) : Math.min(Math.max(index + delta, 0), rows.value.length - 1)
    selectedId.value = rows.value[next]!.id
  }

  // Возвращает true, если клавиша обработана (Enter открывает редактор - это делает компонент)
  function onKey(key: string): boolean {
    if (key === 'ArrowDown') move(1)
    else if (key === 'ArrowUp') move(-1)
    else if (key === 'Home') selectedId.value = rows.value[0]?.id ?? ''
    else if (key === 'End') selectedId.value = rows.value[rows.value.length - 1]?.id ?? ''
    else return false
    return true
  }

  function showViolations(title: MessageKey, vs: readonly Violation[]): void {
    const ctx = violationContext()
    violationsView.value = {title, lines: vs.map((v) => violationText(v, ctx))}
  }

  // Удаляет выбранную операцию после подтверждения; затем выбирается следующая операция, иначе предыдущая
  async function removeSelected(): Promise<void> {
    const b = selected.value
    if (!b) return
    const index = batches.value.findIndex((x) => x.id === b.id)
    const ok = await dialogs.askConfirm(t('contract.operation.delete.title'), t('contract.operation.delete.text', {id: b.id, date: shell.formatDateTime(b.date_time)}), t('dialog.delete'))
    if (!ok) return
    try {
      const res = await contractService.deleteContractBatch({id: b.id})
      if (res.violations.length > 0) {
        showViolations('contract.operation.delete.violations_title', res.violations)
        return
      }
    } catch (err) {
      dialogs.showError(err)
      return
    }
    const neighbour = batches.value[index + 1] ?? batches.value[index - 1]
    batches.value = batches.value.filter((x) => x.id !== b.id)
    selectedId.value = neighbour?.id ?? ''
    await reload(neighbour?.id)
    onChanged()
  }

  // Проведение/отмена проведения выбранной операции (любого вида); нарушения показываются в общем диалоге, выбор сохраняется;
  // после успеха перечитывается и договор: проведение открытия или закрытия меняет его состояние
  async function run(post: boolean): Promise<void> {
    const b = selected.value
    if (!b || b.posted === post) return
    try {
      const res = post ? await contractService.postContractBatch({id: b.id}) : await contractService.unpostContractBatch({id: b.id})
      if (res.violations.length > 0) {
        showViolations(post ? 'contract.operation.post.violations_title' : 'contract.operation.unpost.violations_title', res.violations)
        return
      }
    } catch (err) {
      dialogs.showError(err)
      return
    }
    await reload(b.id)
    onChanged()
  }

  // «Дублировать»: образец и примечание копии для диалога создания (новая несохраненная операция с текущим моментом);
  // undefined - выбрана операция без проводок ГК
  function duplicateSource(): OperationCopy | undefined {
    const b = selectedLedger.value
    if (!b) return undefined
    return {batch: b, note: duplicateNote({id: b.id, dateTime: shell.formatDateTime(b.date_time), note: b.note})}
  }

  // Смена выбранного договора: список перечитывается (или очищается, если договор не выбран)
  watch(() => contract()?.id, () => {
    selectedId.value = ''
    batches.value = []
    loaded.value = false
    void reload()
  })

  return {
    batches, rows, selectedId, selected, selectedLedger, loading, loaded, violationsView,
    init: reload, reload, refresh: reload, select, onKey, removeSelected, duplicateSource,
    post: () => run(true),
    unpost: () => run(false),
    closeViolations: (): void => {
      violationsView.value = null
    },
  }
}
