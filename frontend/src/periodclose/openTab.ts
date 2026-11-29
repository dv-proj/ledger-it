import {useTabs} from '@/tabs/store'
import {registerTab} from '@/tabs/restore'
import {WINDOW_ICONS} from '@/icons/windows'
import PeriodCloseTab from './PeriodCloseTab.vue'

export const PERIOD_CLOSE_TAB_ID = 'period_close'

// Открывает вкладку «Закрытие периода» или активирует уже открытую (вкладку можно закрыть)
export function openPeriodCloseTab(): void {
  useTabs().open({id: PERIOD_CLOSE_TAB_ID, titleKey: 'tabs.period_close', icon: WINDOW_ICONS.periodClose, component: PeriodCloseTab, closable: true})
}

registerTab(PERIOD_CLOSE_TAB_ID, openPeriodCloseTab)
