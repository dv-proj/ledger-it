import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {databaseService, referenceService} from '@/api/rpc'
import {setLanguage} from '@/i18n'
import CreateDatabaseDialog from './CreateDatabaseDialog.vue'
import {optionsOf} from '@/components/comboTest'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {createDatabase: vi.fn(), validateCreateDatabase: vi.fn(), getSettings: vi.fn()},
  referenceService: {listCurrencies: vi.fn()},
}))

describe('CreateDatabaseDialog', () => {
  beforeEach(() => {
    setLanguage('en_US')
    vi.mocked(databaseService.validateCreateDatabase).mockResolvedValue({violations: []})
    vi.mocked(referenceService.listCurrencies).mockResolvedValue({
      currencies: [{id: 'USD', symbol: '$', name: 'US Dollar', denom: 100}],
    })
  })

  it('labels switch language with the database language select', async () => {
    const wrapper = mount(CreateDatabaseDialog, {attachTo: document.body})
    await flushPromises()
    expect(wrapper.text()).toContain('Database language')
    expect(wrapper.find('legend').text()).toBe('Currency')
    // выпадающий список валют открывается видимой кнопкой-стрелкой
    await wrapper.find('button.arrow').trigger('click')
    expect(optionsOf(wrapper.find('.combo'))).toEqual(['USDUS Dollar'])
    await wrapper.findAll('select')[0]!.setValue('ru_RU')
    await flushPromises()
    expect(wrapper.text()).toContain('Язык базы данных')
    expect(wrapper.find('legend').text()).toBe('Валюта')
    expect(wrapper.find('button[type="submit"]').text()).toBe('OK (Ctrl+Enter)')
    wrapper.unmount()
  })

  it('offers format suggestions and shows a live example', async () => {
    const wrapper = mount(CreateDatabaseDialog, {attachTo: document.body})
    await flushPromises()
    const inputs = wrapper.findAll('input[role="combobox"]')
    // валюта, дата, время, разделитель дробной части
    expect(inputs.map((i) => (i.element as HTMLInputElement).value)).toEqual(['USD', 'YYYY-MM-DD', 'hh:mm:ss', '.'])
    expect(wrapper.text()).toContain('Tokens: YYYY - year, MM - month, DD - day.')
    expect(wrapper.text()).toMatch(/Example: \d{4}-\d{2}-\d{2}/)
    await inputs[1]!.setValue('DD/MM/YYYY')
    expect(wrapper.text()).toMatch(/Example: \d{2}\/\d{2}\/\d{4}/)
    await inputs[1]!.setValue('')
    expect(wrapper.text()).not.toMatch(/Example: \d{2}\/\d{2}/)
    const arrows = wrapper.findAll('button.arrow')
    await arrows[1]!.trigger('click')
    expect(optionsOf(wrapper.findAll('.combo')[1]!)).toContain('YYYY.MM.DD')
    wrapper.unmount()
  })

  it('shows backend violations inline on OK and emits close on cancel', async () => {
    const wrapper = mount(CreateDatabaseDialog, {attachTo: document.body})
    await flushPromises()
    vi.mocked(databaseService.validateCreateDatabase).mockResolvedValue({
      violations: [{field: 'title', key: 'dialog.create_db.error.title_required', params: {}, message: 'm'}],
    })
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').text()).toBe('Enter a title.')
    await wrapper.findAll('footer button')[1]!.trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
  })

  it('submits on Ctrl+Enter and Cmd+Enter, not on plain Enter, and not twice in a row', async () => {
    const wrapper = mount(CreateDatabaseDialog, {attachTo: document.body})
    await flushPromises()
    const input = wrapper.find('input[type="text"]')
    await input.trigger('keydown', {key: 'Enter'})
    await flushPromises()
    expect(databaseService.validateCreateDatabase).not.toHaveBeenCalled()
    await input.trigger('keydown', {key: 'Enter', ctrlKey: true, repeat: true})
    expect(databaseService.validateCreateDatabase).not.toHaveBeenCalled()
    // запрос не завершён: повторное нажатие не должно запускать второй
    vi.mocked(databaseService.validateCreateDatabase).mockReturnValue(new Promise(() => {}))
    await input.trigger('keydown', {key: 'Enter', ctrlKey: true})
    await input.trigger('keydown', {key: 'Enter', metaKey: true})
    expect(databaseService.validateCreateDatabase).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })
})
