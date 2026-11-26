import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {getOpenAsTab, setOpenAsTab} from '@/api/shell'
import {contractSalaryAccountService, currencyService, unitService} from '@/api/rpc'
import {ICONS} from '@/icons/registry'
import DialogHost from '@/dialogs/DialogHost.vue'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {isRestorable, restoreTabs, snapshotTabs} from '@/tabs/restore'
import TabPanel from '@/tabs/TabPanel.vue'
import {useTabs} from '@/tabs/store'
import {isOpenAsTab, openReference, refKinds, resetReferenceModes, setOpenAsTabMode} from './references'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  unitService: {listUnits: vi.fn(), createUnit: vi.fn(), updateUnit: vi.fn(), deleteUnit: vi.fn()},
  contractSalaryAccountService: {listSalaryAccounts: vi.fn()},
  currencyService: {listCurrencyRows: vi.fn(), listStandardCurrencies: vi.fn(), createCurrency: vi.fn(), updateCurrency: vi.fn(), deleteCurrency: vi.fn()},
}))

const dialogs = useDialogs()
const tabs = useTabs()

beforeEach(() => {
  vi.resetAllMocks()
  setLanguage('en_US')
  resetReferenceModes()
  tabs.clear()
  dialogs.closeUnits()
  dialogs.closeCurrencies()
  dialogs.closeSalaryAccounts()
  vi.mocked(getOpenAsTab).mockResolvedValue({})
  vi.mocked(unitService.listUnits).mockResolvedValue({units: [{id: '1', code: 'pcs', name: 'Pieces', denom: 1, used: false}]})
  vi.mocked(contractSalaryAccountService.listSalaryAccounts).mockResolvedValue({salary_accounts: []})
  vi.mocked(currencyService.listCurrencyRows).mockResolvedValue({currencies: []} as never)
  vi.mocked(currencyService.listStandardCurrencies).mockResolvedValue({currencies: []})
})

