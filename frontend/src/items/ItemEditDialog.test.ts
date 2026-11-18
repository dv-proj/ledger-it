import {flushPromises, mount} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import type {Item} from '@/api/gen/ledger'
import {itemService, unitService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {choose, openPicker, pickerLabel, pickerOptions, pressBrowse} from '@/components/pickerTest'
import {setLanguage} from '@/i18n'
import ItemEditDialog from './ItemEditDialog.vue'
import {groupTree, item, itemTypes, unitList} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  itemService: {createItem: vi.fn(), updateItem: vi.fn(), listItemTypes: vi.fn()},
  unitService: {listUnits: vi.fn(), createUnit: vi.fn()},
}))

type Props = {item?: Item; groupId?: string; reloadGroups?: () => Promise<void>}
const mountDialog = async (props: Props = {}) => {
  const w = mount(ItemEditDialog, {props: {groups: groupTree, ...props}, attachTo: document.body})
  await flushPromises()
  return w
}
const fields = (w: Awaited<ReturnType<typeof mountDialog>>) => {
  const p = w.findAll('button.picker-field')
  const i = w.findAll('input')
  return {group: p[0]!, sku: i[0]!, name: i[1]!, type: w.find('select'), unit: p[1]!}
}

describe('ItemEditDialog', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    setLanguage('en_US')
    vi.mocked(itemService.listItemTypes).mockResolvedValue({item_types: itemTypes})
    vi.mocked(unitService.listUnits).mockResolvedValue({units: unitList})
    vi.mocked(itemService.createItem).mockResolvedValue({item: item('9'), violations: []})
    vi.mocked(itemService.updateItem).mockResolvedValue({item: item('5'), violations: []})
  })

  it('offers the groups as an indented tree, the types and the units from the API', async () => {
    const w = await mountDialog({groupId: '2'})
    expect(w.find('.dialog-title-text').text()).toBe('New item/service')
    const f = fields(w)
    expect(pickerLabel(f.group)).toBe('1:2')
    await openPicker(f.group)
    expect(pickerOptions()).toEqual(['1Group 1', '1:2Group 2', '1:3Group 3', '4Group 4'])
    expect([...document.body.querySelectorAll<HTMLElement>('.picker-popup [role=option]')].map((o) => o.style.paddingLeft)).toEqual(['', '22px', '22px', ''])
    await f.group.trigger('keydown', {key: 'Escape'})
    expect(f.type.findAll('option').map((o) => o.text())).toEqual(['item', 'service'])
    await openPicker(f.unit)
    expect(pickerOptions()).toEqual(['pcsPieces', 'kgKilograms'])
    await f.unit.trigger('keydown', {key: 'Escape'})
    w.unmount()
  })

  it('creates an item with default type and unit; an empty SKU is allowed', async () => {
    const w = await mountDialog({groupId: '3'})
    const f = fields(w)
    await f.name.setValue(' Pen ')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(itemService.createItem).toHaveBeenCalledWith({item_group_id: '3', sku: '', name: 'Pen', item_type_id: 'item', unit_id: '1'})
    expect(w.emitted('saved')![0]).toEqual(['9'])
    w.unmount()
  })

  it('edits an item with its current values', async () => {
    const w = await mountDialog({item: item('5', {type: {id: 'service', label: 'service'}, unit: {id: '2', code: 'kg', name: 'Kilograms', denom: 1000}})})
    expect(w.find('.dialog-title-text').text()).toBe('Edit item/service')
    const f = fields(w)
    expect((f.sku.element as HTMLInputElement).value).toBe('SKU5')
    expect((f.type.element as HTMLSelectElement).value).toBe('service')
    expect(pickerLabel(f.unit)).toBe('kg')
    await choose(f.unit, '1')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(itemService.updateItem).toHaveBeenCalledWith({id: '5', item: {item_group_id: '2', sku: 'SKU5', name: 'Item 5', item_type_id: 'service', unit_id: '1'}})
    w.unmount()
  })

  it('shows violations at the fields and clears a field error on edit', async () => {
    vi.mocked(itemService.updateItem).mockResolvedValue({
      item: undefined,
      violations: [
        {field: 'sku', key: 'error.item_sku_duplicate', params: {sku: 'SKU5'}, message: 'raw'},
        {field: 'item_type_id', key: 'error.item_has_stocks', params: {id: '5'}, message: 'raw'},
        {field: 'unit_id', key: 'error.item_unit_locked', params: {id: '5'}, message: 'raw'},
      ],
    })
    const w = await mountDialog({item: item('5')})
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.findAll('.error').map((e) => e.text())).toEqual([
      'An item with the SKU SKU5 already exists.',
      'The item has stock balances.',
      'The unit cannot be changed: the item has stock balances or is used in entry lines.',
    ])
    expect(w.emitted('saved')).toBeUndefined()
    await fields(w).sku.setValue('X')
    expect(w.findAll('.error')).toHaveLength(2)
    w.unmount()
  })

  it('reports a failed reference load through the common message dialog', async () => {
    vi.mocked(unitService.listUnits).mockRejectedValue(new Error('boom'))
    const w = await mountDialog()
    expect(useDialogs().message.value?.text).toBe('boom')
    w.unmount()
  })

  describe('"..." buttons open the catalog windows in pick mode', () => {
    const dialogs = useDialogs()
    afterEach(() => dialogs.pickers.value.slice().forEach((p) => dialogs.finishPick(p.key, null)))

    it('picks a unit in the unit window, reloads the list and selects the unit', async () => {
      const w = await mountDialog()
      await pressBrowse(fields(w).unit)
      expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['units'])
      const created = {id: '3', code: 'm', name: 'Meters', denom: 1, used: false}
      vi.mocked(unitService.listUnits).mockResolvedValue({units: [...unitList, created]})
      dialogs.finishPick(dialogs.pickers.value[0]!.key, '3')
      await flushPromises()
      expect(pickerLabel(fields(w).unit)).toBe('m')
      expect(document.activeElement).toBe(fields(w).unit.element)
      w.unmount()
    })

    it('keeps the selected unit when the window is closed without a choice', async () => {
      const w = await mountDialog()
      await pressBrowse(fields(w).unit)
      dialogs.finishPick(dialogs.pickers.value[0]!.key, null)
      await flushPromises()
      expect(pickerLabel(fields(w).unit)).toBe('pcs')
      expect(w.emitted('close')).toBeUndefined()
      w.unmount()
    })

    it('picks a group in the group window and asks the host to reload the groups', async () => {
      const reloadGroups = vi.fn().mockResolvedValue(undefined)
      const w = await mountDialog({reloadGroups})
      await pressBrowse(fields(w).group)
      expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['itemGroups'])
      dialogs.finishPick(dialogs.pickers.value[0]!.key, '4')
      await flushPromises()
      expect(reloadGroups).toHaveBeenCalledTimes(1)
      expect(pickerLabel(fields(w).group)).toBe('4')
      await fields(w).name.setValue('x')
      await w.find('form').trigger('submit')
      await flushPromises()
      expect(vi.mocked(itemService.createItem).mock.calls[0]![0].item_group_id).toBe('4')
      w.unmount()
    })
  })
})
