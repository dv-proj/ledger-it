import {describe, expect, it, vi} from 'vitest'
import {batch} from '@/batches/testData'
import {exchange} from '@/exchanges/testData'
import {translate} from '@/i18n'
import {journal} from '@/invent/testData'
import {payout} from '@/contract/testData'
import {purch} from '@/purch/testData'
import {sales} from '@/sales/testData'
import {
  batchDuplicateInput, DUPLICATE_VIOLATIONS_TITLE, duplicateNote, exchangeDuplicateInput, inventDuplicateInput, NOTE_SEPARATOR, purchDuplicateInput, runDuplicate,
  payoutDuplicateInput, salesDuplicateInput,
} from './duplicate'

const src = {id: '12', dateTime: '05.11.2026 10:30', note: ''}
const en = (key: string, params?: Record<string, string | number>) => translate('en_US', key, params)
const ru = (key: string, params?: Record<string, string | number>) => translate('ru_RU', key, params)

describe('duplicateNote', () => {
  it('builds the note of a document copy in both languages', () => {
    expect(duplicateNote(src, en)).toBe('Duplicate of operation 12 dated 05.11.2026 10:30')
    expect(duplicateNote(src, ru)).toBe('Дублирование операции 12 от 05.11.2026 10:30')
  })

  it('adds the document type for GL entries', () => {
    expect(duplicateNote({...src, type: 'Purchase'}, en)).toBe('Duplicate of operation 12 (Purchase) dated 05.11.2026 10:30')
    expect(duplicateNote({...src, type: 'Закупка'}, ru)).toBe('Дублирование операции 12 (Закупка) от 05.11.2026 10:30')
  })

  it('keeps the own note of the original after the generated text', () => {
    expect(duplicateNote({...src, note: ' paid in cash '}, en)).toBe(`Duplicate of operation 12 dated 05.11.2026 10:30${NOTE_SEPARATOR}paid in cash`)
    expect(duplicateNote({...src, note: '   '}, en)).toBe('Duplicate of operation 12 dated 05.11.2026 10:30')
  })
})

describe('duplicate inputs', () => {
  it('copies an invent journal with its operation type and takes the current moment', () => {
    const j = journal('7', {operation: {id: 'writeoff', label: 'Write-off'}, ledger_batch_id: '9', posted: true})
    expect(inventDuplicateInput(j, 'n')).toEqual({
      date_time: '0', note: 'n', operation_id: 'writeoff', counterparty_id: '1', from_location_id: '0', to_location_id: '1', from_account_id: '4', to_account_id: '0', amount_sum: '1050',
      lines: [{item_id: '5', qty: '2500', amount: '1050', account_id: '2'}],
    })
  })

  it('copies purchase, sales, exchange and GL entry fields', () => {
    expect(purchDuplicateInput(purch('1'), 'n')).toMatchObject({date_time: '0', note: 'n', counterparty_id: '1', location_id: '1', account_id: '4', amount_sum: '1050', lines: [{item_id: '5', expensed: false}]})
    expect(salesDuplicateInput(sales('1'), 'n')).toMatchObject({date_time: '0', note: 'n', location_id: '1', account_id: '4'})
    expect(exchangeDuplicateInput(exchange('1'), 'n')).toEqual({date_time: '0', note: 'n', counterparty_id: '0', from_account_id: '2', from_amount: '1050', to_account_id: '3', to_amount: '130000'})
    expect(batchDuplicateInput(batch('1'), 'n')).toMatchObject({id: '0', date_time: '0', notes: 'n', operation_id: 'general', lines: [{account_id: '2', amount: '1050', counterparty_id: '0'}, {account_id: '4', amount: '-1050'}]})
  })
})

describe('payoutDuplicateInput', () => {
  it('copies a payout with positive amounts, keeps the line accounts and takes the current moment', () => {
    expect(payoutDuplicateInput(payout('3', {posted: true, ledger_batch_id: '9'}), 'n')).toEqual({
      date_time: '0', note: 'n', account_id: '4',
      lines: [{salary_account_id: '1', account_id: '2', counterparty_id: '0', amount: '100000'}, {salary_account_id: '2', account_id: '4', counterparty_id: '3', amount: '13000'}],
    })
  })

  it('sends 0 for a payout without the payout account', () => {
    expect(payoutDuplicateInput(payout('3', {account: undefined, lines: []}), 'n')).toEqual({date_time: '0', note: 'n', account_id: '0', lines: []})
  })
})

describe('runDuplicate', () => {
  const handlers = () => ({showViolations: vi.fn(), showError: vi.fn(), reload: vi.fn().mockResolvedValue(undefined)})

  it('reloads the list selecting the new document', async () => {
    const h = handlers()
    await runDuplicate(async () => ({id: '5', violations: []}), h)
    expect(h.reload).toHaveBeenCalledWith('5')
  })

  it('shows violations and does not reload', async () => {
    const h = handlers()
    const vs = [{field: 'lines', key: 'error.x', params: {}, message: 'x'}]
    await runDuplicate(async () => ({id: undefined, violations: vs}), h)
    expect(h.showViolations).toHaveBeenCalledWith(DUPLICATE_VIOLATIONS_TITLE, vs)
    expect(h.reload).not.toHaveBeenCalled()
  })

  it('shows an RPC error', async () => {
    const h = handlers()
    const err = new Error('boom')
    await runDuplicate(() => Promise.reject(err), h)
    expect(h.showError).toHaveBeenCalledWith(err)
    expect(h.reload).not.toHaveBeenCalled()
  })
})