describe('reference windows: dialog or tab', () => {
  it('opens a dialog by default and a tab when the saved preference says so', async () => {
    await openReference('units')
    expect(dialogs.unitsOpen.value).toBe(true)
    expect(tabs.tabs.value).toEqual([])
    dialogs.closeUnits()

    resetReferenceModes()
    vi.mocked(getOpenAsTab).mockResolvedValue({units: true})
    await openReference('units')
    expect(dialogs.unitsOpen.value).toBe(false)
    expect(tabs.activeId.value).toBe('ref.units')
    expect(isOpenAsTab('units')).toBe(true)
    expect(isOpenAsTab('currencies')).toBe(false)
  })

  it('persists each reference separately and converts the open window at once', async () => {
    await openReference('units')
    expect(dialogs.unitsOpen.value).toBe(true)
    await setOpenAsTabMode('units', true)
    expect(setOpenAsTab).toHaveBeenCalledWith('units', true)
    expect(dialogs.unitsOpen.value).toBe(false)
    expect(tabs.tabs.value.map((t) => t.id)).toEqual(['ref.units'])
    expect(isOpenAsTab('currencies')).toBe(false)

    await setOpenAsTabMode('units', false)
    expect(setOpenAsTab).toHaveBeenLastCalledWith('units', false)
    expect(dialogs.unitsOpen.value).toBe(true)
    expect(tabs.tabs.value).toEqual([])
  })

  it('registers every reference tab for restoring at start', () => {
    for (const kind of refKinds) expect(isRestorable(`ref.${kind}`)).toBe(true)
    expect(restoreTabs({db_path: '/d', ids: ['ref.currencies', 'ref.units'], active: 'ref.units'} as never, '/d')).toBe(2)
    expect(snapshotTabs('/d')).toEqual({db_path: '/d', ids: ['ref.currencies', 'ref.units'], active: 'ref.units'})
  })

  it('the dialog title and the tab title show the icon of the reference command', async () => {
    const host = mount(DialogHost, {attachTo: document.body})
    const panel = mount(TabPanel, {attachTo: document.body})
    await openReference('units')
    await flushPromises()
    const ruler = (w: ReturnType<typeof mount>, sel: string) => w.findAll(`${sel} svg path`).map((p) => p.attributes('d'))
    expect(ruler(host, '.dialog-title')).toEqual(ICONS.ruler)
    expect(host.find('.dialog-title').text()).toContain('Units')

    await setOpenAsTabMode('units', true)
    await flushPromises()
    expect(ruler(panel, '[role=tab]')).toEqual(ICONS.ruler)
    expect(panel.find('[role=tab]').text()).toBe('Units')
    host.unmount()
    panel.unmount()
  })

  it('units: the checkbox switches a dialog into a tab and back, closing the tab closes only that tab', async () => {
    const host = mount(DialogHost, {attachTo: document.body})
    const panel = mount(TabPanel, {attachTo: document.body})
    await openReference('units')
    await flushPromises()
    expect(host.findAll('[role=dialog]')).toHaveLength(1)
    const box = host.find<HTMLInputElement>('[data-test=open-as-tab]')
    expect(box.element.checked).toBe(false)
    expect(host.find('footer').text()).toContain('Open as a tab')

    await box.setValue(true)
    await flushPromises()
    expect(host.findAll('[role=dialog]')).toHaveLength(0)
    expect(panel.find('.catalog-tab').exists()).toBe(true)
    expect(panel.find('[data-test=open-as-tab]').element).toHaveProperty('checked', true)
    expect(panel.findAll('tbody tr')).toHaveLength(1)

    await panel.find('[data-test=open-as-tab]').setValue(false)
    await flushPromises()
    expect(panel.find('.catalog-tab').exists()).toBe(false)
    expect(host.findAll('[role=dialog]')).toHaveLength(1)

    await setOpenAsTabMode('units', true)
    await flushPromises()
    await panel.findAll('.catalog-tab-footer button').at(-1)!.trigger('click')
    await flushPromises()
    expect(tabs.tabs.value).toEqual([])
    host.unmount()
    panel.unmount()
  })

  it('currencies: tab mode has no dialog frame; pick mode shows no checkbox', async () => {
    const host = mount(DialogHost, {attachTo: document.body})
    const panel = mount(TabPanel, {attachTo: document.body})
    await setOpenAsTabMode('currencies', true)
    await flushPromises()
    expect(panel.find('.catalog-tab [data-test=open-as-tab]').exists()).toBe(true)
    expect(host.findAll('[role=dialog]')).toHaveLength(0)

    const result = dialogs.pick('currencies')
    await flushPromises()
    const picker = host.find('[role=dialog]')
    expect(picker.exists()).toBe(true)
    expect(picker.find('[data-test=open-as-tab]').exists()).toBe(false)
    expect(picker.find('[data-test=pick]').exists()).toBe(true)
    await picker.find('footer button:last-child').trigger('click')
    expect(await result).toBeNull()
    host.unmount()
    panel.unmount()
  })

  it('salary accruals and deductions: the checkbox switches the dialog into a persistent closable tab and back', async () => {
    const host = mount(DialogHost, {attachTo: document.body})
    const panel = mount(TabPanel, {attachTo: document.body})
    await openReference('salaryAccounts')
    await flushPromises()
    expect(dialogs.salaryAccountsOpen.value).toBe(true)
    expect(host.find('[data-test=open-as-tab]').exists()).toBe(true)

    await host.find<HTMLInputElement>('[data-test=open-as-tab]').setValue(true)
    await flushPromises()
    expect(setOpenAsTab).toHaveBeenCalledWith('salaryAccounts', true)
    expect(dialogs.salaryAccountsOpen.value).toBe(false)
    expect(tabs.activeId.value).toBe('ref.salaryAccounts')
    expect(tabs.active.value?.closable).toBe(true)
    expect(panel.find('.catalog-tab').exists()).toBe(true)
    expect(isRestorable('ref.salaryAccounts')).toBe(true)

    // сохраненное предпочтение действует и после перезапуска
    tabs.clear()
    resetReferenceModes()
    vi.mocked(getOpenAsTab).mockResolvedValue({salaryAccounts: true})
    await openReference('salaryAccounts')
    expect(dialogs.salaryAccountsOpen.value).toBe(false)
    expect(tabs.activeId.value).toBe('ref.salaryAccounts')

    await setOpenAsTabMode('salaryAccounts', false)
    expect(setOpenAsTab).toHaveBeenLastCalledWith('salaryAccounts', false)
    expect(dialogs.salaryAccountsOpen.value).toBe(true)
    expect(tabs.tabs.value).toEqual([])
    dialogs.closeSalaryAccounts()
    host.unmount()
    panel.unmount()
  })
})
