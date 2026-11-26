import {useTabs} from '@/tabs/store'
import {registerTab} from '@/tabs/restore'
import {postContractNewRequest} from './newRequest'
import ContractTab from './ContractTab.vue'
import {WINDOW_ICONS} from '@/icons/windows'

export const CONTRACT_TAB_ID = 'contracts'

// Открывает вкладку договоров или активирует уже открытую (вкладку можно закрыть)
export function openContractsTab(): void {
  useTabs().open({id: CONTRACT_TAB_ID, titleKey: 'tabs.contracts', icon: WINDOW_ICONS.contracts, component: ContractTab, closable: true})
}

// Открывает вкладку и в ней редактор нового договора
export function openNewContract(): void {
  openContractsTab()
  postContractNewRequest()
}

registerTab(CONTRACT_TAB_ID, openContractsTab)
