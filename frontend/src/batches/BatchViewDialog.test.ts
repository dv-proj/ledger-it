import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {PostedFilter} from '@/api/gen/batch'
import {batchService, databaseService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import BatchViewDialog from './BatchViewDialog.vue'
import {batch, line, settings} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  batchService: {listBatches: vi.fn()},
}))

const mounted: VueWrapper[] = []
const mountDialog = async (batchId = '9') => {
  const w = mount(BatchViewDialog, {props: {batchId}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}

describe('BatchViewDialog', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    await useShell().refreshSettings()
  })

  it('finds the batch by id among the number matches and shows the header and the lines read-only', async () => {
    // фильтр по номеру ищет подстроку: 9 находит и 19; выбирается точное совпадение
    vi.mocked(batchService.listBatches).mockResolvedValue({batches: [batch('19'), batch('9', {notes: 'Posted by purchase', posted: true, lines: [{...line('1', '2', '10~01', '1050'), note: 'fee'}, line('2', '4', '20', '-1050')]})]})
    const w = await mountDialog()
    expect(vi.mocked(batchService.listBatches).mock.calls[0]![0]).toEqual({
      date_from: '0', date_to: '0', account_id: '0', analytic_set_id: '0', posted: PostedFilter.POSTED_FILTER_UNSPECIFIED, operation_ids: [], number: '9',
    })
    expect(w.find('.dialog-title-text').text()).toBe('GL entry #9')
    expect((w.find('[data-test=operation]').element as HTMLInputElement).value).toBe('General operation')
    expect((w.find('[data-test=date-time]').element as HTMLInputElement).value).toMatch(/^05\.11\.2026 \d{2}:\d{2}$/)
    const notes = w.find('[data-test=notes]').element as HTMLTextAreaElement
    expect(notes.value).toBe('Posted by purchase')
    expect(notes.readOnly).toBe(true)
    const rows = w.findAll('tbody tr.line').map((r) => r.findAll('td').map((c) => c.text()))
    expect(rows).toEqual([
      ['10:01 n2', 'USD', '10,50 $', '', '', '', '', '', '', 'fee'],
      ['20 n4', 'USD', '', '10,50 $', '', '', '', '', '', ''],
    ])
    expect(w.find('input:not([readonly]), textarea:not([readonly])').exists()).toBe(false)
  })

  it('tells that the entry was not found', async () => {
    vi.mocked(batchService.listBatches).mockResolvedValue({batches: [batch('19')]})
    const w = await mountDialog()
    expect(w.find('[data-test=not-found]').text()).toBe('The general ledger entry was not found.')
  })

  it('shows the error and closes when loading fails', async () => {
    vi.mocked(batchService.listBatches).mockRejectedValue(new Error('boom'))
    const w = await mountDialog()
    expect(useDialogs().message.value?.text).toContain('boom')
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('closes by the button and by Escape without letting the key reach the window', async () => {
    vi.mocked(batchService.listBatches).mockResolvedValue({batches: [batch('9')]})
    const w = await mountDialog()
    let reached = 0
    const onKey = () => reached++
    window.addEventListener('keydown', onKey)
    await w.find('footer .btn').trigger('click')
    await w.find('[role=dialog]').trigger('keydown', {key: 'F7'})
    await w.find('[role=dialog]').trigger('keydown', {key: 'Escape'})
    window.removeEventListener('keydown', onKey)
    expect(reached).toBe(0)
    expect(w.emitted('close')).toHaveLength(2)
  })
})
