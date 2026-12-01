import {describe, expect, it, vi} from 'vitest'
import {batch} from '@/batches/testData'
import {exchange} from '@/exchanges/testData'
import {translate} from '@/i18n'
import {inventLine, journal} from '@/invent/testData'
import {purch, purchLine} from '@/purch/testData'
import {sales} from '@/sales/testData'
import {
  batchDuplicateInput, DUPLICATE_VIOLATIONS_TITLE, duplicateNote, exchangeDuplicateInput, inventDuplicateInput, NOTE_SEPARATOR, purchDuplicateInput, runDuplicate,
  salesDuplicateInput,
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
    const j = journal('7', {operation: {id: 'writeoff', label: 'Write-off'}, ledger_batch_id: '9', posted: true, lines: [inventLine('1', {analytic_set: {id: '3', code: 'L', name: 'Line'}})]})
    expect(inventDuplicateInput(j, 'n')).toEqual({
      date_time: '0', note: 'n', operation_id: 'writeoff', analytic_set_id: '1', from_location_id: '0', to_location_id: '1', from_account_id: '4', to_account_id: '0', amount_sum: '1050', currency_id: 'USD',
      lines: [{item_id: '5', qty: '2500', amount: '1050', analytic_set_id: '3'}],
    })
  })

  it('copies purchase, sales, exchange and GL entry fields', () => {
    expect(purchDuplicateInput(purch('1'), 'n')).toMatchObject({date_time: '0', note: 'n', analytic_set_id: '1', location_id: '1', account_id: '4', location_amount: '1050', lines: [{item_id: '5', expensed: false, analytic_set_id: '0'}]})
    expect(purchDuplicateInput(purch('1', {lines: [purchLine('1', {analytic_set: {id: '3', code: 'L', name: 'Line'}})]}), 'n').lines[0]!.analytic_set_id).toBe('3')
    expect(salesDuplicateInput(sales('1'), 'n')).toEqual({date_time: '0', note: 'n', analytic_set_id: '1', location_id: '1', account_id: '4', location_amount: '1050',
      lines: [{item_id: '5', qty: '2500', amount: '1050'}]})
    expect(exchangeDuplicateInput(exchange('1'), 'n')).toEqual({date_time: '0', note: 'n', analytic_set_id: '0', from_account_id: '2', from_amount: '1050', to_account_id: '3', to_amount: '130000'})
    expect(batchDuplicateInput(batch('1'), 'n')).toMatchObject({id: '0', date_time: '0', notes: 'n', operation_id: 'general', lines: [{account_id: '2', amount: '1050', analytic_set_id: '0'}, {account_id: '4', amount: '-1050'}]})
  })

  it('copies the lots of the batch lines as they are, receipts and expenses alike, and does not ask to create lots', () => {
    const lines = [{...batch('1').lines[0]!, qty: '2000', item_lot_id: '31'}, {...batch('1').lines[1]!, qty: '-500', item_lot_id: '12'}, {...batch('1').lines[1]!, item_lot_id: '0'}]
    const input = batchDuplicateInput(batch('1', {lines}), 'n')
    expect(input.lines.map((l) => l.item_lot_id)).toEqual(['31', '12', '0'])
    expect(input.create_lots).toBe(false)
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
