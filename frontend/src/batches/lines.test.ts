import {describe, expect, it} from 'vitest'
import type {Violation} from '@/api/gen/ledger'
import {currencyTotals, emptyLine, ensureTrailingEmpty, fromSignedMinor, type GridLine, mapViolations, sentLines, toSignedMinor} from './lines'

const line = (key: number, over: Partial<GridLine> = {}): GridLine => ({...emptyLine(key), ...over})
const v = (field: string, key = 'k'): Violation => ({field, key, params: {}, message: key})
const usd = {id: 'USD', symbol: '$', name: 'US Dollar', denom: 100}
const jpy = {id: 'JPY', symbol: '', name: 'Yen', denom: 1}

describe('signed amounts', () => {
  it('debit is positive and credit is negative', () => {
    expect(toSignedMinor('12,5', '', 2, ',')).toBe('1250')
    expect(toSignedMinor('', '12.5', 2, ',')).toBe('-1250')
    expect(toSignedMinor('', '', 2, ',')).toBe('0')
    expect(toSignedMinor('', '0', 2, ',')).toBe('0')
    expect(toSignedMinor('90071992547409.93', '', 2, '.')).toBe('9007199254740993')
  })

  it('splits a signed amount into debit and credit text', () => {
    expect(fromSignedMinor('1250', 2, ',')).toEqual({debit: '12,50', credit: ''})
    expect(fromSignedMinor('-5', 2, ',')).toEqual({debit: '', credit: '0,05'})
    expect(fromSignedMinor('0', 2, ',')).toEqual({debit: '', credit: ''})
    expect(fromSignedMinor('-300', 0, '.')).toEqual({debit: '', credit: '300'})
  })
})

describe('ensureTrailingEmpty', () => {
  let n = 100
  const next = () => ++n

  it('adds an empty row after input and keeps exactly one at the end', () => {
    expect(ensureTrailingEmpty([], next)).toHaveLength(1)
    const filled = ensureTrailingEmpty([line(1, {debit: '1'})], next)
    expect(filled).toHaveLength(2)
    expect(filled[1]!.account + filled[1]!.debit).toBe('')
    const extra = ensureTrailingEmpty([line(1, {debit: '1'}), line(2), line(3)], next)
    expect(extra.map((l) => l.key)).toEqual([1, 2])
  })

  it('keeps empty rows in the middle', () => {
    const lines = ensureTrailingEmpty([line(1, {debit: '1'}), line(2), line(3, {credit: '1'})], next)
    expect(lines).toHaveLength(4)
  })
})

describe('sentLines and violation mapping', () => {
  const resolve = (l: GridLine) => ({accountId: l.account === 'A' ? '7' : '0', digits: 2})

  it('skips empty rows and maps sent indexes back to rows', () => {
    const grid = [line(1, {account: 'A', debit: '1'}), line(2), line(3, {account: 'A', credit: '2'}), line(4)]
    const sent = sentLines(grid, resolve, '.')
    expect(sent.inputs).toEqual([{account_id: '7', amount: '100'}, {account_id: '7', amount: '-200'}])
    expect(sent.keys).toEqual([1, 3])
    const mapped = mapViolations([v('lines[1].amount'), v('lines[0].account_id'), v('lines'), v('date_time'), v('lines[5].amount')], sent.keys)
    expect(mapped.rows.get(3)?.amount).toHaveLength(1)
    expect(mapped.rows.get(1)?.account).toHaveLength(1)
    expect(mapped.general.map((x) => x.field)).toEqual(['lines', 'date_time', 'lines[5].amount'])
  })
})

describe('currencyTotals', () => {
  it('sums debit and credit per currency with BigInt', () => {
    const totals = currencyTotals([
      {currency: usd, amount: '9007199254740993'}, {currency: usd, amount: '-1'}, {currency: jpy, amount: '-5'}, {currency: jpy, amount: '5'},
    ])
    expect(totals).toEqual([
      {currency: usd, debit: '9007199254740993', credit: '1', difference: '9007199254740992'},
      {currency: jpy, debit: '5', credit: '5', difference: '0'},
    ])
  })
})
