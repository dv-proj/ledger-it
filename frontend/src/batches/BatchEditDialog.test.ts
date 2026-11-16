import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {useEnums} from '@/enums/store'
import type {Batch, Violation} from '@/api/gen/ledger'
import {accountService, batchService, databaseService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import BatchEditDialog from './BatchEditDialog.vue'
import {accounts, batch, settings} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  accountService: {listKinds: vi.fn()},
  databaseService: {getSettings: vi.fn()},
  batchService: {listOperations: vi.fn(), saveBatch: vi.fn(), postBatch: vi.fn(), unpostBatch: vi.fn()},
}))

const mounted: VueWrapper[] = []
const mountDialog = async (b?: Batch) => {
  const w = mount(BatchEditDialog, {props: {batch: b, accounts}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const rows = (w: VueWrapper) => w.findAll('tbody tr.line')
const buttons = (w: VueWrapper) => w.findAll('footer .btn').map((b) => b.text())
const v = (field: string, key: string, params: Record<string, string> = {}): Violation => ({field, key, params, message: key})

// Заполняет строку: счет (полный код), затем сумма в Дт или Кт
async function fill(w: VueWrapper, index: number, code: string, side: 'debit' | 'credit', amount: string) {
  await rows(w)[index]!.find('input[role=combobox]').setValue(code)
  await rows(w)[index]!.findAll('input.amount')[side === 'debit' ? 0 : 1]!.setValue(amount)
}

describe('BatchEditDialog', () => {
  it('has resizable columns with a fixed delete column', async () => {
    const w = await mountDialog()
    expect(w.findAll('thead th.resizable')).toHaveLength(5)
    expect(w.findAll('thead .col-resizer')).toHaveLength(5)
    expect(w.findAll('colgroup col')).toHaveLength(6)
    expect(w.find('thead th.del').find('.col-resizer').exists()).toBe(false)
  })

  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    vi.mocked(accountService.listKinds).mockResolvedValue({kinds: [{id: 'assets', name: 'Assets', invert_sign: false}, {id: 'equity', name: 'Equity', invert_sign: true}, {id: 'income', name: 'Revenue', invert_sign: true}]})
    vi.mocked(batchService.listOperations).mockResolvedValue({operations: [{id: 'other', label: 'Other'}, {id: 'money_move', label: 'Money movement'}]})
    await useEnums().load()
    setLanguage('en_US')
    useDialogs().closeMessage()
    useDialogs().closeRates()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    await useShell().refreshSettings()
  })

  it('starts with the money_move operation, today and one empty row', async () => {
    const w = await mountDialog()
    expect((w.find('select').element as HTMLSelectElement).value).toBe('money_move')
    expect((w.findAll('.head input')[0]!.element as HTMLInputElement).value).toMatch(/^\d{2}\.\d{2}\.\d{4}$/)
    expect(rows(w)).toHaveLength(1)
    expect(buttons(w)).toEqual(['Save (Ctrl+Enter)', 'Post (F9)', 'Close'])
  })

  it('keeps exactly one empty row at the bottom and shows the currency of the account', async () => {
    const w = await mountDialog()
    await fill(w, 0, '10:01', 'debit', '5')
    expect(rows(w)).toHaveLength(2)
    expect(rows(w)[0]!.findAll('td')[1]!.text()).toBe('Cash')
    expect(rows(w)[0]!.findAll('td')[2]!.text()).toBe('USD')
    expect(rows(w)[1]!.findAll('td')[1]!.text()).toBe('')
    await fill(w, 1, '20', 'credit', '5')
    expect(rows(w)).toHaveLength(3)
    await rows(w)[2]!.find('input[role=combobox]').setValue('2')
    expect(rows(w)).toHaveLength(4)
    await rows(w)[2]!.find('input[role=combobox]').setValue('')
    expect(rows(w)).toHaveLength(3)
  })

  it('typing in debit clears credit and vice versa; input is limited to the currency digits', async () => {
    const w = await mountDialog()
    await fill(w, 0, '10:01', 'credit', '1,239')
    const inputs = () => rows(w)[0]!.findAll('input.amount').map((i) => (i.element as HTMLInputElement).value)
    expect(inputs()).toEqual(['', '1,23'])
    await rows(w)[0]!.findAll('input.amount')[0]!.setValue('7')
    expect(inputs()).toEqual(['7', ''])
    // валюта без дробной части (UZS): знаки дроби отбрасываются
    await rows(w)[0]!.find('input[role=combobox]').setValue('10:02')
    expect(inputs()[0]).not.toContain(',')
    await rows(w)[0]!.findAll('input.amount')[0]!.setValue('7,5')
    expect(inputs()[0]).not.toContain(',')
  })

  it('shows running totals per currency as an aid', async () => {
    const w = await mountDialog()
    await fill(w, 0, '10:01', 'debit', '10')
    await fill(w, 1, '20', 'credit', '4')
    const cells = w.findAll('table.totals tbody tr')[0]!.findAll('td').map((c) => c.text())
    expect(cells).toEqual(['USD', '10,00', '4,00', '6,00'])
  })

  it('saves signed amounts without empty rows and keeps the dialog open; a repeated save updates the same batch', async () => {
    const w = await mountDialog()
    await fill(w, 0, '10:01', 'debit', '10,5')
    await fill(w, 1, '20', 'credit', '10,5')
    vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('42'), violations: []})
    await w.find('footer .btn').trigger('click')
    await flushPromises()
    const first = vi.mocked(batchService.saveBatch).mock.calls[0]![0]
    expect(first).toMatchObject({id: '0', operation_id: 'money_move', lines: [{account_id: '2', amount: '1050'}, {account_id: '4', amount: '-1050'}]})
    expect(first.date_time).toMatch(/^\d{14}$/)
    expect(w.emitted('saved')![0]).toEqual(['42'])
    expect(w.emitted('close')).toBeUndefined()
    await w.find('footer .btn').trigger('click')
    await flushPromises()
    expect(vi.mocked(batchService.saveBatch).mock.calls[1]![0].id).toBe('42')
  })

  it('Ctrl+Enter saves', async () => {
    const w = await mountDialog()
    vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('5'), violations: []})
    await w.find('.batch-form').trigger('keydown', {key: 'Enter', ctrlKey: true})
    await flushPromises()
    expect(batchService.saveBatch).toHaveBeenCalledTimes(1)
  })

  it('removes the current row with Ctrl+Delete and the row button', async () => {
    const w = await mountDialog()
    await fill(w, 0, '10:01', 'debit', '1')
    await fill(w, 1, '20', 'credit', '1')
    await rows(w)[0]!.find('input[role=combobox]').trigger('focusin')
    await w.find('.batch-form').trigger('keydown', {key: 'Delete', ctrlKey: true})
    expect(rows(w)).toHaveLength(2)
    expect((rows(w)[0]!.find('input[role=combobox]').element as HTMLInputElement).value).toBe('20')
    await rows(w)[0]!.find('.row-del').trigger('click')
    expect(rows(w)).toHaveLength(1)
  })

  it('posts: saves first, then posts, then closes', async () => {
    const w = await mountDialog()
    await fill(w, 0, '10:01', 'debit', '1')
    vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('9'), violations: []})
    vi.mocked(batchService.postBatch).mockResolvedValue({batch: batch('9', {posted: true}), violations: []})
    await w.find('.batch-form').trigger('keydown', {key: 'F9'})
    await flushPromises()
    expect(batchService.saveBatch).toHaveBeenCalledTimes(1)
    expect(batchService.postBatch).toHaveBeenCalledWith({id: '9'})
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('maps line violations to the rows by the sent index and shows general ones above the buttons', async () => {
    const w = await mountDialog()
    // строки 0 и 2 заполнены, 1 очищена: в запросе они имеют индексы 0 и 1
    await fill(w, 0, '10:01', 'debit', '1')
    await fill(w, 1, '20', 'credit', '5')
    await fill(w, 2, '20', 'credit', '5')
    await rows(w)[1]!.find('input[role=combobox]').setValue('')
    await rows(w)[1]!.findAll('input.amount')[1]!.setValue('')
    await rows(w)[2]!.findAll('input.amount')[1]!.setValue('0')
    expect(rows(w)).toHaveLength(4)
    vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('9'), violations: []})
    vi.mocked(batchService.postBatch).mockResolvedValue({
      batch: undefined,
      violations: [v('lines[1].amount', 'error.batch_amount_zero'), v('lines[0].account_id', 'error.batch_account_required'), v('lines', 'error.batch_lines_required')],
    })
    await w.find('.batch-form').trigger('keydown', {key: 'F9'})
    await flushPromises()
    const sent = vi.mocked(batchService.saveBatch).mock.calls[0]![0].lines
    expect(sent).toHaveLength(2)
    const errors = rows(w).map((r) => r.findAll('.cell-error').map((e) => e.text()))
    expect(errors[0]).toEqual(['Choose an account.'])
    expect(errors[1]).toEqual([])
    expect(errors[2]).toEqual(['The amount must not be zero.'])
    expect(w.find('.errors').text()).toBe('Add at least one entry line.')
    expect(w.emitted('close')).toBeUndefined()
    // правка поля снимает его ошибку
    await rows(w)[2]!.findAll('input.amount')[1]!.setValue('3')
    expect(rows(w)[2]!.findAll('.cell-error')).toHaveLength(0)
  })

  it('a rate conflict shows the message with the pair and a button opening the rates window', async () => {
    const w = await mountDialog()
    await fill(w, 0, '10:01', 'debit', '1')
    vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('9'), violations: []})
    vi.mocked(batchService.postBatch).mockResolvedValue({
      batch: undefined,
      violations: [v('lines', 'error.batch_rate_conflict', {
        from: 'USD', to: 'UZS', date_time: '20261105103000', existing_from_amount: '100', existing_to_amount: '1000', new_from_amount: '100', new_to_amount: '2000',
      })],
    })
    await w.findAll('footer .btn')[1]!.trigger('click')
    await flushPromises()
    expect(w.find('.errors').text()).toContain('USD / UZS')
    await w.find('.errors-actions .btn').trigger('click')
    expect(useDialogs().ratesOpen.value).toBe(true)
    useDialogs().closeRates()
  })

  it('opens a posted operation read-only; unpost switches the same dialog to edit mode', async () => {
    const w = await mountDialog(batch('7', {posted: true}))
    expect(w.find('header').text()).toBe('GL entry (posted)')
    expect(buttons(w)).toEqual(['Unpost (Shift+F9)', 'Close'])
    expect(rows(w)).toHaveLength(2)
    expect(w.findAll('tbody input')).toHaveLength(0)
    expect(w.findAll('.head input').every((i) => i.attributes('readonly') !== undefined)).toBe(true)
    expect(rows(w)[0]!.findAll('td').map((c) => c.text())).toEqual(['10:01', 'Cash', 'USD', '10,50', '', ''])
    // F9 и Ctrl+Enter в режиме просмотра ничего не делают
    await w.find('.batch-form').trigger('keydown', {key: 'F9'})
    await w.find('.batch-form').trigger('keydown', {key: 'Enter', ctrlKey: true})
    await flushPromises()
    expect(batchService.saveBatch).not.toHaveBeenCalled()
    expect(batchService.postBatch).not.toHaveBeenCalled()

    vi.mocked(batchService.unpostBatch).mockResolvedValue({
      batch: batch('7', {lines: [...batch('7').lines, {id: '3', account_id: '3', account_full_code: '10~02', account_name: 'Som', currency: {id: 'UZS', symbol: '', name: 'Som', denom: 1}, amount: '5'}]}),
      violations: [],
    })
    await w.find('.batch-form').trigger('keydown', {key: 'F9', shiftKey: true})
    await flushPromises()
    expect(batchService.unpostBatch).toHaveBeenCalledWith({id: '7'})
    expect(w.find('header').text()).toBe('GL entry')
    expect(buttons(w)).toEqual(['Save (Ctrl+Enter)', 'Post (F9)', 'Close'])
    // три проводки (в том числе добавленная при проведении) и пустая строка
    expect(rows(w)).toHaveLength(4)
    expect(rows(w)[2]!.findAll('input.amount')[0]!.element).toHaveProperty('value', '5')
    expect(w.emitted('saved')![0]).toEqual(['7'])
    expect(w.emitted('close')).toBeUndefined()
  })

  it('shows unpost violations in the posted view', async () => {
    const w = await mountDialog(batch('7', {posted: true}))
    vi.mocked(batchService.unpostBatch).mockResolvedValue({batch: undefined, violations: [v('', 'error.batch_not_posted')]})
    await w.find('footer .btn').trigger('click')
    await flushPromises()
    expect(w.find('.errors').text()).toBe('The operation is not posted.')
    expect(w.find('header').text()).toBe('GL entry (posted)')
  })
})
