import {computed, type Ref} from 'vue'
import {openBatchesTab} from '@/batches/openTab'
import {openReference} from '@/catalog/references'
import {ENUM_CODES, type EnumCode, enumTitleKey} from '@/enums/codes'
import type {IconName} from '@/icons/registry'
import {WINDOW_ICONS} from '@/icons/windows'
import {useDialogs} from '@/dialogs/store'
import {openExchangesTab} from '@/exchanges/openTab'
import {openInventTab, openNewInvent} from '@/invent/openTab'
import {openContractsTab, openNewContract} from '@/contract/openTab'
import {openNewPurch, openPurchTab} from '@/purch/openTab'
import {openAccountMovementTab, openNewAccountMovement} from '@/movement/openTab'
import {openNewSales, openSalesTab} from '@/sales/openTab'
import {openPeriodCloseTab} from '@/periodclose/openTab'
import {openItemLotsTab} from '@/itemlots/openTab'
import {openAccountActivityTab, openContractOperationsTab, openIncomeExpenseTab, openItemStocksTab, openTrialBalanceTab} from '@/reports/openTab'
import type {MessageKey} from '@/i18n'
import {useShell} from '@/shell/store'

export type CommandId =
  | 'db.open'
  | 'db.create'
  | 'db.close'
  | 'theme.system'
  | 'theme.light'
  | 'theme.dark'
  | 'db.wal'
  | 'db.params'
  | 'rates.open'
  | 'currencies.open'
  | 'items.open'
  | 'units.open'
  | 'locations.open'
  | 'itemLots.open'
  | 'salaryAccounts.open'
  | 'analytics.open'
  | 'analyticValues.open'
  | 'analyticSets.open'
  | 'itemStocks.open'
  | 'accountActivity.open'
  | 'trialBalance.open'
  | 'incomeExpense.open'
  | 'contractOperations.open'
  | 'batches.open'
  | 'exchanges.open'
  | 'invent.open'
  | 'invent.new.income'
  | 'invent.new.transfer'
  | 'invent.new.correction'
  | 'invent.new.writeoff'
  | 'purch.open'
  | 'purch.new'
  | 'accountMovement.open'
  | 'accountMovement.new'
  | 'sales.open'
  | 'sales.new'
  | 'contracts.open'
  | 'contracts.new'
  | 'periodClose.open'
  | 'recount.balances.open'
  | 'recount.stocks.open'
  | 'app.exit'
  | 'app.about'
  | EnumCommandId

// Команды окон перечислений: по одной на код перечисления
export type EnumCommandId = `enums.${EnumCode}.open`

export const enumCommandId = (code: EnumCode): EnumCommandId => `enums.${code}.open`

export interface Command {
  id: CommandId
  labelKey: MessageKey
  icon?: IconName
  enabled: Readonly<Ref<boolean>>
  run: () => void | Promise<void>
}

const shell = useShell()
const dialogs = useDialogs()
const always = computed(() => true)

// Команды перечислений: одно общее окно, параметр - код перечисления
const enumCommands = Object.fromEntries(ENUM_CODES.map((code): [EnumCommandId, Command] => {
  const id = enumCommandId(code)
  return [id, {id, labelKey: enumTitleKey(code), icon: WINDOW_ICONS.enums, enabled: shell.hasDatabase, run: () => dialogs.openEnum(code)}]
})) as Record<EnumCommandId, Command>

