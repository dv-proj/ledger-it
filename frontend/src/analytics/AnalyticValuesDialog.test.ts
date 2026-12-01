import {flushPromises, mount} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import type {Analytic, AnalyticValue} from '@/api/gen/analytic'
import {analyticService} from '@/api/rpc'
import {choose, openPicker, pickerLabel, pickerValues, pressBrowse} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import AnalyticValuesDialog from './AnalyticValuesDialog.vue'
import {useAnalyticValueCollapse} from './analyticValueList'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  analyticService: {listAnalytics: vi.fn(), listAnalyticValues: vi.fn(), createAnalyticValue: vi.fn(), updateAnalyticValue: vi.fn(), deleteAnalyticValue: vi.fn()},
}))

const an = (id: string, code: string): Analytic => ({id, code, name: `Name ${code}`, sort_order: id, check_hierarchy: false})
const val = (id: string, analytic: string, parent: string, level: number, fullCode: string, over: Partial<AnalyticValue> = {}): AnalyticValue => ({
  id, analytic_id: analytic, level, has_children: false, parent_id: parent, code: fullCode.split('~').pop()!, full_code: fullCode, name: `V${id}`, ...over,
})
const analytics = [an('1', 'DEP'), an('2', 'PRJ')]
// Аналитика 1: 10 -> 11, 12; аналитика 2: 20
const values: Record<string, AnalyticValue[]> = {
  '1': [val('10', '1', '0', 0, 'DEP~A', {has_children: true}), val('11', '1', '10', 1, 'DEP~A~X'), val('12', '1', '0', 0, 'DEP~B')],
  '2': [val('20', '2', '0', 0, 'PRJ~P')],
}

describe('AnalyticValuesDialog', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    useDialogs().answerConfirm(false)
    useAnalyticValueCollapse().reset()
    setLanguage('en_US')
    vi.mocked(analyticService.listAnalytics).mockResolvedValue({analytics})
    vi.mocked(analyticService.listAnalyticValues).mockImplementation(async ({analytic_id}) => ({values: values[analytic_id] ?? []}))
  })

  const mountDialog = async (props: Record<string, unknown> = {}) => {
    const w = mount(AnalyticValuesDialog, {props, attachTo: document.body})
    await flushPromises()
    return w
  }
  const root = (w: Awaited<ReturnType<typeof mountDialog>>) => w.find('.analytic-values')
  const codes = (w: Awaited<ReturnType<typeof mountDialog>>) => w.findAll('tbody tr').map((r) => r.findAll('td')[0]!.text())

  it('shows the tree of the first analytic and switches the analytic with the selector', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('Analytic values')
    expect(pickerLabel(w.find('[data-test=analytic]'))).toBe('DEP')
    expect(codes(w)).toEqual(['▾A', 'X', 'B'])
    expect(analyticService.listAnalyticValues).toHaveBeenCalledTimes(1)
    await w.find('.table-wrap').trigger('keydown', {key: 'ArrowLeft'})
    expect(codes(w)).toEqual(['▸A', 'B'])
    await choose(w.find('[data-test=analytic]'), '2')
    await flushPromises()
    expect(analyticService.listAnalyticValues).toHaveBeenLastCalledWith({analytic_id: '2'})
    expect(codes(w)).toEqual(['P'])
    w.unmount()
  })

  it('pick mode: shows the given analytic, the selector is locked and Enter picks', async () => {
    const w = await mountDialog({pickMode: true, analyticId: '2'})
    expect(w.find('[data-test=analytic]').attributes('disabled')).toBeDefined()
    expect(codes(w)).toEqual(['P'])
    await w.find('[data-test=filter]').trigger('keydown', {key: 'Enter'})
    expect(w.emitted('pick')).toEqual([['20']])
    w.unmount()
  })

  it('creates a value under the parent of the selected one; the parent picker offers only values of the analytic', async () => {
    vi.mocked(analyticService.createAnalyticValue).mockResolvedValue({value: val('13', '1', '10', 1, 'DEP~A~Y'), violations: []})
    const w = await mountDialog()
    await w.findAll('tbody tr')[1]!.trigger('click')
    await root(w).trigger('keydown', {key: 'F2'})
    const editor = w.findComponent({name: 'AnalyticValueEditDialog'})
    expect(editor.find('.dialog-title-text').text()).toBe('New analytic value')
    const parent = editor.find('[data-test=parent]')
    expect(pickerLabel(parent)).toBe('DEP:A:X')
    await openPicker(parent)
    expect(pickerValues()).toEqual(['', '10', '11', '12'])
    const inputs = editor.findAll('form > * input:not([readonly])')
    await inputs[0]!.setValue('Y~')
    expect((inputs[0]!.element as HTMLInputElement).value).toBe('Y')
    await inputs[1]!.setValue('Why')
    expect((editor.find('[data-test=full-code]').element as HTMLInputElement).value).toBe('DEP:A:X:Y')
    await editor.find('form').trigger('submit')
    await flushPromises()
    expect(analyticService.createAnalyticValue).toHaveBeenCalledWith({analytic_id: '1', parent_id: '11', code: 'Y', name: 'Why'})
    w.unmount()
  })

  it('edits a value: its own subtree is not offered as a parent, top level sends 0', async () => {
    vi.mocked(analyticService.updateAnalyticValue).mockResolvedValue({value: values['1']![0], violations: []})
    const w = await mountDialog()
    await root(w).trigger('keydown', {key: 'F7'})
    const editor = w.findComponent({name: 'AnalyticValueEditDialog'})
    await openPicker(editor.find('[data-test=parent]'))
    expect(pickerValues()).toEqual(['', '12'])
    await editor.find('form').trigger('submit')
    await flushPromises()
    expect(analyticService.updateAnalyticValue).toHaveBeenCalledWith({id: '10', value: {analytic_id: '1', parent_id: '0', code: 'A', name: 'V10'}})
    w.unmount()
  })

  describe('"..." on the parent', () => {
    const dialogs = useDialogs()
    afterEach(() => dialogs.pickers.value.slice().forEach((p) => dialogs.finishPick(p.key, null)))

    it('opens the values window of the same analytic in pick mode', async () => {
      const w = await mountDialog()
      await root(w).trigger('keydown', {key: 'F2'})
      const editor = w.findComponent({name: 'AnalyticValueEditDialog'})
      await pressBrowse(editor.find('[data-test=parent]'))
      expect(dialogs.pickers.value.map((p) => [p.kind, p.context])).toEqual([['analyticValues', '1']])
      dialogs.finishPick(dialogs.pickers.value[0]!.key, '12')
      await flushPromises()
      expect(pickerLabel(editor.find('[data-test=parent]'))).toBe('DEP:B')
      w.unmount()
    })
  })

  it('deletes with confirmation and shows violations', async () => {
    vi.mocked(analyticService.deleteAnalyticValue).mockResolvedValue({violations: [{field: 'id', key: 'error.analytic_value_has_children', params: {}, message: 'raw'}]})
    const w = await mountDialog()
    await root(w).trigger('keydown', {key: 'F8'})
    await flushPromises()
    expect(useDialogs().confirm.value?.text).toContain('DEP:A V10')
    useDialogs().answerConfirm(true)
    await flushPromises()
    expect(analyticService.deleteAnalyticValue).toHaveBeenCalledWith({id: '10'})
    expect(useDialogs().message.value).toEqual({title: 'Cannot delete the value', text: 'The value has child values.'})
    w.unmount()
  })
})
