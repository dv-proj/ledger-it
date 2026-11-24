import {computed, ref} from 'vue'
import type {Kind} from '@/api/gen/account'
import type {Operation} from '@/api/gen/batch'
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
/** Типы операций, доступные для выбора при создании: автоматические (is_auto) создает только код бизнес-операции. */
const selectableOperations = computed(() => operations.value.filter((o) => !o.is_auto))
const operationLabel = (id: string): string => operations.value.find((o) => o.id === id)?.label ?? id

export function useEnums() {
  return {kinds, operations, selectableOperations, loaded: computed(() => loaded.value), load, clear, sync, kindName, kindInverted, operationLabel}
}
