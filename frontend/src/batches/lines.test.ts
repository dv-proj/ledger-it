import {describe, expect, it} from 'vitest'
import type {Violation} from '@/api/gen/common'
import {applyDefaultAnalyticSet, currencyTotals, emptyLine, ensureTrailingEmpty, fromSignedMinor, type GridLine, isEmptyLine, mapViolations, sentLines, toSignedMinor} from './lines'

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
  const resolve = (l: GridLine) => ({
    accountId: l.account === 'A' ? '7' : '0', digits: 2, analyticSetId: l.analyticSet === 'C' ? '9' : '0',
    locationId: l.location || '0', itemId: l.item || '0', qty: l.item ? '1500' : '0', lotId: l.lot || '0',
  })

  it('skips empty rows and maps sent indexes back to rows', () => {
    const grid = [line(1, {account: 'A', debit: '1'}), line(2), line(3, {account: 'A', credit: '2'}), line(4)]
    const sent = sentLines(grid, resolve, '.')
    expect(sent.inputs).toEqual([
      {account_id: '7', amount: '100', analytic_set_id: '0', location_id: '0', item_id: '0', qty: '0', note: '', item_lot_id: '0'},
      {account_id: '7', amount: '-200', analytic_set_id: '0', location_id: '0', item_id: '0', qty: '0', note: '', item_lot_id: '0'},
    ])
    expect(sent.keys).toEqual([1, 3])
    const mapped = mapViolations([v('lines[1].amount'), v('lines[0].account_id'), v('lines'), v('date_time'), v('lines[5].amount')], sent.keys)
    expect(mapped.rows.get(3)?.amount).toHaveLength(1)
    expect(mapped.rows.get(1)?.account).toHaveLength(1)
    expect(mapped.general.map((x) => x.field)).toEqual(['lines', 'date_time', 'lines[5].amount'])
  })

  it('sends the analytic set id and maps its violations to the row', () => {
    const grid = [line(1, {account: 'A', analyticSet: 'C', debit: '1'})]
    const sent = sentLines(grid, resolve, '.')
    expect(sent.inputs).toEqual([{account_id: '7', amount: '100', analytic_set_id: '9', location_id: '0', item_id: '0', qty: '0', note: '', item_lot_id: '0'}])
    const mapped = mapViolations([v('lines[0].analytic_set_id')], sent.keys)
    expect(mapped.rows.get(1)?.analyticSet).toHaveLength(1)
    expect(mapped.general).toEqual([])
  })

  it('a row with only an analytic set is not empty', () => {
    expect(isEmptyLine(line(1, {analyticSet: 'C'}))).toBe(false)
  })

  it('sends the location, item and quantity and maps their violations to the row', () => {
    const grid = [line(1, {account: 'A', debit: '1', location: '3', item: '5', qty: '1,5'})]
    const sent = sentLines(grid, resolve, '.')
    expect(sent.inputs).toEqual([{account_id: '7', amount: '100', analytic_set_id: '0', location_id: '3', item_id: '5', qty: '1500', note: '', item_lot_id: '0'}])
    const mapped = mapViolations([v('lines[0].location_id'), v('lines[0].item_id'), v('lines[0].qty'), v('lines[0].qty', 'k2')], sent.keys)
    expect(mapped.rows.get(1)?.location).toHaveLength(1)
    expect(mapped.rows.get(1)?.item).toHaveLength(1)
    expect(mapped.rows.get(1)?.qty).toHaveLength(2)
    expect(mapped.general).toEqual([])
  })

  it('sends the lot and maps its violations to the row', () => {
    const grid = [line(1, {account: 'A', debit: '1', location: '3', item: '5', qty: '1', lot: '12'})]
    const sent = sentLines(grid, resolve, '.')
    expect(sent.inputs[0]!.item_lot_id).toBe('12')
    const mapped = mapViolations([v('lines[0].item_lot_id')], sent.keys)
    expect(mapped.rows.get(1)?.lot).toHaveLength(1)
    expect(mapped.general).toEqual([])
  })

  it('sends the line note; a row with only a note is not empty', () => {
    expect(sentLines([line(1, {account: 'A', debit: '1', note: 'card fee'})], resolve, '.').inputs[0]!.note).toBe('card fee')
    expect(isEmptyLine(line(1, {note: 'x'}))).toBe(false)
    expect(isEmptyLine(line(1, {note: '  '}))).toBe(true)
  })

  it('a row with only a location, item or quantity is not empty', () => {
    expect(isEmptyLine(line(1, {location: '3'}))).toBe(false)
    expect(isEmptyLine(line(1, {item: '5'}))).toBe(false)
    expect(isEmptyLine(line(1, {qty: '1'}))).toBe(false)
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

describe('applyDefaultAnalytic set', () => {
  it('fills an empty cell', () => {
    expect(applyDefaultAnalyticSet('', false, 'A')).toEqual({text: 'A', auto: true})
  })
  it('never overwrites a value entered by the user', () => {
    expect(applyDefaultAnalyticSet('B', false, 'A')).toEqual({text: 'B', auto: false})
  })
  it('replaces an auto-filled value and clears it when the new account has no default', () => {
    expect(applyDefaultAnalyticSet('A', true, 'B')).toEqual({text: 'B', auto: true})
    expect(applyDefaultAnalyticSet('A', true, '')).toEqual({text: '', auto: false})
  })
  it('does nothing for an empty cell without a default', () => {
    expect(applyDefaultAnalyticSet('', false, '')).toEqual({text: '', auto: false})
  })
})
