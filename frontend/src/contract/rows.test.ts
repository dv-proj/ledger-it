import {beforeEach, describe, expect, it} from 'vitest'
import {setLanguage} from '@/i18n'
import {apiDate, apiDateText, dateTextToApi, dateToApi} from './dates'
import {contractTerms} from './amend'
import {amountSign, operationRows} from './operationRows'
import {contractRows} from './rows'
import {rateText, rateValue} from './rate'
import {
  contract, delivery, depositContract, depositOp, history, loanContract, loanPayment, otherPayment, payout, revolvingContract, vendorContract, vendorLine, vendorPayment,
} from './testData'
import {EMPTY_CONTRACT_FILTER, toContractRequest} from './filter'

const fmt = {codeSeparator: ':', dateFormat: 'DD.MM.YYYY', decimalSeparator: ',', today: '20261127'}

describe('contract rows', () => {
  beforeEach(() => setLanguage('en_US'))

  it('formats the row texts: labels from the DB, counterparty code and name, dates in the DB format', () => {
    const [row] = contractRows([contract('7')], fmt)
    expect(row).toEqual({
      id: '7', kind: 'Work', state: 'Open', stateId: 'open', counterparty: 'A Alpha', currency: 'USD', dateStart: '01.11.2026', dateEnd: '31.12.2026', overdue: false, balance: '', debt: false, available: '', overLimit: false, rate: '', note: 'note7', notifyDate: '', notifyOverdue: false, notifyOperation: '',
    })
  })

  it('shows the DB labels whatever the interface language is', () => {
    setLanguage('ru_RU')
    expect(contractRows([contract('1')], fmt)[0]).toMatchObject({kind: 'Work', state: 'Open'})
    const unknown = contract('2', {kind: {id: 'x', label: 'Custom'}})
    expect(contractRows([unknown], fmt)[0]!.kind).toBe('Custom')
  })

  it('shows the balance with the currency symbol and the rate of a deposit only', () => {
    const [work, deposit] = contractRows([contract('1'), depositContract('2')], fmt)
    expect([work!.balance, work!.rate]).toEqual(['', ''])
    expect([deposit!.kind, deposit!.balance, deposit!.rate]).toEqual(['Deposit', '1\u00A0500,00 $', '10,25 %'])
  })

  it('shows the available amount of a revolving line only and marks a negative one', () => {
    const [loan, card, over] = contractRows([loanContract('1'), revolvingContract('2'), revolvingContract('3', {balance: '1050000', available: '-50000'})], fmt)
    expect([loan!.available, loan!.overLimit]).toEqual(['', false])
    expect([card!.balance, card!.available, card!.overLimit]).toEqual(['8\u00A0000,00 $', '2\u00A0000,00 $', false])
    expect([over!.available, over!.overLimit]).toEqual(['-500,00 $', true])
  })

  it('shows the vendor contract balance and marks a debt', () => {
    const [debt, advance] = contractRows([vendorContract('1'), vendorContract('2', {balance: '5000'})], fmt)
    expect([debt!.balance, debt!.debt, debt!.rate]).toEqual(['-100,00 $', true, ''])
    expect([advance!.balance, advance!.debt]).toEqual(['50,00 $', false])
  })

  it('marks an unclosed contract whose end date is before today as overdue', () => {
    const list = [
      contract('1', {date_end: '20261126'}), contract('2', {date_end: '20261127'}), contract('3', {date_end: '0'}),
      contract('4', {date_end: '20261126', state: {id: 'closed', label: 'Closed'}}), contract('5', {date_end: '20261126', state: {id: 'draft', label: 'Draft'}}),
    ]
    expect(contractRows(list, fmt).map((r) => r.overdue)).toEqual([true, false, false, false, true])
    expect(contractRows(list, {...fmt, today: '20261126'}).map((r) => r.overdue)).toEqual([false, false, false, false, false])
  })

  it('shows the nearest operation date and its overdue mark', () => {
    const [none, soon, late] = contractRows([contract('1'), contract('2', {notify_date: '20261130'}), contract('3', {notify_date: '20261120', notify_overdue: true})], fmt)
    expect([none!.notifyDate, none!.notifyOverdue]).toEqual(['', false])
    expect([soon!.notifyDate, soon!.notifyOverdue]).toEqual(['30.11.2026', false])
    expect([late!.notifyDate, late!.notifyOverdue]).toEqual(['20.11.2026', true])
  })

  it('shows empty dates and a missing counterparty as empty text', () => {
    const [row] = contractRows([contract('3', {date_start: '0', date_end: '0', counterparty: undefined})], fmt)
    expect(row).toMatchObject({dateStart: '', dateEnd: '', counterparty: ''})
  })
})

