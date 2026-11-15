import {type Component, computed, markRaw, shallowRef} from 'vue'
import type {MessageKey} from '@/i18n'
import HomeTab from './HomeTab.vue'

export interface Tab {
  id: string
  // заголовок: ключ i18n (приоритет) или обычный текст
  titleKey?: MessageKey
  title?: string
  component: Component
  props?: Record<string, unknown>
  closable?: boolean
}

export function createTabsStore() {
  const tabs = shallowRef<Tab[]>([
    {id: 'home', titleKey: 'tabs.home', component: markRaw(HomeTab), closable: false},
  ])
  const activeId = shallowRef('home')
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
    tabs.value = tabs.value.filter((tab) => tab.id !== id)
    if (activeId.value === id) {
      const next = tabs.value[index] ?? tabs.value[index - 1]
      if (next) activeId.value = next.id
    }
  }

  return {tabs, activeId, active, open, activate, close}
}

export type TabsStore = ReturnType<typeof createTabsStore>

const store = createTabsStore()

export function useTabs(): TabsStore {
  return store
}
