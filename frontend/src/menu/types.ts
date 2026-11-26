import type {IconName} from '@/icons/registry'

// Модель меню: дерево пунктов с уже готовыми подписями
export interface MenuItem {
  id: string
  label: string
  // иконка перед подписью (декоративная)
  icon?: IconName
  enabled?: boolean
  // задан -> отмечаемый пункт (по умолчанию radio, см. kind)
  checked?: boolean
  // вид отмечаемого пункта: radio (по умолчанию) или checkbox
  kind?: 'radio' | 'checkbox'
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
