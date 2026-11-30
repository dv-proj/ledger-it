import {describe, expect, it} from 'vitest'
import {salesRows, salesTreeRows} from './rows'
import {sales, salesLine, uzs} from './testData'

const fmt = {decimalSeparator: ',', codeSeparator: ':', dateTime: (s: string) => `dt:${s}`}

describe('salesRows', () => {
  it('formats the header: supplier, warehouse code, settlement account, amount with the currency', () => {
    expect(salesRows([sales('1'), sales('2', {analytic_set: undefined, location: undefined, account: undefined, currency: undefined, amount_sum: '0'})], fmt)).toEqual([
      {id: '1', dateTime: 'dt:20261105103000', analyticSet: 'A Alpha', location: 'W1 Main warehouse', account: '20 Bank', amount: '10,50 $', posted: false, note: 'note1'},
      {id: '2', dateTime: 'dt:20261105103000', analyticSet: '', location: '', account: '', amount: '0', posted: false, note: 'note2'},
    ])
  })
})

describe('salesTreeRows', () => {
  const tables = [sales('1', {lines: [salesLine('1'), salesLine('2', {account: {id: '3', full_code: '10~02', name: 'Som'}, currency: uzs, amount: '130000'})]}), sales('2', {lines: []})]

  it('puts the lines under their sale and marks only sales with lines expandable', () => {
    const rows = salesTreeRows(tables, new Set(), fmt)
    expect(rows.map((r) => r.key)).toEqual(['p1', 'l1-1', 'l1-2', 'p2'])
    expect(rows.filter((r) => r.kind === 'sales').map((r) => r.kind === 'sales' && r.expandable)).toEqual([true, false])
    expect(rows[1]).toMatchObject({kind: 'line', id: '1', item: 'Milk', qty: '2,500 l', amount: '10,50 $'})
    expect(rows[1]).not.toHaveProperty('account')
    expect(rows[2]).toMatchObject({amount: '1\u00A0300,00 $'})
  })

  it('hides the lines of a collapsed sale', () => {
    const rows = salesTreeRows(tables, new Set(['1']), fmt)
    expect(rows.map((r) => r.key)).toEqual(['p1', 'p2'])
    expect(rows[0]).toMatchObject({collapsed: true})
  })
})
