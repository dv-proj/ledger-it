import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {useEnums} from '@/enums/store'
import type {Account, Batch, Counterparty, Violation} from '@/api/gen/ledger'
import {accountService, batchService, databaseService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import BatchEditDialog from './BatchEditDialog.vue'
import {acc} from '@/accounts/testData'
import {accounts, batch, counterparties, line, settings, usd, uzs} from './testData'
import {optionsOf} from '@/components/comboTest'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  accountService: {listKinds: vi.fn()},
  databaseService: {getSettings: vi.fn()},
  batchService: {listOperations: vi.fn(), saveBatch: vi.fn(), postBatch: vi.fn(), unpostBatch: vi.fn()},
}))

const mounted: VueWrapper[] = []
const mountDialog = async (b?: Batch, list: Account[] = accounts, cps: Counterparty[] = counterparties) => {
  const w = mount(BatchEditDialog, {props: {batch: b, accounts: list, counterparties: cps}, attachTo: document.body})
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
    expect(w.findAll('thead th.resizable')).toHaveLength(6)
    expect(w.findAll('thead .col-resizer')).toHaveLength(6)
    expect(w.findAll('colgroup col')).toHaveLength(7)
    expect(w.find('thead th.del').find('.col-resizer').exists()).toBe(false)
  })

  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    vi.mocked(accountService.listKinds).mockResolvedValue({kinds: [{id: 'assets', name: 'Assets', invert_sign: false}, {id: 'equity', name: 'Equity', invert_sign: true}, {id: 'income', name: 'Revenue', invert_sign: true}]})
    vi.mocked(batchService.listOperations).mockResolvedValue({operations: [{id: 'other', label: 'Other'}, {id: 'money_move', label: 'Money movement'}, {id: 'currency_exchange', label: 'Currency exchange'}]})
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
    expect(rows(w)[0]!.findAll('td').map((c) => c.text())).toEqual(['10:01', 'Cash', 'USD', '', '10,50', '', ''])
    // F9 и Ctrl+Enter в режиме просмотра ничего не делают
    await w.find('.batch-form').trigger('keydown', {key: 'F9'})
    await w.find('.batch-form').trigger('keydown', {key: 'Enter', ctrlKey: true})
    await flushPromises()
    expect(batchService.saveBatch).not.toHaveBeenCalled()
    expect(batchService.postBatch).not.toHaveBeenCalled()

    vi.mocked(batchService.unpostBatch).mockResolvedValue({
      batch: batch('7', {lines: [...batch('7').lines, {id: '3', account_id: '3', account_full_code: '10~02', account_name: 'Som', currency: {id: 'UZS', symbol: '', name: 'Som', denom: 1}, amount: '5', counterparty: undefined}]}),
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

  describe('counterparty column', () => {
    // 10:01 (id 2) требует контрагента, 20 (id 4) - нет
    const flagged = [
      acc('1', '0', 0, {code: '10', has_children: true}),
      acc('2', '1', 1, {code: '01', name: 'Cash', counterparty_required_effective: true}),
      acc('3', '1', 1, {code: '02', name: 'Som', currency: uzs}),
      acc('4', '0', 0, {code: '20', name: 'Bank'}),
    ]
    const cpInput = (w: VueWrapper, index: number) => rows(w)[index]!.findAll('input[role=combobox]')[1]!
    const open = async (...args: Parameters<typeof mountDialog>) => mountDialog(args[0], args[1] ?? flagged, args[2])

    it('is disabled until an account is chosen and hints "required" or "not used" from the effective flag', async () => {
      const w = await open()
      expect(w.findAll('thead th.resizable').map((h) => h.text())).toContain('Counterparty')
      expect(cpInput(w, 0).attributes('disabled')).toBeDefined()
      await rows(w)[0]!.find('input[role=combobox]').setValue('10:01')
      expect(cpInput(w, 0).attributes('disabled')).toBeUndefined()
      expect(cpInput(w, 0).attributes('placeholder')).toBe('required')
      await rows(w)[0]!.find('input[role=combobox]').setValue('20')
      expect(cpInput(w, 0).attributes('placeholder')).toBe('not used')
      await rows(w)[0]!.find('input[role=combobox]').setValue('')
      expect(cpInput(w, 0).attributes('disabled')).toBeDefined()
    })

    it('offers the tree by full code and name and sends the chosen id (unknown text as an unknown id)', async () => {
      const w = await open()
      await fill(w, 0, '10:01', 'debit', '5')
      await fill(w, 1, '20', 'credit', '5')
      await cpInput(w, 0).setValue('a')
      await rows(w)[0]!.findAll('.combo')[1]!.find('button.arrow').trigger('click')
      expect(optionsOf(rows(w)[0]!.findAll('.combo')[1]!)).toEqual(['AAlpha', 'A:1Alpha one', 'BBeta'])
      await cpInput(w, 0).setValue('a:1')
      await cpInput(w, 1).setValue('nope')
      vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('9'), violations: []})
      await w.find('footer .btn').trigger('click')
      await flushPromises()
      expect(vi.mocked(batchService.saveBatch).mock.calls[0]![0].lines).toEqual([
        {account_id: '2', amount: '500', counterparty_id: '2'}, {account_id: '4', amount: '-500', counterparty_id: '-1'},
      ])
    })

    it('shows the violations from the API at the counterparty cell and clears them on edit', async () => {
      const w = await open()
      await fill(w, 0, '10:01', 'debit', '5')
      vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('9'), violations: []})
      vi.mocked(batchService.postBatch).mockResolvedValue({batch: undefined, violations: [v('lines[0].counterparty_id', 'error.batch_counterparty_required')]})
      await w.find('.batch-form').trigger('keydown', {key: 'F9'})
      await flushPromises()
      expect(rows(w)[0]!.find('.cell-error').text()).toBe('Choose a counterparty: the account requires one.')
      await cpInput(w, 0).setValue('b')
      expect(rows(w)[0]!.findAll('.cell-error')).toHaveLength(0)
    })

    it('loads the counterparty of saved lines and shows it read-only in a posted operation', async () => {
      const lines = [{...line('1', '2', '10~01', '1050'), counterparty: {id: '2', full_code: 'A:1', name: 'Alpha one'}}, line('2', '4', '20', '-1050')]
      const w = await open(batch('7', {posted: true, lines}))
      expect(rows(w)[0]!.findAll('td')[3]!.text()).toBe('A:1')
      expect(rows(w)[1]!.findAll('td')[3]!.text()).toBe('')
      w.unmount()
      const e = await open(batch('7', {lines}))
      expect((cpInput(e, 0).element as HTMLInputElement).value).toBe('A:1')
    })

    describe('default counterparty', () => {
      const ref = (id: string, code: string) => ({id, full_code: code, name: 'n' + id})
      const withDefaults = [
        acc('1', '0', 0, {code: '10', has_children: true}),
        acc('2', '1', 1, {code: '01', name: 'Cash', counterparty_required_effective: true, default_counterparty_effective: ref('1', 'A')}),
        acc('3', '1', 1, {code: '02', name: 'Som', currency: uzs, counterparty_required_effective: true, default_counterparty_effective: ref('3', 'B')}),
        acc('4', '0', 0, {code: '20', name: 'Bank', counterparty_required_effective: true}),
        acc('5', '0', 0, {code: '30', name: 'Not used', default_counterparty_effective: ref('1', 'A')}),
      ]
      const acct = (w: VueWrapper, i: number) => rows(w)[i]!.find('input[role=combobox]')
      const cpValue = (w: VueWrapper, i: number) => (cpInput(w, i).element as HTMLInputElement).value

      it('fills an empty cell when the account is chosen, only if the account requires a counterparty', async () => {
        const w = await open(undefined, withDefaults)
        await acct(w, 0).setValue('10:01')
        expect(cpValue(w, 0)).toBe('A')
        await acct(w, 1).setValue('30')
        expect(cpValue(w, 1)).toBe('')
      })

      it('replaces only an auto-filled value when the account changes', async () => {
        const w = await open(undefined, withDefaults)
        await acct(w, 0).setValue('10:01')
        await acct(w, 0).setValue('10:02')
        expect(cpValue(w, 0)).toBe('B')
        await acct(w, 0).setValue('20')
        expect(cpValue(w, 0)).toBe('')
      })

      it('keeps a value the user entered or edited', async () => {
        const w = await open(undefined, withDefaults)
        await cpInput(w, 0).setValue('')
        await acct(w, 0).setValue('10:01')
        await cpInput(w, 0).setValue('A:1')
        await acct(w, 0).setValue('10:02')
        expect(cpValue(w, 0)).toBe('A:1')
        await acct(w, 1).setValue('10:01')
        await cpInput(w, 1).setValue('')
        expect(cpValue(w, 1)).toBe('')
        await acct(w, 1).setValue('10:02')
        expect(cpValue(w, 1)).toBe('B')
      })

      it('sends the filled counterparty id', async () => {
        const w = await open(undefined, withDefaults)
        await fill(w, 0, '10:01', 'debit', '5')
        await fill(w, 1, '20', 'credit', '5')
        await cpInput(w, 1).setValue('B')
        vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('9'), violations: []})
        await w.find('footer .btn').trigger('click')
        await flushPromises()
        expect(vi.mocked(batchService.saveBatch).mock.calls[0]![0].lines).toEqual([
          {account_id: '2', amount: '500', counterparty_id: '1'}, {account_id: '4', amount: '-500', counterparty_id: '3'},
        ])
      })

      it('fills the sides of a currency exchange', async () => {
        const w = await open(undefined, withDefaults)
        await w.find('select').setValue('currency_exchange')
        const side = (id: string) => w.find(`[data-side=${id}]`)
        await side('give').find('input[role=combobox]').setValue('10:01')
        expect((side('give').findAll('input[role=combobox]')[1]!.element as HTMLInputElement).value).toBe('A')
        await side('give').findAll('input[role=combobox]')[1]!.setValue('B')
        await side('give').find('input[role=combobox]').setValue('10:02')
        expect((side('give').findAll('input[role=combobox]')[1]!.element as HTMLInputElement).value).toBe('B')
        await side('receive').find('input[role=combobox]').setValue('10:02')
        expect((side('receive').findAll('input[role=combobox]')[1]!.element as HTMLInputElement).value).toBe('B')
      })
    })

    it('is available for both sides of a currency exchange', async () => {
      const w = await open()
      await w.find('select').setValue('currency_exchange')
      const side = (id: string) => w.find(`[data-side=${id}]`)
      const cp = (id: string) => side(id).findAll('input[role=combobox]')[1]!
      expect(cp('give').attributes('disabled')).toBeDefined()
      await side('give').find('input[role=combobox]').setValue('10:01')
      await side('give').find('input.amount').setValue('1')
      await side('receive').find('input[role=combobox]').setValue('10:02')
      await side('receive').find('input.amount').setValue('5')
      await cp('give').setValue('B')
      vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('9'), violations: []})
      await w.find('footer .btn').trigger('click')
      await flushPromises()
      expect(vi.mocked(batchService.saveBatch).mock.calls[0]![0].lines).toEqual([
        {account_id: '2', amount: '-100', counterparty_id: '3'}, {account_id: '3', amount: '5', counterparty_id: '0'},
      ])
    })
  })

  describe('currency exchange', () => {
    // 10:01 USD (id 2), 10:02 UZS (id 3), 20 USD (id 4), TR - торговый счет UZS (id 9)
    const withTrading = [...accounts, acc('9', '0', 0, {code: 'TR', name: 'Trading UZS', currency: uzs, is_trading: true})]
    const exchangeBatch = (over: Partial<Batch> = {}) => batch('8', {
      operation: {id: 'currency_exchange', label: 'Currency exchange'},
      lines: [line('1', '2', '10~01', '-1000'), line('2', '3', '10~02', '12000', uzs)], ...over,
    })
    const side = (w: VueWrapper, id: 'give' | 'receive') => w.find(`[data-side=${id}]`)
    async function fillSide(w: VueWrapper, id: 'give' | 'receive', code: string, amount: string) {
      await side(w, id).find('input[role=combobox]').setValue(code)
      await side(w, id).find('input.amount').setValue(amount)
    }
    const chooseOperation = async (w: VueWrapper, id: string) => w.find('select').setValue(id)

    it('replaces the grid with the give/receive form for the exchange type and back', async () => {
      const w = await mountDialog()
      expect(w.find('.exchange').exists()).toBe(false)
      await chooseOperation(w, 'currency_exchange')
      expect(w.find('.exchange').exists()).toBe(true)
      expect(w.find('table.grid').exists()).toBe(false)
      expect(w.find('table.totals').exists()).toBe(false)
      expect(side(w, 'give').find('.side-label').text()).toBe('Give')
      expect(side(w, 'receive').find('.side-label').text()).toBe('Receive')
      await chooseOperation(w, 'money_move')
      expect(w.find('table.grid').exists()).toBe(true)
      expect(rows(w)).toHaveLength(1)
    })

    it('converts the lines when switching the type if they fit, otherwise keeps the grid', async () => {
      const w = await mountDialog()
      await fill(w, 0, '10:01', 'credit', '10')
      await fill(w, 1, '10:02', 'debit', '120')
      await chooseOperation(w, 'currency_exchange')
      expect((side(w, 'give').find('input[role=combobox]').element as HTMLInputElement).value).toBe('10:01')
      expect((side(w, 'give').find('input.amount').element as HTMLInputElement).value).toBe('10')
      expect((side(w, 'receive').find('input.amount').element as HTMLInputElement).value).toBe('120')
      expect(side(w, 'receive').find('.side-currency').text()).toBe('UZS')
      await chooseOperation(w, 'money_move')
      expect(rows(w)).toHaveLength(3)
      expect(rows(w)[0]!.findAll('input.amount')[1]!.element).toHaveProperty('value', '10')
      expect(rows(w)[1]!.findAll('input.amount')[0]!.element).toHaveProperty('value', '120')

      // три строки форме не подходят: остается сетка
      await fill(w, 2, '20', 'debit', '1')
      await chooseOperation(w, 'currency_exchange')
      expect(w.find('.exchange').exists()).toBe(false)
      expect(rows(w)).toHaveLength(4)
    })

    it('shows the rate preview once both rows are filled with different currencies', async () => {
      const w = await mountDialog()
      await chooseOperation(w, 'currency_exchange')
      await fillSide(w, 'give', '10:01', '1')
      expect(w.find('.rate-preview').exists()).toBe(false)
      await fillSide(w, 'receive', '10:02', '12000')
      expect(w.find('.rate-preview').text()).toBe('Rate: 1 USD = 12000 UZS')
      await fillSide(w, 'receive', '20', '1,1')
      expect(w.find('.rate-preview').exists()).toBe(false)
    })

    it('limits amounts to the currency digits', async () => {
      const w = await mountDialog()
      await chooseOperation(w, 'currency_exchange')
      await fillSide(w, 'give', '10:01', '1,234')
      await fillSide(w, 'receive', '10:02', '5,5')
      expect((side(w, 'give').find('input.amount').element as HTMLInputElement).value).toBe('1,23')
      expect((side(w, 'receive').find('input.amount').element as HTMLInputElement).value).toBe('55')
    })

    it('does not offer trading accounts in the picker, but a typed trading code reaches the backend', async () => {
      const w = await mountDialog(undefined, withTrading)
      await rows(w)[0]!.find('.combo button.arrow').trigger('click')
      const offered = () => optionsOf(rows(w)[0]!.find('.combo'), '.value')
      expect(offered()).not.toContain('TR')
      expect(offered()).toContain('20')
      await chooseOperation(w, 'currency_exchange')
      await side(w, 'give').find('.combo button.arrow').trigger('click')
      expect(optionsOf(side(w, 'give').find('.combo'), '.value')).not.toContain('TR')
      await fillSide(w, 'give', '10:01', '1')
      await fillSide(w, 'receive', 'TR', '5')
      vi.mocked(batchService.saveBatch).mockResolvedValue({batch: undefined, violations: [v('lines[1].account_id', 'error.batch_trading_account_forbidden')]})
      await w.find('footer .btn').trigger('click')
      await flushPromises()
      expect(vi.mocked(batchService.saveBatch).mock.calls[0]![0].lines[1]).toEqual({account_id: '9', amount: '5', counterparty_id: '0'})
      expect(side(w, 'receive').find('.cell-error').text()).toContain('Trading accounts cannot be used')
      expect(side(w, 'give').findAll('.cell-error')).toHaveLength(0)
    })

    it('saves give as a negative and receive as a positive line; Ctrl+Enter saves, F9 posts', async () => {
      const w = await mountDialog()
      await chooseOperation(w, 'currency_exchange')
      await fillSide(w, 'give', '10:01', '10')
      await fillSide(w, 'receive', '10:02', '120')
      vi.mocked(batchService.saveBatch).mockResolvedValue({batch: exchangeBatch(), violations: []})
      await w.find('.batch-form').trigger('keydown', {key: 'Enter', ctrlKey: true})
      await flushPromises()
      expect(vi.mocked(batchService.saveBatch).mock.calls[0]![0]).toMatchObject({
        id: '0', operation_id: 'currency_exchange', lines: [{account_id: '2', amount: '-1000', counterparty_id: '0'}, {account_id: '3', amount: '120', counterparty_id: '0'}],
      })
      vi.mocked(batchService.postBatch).mockResolvedValue({batch: exchangeBatch({posted: true}), violations: []})
      await w.find('.batch-form').trigger('keydown', {key: 'F9'})
      await flushPromises()
      expect(batchService.postBatch).toHaveBeenCalledWith({id: '8'})
      expect(vi.mocked(batchService.saveBatch).mock.calls[1]![0].id).toBe('8')
      expect(w.emitted('close')).toHaveLength(1)
    })

    it('maps violations to the sent row and shows the "lines" ones in the general area', async () => {
      const w = await mountDialog()
      await chooseOperation(w, 'currency_exchange')
      // отправляется только "получаю": в запросе оно имеет индекс 0
      await fillSide(w, 'receive', '10:02', '5')
      vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('9'), violations: []})
      vi.mocked(batchService.postBatch).mockResolvedValue({
        batch: undefined, violations: [v('lines[0].amount', 'error.batch_amount_zero'), v('lines', 'error.batch_exchange_currencies')],
      })
      await w.find('.batch-form').trigger('keydown', {key: 'F9'})
      await flushPromises()
      expect(vi.mocked(batchService.saveBatch).mock.calls[0]![0].lines).toEqual([{account_id: '3', amount: '5', counterparty_id: '0'}])
      expect(side(w, 'receive').find('.cell-error').text()).toBe('The amount must not be zero.')
      expect(side(w, 'give').findAll('.cell-error')).toHaveLength(0)
      expect(w.find('.errors').text()).toBe('A currency exchange must involve exactly two currencies.')
      await side(w, 'receive').find('input.amount').setValue('6')
      expect(side(w, 'receive').findAll('.cell-error')).toHaveLength(0)
    })

    it('opens a saved exchange in the form and shows the service lines read-only', async () => {
      const service = line('3', '9', 'TR', '-12000', uzs)
      const w = await mountDialog(exchangeBatch({lines: [...exchangeBatch().lines, service, line('4', '9', 'TR', '1000', usd)]}), withTrading)
      expect(side(w, 'give').find('input[role=combobox]').element).toHaveProperty('value', '10:01')
      expect(w.findAll('.service-lines tbody tr')).toHaveLength(2)
      expect(w.find('.service').text()).toContain('created and replaced automatically')
      expect(w.findAll('.service input')).toHaveLength(0)
    })

    it('shows a posted exchange read-only with its service lines and keeps the unpost button', async () => {
      const posted = exchangeBatch({posted: true, lines: [...exchangeBatch().lines, line('3', '9', 'TR', '-12000', uzs)]})
      const w = await mountDialog(posted, withTrading)
      expect(buttons(w)).toEqual(['Unpost (Shift+F9)', 'Close'])
      expect(w.findAll('tbody input')).toHaveLength(0)
      expect(w.find('.exchange').findAll('input')).toHaveLength(0)
      expect(side(w, 'give').text()).toContain('10:01')
      expect(side(w, 'receive').find('.side-amount').text()).toBe('12000')
      expect(w.findAll('.service-lines tbody tr')[0]!.findAll('td').map((c) => c.text())).toEqual(['TR', 'n9', 'UZS', '', '12000'])
      await w.find('.batch-form').trigger('keydown', {key: 'Enter', ctrlKey: true})
      expect(batchService.saveBatch).not.toHaveBeenCalled()
    })

    it('uses the generic grid for an exchange of another shape and for money_move with trading lines', async () => {
      const three = exchangeBatch({lines: [...exchangeBatch().lines, line('3', '4', '20', '5')]})
      const w = await mountDialog(three, withTrading)
      expect(w.find('.exchange').exists()).toBe(false)
      expect(rows(w)).toHaveLength(4)
      const move = batch('5', {lines: [line('1', '2', '10~01', '5'), line('2', '4', '20', '-5'), line('3', '9', 'TR', '1', uzs)]})
      const w2 = await mountDialog(move, withTrading)
      expect(rows(w2)).toHaveLength(3)
      expect(w2.findAll('.service-lines tbody tr')).toHaveLength(1)
    })
  })
})
