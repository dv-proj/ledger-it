import {flushPromises, mount} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {ExpenseOnPurchase, type ItemGroup} from '@/api/gen/itemgroup'
import type {Account} from '@/api/gen/account'
import {accountService, itemGroupService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {choose, openPicker, pickerLabel, pickerOptions, pickerValues, pressBrowse} from '@/components/pickerTest'
import {setLanguage} from '@/i18n'
import ItemGroupEditDialog from './ItemGroupEditDialog.vue'
import {group, groupTree} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  accountService: {listAccounts: vi.fn()},
  itemGroupService: {createItemGroup: vi.fn(), updateItemGroup: vi.fn()},
}))

const acc = (id: string, code: string, over: Partial<Account> = {}): Account => ({id, parent_id: '0', code, name: `Acc ${code}`, is_virtual: false, is_trading: false, ...over} as Account)
const accounts = [acc('10', '41'), acc('11', '42', {is_virtual: true}), acc('12', '43', {is_trading: true}), acc('13', '44')]

type Props = {group?: ItemGroup; parentId?: string; reloadGroups?: () => Promise<void>}
const mountDialog = (props: Props = {}) => mount(ItemGroupEditDialog, {props: {items: groupTree, ...props}, attachTo: document.body})
const fields = (w: ReturnType<typeof mountDialog>) => {
  const i = w.findAll('input')
  return {parent: w.find('button.picker-field'), code: i[0]!, name: i[1]!, fullCode: i[2]!}
}

