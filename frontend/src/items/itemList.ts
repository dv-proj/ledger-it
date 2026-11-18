import {onScopeDispose, ref, type Ref, watch} from 'vue'
import type {Item} from '@/api/gen/ledger'
import {itemService} from '@/api/rpc'
import {useFlatCatalog} from '@/catalog/flatList'
import {t} from '@/i18n'

// Пауза после правки строки поиска перед повторным запросом
export const ITEM_SEARCH_DEBOUNCE_MS = 250

// Подпись номенклатуры в тексте подтверждения: артикул и название
export const itemLabel = (item: Item): string => [item.sku, item.name].filter(Boolean).join(' ')

// Состояние списка номенклатуры выбранной группы: фильтры (подгруппы, поиск), выбор, удаление
export function useItemList(groupId: Ref<string>) {
  const includeSubgroups = ref(true)
  const search = ref('')

  const catalog = useFlatCatalog<Item>({
    idOf: (i) => i.id,
    load: async () =>
      (await itemService.listItems({item_group_id: groupId.value || '0', include_subgroups: includeSubgroups.value, search: search.value.trim()})).items,
    remove: async (id) => (await itemService.deleteItem({id})).violations,
    deleteTitle: 'dialog.item_delete.title',
    deleteErrorTitle: 'dialog.item_delete.error_title',
    deleteText: (i) => t('dialog.item_delete.text', {item: itemLabel(i)}),
  })

  // Смена группы и флажка перечитывает список сразу, правка поиска - после паузы
  watch([groupId, includeSubgroups], () => void catalog.reload())
  let timer: ReturnType<typeof setTimeout> | undefined
  const stopTimer = (): void => {
    if (timer !== undefined) clearTimeout(timer)
    timer = undefined
  }
  watch(search, () => {
    stopTimer()
    timer = setTimeout(() => void catalog.reload(), ITEM_SEARCH_DEBOUNCE_MS)
  })
  onScopeDispose(stopTimer)

  // Немедленный поиск (Enter в строке поиска)
  function searchNow(): void {
    stopTimer()
    void catalog.reload()
  }

  return {...catalog, includeSubgroups, search, searchNow}
}
