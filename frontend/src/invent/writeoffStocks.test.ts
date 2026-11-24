import {describe, expect, it} from 'vitest'
import {accountStockOptions, itemStockOptions, proposeAmount, stockKey} from './writeoffStocks'
import {stockRow} from './testData'

describe('proposeAmount', () => {
  const stock = {qty: '2500', amount: '1050'}

  it('takes the whole stock amount when the quantity equals the whole stock', () => {
    expect(proposeAmount(stock, '2500')).toBe('1050')
  })

  it('rounds amount * qty / stock qty half up', () => {
    expect(proposeAmount(stock, '1000')).toBe('420')
    // 1050 * 1 / 3 = 350, 1000 * 1 / 3 = 333.33 -> 333, 1000 * 2 / 3 = 666.67 -> 667, 5 * 1 / 2 = 2.5 -> 3
    expect(proposeAmount({qty: '3', amount: '1000'}, '1')).toBe('333')
    expect(proposeAmount({qty: '3', amount: '1000'}, '2')).toBe('667')
    expect(proposeAmount({qty: '2', amount: '5'}, '1')).toBe('3')
  })

  it('does not overflow on large values (BigInt)', () => {
    expect(proposeAmount({qty: '9000000000000000000', amount: '9000000000000000000'}, '4500000000000000000')).toBe('4500000000000000000')
  })

  it('proposes nothing without a stock, a quantity or a positive stock quantity', () => {
    expect(proposeAmount(undefined, '1')).toBeUndefined()
    expect(proposeAmount(stock, '0')).toBeUndefined()
    expect(proposeAmount(stock, '')).toBeUndefined()
    expect(proposeAmount({qty: '0', amount: '0'}, '1')).toBeUndefined()
  })
})

describe('stock options', () => {
  it('lists an item once per account with the stock and account in the detail', () => {
    const opts = itemStockOptions([stockRow('2'), stockRow('4', '1000', '500')], ':', ',')
    expect(opts).toHaveLength(2)
    expect(opts.map((o) => o.value)).toEqual(['5', '5'])
    expect(new Set(opts.map((o) => o.key)).size).toBe(2)
    expect(opts.map((o) => o.meta).sort()).toEqual(['2', '4'])
    expect(opts[0]!.label).toBe('FOOD:DAIRY / Milk')
    expect(opts.map((o) => o.detail).sort()).toEqual(['1,000 l · 20', '2,500 l · 10:01'])
  })

  it('lists accounts of an item with the account name and the stock', () => {
    const opts = accountStockOptions([stockRow('4', '1000', '500'), stockRow('2')], ':', ',')
    expect(opts.map((o) => [o.value, o.label, o.detail])).toEqual([['2', '10:01', 'Cash · 2,500 l'], ['4', '20', 'Bank · 1,000 l']])
    expect(stockKey(stockRow('2'))).toBe('5:2')
  })
})
