import {beforeEach, describe, expect, it} from 'vitest'
import {setLanguage} from '@/i18n'
import {apiDateText, dateTextToApi} from './dates'
import {operationRows} from './operationRows'
import {contractRows} from './rows'
import {contract, history, payout} from './testData'
import {EMPTY_CONTRACT_FILTER, toContractRequest} from './filter'

const fmt = {codeSeparator: ':', dateFormat: 'DD.MM.YYYY'}

describe('contract rows', () => {
  beforeEach(() => setLanguage('en_US'))

  it('formats the row texts: labels from translations, counterparty code and name, dates in the DB format', () => {
    const [row] = contractRows([contract('7')], fmt)
    expect(row).toEqual({
      id: '7', kind: 'Work', state: 'Open', stateId: 'open', counterparty: 'A Alpha', currency: 'USD', dateStart: '01.11.2026', dateEnd: '31.12.2026', note: 'note7',
    })
  })

  it('follows the interface language and falls back to the backend label for an unknown id', () => {
    setLanguage('ru_RU')
    expect(contractRows([contract('1')], fmt)[0]).toMatchObject({kind: 'Работа', state: 'Открыт'})
    const unknown = contract('2', {kind: {id: 'x', label: 'Custom'}})
    expect(contractRows([unknown], fmt)[0]!.kind).toBe('Custom')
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
})

describe('contract dates', () => {
  it('converts between the API value and the text of the date field', () => {
    expect(apiDateText('20261105', 'DD.MM.YYYY')).toBe('05.11.2026')
    expect(apiDateText('0', 'DD.MM.YYYY')).toBe('')
    expect(dateTextToApi('05.11.2026', 'DD.MM.YYYY')).toBe('20261105')
    expect(dateTextToApi('  ', 'DD.MM.YYYY')).toBe('0')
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
