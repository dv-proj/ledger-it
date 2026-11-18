import {flushPromises, mount} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import type {Counterparty} from '@/api/gen/counterparty'
import {counterpartyService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import CounterpartyEditDialog from './CounterpartyEditDialog.vue'
import {choose, openPicker, pickerLabel, pickerValues, pressBrowse} from '@/components/pickerTest'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  counterpartyService: {createCounterparty: vi.fn(), updateCounterparty: vi.fn()},
}))

const cp = (id: string, parent: string, level: number, over: Partial<Counterparty> = {}): Counterparty => ({
  id, level, has_children: false, parent_id: parent, code: id, full_code: id, name: `Name ${id}`, has_operations: false, ...over,
})
// 1 -> 2 -> 3; 4
const items = [cp('1', '0', 0, {has_children: true}), cp('2', '1', 1, {has_children: true, full_code: '1:2'}), cp('3', '2', 2, {full_code: '1:2:3'}), cp('4', '0', 0)]

type Props = {counterparty?: Counterparty; parentId?: string}
const mountDialog = (props: Props = {}) => mount(CounterpartyEditDialog, {props: {items, ...props}, attachTo: document.body})
const fields = (w: ReturnType<typeof mountDialog>) => {
  const i = w.findAll('input')
  return {parent: w.find('button.picker-field'), code: i[0]!, name: i[1]!, fullCode: i[2]!}
}

describe('CounterpartyEditDialog', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    setLanguage('en_US')
    vi.mocked(counterpartyService.createCounterparty).mockResolvedValue({counterparty: cp('9', '0', 0), violations: []})
    vi.mocked(counterpartyService.updateCounterparty).mockResolvedValue({counterparty: cp('2', '1', 1), violations: []})
  })

  it('creates a top-level counterparty and emits the saved id; the full code is read-only', async () => {
    const w = mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('New counterparty')
    const f = fields(w)
    expect(pickerLabel(f.parent)).toBe('— top level —')
    expect(f.fullCode.attributes('readonly')).toBeDefined()
    await f.code.setValue('C1')
    await f.name.setValue(' Customer ')
    expect((f.fullCode.element as HTMLInputElement).value).toBe('C1')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(counterpartyService.createCounterparty).toHaveBeenCalledWith({parent_id: '0', code: 'C1', name: 'Customer'})
    expect(w.emitted('saved')![0]).toEqual(['9'])
    w.unmount()
  })

  it('creates under the given parent and previews the full code with the DB separator', async () => {
    const w = mountDialog({parentId: '2'})
    const f = fields(w)
    expect(pickerLabel(f.parent)).toBe('1:2')
    await f.code.setValue('x~y')
    expect((f.code.element as HTMLInputElement).value).toBe('xy')
    expect((f.fullCode.element as HTMLInputElement).value).toBe('1:2:xy')
    await f.name.setValue('n')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(counterpartyService.createCounterparty).toHaveBeenCalledWith({parent_id: '2', code: 'xy', name: 'n'})
    w.unmount()
  })

  it('edits a counterparty and offers every counterparty except itself and its subtree as a parent', async () => {
    const w = mountDialog({counterparty: items[1]})
    expect(w.find('.dialog-title-text').text()).toBe('Edit counterparty')
    const f = fields(w)
    expect(pickerLabel(f.parent)).toBe('1')
    expect((f.code.element as HTMLInputElement).value).toBe('2')
    expect((f.fullCode.element as HTMLInputElement).value).toBe('1:2')
    await openPicker(f.parent)
    expect(pickerValues()).toEqual(['— top level —', '1', '4'])
    await choose(f.parent, '4')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(counterpartyService.updateCounterparty).toHaveBeenCalledWith({id: '2', counterparty: {parent_id: '4', code: '2', name: 'Name 2'}})
    expect(w.emitted('saved')![0]).toEqual(['2'])
    w.unmount()
  })

  describe('"..." button', () => {
    const dialogs = useDialogs()
    afterEach(() => dialogs.pickers.value.slice().forEach((p) => dialogs.finishPick(p.key, null)))

    it('opens the counterparty window in pick mode, reloads the list and selects the picked parent', async () => {
      const reloadItems = vi.fn().mockResolvedValue(undefined)
      const w = mountDialog()
      await w.setProps({reloadItems})
      await pressBrowse(fields(w).parent)
      expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['counterparties'])
      dialogs.finishPick(dialogs.pickers.value[0]!.key, '4')
      await flushPromises()
      expect(reloadItems).toHaveBeenCalledTimes(1)
      expect(pickerLabel(fields(w).parent)).toBe('4')
      await fields(w).code.setValue('C')
      await fields(w).name.setValue('n')
      await w.find('form').trigger('submit')
      await flushPromises()
      expect(vi.mocked(counterpartyService.createCounterparty).mock.calls[0]![0].parent_id).toBe('4')
      w.unmount()
    })

    it('keeps the parent when the window is closed without a choice', async () => {
      const w = mountDialog({parentId: '2'})
      await pressBrowse(fields(w).parent)
      dialogs.finishPick(dialogs.pickers.value[0]!.key, null)
      await flushPromises()
      expect(pickerLabel(fields(w).parent)).toBe('1:2')
      w.unmount()
    })
  })

  it('shows violations at the fields, keeps the dialog open and clears a field error on edit', async () => {
    vi.mocked(counterpartyService.createCounterparty).mockResolvedValue({
      counterparty: undefined,
      violations: [
        {field: 'code', key: 'error.counterparty_code_duplicate', params: {full_code: 'C1'}, message: 'raw'},
        {field: 'name', key: 'error.counterparty_name_required', params: {}, message: 'raw'},
        {field: '', key: 'error.unknown_thing', params: {}, message: 'general text'},
      ],
    })
    const w = mountDialog()
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.findAll('.error').map((e) => e.text())).toEqual(['A counterparty with the code C1 already exists.', 'The counterparty name is required.'])
    expect(w.find('.general-error').text()).toBe('general text')
    expect(w.emitted('saved')).toBeUndefined()
    await fields(w).name.setValue('x')
    expect(w.findAll('.error')).toHaveLength(1)
    w.unmount()
  })

  it('reports a transport error through the common message dialog', async () => {
    vi.mocked(counterpartyService.createCounterparty).mockRejectedValue(new Error('boom'))
    const w = mountDialog()
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(useDialogs().message.value?.text).toBe('boom')
    w.unmount()
  })
})
