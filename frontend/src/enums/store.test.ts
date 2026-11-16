import {beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, batchService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {useEnums} from './store'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  accountService: {listKinds: vi.fn()},
  batchService: {listOperations: vi.fn()},
}))

describe('enums store', () => {
  const e = useEnums()
  beforeEach(async () => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    await e.sync('')
    vi.mocked(accountService.listKinds).mockResolvedValue({kinds: [{id: 'assets', name: 'Assets', invert_sign: false}, {id: 'equity', name: 'Equity', invert_sign: true}]})
    vi.mocked(batchService.listOperations).mockResolvedValue({operations: [{id: 'money_move', label: 'Money'}]})
  })

  it('loads both lists and resolves names with id fallback', async () => {
    await e.load()
    expect(e.loaded.value).toBe(true)
    expect(e.kindName('assets')).toBe('Assets')
    expect(e.kindName('x')).toBe('x')
    expect(e.operationLabel('money_move')).toBe('Money')
    expect(e.operationLabel('y')).toBe('y')
  })

  it('reports inverted kinds, unknown is false', async () => {
    await e.load()
    expect(e.kindInverted('equity')).toBe(true)
    expect(e.kindInverted('assets')).toBe(false)
    expect(e.kindInverted('x')).toBe(false)
  })

  it('clear empties the cache', async () => {
    await e.load()
    e.clear()
    expect(e.loaded.value).toBe(false)
    expect(e.kinds.value).toEqual([])
  })

  it('loads once per database path and reloads on a different path', async () => {
    await e.sync('/a.db')
    await e.sync('/a.db')
    expect(accountService.listKinds).toHaveBeenCalledTimes(1)
    await e.sync('/b.db')
    expect(accountService.listKinds).toHaveBeenCalledTimes(2)
    await e.sync('')
    expect(e.loaded.value).toBe(false)
  })

  it('an error keeps the previous cache and shows the error dialog', async () => {
    await e.load()
    vi.mocked(batchService.listOperations).mockRejectedValue(new Error('boom'))
    await e.load()
    expect(e.kindName('assets')).toBe('Assets')
    expect(e.loaded.value).toBe(true)
    expect(useDialogs().message.value).not.toBeNull()
  })
})
