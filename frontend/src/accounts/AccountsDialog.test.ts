import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService} from '@/api/rpc'
import {setLanguage} from '@/i18n'
import AccountsDialog from './AccountsDialog.vue'
import {useCollapse} from './collapse'
import {acc} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({accountService: {listAccounts: vi.fn()}}))

const data = [
  acc('1', '0', 0, {has_children: true, code: 'A', name: 'Assets'}),
  acc('2', '1', 1, {code: 'B', name: 'Cash'}),
  acc('3', '0', 0, {code: 'C', name: 'Bank'}),
]

const mounted: VueWrapper[] = []
// Редактор счета подменяется заглушкой: проверяется только, что окно выбора его открывает с нужными параметрами
const EditorStub = {name: 'AccountEditDialog', props: ['account', 'accounts', 'parentId', 'currencyId', 'kindId'], emits: ['close', 'saved'], template: '<div class="editor-stub"/>'}
const mountDialog = async () => {
  const w = mount(AccountsDialog, {attachTo: document.body, global: {stubs: {AccountEditDialog: EditorStub}}})
  mounted.push(w)
  await flushPromises()
  return w
}
const rows = (w: VueWrapper) => w.findAll('tbody tr')

describe('AccountsDialog (pick mode)', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(() => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useCollapse().reset()
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: data})
  })

  it('lists the account tree and picks the selected account with Enter, double click and the button', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('Accounts')
    expect(rows(w).map((r) => r.findAll('td').map((c) => c.text()).slice(0, 2).join('|').replace(/^[▸▾]\s*/, ''))).toEqual(['A|Assets', 'B|Cash', 'C|Bank'])
    expect(w.find('[data-test=pick]').attributes('disabled')).toBeDefined()
    await rows(w)[1]!.trigger('click')
    await w.find('.table-wrap').trigger('keydown', {key: 'Enter'})
    expect(w.emitted('pick')![0]).toEqual(['2'])
    await rows(w)[2]!.trigger('dblclick')
    expect(w.emitted('pick')![1]).toEqual(['3'])
    await w.find('[data-test=pick]').trigger('click')
    expect(w.emitted('pick')![2]).toEqual(['3'])
  })

  it('focuses the filter on open, shows matches with their parents and picks with Enter from the filter', async () => {
    const w = await mountDialog()
    await flushPromises()
    const filter = w.find('[data-test=filter]')
    expect(document.activeElement).toBe(filter.element)
    await filter.setValue('cash')
    expect(rows(w).map((r) => r.findAll('td')[1]!.text())).toEqual(['Assets', 'Cash'])
    expect(rows(w)[1]!.classes()).toContain('selected')
    await filter.trigger('keydown', {key: 'Enter'})
    expect(w.emitted('pick')![0]).toEqual(['2'])
    await filter.setValue('')
    expect(rows(w)).toHaveLength(3)
  })

  it('moves the selection from the filter with the arrow keys', async () => {
    const w = await mountDialog()
    const filter = w.find('[data-test=filter]')
    await filter.setValue('a')
    expect(rows(w).map((r) => r.findAll('td')[1]!.text())).toEqual(['Assets', 'Cash', 'Bank'])
    await filter.trigger('keydown', {key: 'ArrowDown'})
    expect(rows(w)[1]!.classes()).toContain('selected')
  })

  it('moves the selection with the arrow keys, collapses a branch and closes without a choice', async () => {
    const w = await mountDialog()
    await w.find('.table-wrap').trigger('keydown', {key: 'ArrowDown'})
    expect(rows(w)[0]!.classes()).toContain('selected')
    await w.find('.table-wrap').trigger('keydown', {key: 'ArrowLeft'})
    expect(rows(w)).toHaveLength(2)
    await w.find('footer .btn:last-child').trigger('click')
    expect(w.emitted('close')).toHaveLength(1)
    expect(w.emitted('pick')).toBeUndefined()
  })

  it('creates (F2, button) and edits (F7) accounts and selects the saved account for picking', async () => {
    const w = await mountDialog()
    await rows(w)[1]!.trigger('click')
    await w.find('.table-wrap').trigger('keydown', {key: 'F7'})
    expect(w.findComponent(EditorStub).props('account')).toMatchObject({id: '2'})
    w.findComponent(EditorStub).vm.$emit('close')
    await flushPromises()
    expect(w.findComponent(EditorStub).exists()).toBe(false)
    await w.find('.table-wrap').trigger('keydown', {key: 'F2'})
    const editor = w.findComponent(EditorStub)
    expect(editor.props('account')).toBeUndefined()
    expect(editor.props('parentId')).toBe('1')
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: [...data, acc('4', '0', 0, {code: 'D', name: 'Card'})]})
    editor.vm.$emit('saved', '4')
    await flushPromises()
    expect(w.findComponent(EditorStub).exists()).toBe(false)
    await w.find('[data-test=pick]').trigger('click')
    expect(w.emitted('pick')![0]).toEqual(['4'])
    await w.find('[data-test=new]').trigger('click')
    expect(w.findComponent(EditorStub).exists()).toBe(true)
  })
  it('handles F2 from the filter field and toggles with Space in the table', async () => {
    const w = await mountDialog()
    await w.find('[data-test=filter]').trigger('keydown', {key: 'F2'})
    expect(w.findComponent(EditorStub).exists()).toBe(true)
    w.findComponent(EditorStub).vm.$emit('close')
    await flushPromises()
    await w.find('[data-test=filter]').trigger('keydown', {key: 'F2', ctrlKey: true})
    expect(w.findComponent(EditorStub).exists()).toBe(false)
    await rows(w)[0]!.trigger('click')
    await w.find('.table-wrap').trigger('keydown', {key: ' '})
    expect(rows(w)).toHaveLength(2)
    expect(w.emitted('pick')).toBeUndefined()
  })
})
