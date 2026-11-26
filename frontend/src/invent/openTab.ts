import {useTabs} from '@/tabs/store'
import {registerTab} from '@/tabs/restore'
import InventTab from './InventTab.vue'
import {postInventNewRequest} from './newRequest'
import {WINDOW_ICONS} from '@/icons/windows'

export const INVENT_TAB_ID = 'invent'

// Открывает вкладку складских журналов или активирует уже открытую (вкладку можно закрыть)
export function openInventTab(): void {
  useTabs().open({id: INVENT_TAB_ID, titleKey: 'tabs.invent', icon: WINDOW_ICONS.invent, component: InventTab, closable: true})
}

// Открывает вкладку и в ней редактор нового журнала указанной операции ("income", "transfer", "correction" или "writeoff")
export function openNewInvent(operation: string): void {
  openInventTab()
  postInventNewRequest(operation)
}

registerTab(INVENT_TAB_ID, openInventTab)
