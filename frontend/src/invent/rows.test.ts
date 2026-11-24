import {describe, expect, it} from 'vitest'
import {inventRows, inventTreeRows} from './rows'
import {journal, kwd} from './testData'

const fmt = {decimalSeparator: ',', codeSeparator: ':', dateTime: (s: string) => `@${s}`}

describe('inventRows', () => {
  it('formats the columns in server order, amount in the header account currency', () => {
    const rows = inventRows([journal('1'), journal('2', {posted: true, header_currency: kwd, amount_sum: '12345', counterparty: undefined, location: undefined, header_account: {id: '0', full_code: '', name: ''}})], fmt)
    expect(rows.map((r) => r.id)).toEqual(['1', '2'])
    expect(rows[0]).toEqual({id: '1', dateTime: '@20261105103000', operation: 'Receipt', counterparty: 'A Alpha', location: 'W1', account: '20 Bank', amount: '10,50 $', posted: false})
    expect(rows[1]).toMatchObject({counterparty: '', location: '', account: '', amount: '12,345 KWD', posted: true})
  })

  it('builds the tree: a journal row followed by its line rows unless collapsed', () => {
    const rows = inventTreeRows([journal('1'), journal('2', {lines: []})], new Set(), fmt)
    expect(rows.map((r) => `${r.kind}:${r.key}`)).toEqual(['journal:j1', 'line:l1-1', 'journal:j2'])
    expect(rows[0]).toMatchObject({expandable: true, collapsed: false, operation: 'Receipt'})
    expect(rows[1]).toEqual({kind: 'line', key: 'l1-1', id: '1', item: 'Milk', qty: '2,500 l', account: '10:01 Cash', amount: '10,50 $'})
    expect(rows[2]).toMatchObject({expandable: false})
    const folded = inventTreeRows([journal('1')], new Set(['1']), fmt)
    expect(folded.map((r) => r.kind)).toEqual(['journal'])
    expect(folded[0]).toMatchObject({collapsed: true})
  })
})
