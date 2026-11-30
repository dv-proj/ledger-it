import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import type {Analytic, AnalyticSet, AnalyticValue} from '@/api/gen/analytic'
import {analyticService} from '@/api/rpc'
import {bumpRevision} from '@/catalog/revisions'
import {choose} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import AnalyticSetsDialog from './AnalyticSetsDialog.vue'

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
const sets: AnalyticSet[] = [
  {id: '7', signature: '1:10|2:20', items: [{analytic_id: '2', value: values[2]}, {analytic_id: '1', value: values[0]}]},
  {id: '8', signature: '1:11', items: [{analytic_id: '1', value: values[1]}]},
]

describe('AnalyticSetsDialog', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    setLanguage('en_US')
    vi.mocked(analyticService.listAnalytics).mockResolvedValue({analytics})
    vi.mocked(analyticService.listAnalyticValues).mockResolvedValue({values})
    vi.mocked(analyticService.listAnalyticSets).mockResolvedValue({sets})
  })

  const mountDialog = async (pickMode = false) => {
    const w = mount(AnalyticSetsDialog, {props: {pickMode}, attachTo: document.body})
    await flushPromises()
    return w
  }

  it('shows one column per analytic in priority order with the full code and name', async () => {
    const w = await mountDialog()
    expect(analyticService.listAnalyticValues).toHaveBeenCalledWith({analytic_id: '0'})
    expect(analyticService.listAnalyticSets).toHaveBeenCalledWith({conditions: []})
    expect(w.findAll('thead th').map((h) => h.text())).toEqual(['ID', 'Project', 'Department'])
    expect(w.findAll('tbody tr').map((r) => r.findAll('td').map((c) => c.text()))).toEqual([['7', 'PRJ:P V20', 'DEP:A V10'], ['8', '', 'DEP:B V11']])
    w.unmount()
  })

  it('applies the filter with the non-empty conditions in priority order; clear resets it', async () => {
    const w = await mountDialog()
    const pickers = w.find('.filter').findAll('button.picker-field')
    expect(pickers).toHaveLength(2)
    await choose(w.find('[data-test=analytic-1]'), '11')
    await choose(w.find('[data-test=analytic-2]'), '20')
    await w.find('[data-test=apply]').trigger('click')
    await flushPromises()
    expect(analyticService.listAnalyticSets).toHaveBeenLastCalledWith({conditions: [{analytic_id: '2', value_id: '20'}, {analytic_id: '1', value_id: '11'}]})
    await w.find('[data-test=clear]').trigger('click')
    await flushPromises()
    expect(analyticService.listAnalyticSets).toHaveBeenLastCalledWith({conditions: []})
    w.unmount()
  })

  it('adds a combination, shows whether it was created or found and refreshes the grid', async () => {
    vi.mocked(analyticService.addAnalyticSet).mockResolvedValueOnce({set: sets[1], created: false, violations: []})
    const w = await mountDialog()
    await w.find('[data-test=add]').trigger('click')
    const dialog = w.findComponent({name: 'AnalyticSetAddDialog'})
    expect(dialog.find('.dialog-title-text').text()).toBe('Add combination')
    await choose(dialog.find('[data-test=analytic-1]'), '11')
    await dialog.find('form').trigger('submit')
    await flushPromises()
    expect(analyticService.addAnalyticSet).toHaveBeenCalledWith({items: [{analytic_id: '1', value_id: '11'}]})
    expect(dialog.find('[data-test=result]').text()).toBe('Combination 8 already exists.')
    expect(analyticService.listAnalyticSets).toHaveBeenCalledTimes(2)
    expect(w.findAll('tbody tr')[1]!.classes()).toContain('selected')

    vi.mocked(analyticService.addAnalyticSet).mockResolvedValueOnce({set: undefined, created: false, violations: [{field: 'items', key: 'error.analytic_set_empty', params: {}, message: 'raw'}]})
    await choose(dialog.find('[data-test=analytic-1]'), '')
    await dialog.find('form').trigger('submit')
    await flushPromises()
    expect(dialog.find('.general-error').text()).toBe('Choose a value for at least one analytic group.')

    vi.mocked(analyticService.addAnalyticSet).mockResolvedValueOnce({set: {id: '9', signature: '1:10', items: []}, created: true, violations: []})
    await dialog.find('form').trigger('submit')
    await flushPromises()
    expect(dialog.find('[data-test=result]').text()).toBe('Combination 9 created.')
    w.unmount()
  })

  it('pick mode: Select button, double click and Enter pick the set; Cancel closes without a choice', async () => {
    const normal = await mountDialog()
    expect(normal.find('[data-test=pick]').exists()).toBe(false)
    await normal.findAll('tbody tr')[1]!.trigger('dblclick')
    expect(normal.emitted('pick')).toBeUndefined()
    normal.unmount()

    const w = await mountDialog(true)
    expect(w.find('[data-test=pick]').text()).toBe('Select')
    expect(w.findAll('footer button').at(-1)!.text()).toBe('Cancel')
    await w.findAll('tbody tr')[1]!.trigger('dblclick')
    expect(w.emitted('pick')).toEqual([['8']])
    await w.findAll('tbody tr')[0]!.trigger('click')
    await w.find('.table-wrap').trigger('keydown', {key: 'Enter'})
    expect(w.emitted('pick')).toEqual([['8'], ['7']])
    await w.find('[data-test=pick]').trigger('click')
    expect(w.emitted('pick')).toEqual([['8'], ['7'], ['7']])
    await w.findAll('footer button').at(-1)!.trigger('click')
    expect(w.emitted('close')).toHaveLength(1)
    w.unmount()
  })

  it('reloads the sets when a set is added elsewhere', async () => {
    const w = await mountDialog()
    expect(analyticService.listAnalyticSets).toHaveBeenCalledTimes(1)
    bumpRevision('analyticSets')
    await flushPromises()
    expect(analyticService.listAnalyticSets).toHaveBeenCalledTimes(2)
    w.unmount()
  })
})
