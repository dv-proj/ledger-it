import {beforeEach, describe, expect, it, vi} from 'vitest'
import {effectScope, nextTick} from 'vue'
import {openBatchesTab} from '@/batches/openTab'
import {getOpenTabs, saveOpenTabs} from '@/api/shell'
import {useShell} from '@/shell/store'
import {useDatabaseTabs} from './databaseTabs'
import {useTabs} from './store'

vi.mock('@/api/shell')

const ids = () => useTabs().tabs.value.map((t) => t.id)
// Пропускает микрозадачи (чтение сохранённых вкладок и срабатывание наблюдателей)
const settle = async () => {
  for (let i = 0; i < 5; i++) await nextTick()
}
const openDb = async (path: string) => {
  useShell().dbPath.value = path
  await settle()
}

describe('useDatabaseTabs', () => {
  let scope: ReturnType<typeof effectScope>

  beforeEach(() => {
    vi.useFakeTimers()
    vi.mocked(getOpenTabs).mockReset().mockResolvedValue(undefined)
    vi.mocked(saveOpenTabs).mockReset().mockResolvedValue(undefined)
    useShell().dbPath.value = ''
    useTabs().clear()
    scope?.stop()
    scope = effectScope()
    scope.run(() => useDatabaseTabs())
  })

  it('opens the non-closable accounts tab with the database and removes all tabs when it closes', async () => {
    await openDb('/x.ledger')
    const tabs = useTabs()
    expect(ids()).toEqual(['accounts'])
    expect(tabs.tabs.value[0]!.closable).toBe(false)
    openBatchesTab()
    expect(ids()).toEqual(['accounts', 'batches'])
    tabs.close('batches')
    expect(ids()).toEqual(['accounts'])
    openBatchesTab()
    await openDb('')
    expect(tabs.tabs.value).toEqual([])
  })

  it('restores saved tabs in order and activates the saved one without the default tab', async () => {
    vi.mocked(getOpenTabs).mockResolvedValue({db_path: '/x.ledger', ids: ['batches', 'accounts', 'nope', 'exchanges'], active: 'accounts'} as never)
    await openDb('/x.ledger')
    expect(ids()).toEqual(['batches', 'accounts', 'exchanges'])
    expect(useTabs().activeId.value).toBe('accounts')
  })

  it('ignores tabs saved for another database', async () => {
    vi.mocked(getOpenTabs).mockResolvedValue({db_path: '/other.ledger', ids: ['batches'], active: 'batches'} as never)
    await openDb('/x.ledger')
    expect(ids()).toEqual(['accounts'])
  })

  it('falls back to the default tab when nothing could be restored', async () => {
    vi.mocked(getOpenTabs).mockResolvedValue({db_path: '/x.ledger', ids: ['gone'], active: 'gone'} as never)
    await openDb('/x.ledger')
    expect(ids()).toEqual(['accounts'])
  })

  it('saves on open, activate and close, coalescing changes', async () => {
    await openDb('/x.ledger')
    await vi.advanceTimersByTimeAsync(400)
    expect(saveOpenTabs).toHaveBeenLastCalledWith({db_path: '/x.ledger', ids: ['accounts'], active: 'accounts'})
    vi.mocked(saveOpenTabs).mockClear()
    openBatchesTab()
    useTabs().activate('accounts')
    await settle()
    await vi.advanceTimersByTimeAsync(400)
    expect(saveOpenTabs).toHaveBeenCalledTimes(1)
    expect(saveOpenTabs).toHaveBeenLastCalledWith({db_path: '/x.ledger', ids: ['accounts', 'batches'], active: 'accounts'})
    useTabs().close('batches')
    await settle()
    await vi.advanceTimersByTimeAsync(400)
    expect(saveOpenTabs).toHaveBeenLastCalledWith({db_path: '/x.ledger', ids: ['accounts'], active: 'accounts'})
  })

  it('does not save while no database is open or when the database closes', async () => {
    useTabs().activate('accounts')
    await vi.advanceTimersByTimeAsync(400)
    expect(saveOpenTabs).not.toHaveBeenCalled()
    await openDb('/x.ledger')
    await vi.advanceTimersByTimeAsync(400)
    vi.mocked(saveOpenTabs).mockClear()
    openBatchesTab()
    await openDb('')
    await vi.advanceTimersByTimeAsync(400)
    expect(saveOpenTabs).not.toHaveBeenCalled()
  })
})
