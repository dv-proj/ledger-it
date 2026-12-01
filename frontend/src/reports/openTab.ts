import {useTabs} from '@/tabs/store'
import AccountActivityTab from './AccountActivityTab.vue'
import ItemStocksTab from './ItemStocksTab.vue'
import ContractOperationsTab from './ContractOperationsTab.vue'
import TrialBalanceTab from './TrialBalanceTab.vue'
import IncomeExpenseTab from './IncomeExpenseTab.vue'
import {type ActivityPreset, disposeAccountActivity, presetActivityAccount} from './accountActivity'
import {disposeIncomeExpense} from './incomeExpense'
import {disposeStocksList} from './stocksList'
import {disposeContractOperations} from './contractOperations'
import {disposeTrialBalance, presetTrialBalance, type TrialBalanceParams} from './trialBalance'
import {WINDOW_ICONS} from '@/icons/windows'

// Начала id вкладок отчетов: id вкладки - `<начало>:<номер открытия>`
export const ITEM_STOCKS_TAB_ID = 'item-stocks'
export const ACCOUNT_ACTIVITY_TAB_ID = 'account-activity'
export const CONTRACT_OPERATIONS_TAB_ID = 'contract-operations'
export const TRIAL_BALANCE_TAB_ID = 'trial-balance'
export const INCOME_EXPENSE_TAB_ID = 'income-expense'

// Отчеты можно открыть несколько раз: каждое открытие - новая вкладка с номером открытия в заголовке « (n)».
// Счетчик общий для всех отчетов и не сбрасывается до закрытия приложения (в том числе при смене БД).
// Вкладки отчетов не восстанавливаются при запуске и не сохраняются в наборе открытых вкладок.
// Вкладки отчетов сохраняемые (keepAlive): компонент живет до закрытия вкладки, при переключении только скрывается.
let reportSeq = 0

// Номер следующего открытия отчета и id его вкладки
function nextReport(baseId: string): {n: number; id: string} {
  const n = ++reportSeq
  return {n, id: `${baseId}:${n}`}
}

// Открывает новую вкладку остатков номенклатуры
export function openItemStocksTab(): void {
  const {n, id} = nextReport(ITEM_STOCKS_TAB_ID)
  useTabs().open({id, titleKey: 'tabs.item_stocks', titleSuffix: ` (${n})`, icon: WINDOW_ICONS.itemStocks, component: ItemStocksTab, props: {instanceId: id}, closable: true, keepAlive: true, onClose: () => disposeStocksList(id)})
}

// Открывает новую вкладку «Движение по счету». accountId - счет отчета (кнопка окна счетов): он подставляется
// в параметры (вместе с preset - период, фильтр проведения), и отчет формируется сразу
export function openAccountActivityTab(accountId?: string, preset?: ActivityPreset): void {
  const {n, id} = nextReport(ACCOUNT_ACTIVITY_TAB_ID)
  if (accountId) presetActivityAccount(id, accountId, preset)
  useTabs().open({
    id, titleKey: 'tabs.account_activity', titleSuffix: ` (${n})`, icon: WINDOW_ICONS.accountActivity, component: AccountActivityTab,
    props: {instanceId: id}, closable: true, keepAlive: true, onClose: () => disposeAccountActivity(id),
  })
}

// Открывает новую вкладку «Ближайшие операции договоров»
export function openContractOperationsTab(): void {
  const {n, id} = nextReport(CONTRACT_OPERATIONS_TAB_ID)
  useTabs().open({id, titleKey: 'tabs.contract_operations', titleSuffix: ` (${n})`, icon: WINDOW_ICONS.contractOperations, component: ContractOperationsTab, props: {instanceId: id}, closable: true, keepAlive: true, onClose: () => disposeContractOperations(id)})
}

// Открывает новую вкладку «Оборотно-сальдовая ведомость». preset - заданные параметры (например, период закрытия):
// они подставляются, и отчет формируется сразу
export function openTrialBalanceTab(preset?: Partial<TrialBalanceParams>): void {
  const {n, id} = nextReport(TRIAL_BALANCE_TAB_ID)
  if (preset) presetTrialBalance(id, preset)
  useTabs().open({
    id, titleKey: 'tabs.trial_balance', titleSuffix: ` (${n})`, icon: WINDOW_ICONS.trialBalance, component: TrialBalanceTab,
    props: {instanceId: id}, closable: true, keepAlive: true, onClose: () => disposeTrialBalance(id),
  })
}

// Открывает новую вкладку «Доходы и расходы»
export function openIncomeExpenseTab(): void {
  const {n, id} = nextReport(INCOME_EXPENSE_TAB_ID)
  useTabs().open({
    id, titleKey: 'tabs.income_expense', titleSuffix: ` (${n})`, icon: WINDOW_ICONS.incomeExpense, component: IncomeExpenseTab,
    props: {instanceId: id}, closable: true, keepAlive: true, onClose: () => disposeIncomeExpense(id),
  })
}
