import {beforeEach, describe, expect, it, vi} from 'vitest'
import * as api from '@/api/shell'
import {useCommands} from '@/commands'
import {useDialogs} from '@/dialogs/store'
import {ENUM_CODES} from '@/enums/codes'
import {WINDOW_ICONS} from '@/icons/windows'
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
      {file: [{'db.open.group': ['db.open']}, 'db.create', 'db.close', '-', {settings: [{language: languages.map((l) => `lang.${l}`)}, {theme: ['theme.system', 'theme.light', 'theme.dark']}, 'db.wal', 'db.params']}, '-', 'app.exit']},
      {references: ['currencies.open', 'rates.open', '-', 'items.open', 'units.open', 'locations.open', 'itemLots.open', '-', 'salaryAccounts.open', '-', 'analytics.open', 'analyticValues.open', 'analyticSets.open', '-', {enums: ENUM_CODES.map((c) => `enums.${c}.open`)}]},
      {operations: ['batches.open', 'exchanges.open', 'accountMovement.open', 'invent.open', 'purch.open', 'sales.open', 'contracts.open', 'periodClose.open', '-', 'recount.balances.open', 'recount.stocks.open']},
      {reports: ['itemStocks.open', 'accountActivity.open', 'trialBalance.open', 'incomeExpense.open', 'contractOperations.open']},
      {help: ['app.about']},
    ])
  })

  it('references, operations and reports items carry the command icons, the file menu has none', () => {
    const menu = useMainMenu().value as MenuItem[]
    const cmd = useCommands()
    const leaves = (id: string) => menu.find((n) => n.id === id)!.children!.filter((n): n is MenuItem => !isSeparator(n))
    for (const id of ['references', 'operations', 'reports']) {
      for (const item of leaves(id).flatMap((n) => (n.children ? n.children.filter((c): c is MenuItem => !isSeparator(c)) : [n]))) {
        expect(item.icon, item.id).toBeTruthy()
        expect(item.icon).toBe(cmd[item.id as keyof typeof cmd].icon)
      }
    }
    expect(leaves('file').some((item) => item.icon)).toBe(false)
  })

  it('open database submenu lists recent databases and checks the open one', async () => {
    vi.mocked(api.openDatabase).mockResolvedValue('/b.ledgerit')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/b.ledgerit', db_title: 'B', wal: false, recent_dbs: ['/b.ledgerit', '/a.ledgerit']} as api.ShellStateDto)
    await useShell().openDatabase()
    const group = (useMainMenu().value[0] as MenuItem).children![0] as MenuItem
    expect(group.label).toBe('Open database')
    expect(shape(group.children!)).toEqual(['db.open', '-', 'db.recent.0', 'db.recent.1'])
    const items = group.children!.filter((n): n is MenuItem => !isSeparator(n))
    expect(items.map((i) => i.label)).toEqual(['Choose…', '/b.ledgerit', '/a.ledgerit'])
    expect(items.filter((i) => i.checked).map((i) => i.id)).toEqual(['db.recent.0'])
    vi.mocked(api.openRecentDatabase).mockResolvedValue()
    await items[2].run!()
    expect(api.openRecentDatabase).toHaveBeenCalledWith('/a.ledgerit')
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
    const rates = () => ((menu.value[1] as MenuItem).children?.[1] as MenuItem)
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

  it('Analytic combinations are available only with an open database and open the window', async () => {
    const menu = useMainMenu()
    const item = () => ((menu.value[1] as MenuItem).children?.[12] as MenuItem)
    expect(item().label).toBe('Analytic combinations')
    expect(item().enabled).toBe(false)
    expect(useCommands()['analyticSets.open'].labelKey).toBe('menu.references.analytic_sets')
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    expect(item().enabled).toBe(true)
    useDialogs().closeAnalyticSets()
    await item().run?.()
    expect(useDialogs().analyticSetsOpen.value).toBe(true)
    useDialogs().closeAnalyticSets()
  })

  it('Enumerations submenu ends the references menu, its items need an open database and open the enum window', async () => {
    const enums = () => ((useMainMenu().value[1] as MenuItem).children!.at(-1) as MenuItem)
    expect(enums().label).toBe('Enumerations')
    expect(enums().icon).toBe(WINDOW_ICONS.enums)
    const items = () => enums().children as MenuItem[]
    expect(items().map((i) => i.label)).toEqual([
      'Account kinds', 'Operation types', 'Inventory operation types', 'Item types', 'Cost methods', 'Contract kinds', 'Contract states', 'Contract operations', 'Loan repayment kinds',
    ])
    setLanguage('ru_RU')
    expect(enums().label).toBe('Перечисления')
    expect(items().map((i) => i.label)).toEqual([
      'Виды счетов', 'Типы операций', 'Типы складских операций', 'Типы номенклатуры', 'Способы оценки', 'Виды договоров', 'Состояния договоров', 'Операции договоров', 'Виды погашения кредита',
    ])
    setLanguage('en_US')
    expect(items().every((i) => i.enabled === false)).toBe(true)
    expect(useCommands()['enums.item_type.open'].labelKey).toBe('menu.references.enums.item_type')
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    expect(items().every((i) => i.enabled)).toBe(true)
    await items()[3]!.run?.()
    expect(useDialogs().enumCode.value).toBe('item_type')
    await items()[8]!.run?.()
    expect(useDialogs().enumCode.value).toBe('contract_repayment_kind')
    useDialogs().closeEnum()
    expect(useDialogs().enumCode.value).toBeNull()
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

  it('Item lots item follows locations, needs an open database and opens the closable tab with the window icon', async () => {
    const references = () => (useMainMenu().value[1] as MenuItem).children as MenuItem[]
    const item = () => references().find((n) => n.id === 'itemLots.open') as MenuItem
    expect(references().findIndex((n) => n.id === 'itemLots.open')).toBe(references().findIndex((n) => n.id === 'locations.open') + 1)
    expect(item().label).toBe('Item lots')
    expect(item().icon).toBe(WINDOW_ICONS.itemLots)
    expect(item().enabled).toBe(false)
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    expect(item().enabled).toBe(true)
    const tabs = useTabs()
    tabs.clear()
    await item().run?.()
    expect(tabs.activeId.value).toBe('item-lots')
    expect(tabs.active.value?.closable).toBe(true)
    expect(tabs.active.value?.icon).toBe(WINDOW_ICONS.itemLots)
    expect(tabs.active.value?.keepAlive).toBeFalsy()
    await item().run?.()
    expect(tabs.tabs.value.filter((x) => x.id === 'item-lots')).toHaveLength(1)
    tabs.clear()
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
    expect(operations().map((n) => n.id)).toEqual(['batches.open', 'exchanges.open', 'accountMovement.open', 'invent.open', 'purch.open', 'sales.open', 'contracts.open', 'periodClose.open', 'sep.operations.recount', 'recount.balances.open', 'recount.stocks.open'])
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

  it('analytics windows precede the enumerations in the References menu and open only with an open database', async () => {
    const refs = () => (useMainMenu().value[1] as MenuItem).children as MenuItem[]
    const ids = ['analytics.open', 'analyticValues.open', 'analyticSets.open']
    const byId = (id: string) => refs().find((n) => n.id === id) as MenuItem
    expect(refs().slice(-5, -2).map((n) => n.id)).toEqual(ids)
    expect(ids.map((id) => byId(id).label)).toEqual(['Analytic groups', 'Analytic values', 'Analytic combinations'])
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

  it('Reports menu opens a new closable item stocks tab each time, only with an open database', async () => {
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
    expect(tabs.activeId.value).toMatch(/^item-stocks:\d+$/)
    expect(tabs.active.value?.closable).toBe(true)
    await item().run?.()
    expect(tabs.tabs.value.filter((x) => x.id.startsWith('item-stocks:'))).toHaveLength(2)
    tabs.clear()
  })
})