describe('ItemGroupEditDialog', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    setLanguage('en_US')
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: accounts})
    vi.mocked(itemGroupService.createItemGroup).mockResolvedValue({item_group: group('9', '0', 0), violations: []})
    vi.mocked(itemGroupService.updateItemGroup).mockResolvedValue({item_group: group('2', '1', 1), violations: []})
  })

  it('creates a top-level group and emits the saved id; the full code is read-only', async () => {
    const w = mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('New item group')
    const f = fields(w)
    expect(pickerLabel(f.parent)).toBe('— top level —')
    expect(f.fullCode.attributes('readonly')).toBeDefined()
    await f.code.setValue('G1')
    await f.name.setValue(' Goods ')
    expect((f.fullCode.element as HTMLInputElement).value).toBe('G1')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(itemGroupService.createItemGroup).toHaveBeenCalledWith({parent_id: '0', code: 'G1', name: 'Goods', default_account_id: '0', expense_on_purchase: 0, expense_account_id: '0', income_account_id: '0', cost_account_id: '0'})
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
    expect(itemGroupService.createItemGroup).toHaveBeenCalledWith({parent_id: '2', code: 'xy', name: 'n', default_account_id: '0', expense_on_purchase: 0, expense_account_id: '0', income_account_id: '0', cost_account_id: '0'})
    w.unmount()
  })

  it('edits a group and offers every group except itself and its subtree as a parent', async () => {
    const w = mountDialog({group: groupTree[0]})
    expect(w.find('.dialog-title-text').text()).toBe('Edit item group')
    await openPicker(fields(w).parent)
    expect(pickerOptions()).toEqual(['— top level —', '4Group 4'])
    w.unmount()

    const w2 = mountDialog({group: groupTree[1]})
    const f = fields(w2)
    expect(pickerLabel(f.parent)).toBe('1')
    await openPicker(f.parent)
    expect(pickerOptions()).toEqual(['— top level —', '1Group 1', '1:3Group 3', '4Group 4'])
    expect(pickerValues()).toEqual(['0', '1', '3', '4'])
    await choose(f.parent, '4')
    await w2.find('form').trigger('submit')
    await flushPromises()
    expect(itemGroupService.updateItemGroup).toHaveBeenCalledWith({id: '2', item_group: {parent_id: '4', code: '2', name: 'Group 2', default_account_id: '0', expense_on_purchase: 0, expense_account_id: '0', income_account_id: '0', cost_account_id: '0'}})
    expect(w2.emitted('saved')![0]).toEqual(['2'])
    w2.unmount()
  })

  it('shows violations at the fields, keeps the dialog open and clears a field error on edit', async () => {
    vi.mocked(itemGroupService.createItemGroup).mockResolvedValue({
      item_group: undefined,
      violations: [
        {field: 'code', key: 'error.item_group_code_duplicate', params: {full_code: 'G1'}, message: 'raw'},
        {field: 'name', key: 'error.item_group_name_required', params: {}, message: 'raw'},
        {field: '', key: 'error.unknown_thing', params: {}, message: 'general text'},
      ],
    })
    const w = mountDialog()
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.findAll('.error').map((e) => e.text())).toEqual(['An item group with the code G1 already exists.', 'The item group name is required.'])
    expect(w.find('.general-error').text()).toBe('general text')
    expect(w.emitted('saved')).toBeUndefined()
    await fields(w).name.setValue('x')
    expect(w.findAll('.error')).toHaveLength(1)
    w.unmount()
  })

  it('offers only ordinary accounts, sends the chosen default account and prefills it on edit', async () => {
    const w = mountDialog()
    await flushPromises()
    const acct = w.find('[data-test=default-account]')
    expect(pickerLabel(acct)).toBe('— not set —')
    await openPicker(acct)
    expect(pickerValues()).toEqual(['', '10', '13'])
    await choose(acct, '13')
    await fields(w).code.setValue('G')
    await fields(w).name.setValue('n')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(vi.mocked(itemGroupService.createItemGroup).mock.calls[0]![0].default_account_id).toBe('13')
    w.unmount()

    const w2 = mountDialog({group: group('4', '0', 0, {default_account: {id: '10', full_code: '41', name: 'Acc 41'}})})
    await flushPromises()
    expect(pickerLabel(w2.find('[data-test=default-account]'))).toBe('41')
    await w2.find('form').trigger('submit')
    await flushPromises()
    expect(vi.mocked(itemGroupService.updateItemGroup).mock.calls[0]![0].item_group!.default_account_id).toBe('10')
    w2.unmount()
  })

  it('shows the inherited default account as a hint only while the own value is empty, and the field violation', async () => {
    const w = mountDialog({group: group('4', '0', 0, {default_account_effective: {id: '10', full_code: '4~1', name: 'x'}})})
    await flushPromises()
    const hints = () => w.findAll('.hint').map((h) => h.text())
    expect(hints()).toEqual(['inherited: 4:1', 'effective: No'])
    await choose(w.find('[data-test=default-account]'), '13')
    expect(hints()).toEqual(['effective: No'])
    vi.mocked(itemGroupService.updateItemGroup).mockResolvedValue({
      item_group: undefined,
      violations: [{field: 'default_account_id', key: 'error.item_group_default_account_invalid', params: {id: '13'}, message: 'raw'}],
    })
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.find('.error').text()).toBe('A virtual or trading account cannot be a default account.')
    w.unmount()
  })

  it('sends the three-state expense flag and the expense account, prefills them on edit and shows the inherited values', async () => {
    const w = mountDialog()
    await flushPromises()
    const flag = w.find('[data-test=expense-on-purchase]')
    expect((flag.element as HTMLSelectElement).value).toBe('inherit')
    expect(w.findAll('.hint')).toHaveLength(0)
    expect(pickerLabel(w.find('[data-test=expense-account]'))).toBe('— not set —')
    await flag.setValue('yes')
    await choose(w.find('[data-test=expense-account]'), '13')
    await fields(w).code.setValue('G')
    await fields(w).name.setValue('n')
    await w.find('form').trigger('submit')
    await flushPromises()
    const sent = vi.mocked(itemGroupService.createItemGroup).mock.calls[0]![0]
    expect(sent.expense_on_purchase).toBe(ExpenseOnPurchase.EXPENSE_ON_PURCHASE_YES)
    expect(sent.expense_account_id).toBe('13')
    w.unmount()

    const w2 = mountDialog({group: group('4', '0', 0, {
      expense_on_purchase: ExpenseOnPurchase.EXPENSE_ON_PURCHASE_NO, expense_on_purchase_effective: false, expense_account: {id: '10', full_code: '41', name: 'Acc 41'},
    })})
    await flushPromises()
    expect((w2.find('[data-test=expense-on-purchase]').element as HTMLSelectElement).value).toBe('no')
    expect(pickerLabel(w2.find('[data-test=expense-account]'))).toBe('41')
    expect(w2.findAll('.hint')).toHaveLength(0)
    await w2.find('form').trigger('submit')
    await flushPromises()
    expect(vi.mocked(itemGroupService.updateItemGroup).mock.calls[0]![0].item_group).toMatchObject({expense_on_purchase: ExpenseOnPurchase.EXPENSE_ON_PURCHASE_NO, expense_account_id: '10'})
    w2.unmount()

    const w3 = mountDialog({group: group('5', '0', 0, {expense_on_purchase_effective: true, expense_account_effective: {id: '10', full_code: '4~1', name: 'x'}})})
    await flushPromises()
    expect(w3.findAll('.hint').map((h) => h.text())).toEqual(['effective: Yes', 'inherited: 4:1'])
    await w3.find('[data-test=expense-on-purchase]').setValue('no')
    expect(w3.findAll('.hint').map((h) => h.text())).toEqual(['inherited: 4:1'])
    w3.unmount()
  })

  it('sends the income account, prefills it on edit and shows the inherited value', async () => {
    const w = mountDialog()
    await flushPromises()
    expect(pickerLabel(w.find('[data-test=income-account]'))).toBe('— not set —')
    await choose(w.find('[data-test=income-account]'), '13')
    await fields(w).code.setValue('G')
    await fields(w).name.setValue('n')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(vi.mocked(itemGroupService.createItemGroup).mock.calls[0]![0].income_account_id).toBe('13')
    w.unmount()

    const w2 = mountDialog({group: group('4', '0', 0, {income_account: {id: '10', full_code: '41', name: 'Acc 41'}})})
    await flushPromises()
    expect(pickerLabel(w2.find('[data-test=income-account]'))).toBe('41')
    await w2.find('form').trigger('submit')
    await flushPromises()
    expect(vi.mocked(itemGroupService.updateItemGroup).mock.calls[0]![0].item_group).toMatchObject({income_account_id: '10'})
    w2.unmount()

    const w3 = mountDialog({group: group('5', '0', 0, {income_account_effective: {id: '10', full_code: '4~1', name: 'x'}})})
    await flushPromises()
    expect(w3.findAll('.hint').map((h) => h.text())).toContain('inherited: 4:1')
    w3.unmount()
  })

  it('sends the cost of sales account, prefills it on edit and shows the inherited value', async () => {
    const w = mountDialog()
    await flushPromises()
    expect(pickerLabel(w.find('[data-test=cost-account]'))).toBe('— not set —')
    await choose(w.find('[data-test=cost-account]'), '13')
    await fields(w).code.setValue('G')
    await fields(w).name.setValue('n')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(vi.mocked(itemGroupService.createItemGroup).mock.calls[0]![0].cost_account_id).toBe('13')
    w.unmount()

    const w2 = mountDialog({group: group('4', '0', 0, {cost_account: {id: '10', full_code: '41', name: 'Acc 41'}})})
    await flushPromises()
    expect(pickerLabel(w2.find('[data-test=cost-account]'))).toBe('41')
    await w2.find('form').trigger('submit')
    await flushPromises()
    expect(vi.mocked(itemGroupService.updateItemGroup).mock.calls[0]![0].item_group).toMatchObject({cost_account_id: '10'})
    w2.unmount()

    const w3 = mountDialog({group: group('5', '0', 0, {cost_account_effective: {id: '10', full_code: '5~1', name: 'x'}})})
    await flushPromises()
    expect(w3.findAll('.hint').map((h) => h.text())).toContain('inherited: 5:1')
    w3.unmount()
  })

  it('shows the violation of the cost of sales account at its field', async () => {
    vi.mocked(itemGroupService.createItemGroup).mockResolvedValue({
      item_group: undefined,
      violations: [{field: 'cost_account_id', key: 'error.item_group_cost_account_invalid', params: {id: '12'}, message: 'raw'}],
    })
    const w = mountDialog()
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.findAll('.error').map((e) => e.text())).toEqual(['A virtual or trading account cannot be used as a cost of sales account.'])
    w.unmount()
  })

  it('explains every field with a tooltip', () => {
    const w = mountDialog()
    const tips = w.findAll('.field').map((f) => f.attributes('title'))
    expect(tips).toHaveLength(9)
    expect(tips.every((t) => !!t && !t.startsWith('item_groups.'))).toBe(true)
    expect(new Set(tips).size).toBe(9)
    w.unmount()
  })

  it('shows the violation of the income account at its field', async () => {
    vi.mocked(itemGroupService.createItemGroup).mockResolvedValue({
      item_group: undefined,
      violations: [{field: 'income_account_id', key: 'error.item_group_income_account_invalid', params: {id: '12'}, message: 'raw'}],
    })
    const w = mountDialog()
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.findAll('.error').map((e) => e.text())).toEqual(['A virtual or trading account cannot be used as an income account.'])
    w.unmount()
  })

  it('shows the violations of the expense fields at their fields', async () => {
    vi.mocked(itemGroupService.createItemGroup).mockResolvedValue({
      item_group: undefined,
      violations: [
        {field: 'expense_account_id', key: 'error.item_group_expense_account_invalid', params: {id: '12'}, message: 'raw'},
        {field: 'expense_on_purchase', key: 'error.item_group_expense_on_purchase_invalid', params: {}, message: 'raw'},
      ],
    })
    const w = mountDialog()
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.findAll('.error').map((e) => e.text())).toEqual(['Invalid value of the "expense on purchase" flag.', 'A virtual or trading account cannot be used as an expense account.'])
    expect(w.find('.general-error').exists()).toBe(false)
    w.unmount()
  })

  it('reports a transport error through the common message dialog', async () => {
    vi.mocked(itemGroupService.createItemGroup).mockRejectedValue(new Error('boom'))
    const w = mountDialog()
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(useDialogs().message.value?.text).toBe('boom')
    w.unmount()
  })

  describe('"..." button', () => {
    const dialogs = useDialogs()
    afterEach(() => dialogs.pickers.value.slice().forEach((p) => dialogs.finishPick(p.key, null)))

    it('opens the item group window in pick mode, reloads the list and selects the picked parent', async () => {
      const reloadGroups = vi.fn().mockResolvedValue(undefined)
      const w = mountDialog({reloadGroups})
      await pressBrowse(fields(w).parent)
      expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['itemGroups'])
      dialogs.finishPick(dialogs.pickers.value[0]!.key, '3')
      await flushPromises()
      expect(reloadGroups).toHaveBeenCalledTimes(1)
      expect(pickerLabel(fields(w).parent)).toBe('1:3')
      expect((fields(w).fullCode.element as HTMLInputElement).value).toBe('1:3:')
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
})
