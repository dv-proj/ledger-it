import {computed, onScopeDispose, reactive, ref, watch} from 'vue'
import type {Violation} from '@/api/gen/common'
import type {Contract} from '@/api/gen/contract'
import type {AnalyticSet} from '@/api/gen/analytic'
import {contractService} from '@/api/rpc'
import {useViolationContext, type ViolationsView} from '@/batches/batchesList'
import {violationText} from '@/batches/violationText'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {ANALYTIC_SET_REVISIONS, analyticSetIdChoices, listAllAnalyticSets} from '@/analytics/setOptions'
import {today} from '@/format/calendar'
import {reloadOnRevision} from '@/catalog/revisions'
import {useEnums} from '@/enums/store'
import {useDialogs} from '@/dialogs/store'
import {type MessageKey, t} from '@/i18n'
import {useShell} from '@/shell/store'
import {EMPTY_CONTRACT_FILTER, type ContractFilter, toContractRequest} from './filter'
import {enumLabel} from './labels'
import {contractRows} from './rows'
import {dateToApi} from './dates'
import {resetContractsPosition, contractsPosition} from './contractsPosition'

// Пауза после правки фильтра перед повторным запросом
export const CONTRACT_FILTER_DEBOUNCE_MS = 250

// Фильтр живет вместе с приложением и сбрасывается при смене БД
const filter = reactive<ContractFilter>({...EMPTY_CONTRACT_FILTER})

export function resetContractFilter(): void {
  Object.assign(filter, EMPTY_CONTRACT_FILTER)
  resetContractsPosition()
}

watch(useShell().dbPath, resetContractFilter)

