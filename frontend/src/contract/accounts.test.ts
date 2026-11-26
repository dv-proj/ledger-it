import {flushPromises} from '@vue/test-utils'
import {describe, expect, it, vi} from 'vitest'
import {accountService} from '@/api/rpc'
import {useContractAccounts} from './accounts'
import {exchangeAccounts} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({accountService: {listAccounts: vi.fn()}}))

describe('useContractAccounts', () => {
  it('offers the accounts of every currency with the currency in the detail, without virtual and trading ones', async () => {
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    const operation = useContractAccounts()
    await operation.load()
    await flushPromises()
    const usable = exchangeAccounts.filter((a) => !a.is_virtual && !a.is_trading).map((a) => a.id)
    expect(operation.choices.value.map((o) => o.value)).toEqual(usable)
    expect(new Set(operation.choices.value.map((o) => o.detail?.split(' ').pop())).size).toBeGreaterThan(1)
  })
})
