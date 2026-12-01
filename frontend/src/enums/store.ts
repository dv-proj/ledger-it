import {computed, ref} from 'vue'
import type {Kind} from '@/api/gen/account'
import type {Operation} from '@/api/gen/batch'
import type {ContractKind, ContractOperation, ContractRepaymentKind, ContractState} from '@/api/gen/contract'
import type {EnumItem} from '@/api/gen/enum'
import {accountService, batchService, contractService, enumService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'

// Справочники перечислений открытой БД: загружаются один раз за сеанс БД
const kinds = ref<Kind[]>([])
const operations = ref<Operation[]>([])
const contractKinds = ref<ContractKind[]>([])
const contractStates = ref<ContractState[]>([])
const contractOperations = ref<ContractOperation[]>([])
// Виды погашения тела кредита (contract_repayment_kind)
const contractRepaymentKinds = ref<ContractRepaymentKind[]>([])
// Способы оценки номенклатуры (cost_method) в порядке sort_order
const costMethods = ref<EnumItem[]>([])
// Операции, разрешенные виду договора (contract_kind_operation на backend), по id вида
const contractKindOps = ref<Record<string, ContractOperation[]>>({})
const loaded = ref(false)

/** Загружает справочники параллельно; при ошибке показывает общий диалог, прежний кэш не меняется. */
async function load(): Promise<void> {
  try {
    const [k, o, ck, cs, co, rk, cm] = await Promise.all([
      accountService.listKinds({}),
      batchService.listOperations({}),
      contractService.listContractKinds({}),
      contractService.listContractStates({}),
      contractService.listContractOperations({kind_id: ''}),
      contractService.listContractRepaymentKinds({}),
      enumService.listEnumItems({enum_code: 'cost_method'}),
    ])
    const perKind = await Promise.all(ck.kinds.map((kind) => contractService.listContractOperations({kind_id: kind.id})))
    kinds.value = k.kinds
    operations.value = o.operations
    contractKinds.value = ck.kinds
    contractStates.value = cs.states
    contractOperations.value = co.operations
    contractRepaymentKinds.value = rk.kinds
    costMethods.value = cm.items
    contractKindOps.value = Object.fromEntries(ck.kinds.map((kind, i) => [kind.id, perKind[i].operations]))
    loaded.value = true
  } catch (err) {
    useDialogs().showError(err)
  }
}

function clear(): void {
  kinds.value = []
  operations.value = []
  contractKinds.value = []
  contractStates.value = []
  contractOperations.value = []
  contractRepaymentKinds.value = []
  costMethods.value = []
  contractKindOps.value = {}
  loaded.value = false
}

// Путь БД, для которой справочники уже запрошены (смена пути - перезагрузка)
let loadedFor = ''

/** Синхронизирует кэш с открытой БД: пустой путь очищает, новый путь загружает, тот же путь не трогает. */
async function sync(path: string): Promise<void> {
  if (path === loadedFor) return
  loadedFor = path
  if (!path) {
    clear()
    return
  }
  await load()
}

const kindName = (id: string): string => kinds.value.find((k) => k.id === id)?.name ?? id
/** Отображаются ли счета вида с обратным знаком; неизвестный вид - нет. */
const kindInverted = (id: string): boolean => kinds.value.find((k) => k.id === id)?.invert_sign ?? false
/** Типы операций, доступные для выбора при создании: автоматические (is_auto) создает только код бизнес-операции. */
const selectableOperations = computed(() => operations.value.filter((o) => !o.is_auto))
const operationLabel = (id: string): string => operations.value.find((o) => o.id === id)?.label ?? id
const contractKindLabel = (id: string): string => contractKinds.value.find((k) => k.id === id)?.label ?? id
const contractStateLabel = (id: string): string => contractStates.value.find((k) => k.id === id)?.label ?? id
const contractOperationLabel = (id: string): string => contractOperations.value.find((k) => k.id === id)?.label ?? id
const contractRepaymentKindLabel = (id: string): string => contractRepaymentKinds.value.find((k) => k.id === id)?.label ?? id
const costMethodLabel = (id: string): string => costMethods.value.find((m) => m.id === id)?.label ?? id
/** Операции, разрешенные виду договора; неизвестный вид - пусто. */
const contractKindOperations = (kindId: string | undefined): ContractOperation[] => contractKindOps.value[kindId ?? ''] ?? []

export function useEnums() {
  return {
    kinds, operations, selectableOperations, loaded: computed(() => loaded.value), load, clear, sync, kindName, kindInverted, operationLabel,
    contractKinds, contractStates, contractOperations, contractKindLabel, contractStateLabel, contractOperationLabel, contractKindOperations,
    contractRepaymentKinds, contractRepaymentKindLabel, costMethods, costMethodLabel,
  }
}
