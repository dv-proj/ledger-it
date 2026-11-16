import {beforeEach, describe, expect, it, vi} from 'vitest'
import {effectScope, nextTick} from 'vue'
import {openBatchesTab} from '@/batches/openTab'
import {useShell} from '@/shell/store'
import {useDatabaseTabs} from './databaseTabs'
import {useTabs} from './store'

vi.mock('@/api/shell')

describe('useDatabaseTabs', () => {
  beforeEach(() => {
    useShell().dbPath.value = ''
    useTabs().clear()
  })

  it('opens the non-closable accounts tab with the database and removes all tabs when it closes', async () => {
    effectScope().run(() => useDatabaseTabs())
    const tabs = useTabs()
    useShell().dbPath.value = '/x.ledger'
    await nextTick()
    expect(tabs.tabs.value.map((t) => t.id)).toEqual(['accounts'])
    expect(tabs.tabs.value[0]!.closable).toBe(false)
    openBatchesTab()
    expect(tabs.tabs.value.map((t) => t.id)).toEqual(['accounts', 'batches'])
    tabs.close('batches')
    expect(tabs.tabs.value.map((t) => t.id)).toEqual(['accounts'])
    openBatchesTab()
    useShell().dbPath.value = ''
    await nextTick()
    expect(tabs.tabs.value).toEqual([])
  })
})
