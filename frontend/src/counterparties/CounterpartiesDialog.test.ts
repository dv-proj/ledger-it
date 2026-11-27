import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import type {Counterparty} from '@/api/gen/counterparty'
import {accountService, counterpartyService} from '@/api/rpc'
import {saveColumnWidths} from '@/api/shell'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import CounterpartiesDialog from './CounterpartiesDialog.vue'
import {useCounterpartyCollapse} from './collapse'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  accountService: {listAccounts: vi.fn()},
  counterpartyService: {listCounterparties: vi.fn(), createCounterparty: vi.fn(), updateCounterparty: vi.fn(), deleteCounterparty: vi.fn()},
}))

const cp = (id: string, parent: string, level: number, over: Partial<Counterparty> = {}): Counterparty => ({
  id, level, has_children: false, parent_id: parent, code: id, full_code: id, name: `Name ${id}`, has_operations: false, income_account: undefined, income_account_effective: undefined, writeoff_account: undefined, writeoff_account_effective: undefined, ...over,
})
// 1 -> (2, 3), 4
const tree = [cp('1', '0', 0, {has_children: true}), cp('2', '1', 1, {full_code: '1:2'}), cp('3', '1', 1, {full_code: '1:3'}), cp('4', '0', 0)]

describe('CounterpartiesDialog', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: []})
    useDialogs().closeMessage()
    useDialogs().answerConfirm(false)
    useCounterpartyCollapse().reset()
    setLanguage('en_US')
    vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties: tree})
  })

  const mountDialog = async () => {
    const w = mount(CounterpartiesDialog, {attachTo: document.body})
    await flushPromises()
    return w
  }
  const root = (w: Awaited<ReturnType<typeof mountDialog>>) => w.find('.counterparties')
  const answer = async (ok: boolean) => {
    await flushPromises()
    useDialogs().answerConfirm(ok)
    await flushPromises()
  }

  it('renders the tree with indentation, the toggle and the name column', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('Counterparties')
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Code', 'Name'])
    const rows = w.findAll('tbody tr')
    expect(rows.map((r) => r.findAll('td').map((c) => c.text()))).toEqual([['▾1', 'Name 1'], ['2', 'Name 2'], ['3', 'Name 3'], ['4', 'Name 4']])
    expect((rows[1]!.find('.code').element as HTMLElement).style.paddingLeft).toBe('16px')
    expect((rows[0]!.find('.code').element as HTMLElement).style.paddingLeft).toBe('0px')
    expect(rows[0]!.classes()).toContain('selected')
    expect(document.activeElement).toBe(w.find('.table-wrap').element)
    w.unmount()
  })

  it('shows the empty-list text and the hotkeys in the buttons', async () => {
    vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties: []})
    const w = await mountDialog()
    expect(w.find('tr.empty').text()).toBe('No counterparties.')
    expect(w.findAll('footer button').map((b) => b.text())).toEqual(['New', 'Edit', 'Delete', 'Refresh', 'Close'])
    expect(w.findAll('footer button')[1]!.attributes('disabled')).toBeDefined()
    w.unmount()
  })

  it('collapses and expands by keyboard and by the toggle, and keeps the state across F5', async () => {
    const w = await mountDialog()
    const table = w.find('.table-wrap')
    await table.trigger('keydown', {key: 'ArrowLeft'})
    expect(w.findAll('tbody tr')).toHaveLength(2)
    await root(w).trigger('keydown', {key: 'F5'})
    await flushPromises()
    expect(counterpartyService.listCounterparties).toHaveBeenCalledTimes(2)
    expect(w.findAll('tbody tr')).toHaveLength(2)
    await table.trigger('keydown', {key: 'ArrowRight'})
    expect(w.findAll('tbody tr')).toHaveLength(4)
    await w.find('.toggle').trigger('click')
    expect(w.findAll('tbody tr')).toHaveLength(2)
    w.unmount()
  })

  it('F2 opens a new counterparty under the parent of the selected one, F7 and Enter edit the selected one', async () => {
    const w = await mountDialog()
    await w.findAll('tbody tr')[1]!.trigger('click')
    await root(w).trigger('keydown', {key: 'F2'})
    expect(document.body.textContent).toContain('New counterparty')
    expect((document.body.querySelector('.counterparty-form .picker-label') as HTMLElement).textContent).toBe('1')
    w.unmount()

    const w2 = await mountDialog()
    await root(w2).trigger('keydown', {key: 'F7'})
    expect(document.body.textContent).toContain('Edit counterparty')
    w2.unmount()

    const w3 = await mountDialog()
    await w3.find('.table-wrap').trigger('keydown', {key: 'Enter'})
    expect(document.body.textContent).toContain('Edit counterparty')
    w3.unmount()
  })

  it('reloads and selects the saved counterparty, expanding its collapsed parents', async () => {
    vi.mocked(counterpartyService.createCounterparty).mockResolvedValue({counterparty: cp('5', '1', 1, {full_code: '1:5'}), violations: []})
    const w = await mountDialog()
    await w.find('.table-wrap').trigger('keydown', {key: 'ArrowLeft'})
    await root(w).trigger('keydown', {key: 'F2'})
    vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties: [...tree.slice(0, 3), cp('5', '1', 1, {full_code: '1:5'}), tree[3]!]})
    const editor = w.findComponent({name: 'CounterpartyEditDialog'})
    await editor.findAll('input')[1]!.setValue('5')
    await editor.findAll('input')[2]!.setValue('Five')
    await editor.find('form').trigger('submit')
    await flushPromises()
    expect(w.findAll('tbody tr')).toHaveLength(5)
    expect(w.findAll('tbody tr')[3]!.classes()).toContain('selected')
    expect(document.body.textContent).not.toContain('New counterparty')
    expect(document.activeElement).toBe(w.find('.table-wrap').element)
    w.unmount()
  })

  describe('deleting', () => {
    it('asks for confirmation, deletes, reloads and selects the neighbour', async () => {
      vi.mocked(counterpartyService.deleteCounterparty).mockResolvedValue({violations: []})
      const w = await mountDialog()
      await w.findAll('tbody tr')[3]!.trigger('click')
      await root(w).trigger('keydown', {key: 'F8'})
      await flushPromises()
      expect(useDialogs().confirm.value?.text).toContain('4 Name 4')
      expect(counterpartyService.deleteCounterparty).not.toHaveBeenCalled()
      vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties: tree.slice(0, 3)})
      await answer(true)
      expect(counterpartyService.deleteCounterparty).toHaveBeenCalledWith({id: '4'})
      expect(w.findAll('tbody tr')).toHaveLength(3)
      expect(w.findAll('tbody tr')[2]!.classes()).toContain('selected')
      w.unmount()
    })

    it('does nothing when cancelled', async () => {
      const w = await mountDialog()
      await w.findAll('footer button')[2]!.trigger('click')
      await answer(false)
      expect(counterpartyService.deleteCounterparty).not.toHaveBeenCalled()
      w.unmount()
    })

    it('shows violations from the API in a message dialog', async () => {
      vi.mocked(counterpartyService.deleteCounterparty).mockResolvedValue({
        violations: [{field: 'id', key: 'error.counterparty_has_operations', params: {}, message: 'raw'}],
      })
      const w = await mountDialog()
      await root(w).trigger('keydown', {key: 'F8'})
      await answer(true)
      expect(useDialogs().message.value).toEqual({title: 'Cannot delete the counterparty', text: 'The counterparty is used in entry lines or inventory journals.'})
      w.unmount()
    })

    it('deletes on F8 while typing in an input', async () => {
      const w = await mountDialog()
      const input = document.createElement('input')
      root(w).element.appendChild(input)
      await root(w).find('input').trigger('keydown', {key: 'F8'})
      await flushPromises()
      expect(useDialogs().confirm.value).not.toBeNull()
      w.unmount()
    })
  })

  it('renders resizer handles and a drag saves the column widths', async () => {
    const w = await mountDialog()
    const cols = w.findAll('colgroup col')
    expect(cols).toHaveLength(2)
    expect(w.findAll('th .col-resizer')).toHaveLength(2)
    const before = parseInt((cols[0]!.element as HTMLElement).style.width)
    await w.findAll('th .col-resizer')[0]!.trigger('pointerdown', {clientX: 100, button: 0})
    window.dispatchEvent(Object.assign(new Event('pointermove'), {clientX: 140}))
    window.dispatchEvent(new Event('pointerup'))
    await flushPromises()
    expect(parseInt((w.findAll('colgroup col')[0]!.element as HTMLElement).style.width)).toBe(before + 40)
    expect(saveColumnWidths).toHaveBeenCalledTimes(1)
    w.unmount()
  })

  it('pick mode: focuses the filter, keeps parents of matches and picks with Enter from the filter', async () => {
    const w = mount(CounterpartiesDialog, {props: {pickMode: true}, attachTo: document.body})
    await flushPromises()
    const filter = w.find('[data-test=filter]')
    expect(document.activeElement).toBe(filter.element)
    await filter.setValue('name 3')
    expect(w.findAll('tbody tr').map((r) => r.findAll('td')[1]!.text())).toEqual(['Name 1', 'Name 3'])
    expect(w.findAll('tbody tr')[1]!.classes()).toContain('selected')
    await filter.trigger('keydown', {key: 'Enter'})
    expect(w.emitted('pick')).toEqual([['3']])
    await filter.setValue('')
    expect(w.findAll('tbody tr')).toHaveLength(4)
    w.unmount()
  })
})
