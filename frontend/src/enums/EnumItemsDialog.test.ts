import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import type {EnumItem} from '@/api/gen/enum'
import {enumService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import EnumItemsDialog from './EnumItemsDialog.vue'
import {useEnums} from './store'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  enumService: {listEnumItems: vi.fn(), updateEnumItems: vi.fn()},
}))
vi.mock('./store', () => {
  const load = vi.fn()
  return {useEnums: () => ({load})}
})

const item = (id: string, label: string, sort_order: string): EnumItem => ({id, label, sort_order})
const data = [item('equal', 'Equal', '10'), item('annuity', 'Annuity', '20'), item('bullet', 'Bullet', '30')]

describe('EnumItemsDialog', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    useDialogs().answerConfirm(false)
    setLanguage('en_US')
    vi.mocked(enumService.listEnumItems).mockResolvedValue({items: data})
  })

  const mountDialog = async () => {
    const w = mount(EnumItemsDialog, {props: {code: 'contract_repayment_kind'}, attachTo: document.body})
    await flushPromises()
    return w
  }
  type W = Awaited<ReturnType<typeof mountDialog>>
  const cells = (w: W) => w.findAll('tbody tr').map((r) => {
    const inputs = r.findAll('input').map((i) => (i.element as HTMLInputElement).value)
    return [r.find('td').text(), ...inputs]
  })
  const labelInput = (w: W, row: number) => w.findAll('tbody tr')[row]!.find('[data-field=label]')
  const orderInput = (w: W, row: number) => w.findAll('tbody tr')[row]!.find('[data-field=sort_order]')

  it('loads the rows of the enum given by the code and shows its name in the title', async () => {
    const w = await mountDialog()
    expect(enumService.listEnumItems).toHaveBeenCalledWith({enum_code: 'contract_repayment_kind'})
    expect(w.find('.dialog-title-text').text()).toBe('Loan repayment kinds')
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Code', 'Name', 'Order'])
    expect(cells(w)).toEqual([['equal', 'Equal', '10'], ['annuity', 'Annuity', '20'], ['bullet', 'Bullet', '30']])
    expect(w.find('[data-test=save]').attributes('disabled')).toBeDefined()
    w.unmount()
  })

  it('sends only the changed rows and replaces the rows with the response', async () => {
    const saved = [item('equal', 'Equal', '10'), item('annuity', 'Annuity loan', '15'), item('bullet', 'Bullet', '30')]
    vi.mocked(enumService.updateEnumItems).mockResolvedValue({items: saved, violations: []})
    const w = await mountDialog()
    await labelInput(w, 1).setValue(' Annuity loan ')
    await orderInput(w, 1).setValue('1x5')
    expect((orderInput(w, 1).element as HTMLInputElement).value).toBe('15')
    expect(w.find('[data-test=close]').text()).toBe('Cancel')
    await w.find('[data-test=save]').trigger('click')
    await flushPromises()
    expect(enumService.updateEnumItems).toHaveBeenCalledWith({enum_code: 'contract_repayment_kind', items: [{id: 'annuity', label: 'Annuity loan', sort_order: '15'}]})
    expect(cells(w)[1]).toEqual(['annuity', 'Annuity loan', '15'])
    expect(useEnums().load).toHaveBeenCalled()
    expect(w.find('[data-test=save]').attributes('disabled')).toBeDefined()
    expect(w.find('[data-test=close]').text()).toBe('Close')
    w.unmount()
  })

  it('moves the current row with Ctrl+Down and Ctrl+Up, swapping the order values', async () => {
    vi.mocked(enumService.updateEnumItems).mockResolvedValue({items: data, violations: []})
    const w = await mountDialog()
    await w.findAll('tbody tr')[0]!.trigger('click')
    await w.find('.table-wrap').trigger('keydown', {key: 'ArrowDown', ctrlKey: true})
    expect(cells(w)).toEqual([['annuity', 'Annuity', '10'], ['equal', 'Equal', '20'], ['bullet', 'Bullet', '30']])
    expect(w.findAll('tbody tr')[1]!.classes()).toContain('selected')
    // Из поля ввода сочетание тоже работает
    await labelInput(w, 1).trigger('keydown', {key: 'ArrowDown', ctrlKey: true})
    expect(cells(w).map((c) => c[0])).toEqual(['annuity', 'bullet', 'equal'])
    await w.find('[data-test=up]').trigger('click')
    await w.find('[data-test=up]').trigger('click')
    expect(cells(w)).toEqual([['equal', 'Equal', '10'], ['annuity', 'Annuity', '20'], ['bullet', 'Bullet', '30']])
    expect(w.find('[data-test=up]').attributes('disabled')).toBeDefined()
    // Порядок вернулся к исходному: сохранять нечего
    expect(w.find('[data-test=save]').attributes('disabled')).toBeDefined()
    await w.find('.table-wrap').trigger('keydown', {key: 'ArrowDown', ctrlKey: true})
    await w.find('[data-test=save]').trigger('click')
    await flushPromises()
    expect(enumService.updateEnumItems).toHaveBeenCalledWith({
      enum_code: 'contract_repayment_kind',
      items: [{id: 'annuity', label: 'Annuity', sort_order: '10'}, {id: 'equal', label: 'Equal', sort_order: '20'}],
    })
    w.unmount()
  })

  it('arrows without Ctrl move the selection outside the fields', async () => {
    const w = await mountDialog()
    const wrap = w.find('.table-wrap')
    await wrap.trigger('keydown', {key: 'ArrowDown'})
    await wrap.trigger('keydown', {key: 'ArrowDown'})
    await wrap.trigger('keydown', {key: 'ArrowDown'})
    expect(w.findAll('tbody tr')[2]!.classes()).toContain('selected')
    expect(cells(w).map((c) => c[0])).toEqual(['equal', 'annuity', 'bullet'])
    w.unmount()
  })

  it('shows the violations at the rows sent at the reported indexes and clears them on edit', async () => {
    vi.mocked(enumService.updateEnumItems).mockResolvedValue({
      items: [],
      violations: [
        {field: 'items[1].label', key: 'error.enum_label_required', params: {}, message: 'raw'},
        {field: 'items[0].sort_order', key: 'error.enum_sort_order_duplicate', params: {sort_order: '30'}, message: 'raw'},
        {field: 'items', key: 'error.unknown_key', params: {}, message: 'Raw general'},
      ],
    })
    const w = await mountDialog()
    await orderInput(w, 0).setValue('30')
    await labelInput(w, 2).setValue('')
    await w.find('[data-test=save]').trigger('click')
    await flushPromises()
    const errors = (row: number) => w.findAll('tbody tr')[row]!.findAll('.cell-error').map((e) => e.text())
    expect(errors(0)).toEqual(['The order 30 is already used.'])
    expect(errors(1)).toEqual([])
    expect(errors(2)).toEqual(['The name is required.'])
    expect(w.findAll('.general-error').map((e) => e.text())).toEqual(['Raw general'])
    // Ничего не сохранено: правки остаются
    expect(cells(w)[0]).toEqual(['equal', 'Equal', '30'])
    expect(useEnums().load).not.toHaveBeenCalled()
    await labelInput(w, 2).setValue('Bullet')
    expect(errors(2)).toEqual([])
    expect(errors(0)).toEqual(['The order 30 is already used.'])
    w.unmount()
  })

  it('asks before closing with unsaved changes', async () => {
    const w = await mountDialog()
    await w.find('[data-test=close]').trigger('click')
    expect(w.emitted('close')).toHaveLength(1)
    await labelInput(w, 0).setValue('Changed')
    await w.find('[data-test=close]').trigger('click')
    await flushPromises()
    expect(useDialogs().confirm.value?.title).toBe('Unsaved changes')
    useDialogs().answerConfirm(false)
    await flushPromises()
    expect(w.emitted('close')).toHaveLength(1)
    await w.find('[data-test=close]').trigger('click')
    await flushPromises()
    useDialogs().answerConfirm(true)
    await flushPromises()
    expect(w.emitted('close')).toHaveLength(2)
    w.unmount()
  })

  it('shows an RPC error in the message dialog', async () => {
    vi.mocked(enumService.listEnumItems).mockRejectedValue(new Error('boom'))
    const w = await mountDialog()
    expect(useDialogs().message.value?.text).toBe('boom')
    w.unmount()
  })
})
