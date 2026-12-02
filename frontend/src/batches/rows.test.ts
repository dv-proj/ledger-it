import {describe, expect, it} from 'vitest'
import type {Batch} from '@/api/gen/batch'
import {batchLineRows, batchRows} from './rows'

const usd = {id: 'USD', symbol: '$', name: 'US Dollar', denom: 100}
const uzs = {id: 'UZS', symbol: '', name: 'Som', denom: 1}
const fmt = {decimalSeparator: ',', codeSeparator: ':', dateTime: (s: string) => `dt${s}`}
const batch = (id: string, over: Partial<Batch> = {}): Batch => ({
  id, date_time: '2026010100000' + id, notes: 'n' + id, operation: {id: 'general', label: 'General operation', is_auto: false}, posted: false, is_auto: false,
  lines: [
    {id: '1', account_id: '5', account_full_code: '1~2', account_name: 'Cash', currency: usd, amount: '1050', analytic_set: undefined, location: undefined, item: undefined, qty: '0', account_is_trading: false, note: '', item_lot_id: '0'},
    {id: '2', account_id: '6', account_full_code: '3', account_name: 'Bank', currency: usd, amount: '-1050', analytic_set: undefined, location: undefined, item: undefined, qty: '0', account_is_trading: false, note: '', item_lot_id: '0'},
    {id: '3', account_id: '0', account_full_code: '', account_name: '', currency: undefined, amount: '0', analytic_set: undefined, location: undefined, item: undefined, qty: '0', account_is_trading: false, note: '', item_lot_id: '0'},
  ], ...over,
})

describe('batchRows', () => {
  it('builds header rows and line rows in server order', () => {
    const heads = batchRows([batch('1'), batch('2', {lines: []})], fmt)
    expect(heads.map((r) => r.id)).toEqual(['1', '2'])
    expect(heads[0]).toMatchObject({dateTime: 'dt20260101000001', notes: 'n1', operation: 'General operation', debit: '10,50 $', credit: '10,50 $'})
    const lines = batchLineRows(batch('1'), fmt)
    expect(lines.map((r) => r.key)).toEqual(['l1-1', 'l1-2', 'l1-3'])
    expect(lines[0]).toMatchObject({account: '1:2 Cash', currency: 'USD', debit: '10,50 $', credit: ''})
    expect(lines[1]).toMatchObject({account: '3 Bank', debit: '', credit: '10,50 $'})
    expect(lines[2]).toMatchObject({account: '', currency: '', debit: '', credit: ''})
  })

  it('lists the header totals per currency', () => {
    const multi = batch('1', {lines: [
      {id: '1', account_id: '5', account_full_code: '1', account_name: 'A', currency: usd, amount: '100', analytic_set: undefined, location: undefined, item: undefined, qty: '0', account_is_trading: false, note: '', item_lot_id: '0'},
      {id: '2', account_id: '6', account_full_code: '2', account_name: 'B', currency: uzs, amount: '7', analytic_set: undefined, location: undefined, item: undefined, qty: '0', account_is_trading: false, note: '', item_lot_id: '0'},
    ]})
    expect(batchRows([multi], fmt)[0]).toMatchObject({debit: '1,00 $; 7 UZS', credit: ''})
  })
  it('excludes trading-account lines from header totals only in a multi-currency operation', () => {
    const eur = {id: 'EUR', symbol: '€', name: 'Euro', denom: 100}
    const rub = {id: 'RUB', symbol: '₽', name: 'Ruble', denom: 100}
    const ln = (id: string, currency: typeof eur, amount: string, trading: boolean) =>
      ({id, account_id: '5', account_full_code: id, account_name: 'A' + id, currency, amount, analytic_set: undefined, location: undefined, item: undefined, qty: '0', account_is_trading: trading, note: '', item_lot_id: '0'})
    const multi = batch('1', {lines: [ln('1', eur, '40000', false), ln('2', eur, '-40000', true), ln('3', rub, '46000', true), ln('4', rub, '-46000', false)]})
    expect(batchRows([multi], fmt)[0]).toMatchObject({debit: '400,00 €', credit: '460,00 ₽'})
    const rows = batchLineRows(multi, fmt)
    expect(rows[1]).toMatchObject({debit: '', credit: '400,00 €'})
    expect(rows[2]).toMatchObject({debit: '460,00 ₽', credit: ''})
    const single = batch('2', {lines: [ln('1', eur, '40000', false), ln('2', eur, '-40000', true)]})
    expect(batchRows([single], fmt)[0]).toMatchObject({debit: '400,00 €', credit: '400,00 €'})
  })
  it('fills the warehouse, item and quantity (with the unit code) of a line; they are empty without an item', () => {
    const milk = {id: '5', sku: '', name: 'Milk', group_full_code: 'FOOD', type: {id: 'item', label: 'item'}, unit: {id: '1', code: 'l', name: 'l', denom: 1000}}
    const withStock = batch('1', {lines: [
      {id: '1', account_id: '5', account_full_code: '1', account_name: 'A', currency: usd, amount: '100', analytic_set: undefined, location: {id: '2', code: 'W1', name: 'Main'}, item: milk, qty: '-1500', account_is_trading: false, note: '', item_lot_id: '0'},
      {id: '2', account_id: '5', account_full_code: '1', account_name: 'A', currency: usd, amount: '100', analytic_set: undefined, location: undefined, item: undefined, qty: '0', account_is_trading: false, note: '', item_lot_id: '0'},
    ]})
    const rows = batchLineRows(withStock, fmt)
    expect(rows[0]).toMatchObject({location: 'W1 Main', item: 'Milk', qty: '-1,500 l'})
    expect(rows[1]).toMatchObject({location: '', item: '', qty: '', lot: ''})
  })
  it('shows the FIFO lot number of a line', () => {
    const milk = {id: '5', sku: '', name: 'Milk', group_full_code: 'FOOD', type: {id: 'item', label: 'item'}, unit: {id: '1', code: 'l', name: 'l', denom: 1000}}
    const b = batch('1', {lines: [
      {id: '1', account_id: '5', account_full_code: '1', account_name: 'A', currency: usd, amount: '-100', analytic_set: undefined, location: {id: '2', code: 'W1', name: 'Main'}, item: milk, qty: '-1500', account_is_trading: false, note: '', item_lot_id: '12'},
    ]})
    expect(batchLineRows(b, fmt)[0]).toMatchObject({lot: '№12'})
  })
})
