import {describe, expect, it} from 'vitest'
import {itemStockOptions, proposeAmount} from './writeoffStocks'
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
  it('lists an item of the location stock with the quantity in the detail', () => {
    const opts = itemStockOptions([stockRow('2'), stockRow('2', '1000', '500', {item: {id: '6', sku: 'B-1', name: 'Bread', group_full_code: ''}})], ':', ',')
    expect(opts.map((o) => [o.value, o.label, o.detail, o.key])).toEqual([['6', 'Bread', '1,000 l', '6'], ['5', 'FOOD:DAIRY / Milk', '2,500 l', '5']])
  })
})
