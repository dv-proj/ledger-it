import {describe, expect, it} from 'vitest'
import type {ItemStock} from '@/api/gen/itemstock'
import {translate} from '@/i18n'
import {emptyStockFilter, toStockRequest, toStockRow, type StockRowFormat} from './stocksList'

// Снимок настроек отчета: разделители заданы, даты - как есть, тексты - на английском
const fmt = (decimalSeparator: string, codeSeparator: string): StockRowFormat => ({
  decimalSeparator, codeSeparator, formatDateTime: (stamp) => `@${stamp}`, t: (key, params) => translate('en_US', key, params),
})

const stock = (over: Partial<ItemStock> = {}): ItemStock => ({
  item: {id: '5', sku: 'S5', name: 'Flour', group_full_code: '1~2'},
  type: {id: 'item', label: 'item'},
  location: {id: '3', code: 'W1', name: 'Warehouse'},
  account: {id: '7', full_code: '10', name: 'Inventory'},
  currency: {id: 'USD', denom: 100, symbol: '$'},
  unit: {id: '2', code: 'kg', name: 'Kilograms', denom: 1000},
  qty: '12500',
  amount: '123456',
  lot: undefined,
  ...over,
})

describe('toStockRow', () => {
  it('divides the quantity by the unit denom and the amount by the currency denom', () => {
    expect(toStockRow(stock(), fmt(',', ':'))).toEqual({
      key: '5/3/0', sku: 'S5', name: 'Flour', group: '1:2', type: 'item', location: 'W1 Warehouse', account: '10 Inventory', currency: 'USD',
      quantity: '12,500 kg', amount: '1\u00A0234,56 $', lotDate: '', document: '',
    })
  })

  it('uses the DB separators for the numbers and for the group code', () => {
    const row = toStockRow(stock({qty: '-5', amount: '-5'}), fmt('.', '/'))
    expect(row.group).toBe('1/2')
    expect(toStockRow(stock({account: {id: '7', full_code: '10~1', name: 'Inventory'}}), fmt('.', '/')).account).toBe('10/1 Inventory')
    expect(row.quantity).toBe('-0.005 kg')
    expect(row.amount).toBe('-0.05 $')
  })

  it('shows the currency code when there is no symbol and handles huge values exactly', () => {
    const row = toStockRow(stock({currency: {id: 'UZS', denom: 1, symbol: ''}, amount: '9223372036854775807', unit: {id: '1', code: 'pcs', name: 'Pieces', denom: 1}, qty: '3'}), fmt('.', ':'))
    expect(row.amount).toBe('9\u00A0223\u00A0372\u00A0036\u00A0854\u00A0775\u00A0807 UZS')
    expect(row.quantity).toBe('3 pcs')
  })
})

describe('toStockRow by lots', () => {
  const operation = {id: 'purch', label: 'Purchase', is_auto: true}
  it('formats the lot date by the snapshot and names the source document', () => {
    const row = toStockRow(stock({lot: {id: '8', date_time: '20260102030405', batch_id: '11', operation, doc_id: '4'}}), fmt('.', ':'))
    expect(row).toMatchObject({key: '5/3/8', lotDate: '@20260102030405', document: 'Purchase No. 4'})
  })

  it('names the ledger operation when the lot has no document', () => {
    const row = toStockRow(stock({lot: {id: '8', date_time: '20260102030405', batch_id: '11', operation: {...operation, id: 'general', label: 'Manual'}, doc_id: '0'}}), fmt('.', ':'))
    expect(row.document).toBe('Manual, operation No. 11')
  })
})

describe('toStockRequest', () => {
  it('sends "0" for an unrestricted location and group', () => {
    expect(toStockRequest(emptyStockFilter())).toEqual({location_id: '0', item_group_id: '0', item_id: '0', currency_id: '', account_id: '0', search: '', hide_zero: false, by_lots: false})
  })

  it('passes the chosen filters and trims the search', () => {
    expect(toStockRequest({locationId: '3', groupId: '7', currencyId: 'USD', accountId: '7', search: ' flour ', hideZero: true, byLots: true})).toEqual({
      location_id: '3', item_group_id: '7', item_id: '0', currency_id: 'USD', account_id: '7', search: 'flour', hide_zero: true, by_lots: true,
    })
  })
})
