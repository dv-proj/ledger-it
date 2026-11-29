import {describe, expect, it} from 'vitest'
import {inventRows, inventTreeRows} from './rows'
import {correctionJournal, inventLine, journal, kwd, transferJournal, usd, writeoffJournal} from './testData'

const fmt = {decimalSeparator: ',', codeSeparator: ':', dateTime: (s: string) => `@${s}`}

describe('inventRows', () => {
  it('formats the columns in server order, amount - the lines sum in the journal currency', () => {
    const rows = inventRows([journal('1'), journal('2', {posted: true, currency: kwd, lines_sum: '12345', counterparty: undefined, to_location: undefined, from_account: {id: '0', full_code: '', name: ''}})], fmt)
    expect(rows.map((r) => r.id)).toEqual(['1', '2'])
    expect(rows[0]).toEqual({id: '1', dateTime: '@20261105103000', operation: 'Receipt', counterparty: 'A Alpha', location: 'W1 Main warehouse', account: '20 Bank', amount: '10,50 $', posted: false, note: 'note1'})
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

  it('takes the location and the paired account by the operation and shows the location account on the lines', () => {
    const rows = inventRows([writeoffJournal('3', {to_currency: kwd, amount_sum: '12345'})], fmt)
    expect(rows[0]).toMatchObject({operation: 'Writeoff', location: 'W1 Main warehouse', account: '20 Bank', amount: '10,50 $'})
    const o = {id: '3', full_code: '10~02', name: 'Som'}
    const tree = inventTreeRows([journal('4', {currency: kwd, lines: [inventLine('1', {account: o, amount: '1000', currency: usd})]})], new Set(), fmt)
    expect(tree[1]).toMatchObject({kind: 'line', account: '10:02 Som', amount: '1,000 KWD'})
  })

  it('shows the source and the destination of a transfer and its lines in the journal (source) currency with the source account', () => {
    const t = transferJournal('5', {amount_currency: kwd, amount_sum: '12345', lines: [inventLine('1', {amount: '1050'})]})
    const [head, line] = inventTreeRows([t], new Set(), fmt)
    expect(head).toMatchObject({operation: 'Transfer', counterparty: '', location: 'W1 Main warehouse → W2 Shop', account: '10:01 Cash → 10:02 Shop stock',
      amount: '10,50 $'})
    expect(line).toEqual({kind: 'line', key: 'l5-1', id: '5', item: 'Milk', qty: '2,500 l', account: '10:01 Cash', amount: '10,50 $'})
    expect(inventRows([transferJournal('6', {from_location: undefined, from_location_account: undefined})], fmt)[0])
      .toMatchObject({location: ' → W2 Shop', account: ' → 10:02 Shop stock'})
    expect(inventRows([transferJournal('7', {from_location: undefined, to_location: undefined, from_location_account: undefined,
      to_location_account: undefined})], fmt)[0]).toMatchObject({location: '', account: ''})
  })

  it('shows the location, the paired accounts and the signed amounts of a correction', () => {
    const c = correctionJournal('8', {to_account: {id: '2', full_code: '10~01', name: 'Cash'}, to_currency: usd, lines_sum: '-1050'})
    const [head, line] = inventTreeRows([c], new Set(), fmt)
    expect(head).toMatchObject({operation: 'Correction', counterparty: '', location: 'W1 Main warehouse', account: '20 Bank / 10:01 Cash', amount: '-10,50 $'})
    expect(line).toEqual({kind: 'line', key: 'l8-1', id: '8', item: 'Milk', qty: '-2,500 l', account: '10:01 Cash', amount: '-10,50 $'})
    // задан только один парный счет
    const only = inventRows([correctionJournal('9', {from_account: undefined, from_currency: undefined, to_account: {id: '3', full_code: '10~02', name: 'Som'}, to_currency: kwd, lines_sum: '-1050'})], fmt)
    expect(only[0]).toMatchObject({account: '10:02 Som', amount: '-10,50 $'})
    expect(inventRows([correctionJournal('10', {from_account: undefined, from_currency: undefined, lines_sum: '0'})], fmt)[0]).toMatchObject({account: '', amount: '0,00 $'})
  })
})
