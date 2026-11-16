import {watch} from 'vue'
import AccountsTab from '@/accounts/AccountsTab.vue'
import {useShell} from '@/shell/store'
import {useTabs} from './store'

// Вкладки зависят от открытой БД: после открытия/создания появляется "Счета учета", после закрытия вкладок нет
export function useDatabaseTabs(): void {
  const tabs = useTabs()
  const {dbPath} = useShell()
  const sync = (path: string): void => {
    tabs.clear()
    if (path) tabs.open({id: 'accounts', titleKey: 'tabs.accounts', component: AccountsTab, closable: false})
  }
  sync(dbPath.value)
  watch(dbPath, sync)
}
