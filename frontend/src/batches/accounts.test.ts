import {describe, expect, it} from 'vitest'
import {acc} from '@/accounts/testData'
import {accounts} from './testData'
import {accountOptions, findByCode, pickable, suggestions} from './accounts'

describe('account picker options', () => {
  it('offers group accounts together with leaves', () => {
    const options = accountOptions(accounts, ':')
    expect(options.map((o) => o.code)).toEqual(['10', '10:01', '10:02', '20'])
    expect(suggestions(options, '').map((o) => o.value)).toEqual(['10', '10:01', '10:02', '20'])
    expect(suggestions(options, '10').map((o) => o.value)).toContain('10')
  })

  it('does not offer trading accounts in the editor picker, but still resolves their typed code', () => {
    const options = accountOptions([...accounts, acc('8', '0', 0, {code: 'GR', name: 'Group', kind_id: 'trading'}), acc('9', '8', 1, {code: 'TR', name: 'Trading', kind_id: 'trading', is_trading: true})], ':')
    expect(suggestions(pickable(options), '').map((o) => o.value)).toEqual(['10', '10:01', '10:02', '20'])
    // фильтр списка использует все счета
    expect(suggestions(options, 'tr').map((o) => o.value)).toEqual(['GR:TR'])
    expect(findByCode(options, 'gr:tr')?.isTrading).toBe(true)
  })
})
