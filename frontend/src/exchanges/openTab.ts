import {useTabs} from '@/tabs/store'
import {registerTab} from '@/tabs/restore'
import ExchangesTab from './ExchangesTab.vue'
import {WINDOW_ICONS} from '@/icons/windows'

export const EXCHANGES_TAB_ID = 'exchanges'

// Открывает вкладку обмена валюты или активирует уже открытую (вкладку можно закрыть)
export function openExchangesTab(): void {
  useTabs().open({id: EXCHANGES_TAB_ID, titleKey: 'tabs.exchanges', icon: WINDOW_ICONS.exchanges, component: ExchangesTab, closable: true})
}

registerTab(EXCHANGES_TAB_ID, openExchangesTab)
