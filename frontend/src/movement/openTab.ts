import {useTabs} from '@/tabs/store'
import {registerTab} from '@/tabs/restore'
import {WINDOW_ICONS} from '@/icons/windows'
import AccountMovementTab from './AccountMovementTab.vue'
import {postMovementNewRequest} from './newRequest'

export const ACCOUNT_MOVEMENT_TAB_ID = 'account_movement'

// Открывает вкладку «Движение по счету» или активирует уже открытую (вкладку можно закрыть)
export function openAccountMovementTab(): void {
  useTabs().open({id: ACCOUNT_MOVEMENT_TAB_ID, titleKey: 'tabs.account_movement', icon: WINDOW_ICONS.accountMovement, component: AccountMovementTab, closable: true})
}

// Открывает вкладку и в ней редактор нового документа
export function openNewAccountMovement(): void {
  openAccountMovementTab()
  postMovementNewRequest()
}

registerTab(ACCOUNT_MOVEMENT_TAB_ID, openAccountMovementTab)
