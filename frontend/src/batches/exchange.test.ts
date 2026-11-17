import {describe, expect, it} from 'vitest'
import {emptyExchange, exchangeRatePreview, exchangeSendLines, exchangeToLines, GIVE_KEY, linesToExchange, RECEIVE_KEY} from './exchange'
import {emptyLine, type GridLine} from './lines'

const line = (key: number, over: Partial<GridLine> = {}): GridLine => ({...emptyLine(key), ...over})
const currencies: Record<string, string> = {a: 'USD', b: 'UZS', c: 'USD'}
const currencyOf = (l: GridLine): string | undefined => currencies[l.account]
const usd = {id: 'USD', symbol: '$', name: 'US Dollar', denom: 100}
const eur = {id: 'EUR', symbol: '', name: 'Euro', denom: 100}
const uzs = {id: 'UZS', symbol: '', name: 'Som', denom: 1}

describe('linesToExchange', () => {
  it('gives an empty form for empty lines', () => {
    expect(linesToExchange([], currencyOf)).toEqual(emptyExchange())
    expect(linesToExchange([line(1), line(2)], currencyOf)).toEqual(emptyExchange())
  })

  it('maps the credit line to give and the debit line to receive in any order', () => {
    const expected = {give: {key: GIVE_KEY, account: 'a', counterparty: '', amount: '10'}, receive: {key: RECEIVE_KEY, account: 'b', counterparty: '', amount: '120'}}
    expect(linesToExchange([line(1, {account: 'a', credit: '10'}), line(2, {account: 'b', debit: '120'}), line(3)], currencyOf)).toEqual(expected)
    expect(linesToExchange([line(1, {account: 'b', debit: '120'}), line(2, {account: 'a', credit: '10'})], currencyOf)).toEqual(expected)
  })

  it('rejects other shapes', () => {
    // одна строка, три строки, один знак, одна валюта, строка без суммы
    expect(linesToExchange([line(1, {account: 'a', credit: '1'})], currencyOf)).toBeUndefined()
    expect(linesToExchange([line(1, {account: 'a', credit: '1'}), line(2, {account: 'b', debit: '1'}), line(3, {account: 'b', debit: '1'})], currencyOf)).toBeUndefined()
    expect(linesToExchange([line(1, {account: 'a', credit: '1'}), line(2, {account: 'b', credit: '1'})], currencyOf)).toBeUndefined()
    expect(linesToExchange([line(1, {account: 'a', credit: '1'}), line(2, {account: 'c', debit: '1'})], currencyOf)).toBeUndefined()
    expect(linesToExchange([line(1, {account: 'a', credit: '1'}), line(2, {account: 'b'})], currencyOf)).toBeUndefined()
  })
})

describe('exchange lines conversion', () => {
  let n = 0
  const next = () => ++n

  it('converts the form to lines, skipping empty sides, and back', () => {
    const form = {give: {key: GIVE_KEY, account: 'a', counterparty: '', amount: '10'}, receive: {key: RECEIVE_KEY, account: 'b', counterparty: '', amount: '120'}}
    const lines = exchangeToLines(form, next)
    expect(lines.map((l) => [l.account, l.debit, l.credit])).toEqual([['a', '', '10'], ['b', '120', '']])
    expect(linesToExchange(lines, currencyOf)).toEqual(form)
    expect(exchangeToLines(emptyExchange(), next)).toEqual([])
    expect(exchangeToLines({...form, give: emptyExchange().give}, next).map((l) => l.account)).toEqual(['b'])
  })

  it('sends give first and receive second with fixed keys', () => {
    const form = {give: {key: GIVE_KEY, account: 'a', counterparty: '', amount: '10'}, receive: {key: RECEIVE_KEY, account: 'b', counterparty: '', amount: '120'}}
    expect(exchangeSendLines(form).map((l) => [l.key, l.debit, l.credit])).toEqual([[GIVE_KEY, '', '10'], [RECEIVE_KEY, '120', '']])
  })
})

describe('exchangeRatePreview', () => {
  const part = (currency: typeof usd | undefined, amount: string) => ({currency, amount, digits: currency ? String(currency.denom).length - 1 : 2})

  it('takes the more expensive currency as one unit', () => {
    expect(exchangeRatePreview(part(eur, '100'), part(usd, '110'), ',')).toBe('1 EUR = 1,1 USD')
    expect(exchangeRatePreview(part(usd, '110'), part(eur, '100'), '.')).toBe('1 EUR = 1.1 USD')
    expect(exchangeRatePreview(part(usd, '1'), part(uzs, '12000'), '.')).toBe('1 USD = 12000 UZS')
  })

  it('is empty until both sides are filled with different currencies', () => {
    expect(exchangeRatePreview(part(usd, '1'), part(undefined, '2'), '.')).toBe('')
    expect(exchangeRatePreview(part(usd, ''), part(eur, '2'), '.')).toBe('')
    expect(exchangeRatePreview(part(usd, '1'), part(usd, '2'), '.')).toBe('')
  })
})
