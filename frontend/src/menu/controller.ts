import {computed, type ComputedRef, type InjectionKey, inject, provide, type Ref, ref} from 'vue'
import type {MenuItem} from './types'

export interface MenuController {
  // id раскрытых пунктов по уровням: [верхний, вложенный, ...]
  openPath: Readonly<Ref<string[]>>
  isOpen: ComputedRef<boolean>
  // раскрыть пункт id на уровне level (null - закрыть этот и более глубокие уровни)
  openAt: (level: number, id: string | null) => void
  closeAll: () => void
  activate: (item: MenuItem) => void
}

const KEY: InjectionKey<MenuController> = Symbol('menu-controller')

export function provideMenuController(): MenuController {
  const openPath = ref<string[]>([])
  const controller: MenuController = {
    openPath,
    isOpen: computed(() => openPath.value.length > 0),
    openAt(level, id) {
      openPath.value = id === null ? openPath.value.slice(0, level) : [...openPath.value.slice(0, level), id]
    },
    closeAll() {
      openPath.value = []
    },
    activate(item) {
      if (item.enabled === false || item.children) return
      controller.closeAll()
      void item.run?.()
    },
  }
  provide(KEY, controller)
  return controller
}

export function useMenuController(): MenuController {
  const controller = inject(KEY)
  if (!controller) throw new Error('MenuList must be used inside MenuBar')
  return controller
}
