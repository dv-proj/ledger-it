import {ref, watch} from 'vue'
import {useShell} from '@/shell/store'

// Свернутые операции (по id): живут до закрытия приложения, переживают перезагрузку данных и переключение вкладок
const collapsed = ref<ReadonlySet<string>>(new Set())

function reset(): void {
  collapsed.value = new Set()
}

// Закрытие БД или открытие другой БД сбрасывает состояние (по умолчанию всё развернуто)
watch(useShell().dbPath, reset)

export function useBatchCollapse() {
  const set = (id: string, value: boolean): void => {
    if (collapsed.value.has(id) === value) return
    const next = new Set(collapsed.value)
    if (value) next.add(id)
    else next.delete(id)
    collapsed.value = next
  }
  return {
    collapsed,
    isCollapsed: (id: string): boolean => collapsed.value.has(id),
    setCollapsed: set,
    toggle: (id: string): void => set(id, !collapsed.value.has(id)),
    reset,
  }
}
