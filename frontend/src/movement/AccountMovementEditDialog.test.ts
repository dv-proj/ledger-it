import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {accountMovementService, accountService, analyticService, databaseService} from '@/api/rpc'
import {choose} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import AccountMovementEditDialog from './AccountMovementEditDialog.vue'
import {analyticSets, movement, movementAccounts, movementLine, settings, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  analyticService: {listAnalyticSets: vi.fn().mockResolvedValue({sets: []})},
  accountMovementService: {createAccountMovement: vi.fn(), updateAccountMovement: vi.fn(), postAccountMovement: vi.fn(), unpostAccountMovement: vi.fn()},
}))

const mounted: VueWrapper[] = []
const mountDialog = async (props: Record<string, unknown> = {}) => {
  const w = mount(AccountMovementEditDialog, {props, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}

describe('AccountMovementEditDialog', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: movementAccounts})
    vi.mocked(analyticService.listAnalyticSets).mockResolvedValue({sets: analyticSets})
    await useShell().refreshSettings()
  })

  it('shows the header currency, the totals and a currency warning at the line account field', async () => {
    const w = await mountDialog({doc: movement('1')})
    expect((w.find('[data-test=currency]').element as HTMLInputElement).value).toBe('USD US Dollar')
    expect(w.find('[data-test=total-income]').text()).toBe('10,50')
    expect(w.find('[data-test=total-expense]').text()).toBe('3,00')
    expect(w.find('[data-test=total-saldo]').text()).toBe('7,50')
    expect(w.find('[data-test=line-account-error]').exists()).toBe(false)
    await choose(w.findAll('[data-test=line-account]')[0]!, '2')
    const line = w.findAll('[data-test=line]')[0]!
    // счет другой валюты, выбранный в окне справочника "...", помечается сразу
    await line.find('[data-test=line-account]').trigger('click')
    await flushPromises()
    document.body.querySelector<HTMLButtonElement>('.picker-browse')?.click()
    await flushPromises()
    const dialogs = useDialogs()
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['accounts'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '3')
    await flushPromises()
    expect(line.find('[data-test=line-account-error]').text()).toBe('The account currency UZS differs from the document currency USD')
  })

  it('shows a posted document read-only with the unpost button', async () => {
    const w = await mountDialog({doc: movement('1', {posted: true, ledger_batch_id: '9'})})
    expect(w.find('[data-test=view-notice]').exists()).toBe(true)
    expect(w.findAll('[data-test=line-note]').map((c) => c.text())).toEqual(['line1', 'line2'])
    expect(w.findAll('[data-test=expense]').map((c) => c.text())).toEqual(['', '3,00'])
    expect(w.find('[data-test=unpost]').exists()).toBe(true)
    expect(w.find('[data-test=save-and-post]').exists()).toBe(false)
  })
  it('saves and posts on Ctrl+Shift+Enter, F9 does not post; captions have no hotkeys, tooltips do', async () => {
    const doc = movement('1')
    vi.mocked(accountMovementService.updateAccountMovement).mockResolvedValue({account_movement: doc, violations: []})
    vi.mocked(accountMovementService.postAccountMovement).mockResolvedValue({account_movement: movement('1', {posted: true, ledger_batch_id: '9'}), violations: []})
    const w = await mountDialog({doc})
    const post = w.find('[data-test=save-and-post]')
    expect(post.text()).toBe('Save and post')
    expect(post.attributes('title')).toBe('Save and post the document (Ctrl+Shift+Enter)')
    await w.find('.movement-form').trigger('keydown', {key: 'F9'})
    await flushPromises()
    expect(accountMovementService.updateAccountMovement).not.toHaveBeenCalled()
    expect(accountMovementService.postAccountMovement).not.toHaveBeenCalled()
    await w.find('.movement-form').trigger('keydown', {key: 'Enter', ctrlKey: true, shiftKey: true})
    await flushPromises()
    expect(accountMovementService.updateAccountMovement).toHaveBeenCalledTimes(1)
    expect(accountMovementService.postAccountMovement).toHaveBeenCalledWith({id: '1'})
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('shows all post violations in a window with the line and column; OK focuses the field of that line', async () => {
    const doc = movement('1', {lines: [movementLine('1'), movementLine('2'), movementLine('3')]})
    vi.mocked(accountMovementService.updateAccountMovement).mockResolvedValue({account_movement: doc, violations: []})
    vi.mocked(accountMovementService.postAccountMovement).mockResolvedValue({
      account_movement: undefined,
      violations: [{...violation('id', 'test.unknown', {account_movement_field: 'lines[2].account_id'}), message: 'Account is closed'}, {...violation('lines', 'test.unknown'), message: 'Unbalanced'}],
    })
    const w = await mountDialog({doc})
    await w.find('[data-test=save-and-post]').trigger('click')
    await flushPromises()
    const list = document.body.querySelector('[data-test=violations-list]')
    expect(document.body.textContent).toContain('The document was not posted')
    expect(Array.from(list!.querySelectorAll('li')).map((li) => li.textContent)).toEqual(['Line 3, Corresponding account: Account is closed', 'Unbalanced'])
    document.body.querySelector<HTMLButtonElement>('[data-test=violations-ok]')!.click()
    await flushPromises()
    expect(document.body.querySelector('[data-test=violations-list]')).toBeNull()
    const cell = w.findAll('[data-test=line]')[2]!.find('[data-test=line-account]').element
    expect(cell.contains(document.activeElement)).toBe(true)
    expect(w.emitted('close')).toBeUndefined()
  })

  it('does not open the window after a successful save', async () => {
    const doc = movement('1')
    vi.mocked(accountMovementService.updateAccountMovement).mockResolvedValue({account_movement: doc, violations: []})
    const w = await mountDialog({doc})
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(document.body.querySelector('[data-test=violations-list]')).toBeNull()
  })
})
