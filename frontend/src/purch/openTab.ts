import {useTabs} from '@/tabs/store'
import {registerTab} from '@/tabs/restore'
import {postPurchNewRequest} from './newRequest'
import PurchTab from './PurchTab.vue'

export const PURCH_TAB_ID = 'purch'

// Открывает вкладку закупок или активирует уже открытую (вкладку можно закрыть)
export function openPurchTab(): void {
  useTabs().open({id: PURCH_TAB_ID, titleKey: 'tabs.purch', component: PurchTab, closable: true})
}

// Открывает вкладку и в ней редактор новой закупки
export function openNewPurch(): void {
  openPurchTab()
  postPurchNewRequest()
}

registerTab(PURCH_TAB_ID, openPurchTab)
