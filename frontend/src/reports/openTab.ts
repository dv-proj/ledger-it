import {useTabs} from '@/tabs/store'
import {registerTab} from '@/tabs/restore'
import ItemStocksTab from './ItemStocksTab.vue'
import {WINDOW_ICONS} from '@/icons/windows'

export const ITEM_STOCKS_TAB_ID = 'item-stocks'

// Открывает вкладку остатков номенклатуры или активирует уже открытую (вкладку можно закрыть)
export function openItemStocksTab(): void {
  useTabs().open({id: ITEM_STOCKS_TAB_ID, titleKey: 'tabs.item_stocks', icon: WINDOW_ICONS.itemStocks, component: ItemStocksTab, closable: true})
}

registerTab(ITEM_STOCKS_TAB_ID, openItemStocksTab)
