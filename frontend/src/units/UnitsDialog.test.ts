import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import type {Unit} from '@/api/gen/unit'
import {unitService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import UnitsDialog from './UnitsDialog.vue'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  unitService: {listUnits: vi.fn(), createUnit: vi.fn(), updateUnit: vi.fn(), deleteUnit: vi.fn()},
}))

const unit = (id: string, over: Partial<Unit> = {}): Unit => ({id, code: `u${id}`, name: `Unit ${id}`, denom: 1, used: false, ...over})
const data = [unit('1'), unit('2', {denom: 1000, used: true})]

describe('UnitsDialog', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    useDialogs().answerConfirm(false)
    setLanguage('en_US')
    vi.mocked(unitService.listUnits).mockResolvedValue({units: data})
  })

  const mountDialog = async () => {
    const w = mount(UnitsDialog, {attachTo: document.body})
    await flushPromises()
    return w
  }
  const root = (w: Awaited<ReturnType<typeof mountDialog>>) => w.find('.units')
  const answer = async (ok: boolean) => {
    await flushPromises()
    useDialogs().answerConfirm(ok)
    await flushPromises()
  }

  it('renders code, name, precision and the used mark', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('Units')
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Code', 'Name', 'Precision', 'Used'])
    expect(w.findAll('tbody tr').map((r) => r.findAll('td').map((c) => c.text()))).toEqual([['u1', 'Unit 1', '1', ''], ['u2', 'Unit 2', '1000', '✓']])
    w.unmount()
  })

  it('shows the empty text', async () => {
    vi.mocked(unitService.listUnits).mockResolvedValue({units: []})
    const w = await mountDialog()
    expect(w.find('tr.empty').text()).toBe('No units.')
    w.unmount()
  })

  it('creates a unit with the default precision 1 and a numeric precision', async () => {
    vi.mocked(unitService.createUnit).mockResolvedValue({unit: unit('3'), violations: []})
    const w = await mountDialog()
    await root(w).trigger('keydown', {key: 'F2'})
    const editor = w.findComponent({name: 'UnitEditDialog'})
    const inputs = editor.findAll('input')
    expect((inputs[2]!.element as HTMLInputElement).value).toBe('1')
    expect(inputs.every((i) => i.attributes('disabled') === undefined)).toBe(true)
    await inputs[0]!.setValue('m')
    await inputs[1]!.setValue('Meter')
    await inputs[2]!.setValue('1x0y0')
    expect((inputs[2]!.element as HTMLInputElement).value).toBe('100')
    vi.mocked(unitService.listUnits).mockResolvedValue({units: [...data, unit('3')]})
    await editor.find('form').trigger('submit')
    await flushPromises()
    expect(unitService.createUnit).toHaveBeenCalledWith({code: 'm', name: 'Meter', denom: 100})
    expect(w.findAll('tbody tr')[2]!.classes()).toContain('selected')
    w.unmount()
  })

  it('sends an empty precision as 0 so that the backend reports it', async () => {
    vi.mocked(unitService.createUnit).mockResolvedValue({
      unit: undefined,
      violations: [{field: 'denom', key: 'error.unit_denom_invalid', params: {}, message: 'raw'}],
    })
    const w = await mountDialog()
    await root(w).trigger('keydown', {key: 'F2'})
    const editor = w.findComponent({name: 'UnitEditDialog'})
    await editor.findAll('input')[2]!.setValue('')
    await editor.find('form').trigger('submit')
    await flushPromises()
    expect(unitService.createUnit).toHaveBeenCalledWith({code: '', name: '', denom: 0})
    expect(editor.findAll('.error').map((e) => e.text())).toEqual(['The unit precision must be a positive integer.'])
    w.unmount()
  })

  it('locks the code and the precision of a used unit but keeps the name editable', async () => {
    vi.mocked(unitService.updateUnit).mockResolvedValue({unit: unit('2'), violations: []})
    const w = await mountDialog()
    await w.findAll('tbody tr')[1]!.trigger('click')
    await root(w).trigger('keydown', {key: 'F7'})
    const editor = w.findComponent({name: 'UnitEditDialog'})
    const inputs = editor.findAll('input')
    expect(inputs.map((i) => i.attributes('disabled') !== undefined)).toEqual([true, false, true])
    expect(editor.text()).toContain('The unit is used by items')
    await inputs[1]!.setValue('Renamed')
    await editor.find('form').trigger('submit')
    await flushPromises()
    expect(unitService.updateUnit).toHaveBeenCalledWith({id: '2', unit: {code: 'u2', name: 'Renamed', denom: 1000}})
    w.unmount()
  })

  it('shows the used violation at the fields', async () => {
    vi.mocked(unitService.updateUnit).mockResolvedValue({
      unit: undefined,
      violations: [
        {field: 'code', key: 'error.unit_used', params: {count: '3'}, message: 'raw'},
        {field: 'denom', key: 'error.unit_used', params: {count: '3'}, message: 'raw'},
      ],
    })
    const w = await mountDialog()
    await root(w).trigger('keydown', {key: 'F7'})
    const editor = w.findComponent({name: 'UnitEditDialog'})
    await editor.find('form').trigger('submit')
    await flushPromises()
    expect(editor.findAll('.error').map((e) => e.text())).toEqual(['The unit is used by 3 items.', 'The unit is used by 3 items.'])
    w.unmount()
  })

  it('shows delete violations in a message dialog', async () => {
    vi.mocked(unitService.deleteUnit).mockResolvedValue({violations: [{field: 'id', key: 'error.unit_used', params: {count: '2'}, message: 'raw'}]})
    const w = await mountDialog()
    await w.findAll('tbody tr')[1]!.trigger('click')
    await root(w).trigger('keydown', {key: 'F8'})
    await answer(true)
    expect(unitService.deleteUnit).toHaveBeenCalledWith({id: '2'})
    expect(useDialogs().message.value).toEqual({title: 'Cannot delete the unit', text: 'The unit is used by 2 items.'})
    w.unmount()
  })

  it('pick mode: focuses the filter, hides non-matching rows and picks with Enter from the filter', async () => {
    const w = mount(UnitsDialog, {props: {pickMode: true}, attachTo: document.body})
    await flushPromises()
    const filter = w.find('[data-test=filter]')
    expect(document.activeElement).toBe(filter.element)
    await filter.setValue('U2')
    expect(w.findAll('tbody tr').map((r) => r.findAll('td')[0]!.text())).toEqual(['u2'])
    expect(w.findAll('tbody tr')[0]!.classes()).toContain('selected')
    await filter.trigger('keydown', {key: 'Enter'})
    expect(w.emitted('pick')).toEqual([['2']])
    await filter.setValue('')
    await filter.trigger('keydown', {key: 'ArrowDown'})
    expect(w.findAll('tbody tr')).toHaveLength(2)
    w.unmount()
  })
})
