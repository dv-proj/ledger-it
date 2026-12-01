import type {BatchLineItem} from '@/api/gen/batch'
import type {Item} from '@/api/gen/item'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {fullCodeText} from './groupOptions'

// Номенклатура для выбора в строке проводки: достаточно данных для подписи и перевода количества
export interface ItemInfo {
  id: string
  sku: string
  name: string
  // полный код группы (сегменты через "~", как отдает сервер)
  groupCode: string
  unitCode: string
  // число минимальных единиц в одной единице измерения; 1, если единица неизвестна
  denom: number
  // Услуга: в складских журналах не используется (по умолчанию - нет)
  service?: boolean
  // Действующий способ оценки FIFO: сумма расходных складских строк вычисляется при разноске (по умолчанию - нет)
  fifo?: boolean
}

export const itemInfoOf = (i: Item): ItemInfo => ({
  id: i.id, sku: i.sku, name: i.name, groupCode: i.group?.full_code ?? '', unitCode: i.unit?.code ?? '', denom: i.unit?.denom ?? 1, service: i.type?.id === 'service',
  fifo: i.cost_method_effective_id === 'fifo',
})

export const itemInfoOfLine = (i: BatchLineItem): ItemInfo => ({
  id: i.id, sku: i.sku, name: i.name, groupCode: i.group_full_code, unitCode: i.unit?.code ?? '', denom: i.unit?.denom ?? 1,
})

/** Подпись номенклатуры: полный код группы и название, например "FOOD:DAIRY / Milk". */
export const itemLabelText = (i: ItemInfo, codeSeparator: string): string =>
  i.groupCode === '' ? i.name : `${fullCodeText(i.groupCode, codeSeparator)} / ${i.name}`

/** Варианты выбора: сортировка по группе, затем по названию; фильтр выбора ищет и по группе, и по названию (они в подписи), и по артикулу (пояснение). */
export function itemChoices(items: readonly ItemInfo[], codeSeparator: string): PickerOption[] {
  const sorted = [...items].sort((a, b) => a.groupCode.localeCompare(b.groupCode) || a.name.localeCompare(b.name))
  return sorted.map((i) => ({value: i.id, label: itemLabelText(i, codeSeparator), detail: i.sku || undefined}))
}
