import {type Component, computed, markRaw, shallowRef} from 'vue'
import type {MessageKey} from '@/i18n'
import type {IconName} from '@/icons/registry'

export interface Tab {
  id: string
  // заголовок: ключ i18n (приоритет) или обычный текст
  titleKey?: MessageKey
  title?: string
  // добавка к заголовку (например, номер открытого отчета « (3)»)
  titleSuffix?: string
  // иконка перед заголовком (та же, что у команды, открывшей вкладку)
  icon?: IconName
  component: Component
  props?: Record<string, unknown>
  closable?: boolean
  // сохраняемая вкладка (отчеты): компонент создается один раз и живет до закрытия вкладки, при переключении
  // вкладок только скрывается (прокрутка, свертка и прочее состояние показа сохраняются)
  keepAlive?: boolean
  // вызывается, когда вкладка убрана (закрыта или удалена вместе со всеми): освобождает ее состояние
  onClose?: () => void
}

export function createTabsStore() {
  const tabs = shallowRef<Tab[]>([])
  const activeId = shallowRef('')
  const active = computed(() => tabs.value.find((tab) => tab.id === activeId.value))

  // Если вкладка уже открыта - активируем её, а не дублируем
  function open(tab: Tab): void {
    if (!tabs.value.some((existing) => existing.id === tab.id)) {
      tabs.value = [...tabs.value, {...tab, closable: tab.closable ?? true, component: markRaw(tab.component)}]
    }
    activeId.value = tab.id
  }

  function activate(id: string): void {
    if (tabs.value.some((tab) => tab.id === id)) activeId.value = id
  }

  // После закрытия активной вкладки активируется правый сосед, иначе левый
  function close(id: string): void {
    const index = tabs.value.findIndex((tab) => tab.id === id)
    if (index < 0 || !tabs.value[index]?.closable) return
    const removed = tabs.value[index]
    tabs.value = tabs.value.filter((tab) => tab.id !== id)
    if (activeId.value === id) {
      const next = tabs.value[index] ?? tabs.value[index - 1]
      if (next) activeId.value = next.id
    }
    removed?.onClose?.()
  }

  // Удаляет все вкладки (например, при закрытии БД)
  function clear(): void {
    const removed = tabs.value
    tabs.value = []
    activeId.value = ''
    for (const tab of removed) tab.onClose?.()
  }

  return {tabs, activeId, active, open, activate, close, clear}
}

export type TabsStore = ReturnType<typeof createTabsStore>

const store = createTabsStore()

export function useTabs(): TabsStore {
  return store
}
