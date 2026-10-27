import type {Account} from './api'
import {commodityOf} from './api/cache'

// Счёт в виде, который принимает AccountPicker.
export interface AccountOption {
  id: string
  display_code: string
  name: string
  commodity: string
  depth: number
  selectable: boolean
}

// Преобразует счета (в порядке дерева) в варианты для AccountPicker: выбираются листья (selectable) или группы
// (groups = true — выбор родителя).
export function accountOptions(list: Account[], groups = false): AccountOption[] {
  return list.map(a => ({
    id: a.id,
    display_code: a.display_code,
    name: a.name,
    commodity: commodityOf(a.commodity_id)?.code ?? '',
    depth: a.depth,
    selectable: groups ? a.is_group : !a.is_group,
  }))
}
