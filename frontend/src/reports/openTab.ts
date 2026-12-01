import {useTabs} from '@/tabs/store'
import {registerTab} from '@/tabs/restore'
import AccountActivityTab from './AccountActivityTab.vue'
import ItemStocksTab from './ItemStocksTab.vue'
import ContractOperationsTab from './ContractOperationsTab.vue'
import TrialBalanceTab from './TrialBalanceTab.vue'
import IncomeExpenseTab from './IncomeExpenseTab.vue'
import {type ActivityPreset, presetActivityAccount} from './accountActivity'
import {presetTrialBalance, type TrialBalanceParams} from './trialBalance'
import {WINDOW_ICONS} from '@/icons/windows'

export const ITEM_STOCKS_TAB_ID = 'item-stocks'
export const ACCOUNT_ACTIVITY_TAB_ID = 'account-activity'
export const CONTRACT_OPERATIONS_TAB_ID = 'contract-operations'
export const TRIAL_BALANCE_TAB_ID = 'trial-balance'
export const INCOME_EXPENSE_TAB_ID = 'income-expense'

// Открывает вкладку остатков номенклатуры или активирует уже открытую (вкладку можно закрыть)
export function openItemStocksTab(): void {
  useTabs().open({id: ITEM_STOCKS_TAB_ID, titleKey: 'tabs.item_stocks', icon: WINDOW_ICONS.itemStocks, component: ItemStocksTab, closable: true})
}

// Открывает вкладку «Движение по счету» или активирует уже открытую. accountId - счет отчета (кнопка окна счетов):
// он подставляется в параметры (вместе с preset - период, фильтр проведения), и отчет формируется сразу
export function openAccountActivityTab(accountId?: string, preset?: ActivityPreset): void {
  if (accountId) presetActivityAccount(accountId, preset)
  useTabs().open({id: ACCOUNT_ACTIVITY_TAB_ID, titleKey: 'tabs.account_activity', icon: WINDOW_ICONS.accountActivity, component: AccountActivityTab, closable: true})
}

// Открывает вкладку «Ближайшие операции договоров» или активирует уже открытую
export function openContractOperationsTab(): void {
  useTabs().open({id: CONTRACT_OPERATIONS_TAB_ID, titleKey: 'tabs.contract_operations', icon: WINDOW_ICONS.contractOperations, component: ContractOperationsTab, closable: true})
}

// Открывает вкладку «Оборотно-сальдовая ведомость» или активирует уже открытую
// Открывает вкладку «Оборотно-сальдовая ведомость» или активирует уже открытую. preset - заданные параметры
// (например, период закрытия): они подставляются, и отчет формируется сразу
export function openTrialBalanceTab(preset?: Partial<TrialBalanceParams>): void {
  if (preset) presetTrialBalance(preset)
  useTabs().open({id: TRIAL_BALANCE_TAB_ID, titleKey: 'tabs.trial_balance', icon: WINDOW_ICONS.trialBalance, component: TrialBalanceTab, closable: true})
}

// Открывает вкладку «Доходы и расходы» или активирует уже открытую
export function openIncomeExpenseTab(): void {
  useTabs().open({id: INCOME_EXPENSE_TAB_ID, titleKey: 'tabs.income_expense', icon: WINDOW_ICONS.incomeExpense, component: IncomeExpenseTab, closable: true})
}

registerTab(ITEM_STOCKS_TAB_ID, openItemStocksTab)
registerTab(ACCOUNT_ACTIVITY_TAB_ID, () => openAccountActivityTab())
registerTab(CONTRACT_OPERATIONS_TAB_ID, openContractOperationsTab)
registerTab(TRIAL_BALANCE_TAB_ID, () => openTrialBalanceTab())
registerTab(INCOME_EXPENSE_TAB_ID, openIncomeExpenseTab)
