// Модель меню: дерево пунктов с уже готовыми подписями
export interface MenuItem {
  id: string
  label: string
  enabled?: boolean
  // задан -> radio-пункт
  checked?: boolean
  children?: MenuNode[]
  run?: () => void | Promise<void>
}

export interface MenuSeparator {
  separator: true
  id: string
}

export type MenuNode = MenuItem | MenuSeparator

export function isSeparator(node: MenuNode): node is MenuSeparator {
  return 'separator' in node
}
