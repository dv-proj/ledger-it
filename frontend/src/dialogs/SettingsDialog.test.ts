import {flushPromises, mount} from '@vue/test-utils'
import {pickerLabel, pressBrowse} from '@/components/pickerTest'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {databaseService, referenceService} from '@/api/rpc'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {useDialogs} from './store'
import SettingsDialog from './SettingsDialog.vue'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn(), updateSettings: vi.fn()},
  referenceService: {listCurrencies: vi.fn()},
}))

const stored = {
  created_at: '20261115102030', title: 'Home', default_currency_id: 'USD', language: 'en_US', code_separator: ':',
  date_format: 'DD.MM.YYYY', time_format: 'hh:mm', decimal_separator: ',',
}

describe('SettingsDialog', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    setLanguage('en_US')
    vi.mocked(databaseService.getSettings).mockResolvedValue(stored)
    vi.mocked(databaseService.updateSettings).mockResolvedValue({violations: []})
    vi.mocked(referenceService.listCurrencies).mockResolvedValue({
      currencies: [{id: 'USD', symbol: '$', name: 'US Dollar', denom: 100}],
    })
  })

  it('shows all fields with the loaded values and a read-only creation date', async () => {
    await useShell().refreshSettings()
    const wrapper = mount(SettingsDialog, {attachTo: document.body})
    await flushPromises()
    expect(wrapper.find('.dialog-title-text').text()).toBe('Database parameters')
    const text = wrapper.find('input[readonly]')
    expect((text.element as HTMLInputElement).value).toMatch(/^\d{2}\.\d{2}\.\d{4} \d{2}:\d{2}$/)
    const combos = wrapper.findAll('input[role="combobox"]').map((i) => (i.element as HTMLInputElement).value)
    expect(combos).toEqual(['DD.MM.YYYY', 'hh:mm', ','])
    expect(pickerLabel(wrapper.find('[data-test="default-currency"]'))).toBe('USD')
    expect((wrapper.find('select').element as HTMLSelectElement).value).toBe('en_US')
    expect(wrapper.text()).toContain('Example: 1234,50')
    expect(wrapper.findAll('footer button').map((b) => b.text())).toEqual(['Save', 'Cancel'])
    wrapper.unmount()
  })

  it('shows violations next to the fields and stays open', async () => {
    const wrapper = mount(SettingsDialog, {attachTo: document.body})
    await flushPromises()
    vi.mocked(databaseService.updateSettings).mockResolvedValue({
      violations: [{field: 'date_format', key: 'error.date_format_invalid', params: {}, message: 'm'}],
    })
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').text()).toContain('Use YYYY, MM and DD once each')
    expect(wrapper.emitted('close')).toBeUndefined()
    wrapper.unmount()
  })

  it('closes after a successful save', async () => {
    const wrapper = mount(SettingsDialog, {attachTo: document.body})
    await flushPromises()
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(databaseService.updateSettings).toHaveBeenCalledOnce()
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
  })

  it('closes on cancel without saving', async () => {
    const wrapper = mount(SettingsDialog, {attachTo: document.body})
    await flushPromises()
    await wrapper.findAll('footer button')[1]!.trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(1)
    expect(databaseService.updateSettings).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('closes itself and reports the error when the settings cannot be loaded', async () => {
    vi.mocked(databaseService.getSettings).mockRejectedValue(new Error('no db'))
    const wrapper = mount(SettingsDialog, {attachTo: document.body})
    await flushPromises()
    expect(wrapper.emitted('close')).toHaveLength(1)
    expect(useDialogs().message.value?.text).toBe('no db')
    wrapper.unmount()
  })

  it('saves on Ctrl+Enter, not on plain Enter, and not twice while busy', async () => {
    const wrapper = mount(SettingsDialog, {attachTo: document.body})
    await flushPromises()
    const input = wrapper.find('input[type="text"]:not([readonly])')
    await input.trigger('keydown', {key: 'Enter'})
    await flushPromises()
    expect(databaseService.updateSettings).not.toHaveBeenCalled()
    await input.trigger('keydown', {key: 'Enter', ctrlKey: true})
    await input.trigger('keydown', {key: 'Enter', metaKey: true})
    await flushPromises()
    expect(databaseService.updateSettings).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('"..." picks the default currency in the currencies window and reloads the list', async () => {
    const dialogs = useDialogs()
    const wrapper = mount(SettingsDialog, {attachTo: document.body})
    await flushPromises()
    const field = wrapper.find('[data-test="default-currency"]')
    await pressBrowse(field)
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['currencies'])
    vi.mocked(referenceService.listCurrencies).mockResolvedValue({
      currencies: [{id: 'USD', symbol: '$', name: 'US Dollar', denom: 100}, {id: 'EUR', symbol: '', name: 'Euro', denom: 100}],
    })
    dialogs.finishPick(dialogs.pickers.value[0]!.key, 'EUR')
    await flushPromises()
    expect(pickerLabel(wrapper.find('[data-test="default-currency"]'))).toBe('EUR')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(databaseService.updateSettings).toHaveBeenLastCalledWith(expect.objectContaining({default_currency_id: 'EUR'}))
    wrapper.unmount()
  })
})