// Единый реестр: меню и панель инструментов берут подписи, доступность и обработчики отсюда
const commands: Record<CommandId, Command> = {
  'db.open': {id: 'db.open', labelKey: 'menu.file.open_db', icon: 'open', enabled: always, run: shell.openDatabase},
  'db.create': {id: 'db.create', labelKey: 'menu.file.create_db', icon: 'create', enabled: always, run: dialogs.openCreateDatabase},
  'db.close': {id: 'db.close', labelKey: 'menu.file.close_db', icon: 'close', enabled: shell.hasDatabase, run: shell.closeDatabase},
  'theme.system': {id: 'theme.system', labelKey: 'menu.file.settings.theme.system', enabled: always, run: () => shell.setTheme('system')},
  'theme.light': {id: 'theme.light', labelKey: 'menu.file.settings.theme.light', enabled: always, run: () => shell.setTheme('light')},
  'theme.dark': {id: 'theme.dark', labelKey: 'menu.file.settings.theme.dark', enabled: always, run: () => shell.setTheme('dark')},
  'db.wal': {id: 'db.wal', labelKey: 'menu.file.settings.wal', enabled: always, run: shell.toggleWal},
  'db.params': {id: 'db.params', labelKey: 'menu.file.settings.db_params', enabled: shell.hasDatabase, run: dialogs.openSettings},
  'rates.open': {id: 'rates.open', labelKey: 'menu.references.rates', icon: WINDOW_ICONS.rates, enabled: shell.hasDatabase, run: () => openReference('rates')},
  'currencies.open': {id: 'currencies.open', labelKey: 'menu.references.currencies', icon: WINDOW_ICONS.currencies, enabled: shell.hasDatabase, run: () => openReference('currencies')},
  'items.open': {id: 'items.open', labelKey: 'menu.references.items', icon: WINDOW_ICONS.items, enabled: shell.hasDatabase, run: () => openReference('items')},
  'units.open': {id: 'units.open', labelKey: 'menu.references.units', icon: WINDOW_ICONS.units, enabled: shell.hasDatabase, run: () => openReference('units')},
  'locations.open': {id: 'locations.open', labelKey: 'menu.references.locations', icon: WINDOW_ICONS.locations, enabled: shell.hasDatabase, run: () => openReference('locations')},
  'itemLots.open': {id: 'itemLots.open', labelKey: 'menu.references.item_lots', icon: WINDOW_ICONS.itemLots, enabled: shell.hasDatabase, run: openItemLotsTab},
  'salaryAccounts.open': {id: 'salaryAccounts.open', labelKey: 'menu.references.salary_accounts', icon: WINDOW_ICONS.salaryAccounts, enabled: shell.hasDatabase, run: () => openReference('salaryAccounts')},
  'analytics.open': {id: 'analytics.open', labelKey: 'menu.references.analytics', icon: WINDOW_ICONS.analytics, enabled: shell.hasDatabase, run: () => openReference('analytics')},
  'analyticValues.open': {id: 'analyticValues.open', labelKey: 'menu.references.analytic_values', icon: WINDOW_ICONS.analyticValues, enabled: shell.hasDatabase, run: () => openReference('analyticValues')},
  'analyticSets.open': {id: 'analyticSets.open', labelKey: 'menu.references.analytic_sets', icon: WINDOW_ICONS.analyticSets, enabled: shell.hasDatabase, run: () => openReference('analyticSets')},
  'itemStocks.open': {id: 'itemStocks.open', labelKey: 'menu.reports.item_stocks', icon: WINDOW_ICONS.itemStocks, enabled: shell.hasDatabase, run: openItemStocksTab},
  'accountActivity.open': {id: 'accountActivity.open', labelKey: 'menu.reports.account_activity', icon: WINDOW_ICONS.accountActivity, enabled: shell.hasDatabase, run: () => openAccountActivityTab()},
  'trialBalance.open': {id: 'trialBalance.open', labelKey: 'menu.reports.trial_balance', icon: WINDOW_ICONS.trialBalance, enabled: shell.hasDatabase, run: () => openTrialBalanceTab()},
  'incomeExpense.open': {id: 'incomeExpense.open', labelKey: 'menu.reports.income_expense', icon: WINDOW_ICONS.incomeExpense, enabled: shell.hasDatabase, run: openIncomeExpenseTab},
  'contractOperations.open': {id: 'contractOperations.open', labelKey: 'menu.reports.contract_operations', icon: WINDOW_ICONS.contractOperations, enabled: shell.hasDatabase, run: openContractOperationsTab},
  'batches.open': {id: 'batches.open', labelKey: 'menu.operations.batches', icon: WINDOW_ICONS.batches, enabled: shell.hasDatabase, run: openBatchesTab},
  'exchanges.open': {id: 'exchanges.open', labelKey: 'menu.operations.exchanges', icon: WINDOW_ICONS.exchanges, enabled: shell.hasDatabase, run: openExchangesTab},
  'invent.open': {id: 'invent.open', labelKey: 'menu.operations.invent', icon: WINDOW_ICONS.invent, enabled: shell.hasDatabase, run: openInventTab},
  'invent.new.income': {id: 'invent.new.income', labelKey: 'invent.command.new_income', enabled: shell.hasDatabase, run: () => openNewInvent('income')},
  'invent.new.transfer': {id: 'invent.new.transfer', labelKey: 'invent.command.new_transfer', enabled: shell.hasDatabase, run: () => openNewInvent('transfer')},
  'invent.new.correction': {id: 'invent.new.correction', labelKey: 'invent.command.new_correction', enabled: shell.hasDatabase, run: () => openNewInvent('correction')},
  'invent.new.writeoff': {id: 'invent.new.writeoff', labelKey: 'invent.command.new_writeoff', enabled: shell.hasDatabase, run: () => openNewInvent('writeoff')},
  'purch.open': {id: 'purch.open', labelKey: 'menu.operations.purch', icon: WINDOW_ICONS.purch, enabled: shell.hasDatabase, run: openPurchTab},
  'purch.new': {id: 'purch.new', labelKey: 'purch.command.new', enabled: shell.hasDatabase, run: openNewPurch},
  'accountMovement.open': {id: 'accountMovement.open', labelKey: 'menu.operations.account_movement', icon: WINDOW_ICONS.accountMovement, enabled: shell.hasDatabase, run: openAccountMovementTab},
  'accountMovement.new': {id: 'accountMovement.new', labelKey: 'account_movement.command.new', enabled: shell.hasDatabase, run: openNewAccountMovement},
  'sales.open': {id: 'sales.open', labelKey: 'menu.operations.sales', icon: WINDOW_ICONS.sales, enabled: shell.hasDatabase, run: openSalesTab},
  'sales.new': {id: 'sales.new', labelKey: 'sales.command.new', enabled: shell.hasDatabase, run: openNewSales},
  'contracts.open': {id: 'contracts.open', labelKey: 'menu.operations.contracts', icon: WINDOW_ICONS.contracts, enabled: shell.hasDatabase, run: openContractsTab},
  'contracts.new': {id: 'contracts.new', labelKey: 'contract.command.new', enabled: shell.hasDatabase, run: openNewContract},
  'periodClose.open': {id: 'periodClose.open', labelKey: 'menu.operations.period_close', icon: WINDOW_ICONS.periodClose, enabled: shell.hasDatabase, run: openPeriodCloseTab},
  'recount.balances.open': {id: 'recount.balances.open', labelKey: 'menu.operations.recount_balances', icon: WINDOW_ICONS.recount, enabled: shell.hasDatabase, run: () => dialogs.openRecount({balances: true, stocks: false})},
  'recount.stocks.open': {id: 'recount.stocks.open', labelKey: 'menu.operations.recount_stocks', icon: WINDOW_ICONS.recount, enabled: shell.hasDatabase, run: () => dialogs.openRecount({balances: false, stocks: true})},
  'app.exit': {id: 'app.exit', labelKey: 'menu.file.exit', enabled: always, run: shell.exit},
  'app.about': {id: 'app.about', labelKey: 'menu.about', enabled: always, run: dialogs.openAbout},
  ...enumCommands,
}

export function useCommands(): Record<CommandId, Command> {
  return commands
}
