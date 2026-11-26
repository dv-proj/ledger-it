import {useTabs} from '@/tabs/store'
import {registerTab} from '@/tabs/restore'
import AccountsTab from './AccountsTab.vue'
import {WINDOW_ICONS} from '@/icons/windows'

export const ACCOUNTS_TAB_ID = 'accounts'

// Открывает вкладку счетов учета или активирует уже открытую (вкладку закрыть нельзя)
export function openAccountsTab(): void {
  useTabs().open({id: ACCOUNTS_TAB_ID, titleKey: 'tabs.accounts', icon: WINDOW_ICONS.accounts, component: AccountsTab, closable: false})
}

registerTab(ACCOUNTS_TAB_ID, openAccountsTab)
