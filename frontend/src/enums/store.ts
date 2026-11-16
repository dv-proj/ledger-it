import {computed, ref} from 'vue'
import type {Kind, Operation} from '@/api/gen/ledger'
import {accountService, batchService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'

// Справочники перечислений открытой БД: загружаются один раз за сеанс БД
const kinds = ref<Kind[]>([])
const operations = ref<Operation[]>([])
const loaded = ref(false)

/** Загружает оба справочника параллельно; при ошибке показывает общий диалог, прежний кэш не меняется. */
async function load(): Promise<void> {
  try {
    const [k, o] = await Promise.all([accountService.listKinds({}), batchService.listOperations({})])
    kinds.value = k.kinds
    operations.value = o.operations
    loaded.value = true
  } catch (err) {
    useDialogs().showError(err)
  }
}

function clear(): void {
  kinds.value = []
  operations.value = []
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
const operationLabel = (id: string): string => operations.value.find((o) => o.id === id)?.label ?? id

export function useEnums() {
  return {kinds, operations, loaded: computed(() => loaded.value), load, clear, sync, kindName, kindInverted, operationLabel}
}
