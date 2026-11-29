import {type Component, defineAsyncComponent, ref} from 'vue'
import {getOpenAsTab, setOpenAsTab} from '@/api/shell'
import {useDialogs} from '@/dialogs/store'
import type {MessageKey} from '@/i18n'
import {WINDOW_ICONS} from '@/icons/windows'
import {registerTab} from '@/tabs/restore'
import {useTabs} from '@/tabs/store'

// Справочники, окно списка которых можно открыть как вкладку или как диалог
export type RefKind = 'rates' | 'currencies' | 'counterparties' | 'items' | 'units' | 'locations' | 'salaryAccounts' | 'analytics' | 'analyticValues' | 'analyticSets'

interface RefDef {
  titleKey: MessageKey
  // Компонент списка подгружается лениво: сам он зависит от этого модуля (флажок «Открывать как вкладку»), прямой импорт дал бы цикл
  load: () => Promise<{ default: Component }>
  openDialog: () => void
  closeDialog: () => void
}

const dialogs = useDialogs()

const defs: Record<RefKind, RefDef> = {
  rates: {titleKey: 'menu.references.rates', load: () => import('@/rates/RatesDialog.vue'), openDialog: dialogs.openRates, closeDialog: dialogs.closeRates},
  currencies: {titleKey: 'menu.references.currencies', load: () => import('@/currencies/CurrenciesDialog.vue'), openDialog: dialogs.openCurrencies, closeDialog: dialogs.closeCurrencies},
  counterparties: {titleKey: 'menu.references.counterparties', load: () => import('@/counterparties/CounterpartiesDialog.vue'), openDialog: dialogs.openCounterparties, closeDialog: dialogs.closeCounterparties},
  items: {titleKey: 'menu.references.items', load: () => import('@/items/ItemsDialog.vue'), openDialog: dialogs.openItems, closeDialog: dialogs.closeItems},
  units: {titleKey: 'menu.references.units', load: () => import('@/units/UnitsDialog.vue'), openDialog: dialogs.openUnits, closeDialog: dialogs.closeUnits},
  locations: {titleKey: 'menu.references.locations', load: () => import('@/locations/LocationsDialog.vue'), openDialog: dialogs.openLocations, closeDialog: dialogs.closeLocations},
  salaryAccounts: {titleKey: 'menu.references.salary_accounts', load: () => import('@/salaryaccounts/SalaryAccountsDialog.vue'), openDialog: dialogs.openSalaryAccounts, closeDialog: dialogs.closeSalaryAccounts},
  analytics: {titleKey: 'menu.references.analytics', load: () => import('@/analytics/AnalyticsDialog.vue'), openDialog: dialogs.openAnalytics, closeDialog: dialogs.closeAnalytics},
  analyticValues: {titleKey: 'menu.references.analytic_values', load: () => import('@/analytics/AnalyticValuesDialog.vue'), openDialog: dialogs.openAnalyticValues, closeDialog: dialogs.closeAnalyticValues},
  analyticSets: {titleKey: 'menu.references.analytic_sets', load: () => import('@/analytics/AnalyticSetsDialog.vue'), openDialog: dialogs.openAnalyticSets, closeDialog: dialogs.closeAnalyticSets},
}

export const refKinds = Object.keys(defs) as RefKind[]
export const refTabId = (kind: RefKind): string => `ref.${kind}`

const components = Object.fromEntries(refKinds.map((kind) => [kind, defineAsyncComponent(defs[kind].load)])) as Record<RefKind, Component>

// Предпочтения «открывать как вкладку» по справочникам; по умолчанию - диалог. Хранятся в state.json оболочки
const asTabMap = ref<Partial<Record<RefKind, boolean>>>({})
let loading: Promise<void> | undefined

// Загружает предпочтения один раз; нужна и флажку: вкладка справочника может быть восстановлена при старте раньше любого открытия через меню
export function ensureLoaded(): Promise<void> {
  loading ??= Promise.resolve(getOpenAsTab()).then((saved) => {
    // Пока шла загрузка, пользователь мог уже переключить справочник - его выбор важнее
    asTabMap.value = {...Object.fromEntries(refKinds.filter((k) => saved?.[k]).map((k) => [k, true])), ...asTabMap.value}
  })
  return loading
}

// Для тестов: сбрасывает загруженные предпочтения
export function resetReferenceModes(): void {
  asTabMap.value = {}
  loading = undefined
}

// Открывает вкладку справочника или активирует уже открытую; закрытие окна списка закрывает вкладку
export function openReferenceTab(kind: RefKind): void {
  const id = refTabId(kind)
  const tabs = useTabs()
  tabs.open({id, titleKey: defs[kind].titleKey, icon: WINDOW_ICONS[kind], component: components[kind], props: {asTab: true, onClose: () => tabs.close(id)}, closable: true})
}

// Открывает справочник так, как выбрано пользователем: вкладкой или диалогом
export async function openReference(kind: RefKind): Promise<void> {
  await ensureLoaded()
  if (asTabMap.value[kind]) openReferenceTab(kind)
  else defs[kind].openDialog()
}

export const isOpenAsTab = (kind: RefKind): boolean => !!asTabMap.value[kind]

// Переключает режим справочника: запоминает выбор и сразу заменяет открытое окно (диалог на вкладку и обратно).
// Список при этом открывается заново: данные перечитываются, фильтры и выбор сбрасываются
export async function setOpenAsTabMode(kind: RefKind, asTab: boolean): Promise<void> {
  await ensureLoaded()
  asTabMap.value = {...asTabMap.value, [kind]: asTab}
  void setOpenAsTab(kind, asTab)
  if (asTab) {
    defs[kind].closeDialog()
    openReferenceTab(kind)
  } else {
    useTabs().close(refTabId(kind))
    defs[kind].openDialog()
  }
}

// Вкладки справочников восстанавливаются при запуске, как и остальные
for (const kind of refKinds) registerTab(refTabId(kind), () => openReferenceTab(kind))
