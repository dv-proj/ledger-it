import {describe, expect, it} from 'vitest'
import {purchRows, purchTreeRows} from './rows'
import {purch, purchLine, uzs} from './testData'

const fmt = {decimalSeparator: ',', codeSeparator: ':', dateTime: (s: string) => `dt:${s}`}

describe('purchRows', () => {
  it('formats the header: supplier, warehouse code, settlement account, amount with the currency', () => {
    expect(purchRows([purch('1'), purch('2', {analytic_set: undefined, location: undefined, account: undefined, currency: undefined, amount_sum: '0'})], fmt)).toEqual([
      {id: '1', dateTime: 'dt:20261105103000', analyticSet: 'A Alpha', location: 'W1 Main warehouse', account: '20 Bank', amount: '10,50 $', posted: false, note: 'note1'},
      {id: '2', dateTime: 'dt:20261105103000', analyticSet: '', location: '', account: '', amount: '0', posted: false, note: 'note2'},
    ])
  })
})

describe('purchTreeRows', () => {
  const tables = [purch('1', {lines: [purchLine('1'), purchLine('2', {account: {id: '3', full_code: '10~02', name: 'Som'}, currency: uzs, amount: '130000'})]}), purch('2', {lines: []})]

  it('puts the lines under their purchase and marks only purchases with lines expandable', () => {
    const rows = purchTreeRows(tables, new Set(), fmt)
    expect(rows.map((r) => r.key)).toEqual(['p1', 'l1-1', 'l1-2', 'p2'])
    expect(rows.filter((r) => r.kind === 'purch').map((r) => r.kind === 'purch' && r.expandable)).toEqual([true, false])
    expect(rows[1]).toMatchObject({kind: 'line', id: '1', item: 'Milk', qty: '2,500 l', amount: '10,50 $'})
    expect(rows[1]).not.toHaveProperty('account')
    // сумма строки - в валюте счета шапки, даже если счет строки в другой валюте
    expect(rows[2]).toMatchObject({amount: '1\u00A0300,00 $'})
  })

  it('hides the lines of a collapsed purchase', () => {
    const rows = purchTreeRows(tables, new Set(['1']), fmt)
    expect(rows.map((r) => r.key)).toEqual(['p1', 'p2'])
    expect(rows[0]).toMatchObject({collapsed: true})
  })
})
