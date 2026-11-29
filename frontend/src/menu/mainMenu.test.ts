import {beforeEach, describe, expect, it, vi} from 'vitest'
import * as api from '@/api/shell'
import {useCommands} from '@/commands'
import {useDialogs} from '@/dialogs/store'
import {languages, setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {useTabs} from '@/tabs/store'
import {useMainMenu} from './mainMenu'
import {isSeparator, type MenuItem} from './types'

vi.mock('@/api/shell')

const shape = (nodes: ReturnType<typeof useMainMenu>['value']): unknown[] =>
  nodes.map((n) => (isSeparator(n) ? '-' : n.children ? {[n.id]: shape(n.children)} : n.id))

describe('useMainMenu', () => {
  beforeEach(async () => {
    vi.mocked(api.closeDatabase).mockResolvedValue()
    await useShell().closeDatabase()
    setLanguage('en_US')
  })

  it('структура соответствует спецификации', () => {
    const menu = useMainMenu()
    expect(shape(menu.value)).toEqual([
      {file: ['db.open', 'db.create', 'db.close', '-', {settings: [{language: languages.map((l) => `lang.${l}`)}, {theme: ['theme.system', 'theme.light', 'theme.dark']}, 'db.wal', 'db.params']}, '-', 'app.exit']},
      {references: ['currencies.open', 'counterparties.open', 'rates.open', '-', 'items.open', 'units.open', 'locations.open', '-', 'salaryAccounts.open', '-', 'analytics.open', 'analyticValues.open', 'analyticSets.open']},
      {operations: ['batches.open', 'exchanges.open', 'accountMovement.open', 'invent.open', 'purch.open', 'sales.open', 'contracts.open', 'periodClose.open']},
      {reports: ['itemStocks.open', 'accountActivity.open', 'contractOperations.open']},
      'app.about',
    ])
  })

  it('references, operations and reports items carry the command icons, the file menu has none', () => {
    const menu = useMainMenu().value as MenuItem[]
    const cmd = useCommands()
    const leaves = (id: string) => menu.find((n) => n.id === id)!.children!.filter((n): n is MenuItem => !isSeparator(n))
    for (const id of ['references', 'operations', 'reports']) {
      for (const item of leaves(id)) {
        expect(item.icon, item.id).toBeTruthy()
        expect(item.icon).toBe(cmd[item.id as keyof typeof cmd].icon)
      }
    }
    expect(leaves('file').some((item) => item.icon)).toBe(false)
  })

  it('отмечен только текущий язык', () => {
    const file = useMainMenu().value[0] as MenuItem
    const settings = file.children?.find((n) => n.id === 'settings') as MenuItem
    const langs = (settings.children?.[0] as MenuItem).children as MenuItem[]
    expect(langs.filter((l) => l.checked).map((l) => l.id)).toEqual(['lang.en_US'])
  })

  const settings = () => ((useMainMenu().value[0] as MenuItem).children?.find((n) => n.id === 'settings') as MenuItem)

  const themeItems = () => (settings().children?.find((n) => n.id === 'theme') as MenuItem).children as MenuItem[]

  it('theme submenu has translated items and checks the current theme', async () => {
    expect((settings().children?.find((n) => n.id === 'theme') as MenuItem).label).toBe('Theme')
    expect(themeItems().map((i) => i.label)).toEqual(['System', 'Light', 'Dark'])
    expect(themeItems().filter((i) => i.checked).map((i) => i.id)).toEqual(['theme.system'])
    vi.mocked(api.setTheme).mockResolvedValue()
    await themeItems()[2].run?.()
    expect(api.setTheme).toHaveBeenCalledWith('dark')
    expect(themeItems().filter((i) => i.checked).map((i) => i.id)).toEqual(['theme.dark'])
    expect(themeItems().every((i) => i.kind === undefined)).toBe(true)
    setLanguage('ru_RU')
    expect(themeItems().map((i) => i.label)).toEqual(['Как в системе', 'Светлая', 'Тёмная'])
    await useShell().setTheme('system')
  })

  it('WAL is a checkbox item that follows the state', async () => {
    const wal = () => settings().children?.find((n) => n.id === 'db.wal') as MenuItem
    expect(wal().kind).toBe('checkbox')
    expect(wal().checked).toBe(false)
    vi.mocked(api.setWAL).mockResolvedValue()
    await useShell().toggleWal()
    expect(wal().checked).toBe(true)
    await useShell().toggleWal()
  })

  it('database parameters are available only with an open database', () => {
    const params = () => settings().children?.find((n) => n.id === 'db.params') as MenuItem
    expect(params().enabled).toBe(false)
  })

  it('language items stay radio items', () => {
    const langs = (settings().children?.[0] as MenuItem).children as MenuItem[]
    expect(langs.every((l) => l.kind === undefined && l.checked !== undefined)).toBe(true)
  })

  it('Exchange rates are available only with an open database', async () => {
    const menu = useMainMenu()
    const rates = () => ((menu.value[1] as MenuItem).children?.[2] as MenuItem)
    expect(rates().label).toBe('Exchange rates')
    expect(rates().enabled).toBe(false)
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    expect(rates().enabled).toBe(true)
  })

  it('Currencies are available only with an open database and open the window', async () => {
    const menu = useMainMenu()
    const currencies = () => ((menu.value[1] as MenuItem).children?.[0] as MenuItem)
    expect(currencies().label).toBe('Currencies')
    expect(currencies().enabled).toBe(false)
    expect(useCommands()['currencies.open'].labelKey).toBe('menu.references.currencies')
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    expect(currencies().enabled).toBe(true)
    useDialogs().closeCurrencies()
    await currencies().run?.()
    expect(useDialogs().currenciesOpen.value).toBe(true)
    useDialogs().closeCurrencies()
  })

  it('Counterparties are available only with an open database and open the window', async () => {
    const menu = useMainMenu()
    const item = () => ((menu.value[1] as MenuItem).children?.[1] as MenuItem)
    expect(item().label).toBe('Counterparties')
    expect(item().enabled).toBe(false)
    expect(useCommands()['counterparties.open'].labelKey).toBe('menu.references.counterparties')
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    expect(item().enabled).toBe(true)
    useDialogs().closeCounterparties()
    await item().run?.()
    expect(useDialogs().counterpartiesOpen.value).toBe(true)
    useDialogs().closeCounterparties()
  })

  it('Close database недоступен без открытой базы', async () => {
    const menu = useMainMenu()
    const close = () => ((menu.value[0] as MenuItem).children?.[2] as MenuItem).enabled
    expect(close()).toBe(false)
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    expect(close()).toBe(true)
  })

  it('GL entries item is enabled only with an open database and opens the closable tab', async () => {
    const item = () => ((useMainMenu().value[2] as MenuItem).children?.[0] as MenuItem)
    expect((useMainMenu().value[2] as MenuItem).label).toBe('Operations')
    expect(item().label).toBe('General ledger entries')
    expect(item().enabled).toBe(false)
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    expect(item().enabled).toBe(true)
    const tabs = useTabs()
    tabs.clear()
    await item().run?.()
    expect(tabs.activeId.value).toBe('batches')
    expect(tabs.active.value?.closable).toBe(true)
    // повторный вызов не дублирует вкладку
    await item().run?.()
    expect(tabs.tabs.value.filter((x) => x.id === 'batches')).toHaveLength(1)
    tabs.clear()
  })

  it('Currency exchange item sits next to GL entries, is enabled only with an open database and opens the closable tab', async () => {
    const operations = () => (useMainMenu().value[2] as MenuItem).children as MenuItem[]
    const item = () => operations()[1] as MenuItem
    expect(operations().map((n) => n.id)).toEqual(['batches.open', 'exchanges.open', 'accountMovement.open', 'invent.open', 'purch.open', 'sales.open', 'contracts.open', 'periodClose.open'])
    expect(item().label).toBe('Currency exchange')
    expect(item().enabled).toBe(false)
    setLanguage('ru_RU')
    expect(item().label).toBe('Обмен валюты')
    setLanguage('en_US')
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    expect(item().enabled).toBe(true)
    const tabs = useTabs()
    tabs.clear()
    await item().run?.()
    expect(tabs.activeId.value).toBe('exchanges')
    expect(tabs.active.value?.closable).toBe(true)
    await item().run?.()
    expect(tabs.tabs.value.filter((x) => x.id === 'exchanges')).toHaveLength(1)
    tabs.clear()
  })

  it('Account movement item follows currency exchange, needs an open database and opens the closable tab', async () => {
    const item = () => ((useMainMenu().value[2] as MenuItem).children as MenuItem[])[2] as MenuItem
    expect(item().id).toBe('accountMovement.open')
    expect(item().label).toBe('Account movement')
    expect(item().enabled).toBe(false)
    setLanguage('ru_RU')
    expect(item().label).toBe('Движение по счету')
    setLanguage('en_US')
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    expect(item().enabled).toBe(true)
    const tabs = useTabs()
    tabs.clear()
    await item().run?.()
    expect(tabs.activeId.value).toBe('account_movement')
    expect(tabs.active.value?.closable).toBe(true)
    tabs.clear()
  })

  it('Item movements item follows account movement, needs an open database and opens the closable tab', async () => {
    const item = () => ((useMainMenu().value[2] as MenuItem).children as MenuItem[])[3] as MenuItem
    expect(item().label).toBe('Item movements')
    setLanguage('ru_RU')
    expect(item().label).toBe('Движение номенклатур')
    setLanguage('en_US')
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    expect(item().enabled).toBe(true)
    const tabs = useTabs()
    tabs.clear()
    await item().run?.()
    expect(tabs.activeId.value).toBe('invent')
    expect(tabs.active.value?.closable).toBe(true)
    tabs.clear()
  })

  it('Purchases item follows item movements, needs an open database and opens the closable tab', async () => {
    const item = () => ((useMainMenu().value[2] as MenuItem).children as MenuItem[])[4] as MenuItem
    expect(item().id).toBe('purch.open')
    expect(item().label).toBe('Purchases')
    expect(item().enabled).toBe(false)
    setLanguage('ru_RU')
    expect(item().label).toBe('Закупки')
    setLanguage('en_US')
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    expect(item().enabled).toBe(true)
    const tabs = useTabs()
    tabs.clear()
    await item().run?.()
    expect(tabs.activeId.value).toBe('purch')
    expect(tabs.active.value?.closable).toBe(true)
    tabs.clear()
  })

  it('Sales item follows Purchases, needs an open database and opens the closable tab', async () => {
    const item = () => ((useMainMenu().value[2] as MenuItem).children as MenuItem[])[5] as MenuItem
    expect(item().id).toBe('sales.open')
    expect(item().label).toBe('Sales')
    expect(item().enabled).toBe(false)
    setLanguage('ru_RU')
    expect(item().label).toBe('Продажи')
    setLanguage('en_US')
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    expect(item().enabled).toBe(true)
    const tabs = useTabs()
    tabs.clear()
    await item().run?.()
    expect(tabs.activeId.value).toBe('sales')
    expect(tabs.active.value?.closable).toBe(true)
    tabs.clear()
  })

  it('Contracts item follows Sales, needs an open database and opens the closable tab', async () => {
    const item = () => ((useMainMenu().value[2] as MenuItem).children as MenuItem[])[6] as MenuItem
    expect(item().id).toBe('contracts.open')
    expect(item().label).toBe('Contracts')
    expect(item().enabled).toBe(false)
    setLanguage('ru_RU')
    expect(item().label).toBe('Договоры')
    setLanguage('en_US')
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    expect(item().enabled).toBe(true)
    const tabs = useTabs()
    tabs.clear()
    await item().run?.()
    expect(tabs.activeId.value).toBe('contracts')
    expect(tabs.active.value?.closable).toBe(true)
    tabs.clear()
  })

  it('Salary accruals and deductions catalog opens its window only with an open database', async () => {
    const refs = () => (useMainMenu().value[1] as MenuItem).children as MenuItem[]
    const item = () => refs().find((n) => n.id === 'salaryAccounts.open') as MenuItem
    expect(item().id).toBe('salaryAccounts.open')
    expect(item().label).toBe('Salary accruals and deductions')
    expect(item().enabled).toBe(false)
    setLanguage('ru_RU')
    expect(item().label).toBe('Начисления и удержания по зарплате')
    setLanguage('en_US')
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    expect(item().enabled).toBe(true)
    const dialogs = useDialogs()
    await item().run?.()
    expect(dialogs.salaryAccountsOpen.value).toBe(true)
    dialogs.closeSalaryAccounts()
  })

  it('analytics windows close the References menu and open only with an open database', async () => {
    const refs = () => (useMainMenu().value[1] as MenuItem).children as MenuItem[]
    const ids = ['analytics.open', 'analyticValues.open', 'analyticSets.open']
    const byId = (id: string) => refs().find((n) => n.id === id) as MenuItem
    expect(refs().slice(-3).map((n) => n.id)).toEqual(ids)
    expect(ids.map((id) => byId(id).label)).toEqual(['Analytics', 'Analytic values', 'Analytic combinations'])
    expect(ids.map((id) => byId(id).enabled)).toEqual([false, false, false])
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    const dialogs = useDialogs()
    await byId('analytics.open').run?.()
    await byId('analyticValues.open').run?.()
    await byId('analyticSets.open').run?.()
    expect([dialogs.analyticsOpen.value, dialogs.analyticValuesOpen.value, dialogs.analyticSetsOpen.value]).toEqual([true, true, true])
    dialogs.closeAnalytics()
    dialogs.closeAnalyticValues()
    dialogs.closeAnalyticSets()
  })

  it('Items, Units and Locations open their windows only with an open database', async () => {
    const refs = () => (useMainMenu().value[1] as MenuItem).children as MenuItem[]
    const byId = (id: string) => refs().find((n) => n.id === id) as MenuItem
    expect(['items.open', 'units.open', 'locations.open'].map((id) => byId(id).label)).toEqual(['Items and services', 'Units', 'Storage locations (Warehouses)'])
    expect(['items.open', 'units.open', 'locations.open'].map((id) => byId(id).enabled)).toEqual([false, false, false])
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    const dialogs = useDialogs()
    await byId('items.open').run?.()
    await byId('units.open').run?.()
    await byId('locations.open').run?.()
    expect([dialogs.itemsOpen.value, dialogs.unitsOpen.value, dialogs.locationsOpen.value]).toEqual([true, true, true])
    dialogs.closeItems()
    dialogs.closeUnits()
    dialogs.closeLocations()
    expect([dialogs.itemsOpen.value, dialogs.unitsOpen.value, dialogs.locationsOpen.value]).toEqual([false, false, false])
  })

  it('Reports menu opens the closable item stocks tab only with an open database', async () => {
    const reports = () => useMainMenu().value[3] as MenuItem
    const item = () => reports().children?.[0] as MenuItem
    expect(reports().label).toBe('Reports')
    expect(item().label).toBe('Item stocks')
    expect(useCommands()['itemStocks.open'].labelKey).toBe('menu.reports.item_stocks')
    expect(item().enabled).toBe(false)
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    expect(item().enabled).toBe(true)
    const tabs = useTabs()
    tabs.clear()
    await item().run?.()
    expect(tabs.activeId.value).toBe('item-stocks')
    expect(tabs.active.value?.closable).toBe(true)
    await item().run?.()
    expect(tabs.tabs.value.filter((x) => x.id === 'item-stocks')).toHaveLength(1)
    tabs.clear()
  })
})
