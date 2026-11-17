import {describe, expect, it} from 'vitest'
import type {Counterparty} from '@/api/gen/ledger'
import {counterpartyCode, counterpartyOptions, counterpartySuggestions, findCounterparty} from './options'

const cp = (id: string, fullCode: string, name: string): Counterparty => ({
  id, level: 0, has_children: false, parent_id: '0', code: fullCode, full_code: fullCode, name, has_operations: false,
})
const list = [cp('1', 'A', 'Alpha'), cp('2', 'A:1', 'Alpha one'), cp('3', 'B~7', 'Beta')]

describe('counterparty options', () => {
  it('replaces the account separator by the DB code separator and keeps the server order', () => {
    expect(counterpartyCode('B~7', ':')).toBe('B:7')
    expect(counterpartyOptions(list, ':').map((o) => o.code)).toEqual(['A', 'A:1', 'B:7'])
  })

  it('finds a counterparty by its full code ignoring case', () => {
    const options = counterpartyOptions(list, ':')
    expect(findCounterparty(options, ' a:1 ')?.id).toBe('2')
    expect(findCounterparty(options, 'nope')).toBeUndefined()
    expect(findCounterparty(options, '')).toBeUndefined()
  })

  it('suggests by a part of the code or the name', () => {
    const options = counterpartyOptions(list, ':')
    expect(counterpartySuggestions(options, '').map((o) => o.value)).toEqual(['A', 'A:1', 'B:7'])
    expect(counterpartySuggestions(options, 'beta')).toEqual([{value: 'B:7', label: 'Beta'}])
    expect(counterpartySuggestions(options, 'one').map((o) => o.value)).toEqual(['A:1'])
  })
})
