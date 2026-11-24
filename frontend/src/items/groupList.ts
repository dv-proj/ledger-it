import type {ItemGroup} from '@/api/gen/itemgroup'
import {itemGroupService} from '@/api/rpc'
import {useTreeCatalog} from '@/catalog/treeList'
import {t} from '@/i18n'
import {useShell} from '@/shell/store'
import {useItemGroupCollapse} from './groupCollapse'
import {fullCodeText} from './groupOptions'

// Состояние дерева групп номенклатуры в окне «Номенклатура»
export function useItemGroupList() {
  const shell = useShell()
  return useTreeCatalog<ItemGroup>({
    load: async () => (await itemGroupService.listItemGroups({})).item_groups,
    remove: async (id) => (await itemGroupService.deleteItemGroup({id})).violations,
    collapse: useItemGroupCollapse(),
    deleteTitle: 'dialog.item_group_delete.title',
    deleteErrorTitle: 'dialog.item_group_delete.error_title',
    deleteText: (g) => t('dialog.item_group_delete.text', {group: [fullCodeText(g.full_code || g.code, shell.codeSeparator.value), g.name].filter(Boolean).join(' ')}),
  })
}