describe('operation rows', () => {
  beforeEach(() => setLanguage('en_US'))
  const f = {decimalSeparator: ',', dateTime: (s: string) => `dt${s}`}

  it('shows the net amount of a payout only and the posted flag of every operation', () => {
    const rows = operationRows([payout('5'), payout('6', {posted: true, ledger_batch_id: '9'}), history('4'), history('3', {posted: true})], f)
    expect(rows.map((r) => [r.id, r.operation, r.isPayout, r.posted, r.net])).toEqual([
      ['5', 'Payout', true, false, '870,00 $'],
      ['6', 'Payout', true, true, '870,00 $'],
      ['4', 'Open', false, false, ''],
      ['3', 'Open', false, true, ''],
    ])
    expect(rows[0]!.dateTime).toBe('dt20261105103000')
    expect(rows[0]!.note).toBe('note5')
  })

  it('shows the amount of a deposit operation', () => {
    const rows = operationRows([depositOp('7'), depositOp('8', {operation: {id: 'interest', label: 'I'}, amount: '1234'})], f)
    expect(rows.map((r) => [r.operation, r.net])).toEqual([['Top-up', '+500,00 $'], ['I', '12,34 $']])
  })

  it('signs the amount by its effect on the contract balance', () => {
    const op = (id: string, amount = '1234') => depositOp(id, {operation: {id, label: id}, amount})
    const capitalized = contractTerms(depositContract('1'))
    const batches = [op('topup'), op('withdraw'), op('interest'), op('drawdown'), loanPayment('5'), otherPayment('6'), payout('7'), history('8'), op('topup', '0')]
    const rows = operationRows(batches, {...f, terms: capitalized})
    expect(rows.map((r) => [r.net, r.sign])).toEqual([
      ['+12,34 $', 1], ['-12,34 $', -1], ['+12,34 $', 1], ['+12,34 $', 1], ['-800,00 $', -1], ['50,00 $', 0], ['870,00 $', 0], ['', 0], ['0,00 $', 1],
    ])
    // проценты без капитализации выплачиваются на счет зачисления: остаток вклада не меняют
    const plain = contractTerms(depositContract('1', {deposit: {...depositContract('1').deposit!, capitalization: false}}))
    expect(operationRows([op('interest')], {...f, terms: plain}).map((r) => [r.net, r.sign])).toEqual([['12,34 $', 0]])
  })

  it('gives the sign of an operation by its semantics', () => {
    expect(['topup', 'drawdown', 'withdraw', 'payment', 'other_payment', 'payout', 'open', undefined].map((id) => amountSign(id, false))).toEqual([1, 1, -1, -1, 0, 0, 0, 0])
    expect([amountSign('interest', true), amountSign('interest', false)]).toEqual([1, 0])
    // договор с поставщиком: платеж увеличивает баланс (аванс), возврат уменьшает, поставка направления не имеет
    expect(['payment', 'refund', 'delivery', 'other_payment'].map((id) => amountSign(id, false, 'vendor'))).toEqual([1, -1, 0, 0])
  })

  it('shows the lines total of a delivery and the signed amounts of the vendor payments', () => {
    const rows = operationRows([
      delivery('1', {amount: '0', vendor_lines: [vendorLine('1'), vendorLine('2', {amount: '950'})]}), vendorPayment('2'),
      vendorPayment('3', {operation: {id: 'refund', label: 'Refund'}, amount: '2500'}),
    ], f)
    expect(rows.map((r) => [r.net, r.sign])).toEqual([['20,00 $', 0], ['+100,00 $', 1], ['-25,00 $', -1]])
  })
})

describe('deposit rate', () => {
  it('converts the percent text to hundredths of a percent and back without float drift', () => {
    expect(rateValue('10,25', ',')).toBe('1025')
    expect(rateValue('0,07', ',')).toBe('7')
    expect(rateValue('1,1', ',')).toBe('110')
    expect(rateValue('16.3', '.')).toBe('1630')
    expect(rateValue('', ',')).toBe('0')
    expect(rateText('1025', ',')).toBe('10,25')
    expect(rateText('7', ',')).toBe('0,07')
    expect(rateText('1630', '.')).toBe('16.30')
  })
})

describe('contract dates', () => {
  it('converts between the API value and the text of the date field', () => {
    expect(apiDateText('20261105', 'DD.MM.YYYY')).toBe('05.11.2026')
    expect(apiDateText('0', 'DD.MM.YYYY')).toBe('')
    expect(dateTextToApi('05.11.2026', 'DD.MM.YYYY')).toBe('20261105')
    expect(dateTextToApi('  ', 'DD.MM.YYYY')).toBe('0')
    expect(apiDate('20261105')).toEqual(new Date(2026, 10, 5))
    expect(apiDate('0')).toBeUndefined()
    expect(dateToApi(new Date(2026, 0, 7, 23, 59))).toBe('20260107')
  })

  it('sends a value the backend rejects for unrecognised text instead of "no date"', () => {
    expect(dateTextToApi('31.02.2026', 'DD.MM.YYYY')).toBe('1')
    expect(dateTextToApi('abc', 'DD.MM.YYYY')).toBe('1')
  })
})

describe('contract filter', () => {
  it('turns the empty filter into a request without restrictions', () => {
    expect(toContractRequest(EMPTY_CONTRACT_FILTER)).toEqual({number: '', kind_id: '', state_id: '', counterparty_id: '0'})
  })

  it('passes the chosen values', () => {
    expect(toContractRequest({number: '12', kind: 'work', state: 'open', counterparty: '3'})).toEqual({number: '12', kind_id: 'work', state_id: 'open', counterparty_id: '3'})
  })
})
