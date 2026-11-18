import {useTabs} from '@/tabs/store'
import {registerTab} from '@/tabs/restore'
import ExchangesTab from './ExchangesTab.vue'

export const EXCHANGES_TAB_ID = 'exchanges'

// Открывает вкладку обмена валюты или активирует уже открытую (вкладку можно закрыть)
export function openExchangesTab(): void {
  useTabs().open({id: EXCHANGES_TAB_ID, titleKey: 'tabs.exchanges', component: ExchangesTab, closable: true})
}

registerTab(EXCHANGES_TAB_ID, openExchangesTab)