// Состояние вкладки договоров: фильтр, список с сервера, выбор, действия над выбранным договором
export function useContractList() {
  const shell = useShell()
  const dialogs = useDialogs()

  const contracts = ref<Contract[]>([])
  const analyticSets = ref<AnalyticSet[]>([])
  const enums = useEnums()
  const kinds = enums.contractKinds
  const states = enums.contractStates
  const selectedId = ref('')
  watch(selectedId, (id) => void (id && (contractsPosition.contractId = id)), {flush: 'sync'})
  const loading = ref(false)
  const loaded = ref(false)
  const violationsView = ref<ViolationsView | null>(null)
  let loadSeq = 0
  // Фильтр, по которому список запрошен последним: правка, не меняющая его, повторного запроса не вызывает
  let loadedKey = ''
  let timer: ReturnType<typeof setTimeout> | undefined

  // Сегодняшний день берется при каждом пересчете строк (подменяется в тестах через системное время)
  const rows = computed(() => contractRows(contracts.value, {
    codeSeparator: shell.codeSeparator.value, dateFormat: shell.dateFormat.value, decimalSeparator: shell.decimalSeparator.value, today: dateToApi(today()),
  }))
  const selected = computed(() => contracts.value.find((c) => c.id === selectedId.value))
  const violationContext = useViolationContext(() => [])

  // Варианты выбора в фильтре
  const analyticSetChoices = computed<PickerOption[]>(() => analyticSetIdChoices(analyticSets.value, shell.codeSeparator.value))
  const kindChoices = computed(() => kinds.value.map((k) => ({id: k.id, label: enumLabel('contract_kind', k)})))
  const stateChoices = computed(() => states.value.map((s) => ({id: s.id, label: enumLabel('contract_state', s)})))

  // Загружает договоры по текущему фильтру; выбор сохраняется, если строка осталась в списке; preferId - выбрать этот договор
  async function reload(preferId?: string): Promise<void> {
    const seq = ++loadSeq
    loadedKey = JSON.stringify(filter)
    loading.value = true
    try {
      const res = await contractService.listContracts(toContractRequest(filter))
      if (seq !== loadSeq) return
      contracts.value = res.contracts
      loaded.value = true
      const want = preferId ?? (selectedId.value || contractsPosition.contractId)
      // Если прежнего выбора нет, выделяется первый договор списка
      selectedId.value = res.contracts.some((c) => c.id === want) ? want : (res.contracts[0]?.id ?? '')
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  // Справочники фильтра перечитываются отдельно (после окон справочников)
  // Варианты фильтра перечитываются и при смене ревизии наборов аналитик
  const loadReferences = reloadOnRevision(ANALYTIC_SET_REVISIONS, async (): Promise<void> => {
    try {
      const [c] = await Promise.all([listAllAnalyticSets(), enums.loaded.value ? Promise.resolve() : enums.load()])
      analyticSets.value = c
    } catch (err) {
      dialogs.showError(err)
    }
  })

  async function init(): Promise<void> {
    await Promise.all([reload(), loadReferences()])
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

  // Удаляет выбранный договор после подтверждения; затем выбирается следующий, иначе предыдущий (удаление договора с операциями отвергает backend)
  async function removeSelected(): Promise<void> {
    const c = selected.value
    if (!c) return
    const index = contracts.value.findIndex((x) => x.id === c.id)
    const row = rows.value[index]
    const ok = await dialogs.askConfirm(t('contract.delete.title'), t('contract.delete.text', {id: c.id, contract: row ? [row.analyticSet, row.kind].filter(Boolean).join(' ') : ''}), t('dialog.delete'))
    if (!ok) return
    try {
      const res = await contractService.deleteContract({id: c.id})
      if (res.violations.length > 0) {
        showViolations('contract.delete.violations_title', res.violations)
        return
      }
    } catch (err) {
      dialogs.showError(err)
      return
    }
    const neighbour = contracts.value[index + 1] ?? contracts.value[index - 1]
    // Строка убирается сразу: перезагрузка идет по фильтру и может не вернуть соседа
    contracts.value = contracts.value.filter((x) => x.id !== c.id)
    selectedId.value = neighbour?.id ?? ''
    await reload(neighbour?.id)
  }

  // Быстрое открытие/закрытие выбранного договора (после подтверждения): создается операция с текущим моментом и сразу проводится.
  // Допустимость решает backend; нарушения показываются в общем диалоге. Если проведение отвергнуто, созданная непроведенная операция остается.
  // Возвращает true, если операция создана (список операций договора нужно перечитать)
  async function transition(open: boolean): Promise<boolean> {
    const c = selected.value
    if (!c) return false
    const ok = await dialogs.askConfirm(
      t(open ? 'contract.open.title' : 'contract.close.title'), t(open ? 'contract.open.text' : 'contract.close.text', {id: c.id}), t(open ? 'contract.button.open' : 'contract.button.close'),
    )
    if (!ok) return false
    const violationsTitle: MessageKey = open ? 'contract.open.violations_title' : 'contract.close.violations_title'
    let created = false
    try {
      // Момент "0" - текущий на стороне backend
      const made = await contractService.createStateOperation({contract_id: c.id, operation_id: open ? 'open' : 'close', date_time: '0', note: ''})
      if (made.violations.length > 0) {
        showViolations(violationsTitle, made.violations)
        return false
      }
      if (!made.batch) return false
      created = true
      const posted = await contractService.postContractBatch({id: made.batch.id})
      if (posted.violations.length > 0) {
        // Не проведенная операция быстрого пути не остается: иначе она блокирует правку реквизитов договора
        await contractService.deleteContractBatch({id: made.batch.id})
        created = false
        showViolations(violationsTitle, posted.violations)
      }
    } catch (err) {
      dialogs.showError(err)
    }
    await reload(c.id)
    return created
  }

  // Правка фильтра перезапрашивает список с небольшой задержкой
  watch(filter, () => {
    clearTimeout(timer)
    if (JSON.stringify(filter) === loadedKey) return
    timer = setTimeout(() => void reload(), CONTRACT_FILTER_DEBOUNCE_MS)
  })
  onScopeDispose(() => clearTimeout(timer))

  return {
    filter, contracts, rows, analyticSetChoices, kindChoices, stateChoices, selectedId, selected, loading, loaded, violationsView,
    init, reload, refresh: reload, loadReferences, select, onKey, removeSelected,
    open: () => transition(true),
    close: () => transition(false),
    closeViolations: (): void => {
      violationsView.value = null
    },
  }
}
