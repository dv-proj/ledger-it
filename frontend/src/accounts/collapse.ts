import {type Ref, ref, watch} from 'vue'
import {useShell} from '@/shell/store'

/**
 * Состояние свертывания дерева (по id узлов): живет до закрытия приложения, переживает перезагрузку данных.
 * Каждое дерево (счета, значения аналитик) создает свой экземпляр.
 */
export function createCollapse() {
  const collapsed = ref<ReadonlySet<string>>(new Set())

  function reset(): void {
    collapsed.value = new Set()
  }

  // Закрытие БД или открытие другой БД сбрасывает состояние (по умолчанию всё развернуто)
  watch(useShell().dbPath, reset)

  return () => collapseApi(collapsed, reset)
}

function collapseApi(collapsed: Ref<ReadonlySet<string>>, reset: () => void) {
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

// Свернутые счета
export const useCollapse = createCollapse()
