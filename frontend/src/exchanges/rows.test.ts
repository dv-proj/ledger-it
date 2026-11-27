import {describe, expect, it} from 'vitest'
import {exchange, kwd} from './testData'
import {exchangeRows} from './rows'
import {EMPTY_EXCHANGE_FILTER, toExchangeRequest} from './filter'

const fmt = {decimalSeparator: ',', codeSeparator: ':', dateTime: (s: string) => `dt:${s}`}

describe('exchangeRows', () => {
  it('formats accounts with the DB code separator, amounts with the currency symbol and the status', () => {
    const rows = exchangeRows([
      exchange('1', {counterparty: {id: '3', full_code: 'A~1', name: 'Alpha'}}),
      exchange('2', {posted: true, ledger_batch_id: '9', to_account: {id: '5', full_code: '30', name: 'Dinar', currency: kwd}, to_amount: '1500'}),
    ], fmt)
    expect(rows[0]).toEqual({
      id: '1', dateTime: 'dt:20261105103000', counterparty: 'A:1 Alpha', fromAccount: '10:01 Cash', fromAmount: '10,50 $',
      toAccount: '10:02 Som', toAmount: '130\u00A0000 UZS', note: 'note1', posted: false,
    })
    // валюта без символа показывается кодом, три знака дроби по denom 1000
    expect(rows[1]).toMatchObject({counterparty: '', toAmount: '1,500 KWD', posted: true})
  })

  it('keeps the server order', () => {
    expect(exchangeRows([exchange('3'), exchange('1'), exchange('2')], fmt).map((r) => r.id)).toEqual(['3', '1', '2'])
  })
})

describe('toExchangeRequest', () => {
  it('turns empty dates into an unbounded range', () => {
    expect(toExchangeRequest(EMPTY_EXCHANGE_FILTER, 'DD.MM.YYYY')).toEqual({date_from: '0', date_to: '0', number: ''})
  })

  it('converts dates to stamps with the end of the day for the upper bound', () => {
    const req = toExchangeRequest({dateFrom: '05.11.2026', dateTo: '06.11.2026', number: ''}, 'DD.MM.YYYY')!
    expect(req.date_from).toMatch(/^\d{14}$/)
    expect(Number(req.date_to)).toBeGreaterThan(Number(req.date_from))
  })

  it('rejects a date that does not match the DB format', () => {
    expect(toExchangeRequest({dateFrom: '2026-11-05', dateTo: '', number: ''}, 'DD.MM.YYYY')).toBeUndefined()
  })

  it('passes the number filter to the request', () => {
    expect(toExchangeRequest({...EMPTY_EXCHANGE_FILTER, number: '12'}, 'DD.MM.YYYY')?.number).toBe('12')
  })
})
