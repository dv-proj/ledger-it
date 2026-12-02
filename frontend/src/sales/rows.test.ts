import {describe, expect, it} from 'vitest'
import {salesLineRows, salesRows} from './rows'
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

describe('salesLineRows', () => {
  const table = sales('1', {lines: [salesLine('1'), salesLine('2', {account: {id: '3', full_code: '10~02', name: 'Som'}, currency: uzs, amount: '130000'})]})

  it('formats the lines of the document in server order', () => {
    const rows = salesLineRows(table, fmt)
    expect(rows.map((r) => r.key)).toEqual(['l1-1', 'l1-2'])
    expect(rows[0]).toEqual({key: 'l1-1', item: 'Milk', qty: '2,500 l', amount: '10,50 $'})
    // сумма строки - в валюте счета шапки, даже если счет строки в другой валюте
    expect(rows[1]).toMatchObject({amount: '1\u00A0300,00 $'})
  })
})
