import {beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, batchService, contractService, enumService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {useEnums} from './store'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  accountService: {listKinds: vi.fn()},
  batchService: {listOperations: vi.fn()},
  contractService: {listContractKinds: vi.fn(), listContractStates: vi.fn(), listContractOperations: vi.fn(), listContractRepaymentKinds: vi.fn()},
  enumService: {listEnumItems: vi.fn()},
}))

describe('enums store', () => {
  const e = useEnums()
  beforeEach(async () => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    await e.sync('')
    vi.mocked(accountService.listKinds).mockResolvedValue({kinds: [{id: 'assets', name: 'Assets', invert_sign: false}, {id: 'equity', name: 'Equity', invert_sign: true}]})
    vi.mocked(batchService.listOperations).mockResolvedValue({operations: [{id: 'general', label: 'General', is_auto: false}]})
    vi.mocked(contractService.listContractKinds).mockResolvedValue({kinds: [{id: 'work', label: 'Work'}, {id: 'deposit', label: 'Deposit'}]})
    vi.mocked(contractService.listContractStates).mockResolvedValue({states: [{id: 'draft', label: 'Draft'}]})
    vi.mocked(contractService.listContractRepaymentKinds).mockResolvedValue({kinds: [{id: 'equal', label: 'Equal'}, {id: 'annuity', label: 'Annuity'}]})
    vi.mocked(enumService.listEnumItems).mockResolvedValue({items: [{id: 'average', label: 'Average', sort_order: '100'}, {id: 'fifo', label: 'FIFO', sort_order: '200'}]})
    vi.mocked(contractService.listContractOperations).mockImplementation(async (req) => ({operations: req.kind_id === 'deposit'
      ? [{id: 'topup', label: 'Top-up'}]
      : req.kind_id === 'work' ? [{id: 'payout', label: 'Payout'}] : [{id: 'payout', label: 'Payout'}, {id: 'topup', label: 'Top-up'}]}))
  })

  it('loads the contract kinds, states, operations and the operations allowed per kind', async () => {
    await e.load()
    expect(e.contractKinds.value.map((k) => k.id)).toEqual(['work', 'deposit'])
    expect(e.contractKindLabel('deposit')).toBe('Deposit')
    expect(e.contractKindLabel('x')).toBe('x')
    expect(e.contractStateLabel('draft')).toBe('Draft')
    expect(e.contractStateLabel('x')).toBe('x')
    expect(e.contractOperationLabel('topup')).toBe('Top-up')
    expect(e.contractOperationLabel('x')).toBe('x')
    expect(e.contractKindOperations('deposit').map((o) => o.id)).toEqual(['topup'])
    expect(e.contractKindOperations('work').map((o) => o.id)).toEqual(['payout'])
    expect(e.contractKindOperations('x')).toEqual([])
    expect(e.contractKindOperations(undefined)).toEqual([])
  })

  it('loads the repayment kinds once and clears them on database close', async () => {
    await e.sync('/a.db')
    await e.sync('/a.db')
    expect(contractService.listContractRepaymentKinds).toHaveBeenCalledTimes(1)
    expect(e.contractRepaymentKinds.value.map((k) => k.id)).toEqual(['equal', 'annuity'])
    expect(e.contractRepaymentKindLabel('annuity')).toBe('Annuity')
    expect(e.contractRepaymentKindLabel('x')).toBe('x')
    await e.sync('')
    expect(e.contractRepaymentKinds.value).toEqual([])
  })

  it('loads the cost methods and resolves labels with id fallback', async () => {
    await e.load()
    expect(enumService.listEnumItems).toHaveBeenCalledWith({enum_code: 'cost_method'})
    expect(e.costMethods.value.map((m) => m.id)).toEqual(['average', 'fifo'])
    expect(e.costMethodLabel('fifo')).toBe('FIFO')
    expect(e.costMethodLabel('x')).toBe('x')
    e.clear()
    expect(e.costMethods.value).toEqual([])
  })

  it('loads both lists and resolves names with id fallback', async () => {
    await e.load()
    expect(e.loaded.value).toBe(true)
    expect(e.kindName('assets')).toBe('Assets')
    expect(e.kindName('x')).toBe('x')
    expect(e.operationLabel('general')).toBe('General')
    expect(e.operationLabel('y')).toBe('y')
  })

  it('offers only manual operation types for selection, automatic ones stay resolvable by label', async () => {
    vi.mocked(batchService.listOperations).mockResolvedValue({operations: [
      {id: 'general', label: 'General', is_auto: false},
      {id: 'currency_exchange', label: 'Currency exchange', is_auto: true},
    ]})
    await e.load()
    expect(e.selectableOperations.value.map((o) => o.id)).toEqual(['general'])
    expect(e.operationLabel('currency_exchange')).toBe('Currency exchange')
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
    expect(e.contractKinds.value).toEqual([])
    expect(e.contractStates.value).toEqual([])
    expect(e.contractOperations.value).toEqual([])
    expect(e.contractKindOperations('deposit')).toEqual([])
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
    vi.mocked(contractService.listContractStates).mockRejectedValue(new Error('boom'))
    await e.load()
    expect(e.kindName('assets')).toBe('Assets')
    expect(e.contractStateLabel('draft')).toBe('Draft')
    expect(e.contractKindOperations('deposit').map((o) => o.id)).toEqual(['topup'])
    expect(e.loaded.value).toBe(true)
    expect(useDialogs().message.value).not.toBeNull()
  })
})
