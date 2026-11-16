import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {databaseService, referenceService} from '@/api/rpc'
import {setLanguage} from '@/i18n'
import CreateDatabaseDialog from './CreateDatabaseDialog.vue'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {createDatabase: vi.fn(), validateCreateDatabase: vi.fn()},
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
    expect(wrapper.findAll('option[value="USD"]')).toHaveLength(1)
    await wrapper.findAll('select')[0]!.setValue('ru_RU')
    await flushPromises()
    expect(wrapper.text()).toContain('Язык базы данных')
    expect(wrapper.find('legend').text()).toBe('Валюта')
    expect(wrapper.find('button[type="submit"]').text()).toBe('OK')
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
})
