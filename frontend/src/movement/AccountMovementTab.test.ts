import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {PostedFilter} from '@/api/gen/batch'
import * as shellApi from '@/api/shell'
import {accountMovementService, accountService, analyticService, databaseService} from '@/api/rpc'
import {batchFocusRequest} from '@/batches/focusRequest'
import {choose} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {useTabs} from '@/tabs/store'
import AccountMovementTab from './AccountMovementTab.vue'
import {MOVEMENT_FILTER_DEBOUNCE_MS, resetMovementFilter} from './movementList'
import {postMovementNewRequest} from './newRequest'
import {analyticSets, movement, movementAccounts, settings, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  batchService: {listBatches: vi.fn()},
  analyticService: {listAnalyticSets: vi.fn().mockResolvedValue({sets: []})},
  accountMovementService: {
    listAccountMovements: vi.fn(), createAccountMovement: vi.fn(), updateAccountMovement: vi.fn(),
    deleteAccountMovement: vi.fn(), postAccountMovement: vi.fn(), unpostAccountMovement: vi.fn(),
  },
}))

const mounted: VueWrapper[] = []
const mountTab = async () => {
  const w = mount(AccountMovementTab, {attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const press = async (key: string, init: KeyboardEventInit = {}) => {
  window.dispatchEvent(new KeyboardEvent('keydown', {key, bubbles: true, ...init}))
  await flushPromises()
}
const wait = (ms: number) => new Promise((r) => setTimeout(r, ms))
const rowsOf = (w: VueWrapper) => w.findAll('tbody tr.doc-row')
const btn = (w: VueWrapper, name: string) => w.find(`[data-test=${name}]`)
const disabled = (w: VueWrapper) => ['new', 'edit', 'delete', 'duplicate', 'post', 'unpost', 'entries'].map((n) => btn(w, n).attributes('disabled') !== undefined)
const title = (w: VueWrapper) => w.find('.dialog-title-text').text()
const closeDialog = async (w: VueWrapper) => {
  await w.find('footer .btn:last-child').trigger('click')
  await flushPromises()
}
const afterFilter = async () => {
  await wait(MOVEMENT_FILTER_DEBOUNCE_MS + 60)
  await flushPromises()
}

const plain = movement('1')
const posted = movement('2', {posted: true, ledger_batch_id: '9'})

describe('AccountMovementTab', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    resetMovementFilter()
    const dialogs = useDialogs()
    dialogs.closeMessage()
    dialogs.answerConfirm(false)
    useTabs().clear()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: movementAccounts})
    vi.mocked(analyticService.listAnalyticSets).mockResolvedValue({sets: analyticSets})
    vi.mocked(accountMovementService.listAccountMovements).mockResolvedValue({account_movements: [plain, posted]})
    await useShell().refreshSettings()
    vi.mocked(shellApi.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(shellApi.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as shellApi.ShellStateDto)
    await useShell().openDatabase()
    await flushPromises()
  })

  it('renders the columns with the note last and requests the default year range', async () => {
    const w = await mountTab()
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Number', 'Date and time', 'Account', 'Currency', 'Expense', 'Income', 'Net', 'Posting', 'Note'])
    const rows = rowsOf(w)
    expect(rows).toHaveLength(2)
    expect(rows[0]!.findAll('td').map((c) => c.text()).slice(2)).toEqual(['20 Bank', 'USD', '3,00 $', '10,50 $', '7,50 $', 'Not posted', 'note1'])
    expect(rows[1]!.findAll('td')[7]!.text()).toBe('Posted')
    const req = vi.mocked(accountMovementService.listAccountMovements).mock.calls[0]![0]
    expect(req.date_from).toMatch(/^\d{14}$/)
    expect(req).toMatchObject({account_id: '0', posted: PostedFilter.POSTED_FILTER_UNSPECIFIED, number: ''})
  })

  it('requests the date, account, posted and number filters from the backend with a debounce', async () => {
    const w = await mountTab()
    vi.mocked(accountMovementService.listAccountMovements).mockClear()
    await w.findAll('.filter input')[1]!.setValue('')
    await w.find('[data-test=posted-filter]').setValue(PostedFilter.POSTED_FILTER_NO)
    await choose(w.find('[data-test=account-filter]'), '4')
    await w.find('[data-test=number-filter]').setValue('12')
    expect(accountMovementService.listAccountMovements).not.toHaveBeenCalled()
    await afterFilter()
    expect(accountMovementService.listAccountMovements).toHaveBeenCalledTimes(1)
    expect(vi.mocked(accountMovementService.listAccountMovements).mock.calls[0]![0]).toMatchObject({date_from: '0', account_id: '4', posted: PostedFilter.POSTED_FILTER_NO, number: '12'})
  })

  it('enables the commands by the state of the selected row', async () => {
    const w = await mountTab()
    expect(disabled(w)).toEqual([false, true, true, true, true, true, true])
    await rowsOf(w)[0]!.trigger('click')
    expect(disabled(w)).toEqual([false, false, false, false, false, true, true])
    await rowsOf(w)[1]!.trigger('click')
    expect(disabled(w)).toEqual([false, false, true, false, true, false, false])
  })

  it('goes to the GL entry of a posted document', async () => {
    const w = await mountTab()
    await rowsOf(w)[1]!.trigger('click')
    await btn(w, 'entries').trigger('click')
    await w.find('[data-test=entries-go]').trigger('click')
    expect(useTabs().activeId.value).toBe('batches')
    expect(batchFocusRequest.value?.id).toBe('9')
    useTabs().clear()
    batchFocusRequest.value = null
  })

  it('opens a new document with the button, F2 and a posted request', async () => {
    const w = await mountTab()
    await btn(w, 'new').trigger('click')
    await flushPromises()
    expect(title(w)).toBe('New account movement')
    await closeDialog(w)
    await press('F2')
    expect(title(w)).toBe('New account movement')
    await closeDialog(w)
    postMovementNewRequest()
    await flushPromises()
    expect(title(w)).toBe('New account movement')
    await closeDialog(w)
  })

  it('opens the editor with F7 and Enter; a posted document opens read-only', async () => {
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await press('F7')
    expect(title(w)).toBe('Account movement')
    await closeDialog(w)
    await rowsOf(w)[1]!.trigger('click')
    await w.find('.table-wrap').trigger('keydown', {key: 'Enter'})
    await flushPromises()
    expect(title(w)).toBe('Account movement (view)')
    expect(w.find('[data-test=view-notice]').exists()).toBe(true)
  })

  it('F6 opens a pre-filled new document with the current moment and saves nothing until Save', async () => {
    vi.mocked(accountMovementService.createAccountMovement).mockResolvedValue({account_movement: movement('3'), violations: []})
    const w = await mountTab()
    await press('F6')
    expect(w.find('.dialog-title-text').exists()).toBe(false)
    await rowsOf(w)[1]!.trigger('click')
    await press('F6')
    expect(title(w)).toBe('New account movement')
    expect(accountMovementService.createAccountMovement).not.toHaveBeenCalled()
    expect((w.find('[data-test=note]').element as HTMLInputElement).value).toBe(`Duplicate of operation 2 dated ${useShell().formatDateTime(posted.date_time)} — note2`)
    vi.mocked(accountMovementService.listAccountMovements).mockResolvedValue({account_movements: [movement('3'), plain, posted]})
    await w.find('footer button[type=submit]').trigger('click')
    await flushPromises()
    const input = vi.mocked(accountMovementService.createAccountMovement).mock.calls[0]![0]
    expect(input).toMatchObject({account_id: '4'})
    expect(input.date_time).not.toBe(posted.date_time)
    expect(input.lines.map((l) => l.amount)).toEqual(['1050', '-300'])
    expect(rowsOf(w)[0]!.classes()).toContain('selected')
  })

  it('posts with F9 and unposts with Shift+F9, keeping the selection', async () => {
    vi.mocked(accountMovementService.postAccountMovement).mockResolvedValue({account_movement: undefined, violations: []})
    vi.mocked(accountMovementService.unpostAccountMovement).mockResolvedValue({account_movement: undefined, violations: []})
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await press('F9', {shiftKey: true})
    expect(accountMovementService.unpostAccountMovement).not.toHaveBeenCalled()
    await press('F9')
    expect(accountMovementService.postAccountMovement).toHaveBeenCalledWith({id: '1'})
    expect(accountMovementService.listAccountMovements).toHaveBeenCalledTimes(2)
    await rowsOf(w)[1]!.trigger('click')
    await press('F9', {shiftKey: true})
    expect(accountMovementService.unpostAccountMovement).toHaveBeenCalledWith({id: '2'})
    expect(rowsOf(w)[1]!.classes()).toContain('selected')
  })

  it('shows the posting violations in the common dialog', async () => {
    vi.mocked(accountMovementService.postAccountMovement).mockResolvedValue({account_movement: undefined, violations: [violation('lines', 'error.some_rule')]})
    const w = await mountTab()
    await rowsOf(w)[0]!.trigger('click')
    await btn(w, 'post').trigger('click')
    await flushPromises()
    expect(title(w)).toBe('Cannot post the account movement')
    expect(accountMovementService.listAccountMovements).toHaveBeenCalledTimes(1)
  })

  it('deletes only an unposted document after confirmation and selects the neighbour', async () => {
    vi.mocked(accountMovementService.deleteAccountMovement).mockResolvedValue({violations: []})
    const w = await mountTab()
    await rowsOf(w)[1]!.trigger('click')
    await press('F8')
    expect(useDialogs().confirm.value).toBeNull()
    await rowsOf(w)[0]!.trigger('click')
    vi.mocked(accountMovementService.listAccountMovements).mockResolvedValue({account_movements: [posted]})
    const done = press('F8')
    await flushPromises()
    expect(useDialogs().confirm.value?.title).toBe('Delete account movement')
    useDialogs().answerConfirm(true)
    await done
    await flushPromises()
    expect(accountMovementService.deleteAccountMovement).toHaveBeenCalledWith({id: '1'})
    expect(rowsOf(w)).toHaveLength(1)
    expect(rowsOf(w)[0]!.classes()).toContain('selected')
  })

  it('refreshes with F5 and shows the empty hint', async () => {
    const w = await mountTab()
    vi.mocked(accountMovementService.listAccountMovements).mockResolvedValue({account_movements: []})
    await press('F5')
    expect(accountMovementService.listAccountMovements).toHaveBeenCalledTimes(2)
    expect(w.find('tr.empty').text()).toBe('No account movements.')
  })
})
