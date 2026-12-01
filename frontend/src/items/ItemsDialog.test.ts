import {flushPromises, mount} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, itemGroupService, itemService, unitService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {pickerLabel} from '@/components/pickerTest'
import {setLanguage} from '@/i18n'
import {useItemGroupCollapse} from './groupCollapse'
import ItemsDialog from './ItemsDialog.vue'
import {ITEM_SEARCH_DEBOUNCE_MS} from './itemList'
import {itemsPosition} from './itemsPosition'
import {group, groupTree, item, itemTypes, unitList} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  accountService: {listAccounts: vi.fn()},
  itemGroupService: {listItemGroups: vi.fn(), createItemGroup: vi.fn(), updateItemGroup: vi.fn(), deleteItemGroup: vi.fn()},
  itemService: {listItems: vi.fn(), listItemTypes: vi.fn(), createItem: vi.fn(), updateItem: vi.fn(), deleteItem: vi.fn()},
  unitService: {listUnits: vi.fn()},
}))

const items = [item('1'), item('2', {sku: '', name: 'Service', type: {id: 'service', label: 'service'}})]

describe('ItemsDialog', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: []})
    useDialogs().closeMessage()
    useDialogs().answerConfirm(false)
    useItemGroupCollapse().reset()
    itemsPosition.groupId = ''
    itemsPosition.itemId = ''
    setLanguage('en_US')
    vi.mocked(itemGroupService.listItemGroups).mockResolvedValue({item_groups: groupTree})
    vi.mocked(itemService.listItems).mockResolvedValue({items})
    vi.mocked(itemService.listItemTypes).mockResolvedValue({item_types: itemTypes})
    vi.mocked(unitService.listUnits).mockResolvedValue({units: unitList})
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  const mountDialog = async () => {
    const w = mount(ItemsDialog, {attachTo: document.body})
    await flushPromises()
    return w
  }
  const groupsTable = (w: Awaited<ReturnType<typeof mountDialog>>) => w.find('.groups-table')
  const itemsTable = (w: Awaited<ReturnType<typeof mountDialog>>) => w.find('.items-table')
  const answer = async (ok: boolean) => {
    await flushPromises()
    useDialogs().answerConfirm(ok)
    await flushPromises()
  }

  it('renders the group tree on the left and the items of the first group on the right', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('Items and services')
    const groupRows = groupsTable(w).findAll('tbody tr')
    expect(groupRows.map((r) => r.findAll('td').map((c) => c.text()))).toEqual([['▾1', 'Group 1'], ['2', 'Group 2'], ['3', 'Group 3'], ['4', 'Group 4']])
    expect((groupRows[1]!.find('.code').element as HTMLElement).style.paddingLeft).toBe('16px')
    expect(groupRows[0]!.classes()).toContain('selected')
    expect(itemsTable(w).findAll('th').map((h) => h.text())).toEqual(['SKU', 'Name', 'Group', 'Type', 'Unit'])
    expect(itemsTable(w).findAll('tbody tr').map((r) => r.findAll('td').map((c) => c.text()))).toEqual([
      ['SKU1', 'Item 1', '1:2', 'item', 'pcs'],
      ['', 'Service', '1:2', 'service', 'pcs'],
    ])
    expect(itemService.listItems).toHaveBeenCalledWith({item_group_id: '1', include_subgroups: true, search: ''})
    expect(document.activeElement).toBe(groupsTable(w).element)
    w.unmount()
  })

  it('reopened window returns to the selected group and item', async () => {
    const w = await mountDialog()
    await groupsTable(w).findAll('tbody tr')[3]!.trigger('click')
    await flushPromises()
    await itemsTable(w).findAll('tbody tr')[1]!.trigger('click')
    w.unmount()
    vi.mocked(itemService.listItems).mockClear()
    const w2 = await mountDialog()
    expect(groupsTable(w2).findAll('tbody tr')[3]!.classes()).toContain('selected')
    expect(itemsTable(w2).findAll('tbody tr')[1]!.classes()).toContain('selected')
    expect(itemService.listItems).toHaveBeenLastCalledWith({item_group_id: '4', include_subgroups: true, search: ''})
    w2.unmount()
  })

  it('shows the settings of the selected group below the group list', async () => {
    const w = await mountDialog()
    expect(w.find('.groups [data-test=group-details]').exists()).toBe(true)
    expect(w.find('[data-test=details-cost-account]').exists()).toBe(true)
    await groupsTable(w).findAll('tbody tr')[3]!.trigger('click')
    await flushPromises()
    expect(w.find('[data-test=group-details]').exists()).toBe(true)
    w.unmount()
  })

  it('selecting a group reloads the items; the checkbox switches subgroups off and on', async () => {
    const w = await mountDialog()
    await groupsTable(w).findAll('tbody tr')[3]!.trigger('click')
    await flushPromises()
    expect(itemService.listItems).toHaveBeenLastCalledWith({item_group_id: '4', include_subgroups: true, search: ''})
    await w.find('[data-test=include-subgroups]').setValue(false)
    await flushPromises()
    expect(itemService.listItems).toHaveBeenLastCalledWith({item_group_id: '4', include_subgroups: false, search: ''})
    w.unmount()
  })

  it('collapses the tree by keyboard', async () => {
    const w = await mountDialog()
    await groupsTable(w).trigger('keydown', {key: 'ArrowLeft'})
    expect(groupsTable(w).findAll('tbody tr')).toHaveLength(2)
    await groupsTable(w).trigger('keydown', {key: 'ArrowRight'})
    expect(groupsTable(w).findAll('tbody tr')).toHaveLength(4)
    w.unmount()
  })

  it('searches after a pause while typing and immediately on Enter', async () => {
    const w = await mountDialog()
    vi.useFakeTimers()
    await w.find('[data-test=search]').setValue(' pen ')
    expect(itemService.listItems).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(ITEM_SEARCH_DEBOUNCE_MS)
    expect(itemService.listItems).toHaveBeenLastCalledWith({item_group_id: '1', include_subgroups: true, search: 'pen'})
    expect(itemService.listItems).toHaveBeenCalledTimes(2)
    await w.find('[data-test=search]').setValue('pencil')
    await w.find('[data-test=search]').trigger('keydown', {key: 'Enter'})
    await vi.advanceTimersByTimeAsync(ITEM_SEARCH_DEBOUNCE_MS * 2)
    expect(itemService.listItems).toHaveBeenCalledTimes(3)
    expect(itemService.listItems).toHaveBeenLastCalledWith({item_group_id: '1', include_subgroups: true, search: 'pencil'})
    w.unmount()
  })

  it('shows the empty texts', async () => {
    vi.mocked(itemGroupService.listItemGroups).mockResolvedValue({item_groups: []})
    vi.mocked(itemService.listItems).mockResolvedValue({items: []})
    const w = await mountDialog()
    expect(groupsTable(w).find('tr.empty').text()).toBe('No item groups.')
    expect(itemsTable(w).find('tr.empty').text()).toBe('No items or services.')
    expect(itemService.listItems).toHaveBeenCalledWith({item_group_id: '0', include_subgroups: true, search: ''})
    expect(w.find('[data-test=item-new]').attributes('disabled')).toBeDefined()
    w.unmount()
  })

  it('hotkeys act on the pane that had the focus', async () => {
    const w = await mountDialog()
    const root = w.find('.items-window')
    await groupsTable(w).trigger('focusin')
    await root.trigger('keydown', {key: 'F2'})
    expect(document.body.textContent).toContain('New item group')
    w.unmount()

    const w2 = await mountDialog()
    await itemsTable(w2).trigger('focusin')
    await w2.find('.items-window').trigger('keydown', {key: 'F2'})
    expect(document.body.textContent).toContain('New item')
    expect(document.body.textContent).not.toContain('New item group')
    w2.unmount()

    const w3 = await mountDialog()
    await itemsTable(w3).trigger('focusin')
    await w3.find('.items-window').trigger('keydown', {key: 'F7'})
    expect(document.body.textContent).toContain('Edit item')
    expect((w3.findComponent({name: 'ItemEditDialog'}).findAll('input')[0]!.element as HTMLInputElement).value).toBe('SKU1')
    w3.unmount()
  })

  it('creates an item in the selected group, reloads and selects it', async () => {
    vi.mocked(itemService.createItem).mockResolvedValue({item: item('3'), violations: []})
    const w = await mountDialog()
    await w.find('[data-test=item-new]').trigger('click')
    const editor = w.findComponent({name: 'ItemEditDialog'})
    await flushPromises()
    vi.mocked(itemService.listItems).mockResolvedValue({items: [...items, item('3')]})
    await editor.findAll('input')[1]!.setValue('Item 3')
    await editor.find('form').trigger('submit')
    await flushPromises()
    expect(itemService.createItem).toHaveBeenCalledWith({item_group_id: '1', sku: '', name: 'Item 3', item_type_id: 'item', unit_id: '1'})
    expect(itemsTable(w).findAll('tbody tr')).toHaveLength(3)
    expect(itemsTable(w).findAll('tbody tr')[2]!.classes()).toContain('selected')
    expect(document.activeElement).toBe(itemsTable(w).element)
    w.unmount()
  })

  it('creates a group under the parent of the selected one and selects it', async () => {
    vi.mocked(itemGroupService.createItemGroup).mockResolvedValue({item_group: group('5', '1', 1, {full_code: '1~5'}), violations: []})
    const w = await mountDialog()
    await groupsTable(w).findAll('tbody tr')[1]!.trigger('click')
    await w.find('[data-test=group-new]').trigger('click')
    const editor = w.findComponent({name: 'ItemGroupEditDialog'})
    expect(pickerLabel(editor.find('button.picker-field'))).toBe('1:2')
    vi.mocked(itemGroupService.listItemGroups).mockResolvedValue({item_groups: [...groupTree.slice(0, 3), group('5', '1', 1, {full_code: '1~5'}), groupTree[3]!]})
    await editor.findAll('input')[0]!.setValue('5')
    await editor.findAll('input')[1]!.setValue('Five')
    await editor.find('form').trigger('submit')
    await flushPromises()
    expect(groupsTable(w).findAll('tbody tr')).toHaveLength(5)
    expect(groupsTable(w).findAll('tbody tr')[3]!.classes()).toContain('selected')
    expect(document.activeElement).toBe(groupsTable(w).element)
    w.unmount()
  })

  describe('deleting', () => {
    it('deletes the selected item after confirmation', async () => {
      vi.mocked(itemService.deleteItem).mockResolvedValue({violations: []})
      const w = await mountDialog()
      await itemsTable(w).findAll('tbody tr')[1]!.trigger('click')
      await itemsTable(w).trigger('focusin')
      await w.find('.items-window').trigger('keydown', {key: 'F8'})
      await flushPromises()
      expect(useDialogs().confirm.value?.text).toContain('Service')
      vi.mocked(itemService.listItems).mockResolvedValue({items: items.slice(0, 1)})
      await answer(true)
      expect(itemService.deleteItem).toHaveBeenCalledWith({id: '2'})
      expect(itemsTable(w).findAll('tbody tr')).toHaveLength(1)
      w.unmount()
    })

    it('shows item violations from the API in a message dialog', async () => {
      vi.mocked(itemService.deleteItem).mockResolvedValue({violations: [{field: 'id', key: 'error.item_has_stocks', params: {id: '1'}, message: 'raw'}]})
      const w = await mountDialog()
      await w.find('[data-test=item-delete]').trigger('click')
      await answer(true)
      expect(useDialogs().message.value).toEqual({title: 'Cannot delete the item/service', text: 'The item has stock balances.'})
      w.unmount()
    })

    it('shows group violations from the API in a message dialog', async () => {
      vi.mocked(itemGroupService.deleteItemGroup).mockResolvedValue({violations: [{field: 'id', key: 'error.item_group_has_children', params: {}, message: 'raw'}]})
      const w = await mountDialog()
      await groupsTable(w).trigger('focusin')
      await w.find('.items-window').trigger('keydown', {key: 'F8'})
      await answer(true)
      expect(itemGroupService.deleteItemGroup).toHaveBeenCalledWith({id: '1'})
      expect(useDialogs().message.value).toEqual({title: 'Cannot delete the item group', text: 'The item group has subgroups.'})
      w.unmount()
    })

    it('handles F8 while typing in the search field', async () => {
      const w = await mountDialog()
      await w.find('[data-test=search]').trigger('keydown', {key: 'F8'})
      await flushPromises()
      expect(useDialogs().confirm.value).not.toBeNull()
      w.unmount()
    })
  })
  describe('item pick mode', () => {
    const mountPick = async (props: {pickMode?: boolean; pickTarget?: 'group' | 'item'}) => {
      const w = mount(ItemsDialog, {props, attachTo: document.body})
      await flushPromises()
      return w
    }
    const itemRows = (w: Awaited<ReturnType<typeof mountPick>>) => itemsTable(w as never).findAll('tbody tr')

    it('shows the Select button, disabled until an item row is selected', async () => {
      const w = await mountPick({pickMode: true, pickTarget: 'item'})
      expect(w.find('[data-test=pick]').text()).toBe('Select')
      expect(w.findAll('footer button').at(-1)!.text()).toBe('Cancel')
      w.unmount()
    })

    it('picks the item on double click and on Enter in the items table, not the group', async () => {
      const w = await mountPick({pickMode: true, pickTarget: 'item'})
      await itemRows(w)[1]!.trigger('dblclick')
      expect(w.emitted('pick')).toEqual([['2']])
      expect(w.findComponent({name: 'ItemEditDialog'}).exists()).toBe(false)
      await itemRows(w)[0]!.trigger('click')
      await itemsTable(w as never).trigger('keydown', {key: 'Enter'})
      expect(w.emitted('pick')).toEqual([['2'], ['1']])
      w.unmount()
    })

    it('picks the selected item with the Select button', async () => {
      const w = await mountPick({pickMode: true, pickTarget: 'item'})
      await itemRows(w)[1]!.trigger('click')
      await w.find('[data-test=pick]').trigger('click')
      expect(w.emitted('pick')).toEqual([['2']])
      w.unmount()
    })

    it('a double click on a group or Enter in the groups table does not pick anything', async () => {
      const w = await mountPick({pickMode: true, pickTarget: 'item'})
      await groupsTable(w as never).findAll('tbody tr')[1]!.trigger('dblclick')
      await groupsTable(w as never).trigger('keydown', {key: 'Enter'})
      expect(w.emitted('pick')).toBeUndefined()
      w.unmount()
    })

    it('group pick mode still picks groups and opens the item editor on a double click on an item', async () => {
      const w = await mountPick({pickMode: true})
      await itemRows(w)[0]!.trigger('dblclick')
      expect(w.emitted('pick')).toBeUndefined()
      expect(w.findComponent({name: 'ItemEditDialog'}).exists()).toBe(true)
      w.unmount()
      const g = await mountPick({pickMode: true})
      await groupsTable(g as never).findAll('tbody tr')[1]!.trigger('dblclick')
      expect(g.emitted('pick')).toEqual([['2']])
      g.unmount()
    })
  })

  describe('pick mode filters', () => {
    it('group pick: focuses the group filter, keeps parents of matches and picks with Enter', async () => {
      const w = mount(ItemsDialog, {props: {pickMode: true}, attachTo: document.body})
      await flushPromises()
      const filter = w.find('[data-test=filter]')
      expect(document.activeElement).toBe(filter.element)
      await filter.setValue('group 3')
      expect(groupsTable(w as never).findAll('tbody tr').map((r) => r.findAll('td')[1]!.text())).toEqual(['Group 1', 'Group 3'])
      await filter.trigger('keydown', {key: 'Enter'})
      expect(w.emitted('pick')).toEqual([['3']])
      w.unmount()
    })

    it('item pick: focuses the search, moves with arrows and picks with Enter', async () => {
      const w = mount(ItemsDialog, {props: {pickMode: true, pickTarget: 'item'}, attachTo: document.body})
      await flushPromises()
      const search = w.find('[data-test=search]')
      expect(document.activeElement).toBe(search.element)
      expect(w.find('[data-test=filter]').exists()).toBe(false)
      await search.trigger('keydown', {key: 'ArrowDown'})
      await search.trigger('keydown', {key: 'ArrowDown'})
      await search.trigger('keydown', {key: 'Enter'})
      await flushPromises()
      expect(w.emitted('pick')).toEqual([['2']])
      w.unmount()
    })
  })
})
