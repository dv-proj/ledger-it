import {useTabs} from '@/tabs/store'
import {registerTab} from '@/tabs/restore'
import AccountActivityTab from './AccountActivityTab.vue'
import ItemStocksTab from './ItemStocksTab.vue'
import ContractOperationsTab from './ContractOperationsTab.vue'
import {presetActivityAccount} from './accountActivity'
import {WINDOW_ICONS} from '@/icons/windows'

export const ITEM_STOCKS_TAB_ID = 'item-stocks'
export const ACCOUNT_ACTIVITY_TAB_ID = 'account-activity'
export const CONTRACT_OPERATIONS_TAB_ID = 'contract-operations'

// Открывает вкладку остатков номенклатуры или активирует уже открытую (вкладку можно закрыть)
export function openItemStocksTab(): void {
  useTabs().open({id: ITEM_STOCKS_TAB_ID, titleKey: 'tabs.item_stocks', icon: WINDOW_ICONS.itemStocks, component: ItemStocksTab, closable: true})
}

// Открывает вкладку «Движение по счету» или активирует уже открытую. accountId - счет отчета (кнопка окна счетов):
// он подставляется в параметры, и отчет формируется сразу
export function openAccountActivityTab(accountId?: string): void {
  if (accountId) presetActivityAccount(accountId)
  useTabs().open({id: ACCOUNT_ACTIVITY_TAB_ID, titleKey: 'tabs.account_activity', icon: WINDOW_ICONS.accountActivity, component: AccountActivityTab, closable: true})
}

// Открывает вкладку «Ближайшие операции договоров» или активирует уже открытую
export function openContractOperationsTab(): void {
  useTabs().open({id: CONTRACT_OPERATIONS_TAB_ID, titleKey: 'tabs.contract_operations', icon: WINDOW_ICONS.contractOperations, component: ContractOperationsTab, closable: true})
}

registerTab(ITEM_STOCKS_TAB_ID, openItemStocksTab)
registerTab(ACCOUNT_ACTIVITY_TAB_ID, () => openAccountActivityTab())
registerTab(CONTRACT_OPERATIONS_TAB_ID, openContractOperationsTab)
