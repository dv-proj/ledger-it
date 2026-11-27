import {computed, ref} from 'vue'
import type {ItemType} from '@/api/gen/common'
import type {Item} from '@/api/gen/item'
import type {ItemGroup} from '@/api/gen/itemgroup'
import type {Unit} from '@/api/gen/unit'
import {itemService, unitService} from '@/api/rpc'
import {bumpRevision, reloadOnRevision} from '@/catalog/revisions'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {useViolations} from '@/dialogs/violations'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {groupOptions} from './groupOptions'

export type ItemFieldName = 'group' | 'sku' | 'name' | 'type' | 'unit'

// Соответствие поля нарушения (backend) полю формы
const FIELD_MAP: Record<string, ItemFieldName> = {item_group_id: 'group', sku: 'sku', name: 'name', item_type_id: 'type', unit_id: 'unit'}

export interface ItemFormInit {
  item?: Item
  // Группа новой номенклатуры
  groupId?: string
}

// Состояние и отправка формы номенклатуры (создание, если item не задана); без привязки к компоненту
export function useItemForm(init: ItemFormInit, groups: () => readonly ItemGroup[]) {
  const {language} = useI18n()
  const dialogs = useDialogs()
  const shell = useShell()
  const edited = init.item
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)

  const types = ref<ItemType[]>([])
  const units = ref<Unit[]>([])

  const groupValue = ref(edited?.group?.id ?? init.groupId ?? '0')
  const skuValue = ref(edited?.sku ?? '')
  const nameValue = ref(edited?.name ?? '')
  const typeValue = ref(edited?.type?.id ?? '')
  const unitValue = ref(edited?.unit?.id ?? '')
  const busy = ref(false)

  const groupChoices = computed<PickerOption[]>(() => groupOptions(groups(), shell.codeSeparator.value))
  const typeOptions = computed(() => types.value.map((x) => ({value: x.id, label: x.label})))
  const unitOptions = computed<PickerOption[]>(() => units.value.map((u) => ({value: u.id, label: u.code, detail: u.name})))

  const {clear, editable, errors, generalError, violations} = useViolations(FIELD_MAP, () => language.value)
  const group = editable(groupValue, 'group')
  const sku = editable(skuValue, 'sku')
  const name = editable(nameValue, 'name')
  const type = editable(typeValue, 'type')
  const unit = editable(unitValue, 'unit')

  // Типы и единицы грузятся при открытии; для новой номенклатуры выбираются первые значения.
  // При ошибке показывается сообщение
  async function loadRefs(): Promise<void> {
    try {
      const [typeList, unitList] = await Promise.all([itemService.listItemTypes({}), unitService.listUnits({})])
      types.value = typeList.item_types
      units.value = unitList.units
      if (!typeValue.value) typeValue.value = types.value[0]?.id ?? ''
      if (!unitValue.value) unitValue.value = units.value[0]?.id ?? ''
    } catch (err) {
      dialogs.showError(err)
    }
  }

  // Перечитывает список единиц (в окне справочника могли создать или изменить записи)
  const reloadUnits = reloadOnRevision('units', async (): Promise<void> => {
    try {
      units.value = (await unitService.listUnits({})).units
    } catch (err) {
      dialogs.showError(err)
    }
  })

  // id сохраненной номенклатуры или undefined (нарушения показаны у полей либо показана ошибка)
  async function submit(): Promise<string | undefined> {
    if (busy.value) return undefined
    busy.value = true
    try {
      const input = {item_group_id: groupValue.value, sku: skuValue.value.trim(), name: nameValue.value.trim(), item_type_id: typeValue.value, unit_id: unitValue.value}
      const result = edited
        ? await itemService.updateItem({id: edited.id, item: input})
        : await itemService.createItem(input)
      violations.value = result.violations
      if (result.violations.length === 0) bumpRevision('items')
      return result.violations.length > 0 ? undefined : (result.item?.id ?? edited?.id)
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  return {group, sku, name, type, unit, groupChoices, typeOptions, unitOptions, busy, errors, generalError, tr, clear, loadRefs, reloadUnits, submit}
}
