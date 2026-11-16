import {describe, expect, it} from 'vitest'
import {accounts} from './testData'
import {accountOptions, suggestions} from './accounts'

describe('account picker options', () => {
  it('offers group accounts together with leaves', () => {
    const options = accountOptions(accounts, ':')
    expect(options.map((o) => o.code)).toEqual(['10', '10:01', '10:02', '20'])
    expect(suggestions(options, '').map((o) => o.value)).toEqual(['10', '10:01', '10:02', '20'])
    expect(suggestions(options, '10').map((o) => o.value)).toContain('10')
  })
})
