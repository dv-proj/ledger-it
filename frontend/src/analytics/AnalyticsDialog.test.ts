import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import type {Analytic} from '@/api/gen/analytic'
import {analyticService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import AnalyticsDialog from './AnalyticsDialog.vue'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  analyticService: {listAnalytics: vi.fn(), createAnalytic: vi.fn(), updateAnalytic: vi.fn(), deleteAnalytic: vi.fn(), moveAnalytic: vi.fn()},
}))

const an = (id: string, sort: string): Analytic => ({id, code: `A${id}`, name: `Name ${id}`, sort_order: sort, check_hierarchy: false})
const list = [an('1', '1'), an('2', '2'), {...an('3', '3'), check_hierarchy: true}]

describe('AnalyticsDialog', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    useDialogs().answerConfirm(false)
    setLanguage('en_US')
    vi.mocked(analyticService.listAnalytics).mockResolvedValue({analytics: list})
  })

  const mountDialog = async () => {
    const w = mount(AnalyticsDialog, {attachTo: document.body})
    await flushPromises()
    return w
  }
  const root = (w: Awaited<ReturnType<typeof mountDialog>>) => w.find('.analytics')

  it('lists analytics in server order with the buttons', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('Analytic groups')
    expect(w.findAll('tbody tr').map((r) => r.findAll('td').map((c) => c.text()))).toEqual([['A1', 'Name 1', ''], ['A2', 'Name 2', ''], ['A3', 'Name 3', '✓']])
    expect(w.findAll('thead th').map((c) => c.text())).toContain('Check hierarchy')
    expect(w.findAll('footer button').map((b) => b.text())).toEqual(['New', 'Edit', 'Delete', 'Up', 'Down', 'Refresh', 'Close'])
    // Первая аналитика выбрана: выше ее не поднять
    expect(w.find('[data-test=move-up]').attributes('disabled')).toBeDefined()
    expect(w.find('[data-test=move-down]').attributes('disabled')).toBeUndefined()
    w.unmount()
  })

  it('creates an analytic with F2 and shows violations at the fields', async () => {
    vi.mocked(analyticService.createAnalytic).mockResolvedValueOnce({
      analytic: undefined,
      violations: [{field: 'code', key: 'error.analytic_code_duplicate', params: {code: 'DEP'}, message: 'raw'}],
    })
    const w = await mountDialog()
    await root(w).trigger('keydown', {key: 'F2'})
    const editor = w.findComponent({name: 'AnalyticEditDialog'})
    expect(editor.find('.dialog-title-text').text()).toBe('New analytic group')
    await editor.findAll('input')[0]!.setValue(' DEP ')
    await editor.findAll('input')[1]!.setValue('Departments')
    await editor.find('form').trigger('submit')
    await flushPromises()
    expect(analyticService.createAnalytic).toHaveBeenCalledWith({code: 'DEP', name: 'Departments', check_hierarchy: false})
    expect(editor.find('.error').text()).toBe('An analytic group with the code DEP already exists.')
    vi.mocked(analyticService.createAnalytic).mockResolvedValueOnce({analytic: an('4', '4'), violations: []})
    vi.mocked(analyticService.listAnalytics).mockResolvedValue({analytics: [...list, an('4', '4')]})
    await editor.find('form').trigger('submit')
    await flushPromises()
    expect(w.findComponent({name: 'AnalyticEditDialog'}).exists()).toBe(false)
    expect(w.findAll('tbody tr')[3]!.classes()).toContain('selected')
    w.unmount()
  })

  it('F7 edits the selected analytic', async () => {
    vi.mocked(analyticService.updateAnalytic).mockResolvedValue({analytic: list[1], violations: []})
    const w = await mountDialog()
    await w.findAll('tbody tr')[1]!.trigger('click')
    await root(w).trigger('keydown', {key: 'F7'})
    const editor = w.findComponent({name: 'AnalyticEditDialog'})
    expect(editor.find('.dialog-title-text').text()).toBe('Edit analytic group')
    expect((editor.find('[data-test=check-hierarchy]').element as HTMLInputElement).checked).toBe(false)
    await editor.findAll('input')[1]!.setValue('New name')
    await editor.find('[data-test=check-hierarchy]').setValue(true)
    await editor.find('form').trigger('submit')
    await flushPromises()
    expect(analyticService.updateAnalytic).toHaveBeenCalledWith({id: '2',
      analytic: {code: 'A2', name: 'New name', check_hierarchy: true}})
    w.unmount()
  })

  it('moves the selected analytic down with the button and up with Ctrl+ArrowUp, keeping it selected', async () => {
    vi.mocked(analyticService.moveAnalytic).mockResolvedValue({analytics: []})
    const w = await mountDialog()
    vi.mocked(analyticService.listAnalytics).mockResolvedValue({analytics: [list[1]!, list[0]!, list[2]!]})
    await w.find('[data-test=move-down]').trigger('click')
    await flushPromises()
    expect(analyticService.moveAnalytic).toHaveBeenCalledWith({id: '1', up: false})
    expect(w.findAll('tbody tr')[1]!.classes()).toContain('selected')
    await root(w).trigger('keydown', {key: 'ArrowUp', ctrlKey: true})
    await flushPromises()
    expect(analyticService.moveAnalytic).toHaveBeenLastCalledWith({id: '1', up: true})
    w.unmount()
  })

  it('F8 warns that values and combinations are deleted too, then deletes', async () => {
    vi.mocked(analyticService.deleteAnalytic).mockResolvedValue({violations: []})
    const w = await mountDialog()
    await root(w).trigger('keydown', {key: 'F8'})
    await flushPromises()
    expect(useDialogs().confirm.value?.text).toContain('A1 Name 1')
    expect(useDialogs().confirm.value?.text).toContain('combinations')
    useDialogs().answerConfirm(true)
    await flushPromises()
    expect(analyticService.deleteAnalytic).toHaveBeenCalledWith({id: '1'})
    w.unmount()
  })
})
