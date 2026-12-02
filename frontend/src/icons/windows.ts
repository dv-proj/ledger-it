import type {IconName} from './registry'

// Единственный источник иконок окон: команда меню и открытое ею окно (вкладка, диалог справочника) берут иконку отсюда
export const WINDOW_ICONS = {
  // справочники (ключи - RefKind)
  currencies: 'coins',
  rates: 'trending',
  items: 'package',
  units: 'ruler',
  locations: 'warehouse',
  // вкладка партий номенклатуры (справочник только для просмотра)
  itemLots: 'archive',
  salaryAccounts: 'wallet',
  analytics: 'layers',
  analyticValues: 'listTree',
  analyticSets: 'grid',
  // окно правки перечисления (одно на все перечисления)
  enums: 'list',
  // операции
  batches: 'book',
  exchanges: 'exchange',
  invent: 'clipboard',
  purch: 'cart',
  accountMovement: 'movement',
  sales: 'tag',
  contracts: 'signature',
  periodClose: 'lock',
  // окно пересчета остатков (одно на обе команды)
  recount: 'refresh',
  // отчеты
  itemStocks: 'chart',
  accountActivity: 'activity',
  contractOperations: 'calendarClock',
  trialBalance: 'ledgerSheet',
  incomeExpense: 'pieChart',
  // вкладка плана счетов
  accounts: 'tree',
} as const satisfies Record<string, IconName>

export type WindowKind = keyof typeof WINDOW_ICONS
