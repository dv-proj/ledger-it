import {useTabs} from '@/tabs/store'
import {registerTab} from '@/tabs/restore'
import {postSalesNewRequest} from './newRequest'
import SalesTab from './SalesTab.vue'
import {WINDOW_ICONS} from '@/icons/windows'

export const SALES_TAB_ID = 'sales'

// Открывает вкладку продаж или активирует уже открытую (вкладку можно закрыть)
export function openSalesTab(): void {
  useTabs().open({id: SALES_TAB_ID, titleKey: 'tabs.sales', icon: WINDOW_ICONS.sales, component: SalesTab, closable: true})
}

// Открывает вкладку и в ней редактор новой продажи
export function openNewSales(): void {
  openSalesTab()
  postSalesNewRequest()
}

registerTab(SALES_TAB_ID, openSalesTab)
