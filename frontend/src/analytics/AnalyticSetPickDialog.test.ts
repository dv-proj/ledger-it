import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import type {Analytic, AnalyticSet, AnalyticValue} from '@/api/gen/analytic'
import {analyticService} from '@/api/rpc'
import {choose} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import AnalyticSetPickDialog from './AnalyticSetPickDialog.vue'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  analyticService: {listAnalytics: vi.fn(), listAnalyticValues: vi.fn(), listAnalyticSets: vi.fn(), addAnalyticSet: vi.fn()},
}))

// Порядок сервера 1, 2, но приоритет у 2 выше (sort_order)
const analytics: Analytic[] = [{id: '1', code: 'DEP', name: 'Department', sort_order: '5', check_hierarchy: false}, {id: '2', code: 'PRJ', name: 'Project', sort_order: '1', check_hierarchy: false}]
const val = (id: string, analytic: string, fullCode: string): AnalyticValue => ({
  id, analytic_id: analytic, level: 0, has_children: false, parent_id: '0', code: fullCode, full_code: fullCode, name: `V${id}`,
})
const values = [val('10', '1', 'DEP~A'), val('11', '1', 'DEP~B'), val('20', '2', 'PRJ~P')]
const sets: AnalyticSet[] = [{id: '7', signature: '1:10|2:20', items: [{analytic_id: '2', value: values[2]}, {analytic_id: '1', value: values[0]}]}]

describe('AnalyticSetPickDialog', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    setLanguage('en_US')
    vi.mocked(analyticService.listAnalytics).mockResolvedValue({analytics})
    vi.mocked(analyticService.listAnalyticValues).mockResolvedValue({values})
    vi.mocked(analyticService.listAnalyticSets).mockResolvedValue({sets})
  })

  const mountDialog = async (setId?: string) => {
    const w = mount(AnalyticSetPickDialog, {props: {setId}, attachTo: document.body})
    await flushPromises()
    return w
  }
  const chosen = (w: Awaited<ReturnType<typeof mountDialog>>): unknown[] => w.findAllComponents({name: 'PickerSelect'}).map((c) => c.props('modelValue'))

  it('shows a row per analytic in priority order and fills the values of the current set', async () => {
    const w = await mountDialog('7')
    expect(w.findAll('.analytic-pickers label').map((l) => l.text())).toEqual(['Project', 'Department'])
    expect(chosen(w)).toEqual(['20', '10'])
    w.unmount()
  })

  it('picks the set found or created for the chosen values', async () => {
    vi.mocked(analyticService.addAnalyticSet).mockResolvedValueOnce({set: {id: '9', signature: '1:11', items: []}, created: true, violations: []})
    const w = await mountDialog()
    expect(analyticService.listAnalyticSets).not.toHaveBeenCalled()
    expect(chosen(w)).toEqual(['', ''])
    await choose(w.find('[data-test=analytic-1]'), '11')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(analyticService.addAnalyticSet).toHaveBeenCalledWith({items: [{analytic_id: '1', value_id: '11'}]})
    expect(w.emitted('pick')).toEqual([['9']])
    w.unmount()
  })

  it('shows violations and does not pick', async () => {
    vi.mocked(analyticService.addAnalyticSet).mockResolvedValueOnce({set: undefined, created: false, violations: [{field: 'items', key: 'error.analytic_set_empty', params: {}, message: 'raw'}]})
    const w = await mountDialog()
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.find('.general-error').text()).toBe('Choose a value for at least one analytic group.')
    expect(w.emitted('pick')).toBeUndefined()
    w.unmount()
  })
})
