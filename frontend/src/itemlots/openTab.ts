import {WINDOW_ICONS} from '@/icons/windows'
import {registerTab} from '@/tabs/restore'
import {useTabs} from '@/tabs/store'
import ItemLotsTab from './ItemLotsTab.vue'

export const ITEM_LOTS_TAB_ID = 'item-lots'

// Открывает вкладку партий номенклатуры или активирует уже открытую (вкладку можно закрыть)
export function openItemLotsTab(): void {
  useTabs().open({id: ITEM_LOTS_TAB_ID, titleKey: 'tabs.item_lots', icon: WINDOW_ICONS.itemLots, component: ItemLotsTab, closable: true})
}

registerTab(ITEM_LOTS_TAB_ID, openItemLotsTab)
