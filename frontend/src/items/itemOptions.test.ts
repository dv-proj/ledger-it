import {describe, expect, it} from 'vitest'
import {itemChoices, type ItemInfo} from './itemOptions'

const info = (id: string, groupCode: string, name: string, sku = ''): ItemInfo => ({id, sku, name, groupCode, unitCode: 'kg', denom: 1000})

describe('itemChoices', () => {
  it('labels with the group code and name and sorts by group, then name', () => {
    const list = itemChoices([info('1', 'FOOD~MEAT', 'Beef'), info('2', 'FOOD~DAIRY', 'Milk'), info('3', 'FOOD~DAIRY', 'Cheese', 'CH-1'), info('4', '', 'Misc')], ':')
    expect(list.map((o) => o.label)).toEqual(['Misc', 'FOOD:DAIRY / Cheese', 'FOOD:DAIRY / Milk', 'FOOD:MEAT / Beef'])
    expect(list.map((o) => o.value)).toEqual(['4', '3', '2', '1'])
    expect(list[1]!.detail).toBe('CH-1')
  })
})
