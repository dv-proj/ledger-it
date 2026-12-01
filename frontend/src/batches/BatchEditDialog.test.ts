import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {defineComponent, h} from 'vue'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {useEnums} from '@/enums/store'
import type {Account} from '@/api/gen/account'
import type {Batch} from '@/api/gen/batch'
import type {Violation} from '@/api/gen/common'
import type {AnalyticSet} from '@/api/gen/analytic'
import {accountService, batchService, databaseService, itemLotService, itemService, locationService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {toStamp} from '@/format/datetime'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import BatchEditDialog from './BatchEditDialog.vue'
import {acc} from '@/accounts/testData'
import {accounts, batch, analyticSets, itemList, line, locationList, settings, uzs} from './testData'
import {choose, openPicker, pickerLabel, pickerOptions, popupEl, pressBrowse} from '@/components/pickerTest'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  accountService: {listKinds: vi.fn()},
  databaseService: {getSettings: vi.fn()},
  batchService: {listOperations: vi.fn(), saveBatch: vi.fn(), postBatch: vi.fn(), unpostBatch: vi.fn()},
  itemService: {listItems: vi.fn()},
  itemLotService: {listItemLots: vi.fn()},
  locationService: {listLocations: vi.fn()},
}))

const mounted: VueWrapper[] = []
const mountDialog = async (b?: Batch, list: Account[] = accounts, cps: AnalyticSet[] = analyticSets) => {
  const w = mount(BatchEditDialog, {props: {batch: b, accounts: list, analyticSets: cps}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const rows = (w: VueWrapper) => w.findAll('tbody tr.line')
const buttons = (w: VueWrapper) => w.findAll('footer .btn').map((b) => b.text())
const v = (field: string, key: string, params: Record<string, string> = {}): Violation => ({field, key, params, message: key})
// Отправляемая строка без места хранения, номенклатуры и количества
const stockless = (accountId: string, amount: string, analyticSetId: string) => ({account_id: accountId, amount, analytic_set_id: analyticSetId, location_id: '0', item_id: '0', qty: '0', note: '', item_lot_id: '0'})

// Ячейка счета строки и выбор счета по полному коду ('' - очистить)
const acctCell = (w: VueWrapper, i: number) => rows(w)[i]!.find('[data-test=account]')
const setAcct = (w: VueWrapper, i: number, code: string) => choose(acctCell(w, i), code)

// Заполняет строку: счет (полный код), затем сумма в Дт или Кт
async function fill(w: VueWrapper, index: number, code: string, side: 'debit' | 'credit', amount: string) {
  await setAcct(w, index, code)
  await rows(w)[index]!.findAll('input.amount')[side === 'debit' ? 0 : 1]!.setValue(amount)
}

describe('BatchEditDialog', () => {
  it('has resizable columns with a fixed delete column', async () => {
    const w = await mountDialog()
    expect(w.findAll('thead th.resizable')).toHaveLength(12)
    expect(w.findAll('thead .col-resizer')).toHaveLength(12)
    expect(w.findAll('colgroup col')).toHaveLength(13)
    expect(w.find('thead th.del').find('.col-resizer').exists()).toBe(false)
  })

  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    vi.mocked(accountService.listKinds).mockResolvedValue({kinds: [{id: 'assets', name: 'Assets', invert_sign: false}, {id: 'equity', name: 'Equity', invert_sign: true}, {id: 'income', name: 'Revenue', invert_sign: true}]})
    vi.mocked(batchService.listOperations).mockResolvedValue({operations: [{id: 'other', label: 'Other', is_auto: false}, {id: 'general', label: 'General operation', is_auto: false}]})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
    vi.mocked(itemService.listItems).mockResolvedValue({items: itemList})
    vi.mocked(itemLotService.listItemLots).mockResolvedValue({item_lots: []})
    await useEnums().load()
    setLanguage('en_US')
    useDialogs().closeMessage()
    useDialogs().closeRates()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    await useShell().refreshSettings()
  })

  it('starts today with one empty row and no operation selector', async () => {
    const w = await mountDialog()
    expect(w.find('select').exists()).toBe(false)
    expect((w.findAll('.head input')[0]!.element as HTMLInputElement).value).toMatch(/^\d{2}\.\d{2}\.\d{4} \d{2}:\d{2}$/)
    expect(rows(w)).toHaveLength(1)
    expect(buttons(w)).toEqual(['Save', 'Post', 'Close'])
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
    await setAcct(w, 2, '20')
    expect(rows(w)).toHaveLength(4)
    await setAcct(w, 2, '')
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
    await setAcct(w, 0, '10:02')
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

  describe('date and time field', () => {
    const saveWith = async (text: string) => {
      const w = await mountDialog()
      await fill(w, 0, '10:01', 'debit', '10,5')
      await fill(w, 1, '20', 'credit', '10,5')
      vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('42'), violations: []})
      const field = w.find('.head input')
      await field.setValue(text)
      await w.find('footer .btn').trigger('click')
      await flushPromises()
      return {field, input: vi.mocked(batchService.saveBatch).mock.calls[0]?.[0]}
    }

    it('sends the typed date and time as a UTC stamp', async () => {
      expect((await saveWith('25.11.2026 10:49')).input?.date_time).toBe(toStamp(new Date(2026, 10, 25, 10, 49, 0)))
    })

    it('accepts digits-only input', async () => {
      expect((await saveWith('251120261049')).input?.date_time).toBe(toStamp(new Date(2026, 10, 25, 10, 49, 0)))
    })

    it('sends "0" (now) for an empty text', async () => {
      expect((await saveWith('')).input?.date_time).toBe('0')
    })

    it('does not save an unparsable text and marks the field invalid', async () => {
      const {field, input} = await saveWith('nonsense')
      expect(input).toBeUndefined()
      expect(field.attributes('aria-invalid')).toBe('true')
    })
  })

  it('saves signed amounts without empty rows and keeps the dialog open; a repeated save updates the same batch', async () => {
    const w = await mountDialog()
    await fill(w, 0, '10:01', 'debit', '10,5')
    await fill(w, 1, '20', 'credit', '10,5')
    vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('42'), violations: []})
    await w.find('footer .btn').trigger('click')
    await flushPromises()
    const first = vi.mocked(batchService.saveBatch).mock.calls[0]![0]
    expect(first).toMatchObject({id: '0', operation_id: 'general', lines: [{account_id: '2', amount: '1050'}, {account_id: '4', amount: '-1050'}]})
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

  it('removes the current row with Ctrl+F8 and the row button', async () => {
    const w = await mountDialog()
    await fill(w, 0, '10:01', 'debit', '1')
    await fill(w, 1, '20', 'credit', '1')
    await acctCell(w, 0).trigger('focusin')
    await w.find('.batch-form').trigger('keydown', {key: 'F8', ctrlKey: true})
    expect(rows(w)).toHaveLength(2)
    expect(pickerLabel(acctCell(w, 0))).toBe('20')
    await rows(w)[0]!.find('.row-del').trigger('click')
    expect(rows(w)).toHaveLength(1)
  })

  it('Ctrl+Up/Down move focus to the same column of the adjacent row', async () => {
    const w = await mountDialog()
    await fill(w, 0, '10:01', 'debit', '15')
    expect(rows(w)).toHaveLength(2)
    // ячейка суммы: переход в пустую строку и обратно с выделением текста
    const debit = (i: number) => rows(w)[i]!.findAll('input.amount')[0]!
    ;(debit(0).element as HTMLInputElement).focus()
    await debit(0).trigger('keydown', {key: 'ArrowDown', ctrlKey: true})
    expect(document.activeElement).toBe(debit(1).element)
    await debit(1).trigger('keydown', {key: 'ArrowDown', ctrlKey: true})
    expect(document.activeElement).toBe(debit(1).element)
    await debit(1).trigger('keydown', {key: 'ArrowUp', ctrlKey: true})
    const input = debit(0).element as HTMLInputElement
    expect(document.activeElement).toBe(input)
    expect([input.selectionStart, input.selectionEnd]).toEqual([0, input.value.length])
    // ячейка PickerSelect: окно выбора не открывается, фокус уходит в поле следующей строки
    ;(acctCell(w, 0).element as HTMLElement).focus()
    await acctCell(w, 0).trigger('keydown', {key: 'ArrowDown', ctrlKey: true})
    expect(popupEl()).toBeNull()
    expect(document.activeElement).toBe(acctCell(w, 1).element)
    await acctCell(w, 1).trigger('keydown', {key: 'ArrowUp', ctrlKey: true})
    expect(popupEl()).toBeNull()
    expect(document.activeElement).toBe(acctCell(w, 0).element)
  })

  it('F9 does not post; the post button has no hotkey in the caption, only in the tooltip', async () => {
    const w = await mountDialog()
    await fill(w, 0, '10:01', 'debit', '1')
    await w.find('.batch-form').trigger('keydown', {key: 'F9'})
    await flushPromises()
    expect(batchService.saveBatch).not.toHaveBeenCalled()
    expect(batchService.postBatch).not.toHaveBeenCalled()
    expect(w.find('[data-test=post]').text()).toBe('Post')
    expect(w.find('[data-test=post]').attributes('title')).toBe('Save and post the document (Ctrl+Shift+Enter)')
  })

  it('posts on Ctrl+Shift+Enter: saves first, then posts, then closes', async () => {
    const w = await mountDialog()
    await fill(w, 0, '10:01', 'debit', '1')
    vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('9'), violations: []})
    vi.mocked(batchService.postBatch).mockResolvedValue({batch: batch('9', {posted: true}), violations: []})
    await w.find('.batch-form').trigger('keydown', {key: 'Enter', ctrlKey: true, shiftKey: true})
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
    await setAcct(w, 1, '')
    await rows(w)[1]!.findAll('input.amount')[1]!.setValue('')
    await rows(w)[2]!.findAll('input.amount')[1]!.setValue('0')
    expect(rows(w)).toHaveLength(4)
    vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('9'), violations: []})
    vi.mocked(batchService.postBatch).mockResolvedValue({
      batch: undefined,
      violations: [v('lines[1].amount', 'error.invent_amount_invalid'), v('lines[0].account_id', 'error.batch_account_required'), v('lines', 'error.batch_lines_required')],
    })
    await w.find('.batch-form').trigger('keydown', {key: 'Enter', ctrlKey: true, shiftKey: true})
    await flushPromises()
    const sent = vi.mocked(batchService.saveBatch).mock.calls[0]![0].lines
    expect(sent).toHaveLength(2)
    const errors = rows(w).map((r) => r.findAll('.cell-error').map((e) => e.text()))
    expect(errors[0]).toEqual(['Choose an account.'])
    expect(errors[1]).toEqual([])
    expect(errors[2]).toEqual(['The amount must not be negative.'])
    expect(w.find('.errors').text()).toBe('Add at least one entry line.')
    expect(w.emitted('close')).toBeUndefined()
    // правка поля снимает его ошибку
    await rows(w)[2]!.findAll('input.amount')[1]!.setValue('3')
    expect(rows(w)[2]!.findAll('.cell-error')).toHaveLength(0)
  })

  it('opens a posted operation read-only; unpost switches the same dialog to edit mode', async () => {
    const w = await mountDialog(batch('7', {posted: true}))
    expect(w.find('.dialog-title-text').text()).toBe('GL entry (posted)')
    expect(buttons(w)).toEqual(['Unpost', 'Close'])
    expect(rows(w)).toHaveLength(2)
    expect(w.findAll('tbody input')).toHaveLength(0)
    expect(w.findAll('.head input').every((i) => i.attributes('readonly') !== undefined)).toBe(true)
    expect(rows(w)[0]!.findAll('td').map((c) => c.text())).toEqual(['10:01', 'Cash', 'USD', '10,50', '', '', '', '', '', '', '', '', ''])
    // F9 и Ctrl+Enter в режиме просмотра ничего не делают
    await w.find('.batch-form').trigger('keydown', {key: 'F9'})
    await w.find('.batch-form').trigger('keydown', {key: 'Enter', ctrlKey: true})
    await flushPromises()
    expect(batchService.saveBatch).not.toHaveBeenCalled()
    expect(batchService.postBatch).not.toHaveBeenCalled()

    vi.mocked(batchService.unpostBatch).mockResolvedValue({
      batch: batch('7', {lines: [...batch('7').lines, {id: '3', account_id: '3', account_full_code: '10~02', account_name: 'Som', currency: {id: 'UZS', symbol: '', name: 'Som', denom: 1}, amount: '5', analytic_set: undefined, location: undefined, item: undefined, qty: '0', account_is_trading: false, note: '', item_lot_id: '0'}]}),
      violations: [],
    })
    await w.find('.batch-form').trigger('keydown', {key: 'F9', shiftKey: true})
    await flushPromises()
    expect(batchService.unpostBatch).toHaveBeenCalledWith({id: '7'})
    expect(w.find('.dialog-title-text').text()).toBe('GL entry')
    expect(buttons(w)).toEqual(['Save', 'Post', 'Close'])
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
    expect(w.find('.dialog-title-text').text()).toBe('GL entry (posted)')
  })

  describe('analytic set column', () => {
    // Счета без набора аналитик по умолчанию: 10:01 (id 2), 10:02 (id 3), 20 (id 4)
    const flagged = [
      acc('1', '0', 0, {code: '10', has_children: true}),
      acc('2', '1', 1, {code: '01', name: 'Cash'}),
      acc('3', '1', 1, {code: '02', name: 'Som', currency: uzs}),
      acc('4', '0', 0, {code: '20', name: 'Bank'}),
    ]
    const cpInput = (w: VueWrapper, index: number) => rows(w)[index]!.find('[data-test=analyticSet]')
    const open = async (...args: Parameters<typeof mountDialog>) => mountDialog(args[0], args[1] ?? flagged, args[2])

    it('is always enabled, with or without an account', async () => {
      const w = await open()
      expect(w.findAll('thead th.resizable').map((h) => h.text())).toContain('Analytics')
      expect(cpInput(w, 0).attributes('disabled')).toBeUndefined()
      await setAcct(w, 0, '10:01')
      expect(cpInput(w, 0).attributes('disabled')).toBeUndefined()
      expect(pickerLabel(cpInput(w, 0))).toBe('— not set —')
      await setAcct(w, 0, '')
      expect(cpInput(w, 0).attributes('disabled')).toBeUndefined()
      // выбор доступен и без счета
      await choose(cpInput(w, 0), 'B')
      expect(pickerLabel(cpInput(w, 0))).toBe('B')
    })

    it('offers the tree by full code and name and sends the chosen id (0 when not chosen)', async () => {
      const w = await open()
      await fill(w, 0, '10:01', 'debit', '5')
      await fill(w, 1, '20', 'credit', '5')
      await openPicker(cpInput(w, 0))
      expect(pickerOptions()).toEqual(['— not set —', 'AAlpha', 'A:1Alpha one', 'BBeta'])
      await cpInput(w, 0).trigger('keydown', {key: 'Escape'})
      await choose(cpInput(w, 0), 'A:1')
      vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('9'), violations: []})
      await w.find('footer .btn').trigger('click')
      await flushPromises()
      expect(vi.mocked(batchService.saveBatch).mock.calls[0]![0].lines).toEqual([
        {...stockless('2', '500', '2')}, {...stockless('4', '-500', '0')},
      ])
    })

    it('"..." opens the analytic set window in pick mode, reloads the list and fills the cell with the picked one', async () => {
      const dialogs = useDialogs()
      const reloadAnalyticSets = vi.fn().mockResolvedValue(undefined)
      const w = await open()
      await w.setProps({reloadAnalyticSets})
      await fill(w, 0, '10:01', 'debit', '5')
      await pressBrowse(cpInput(w, 0))
      expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['analyticSets'])
      dialogs.finishPick(dialogs.pickers.value[0]!.key, '3')
      await flushPromises()
      expect(reloadAnalyticSets).toHaveBeenCalledTimes(1)
      expect(pickerLabel(cpInput(w, 0))).toBe('B')
      await pressBrowse(cpInput(w, 0))
      dialogs.finishPick(dialogs.pickers.value[0]!.key, null)
      await flushPromises()
      expect(pickerLabel(cpInput(w, 0))).toBe('B')
      w.unmount()
    })

    it('shows the violations from the API at the analytic set cell and clears them on edit', async () => {
      const w = await open()
      await fill(w, 0, '10:01', 'debit', '5')
      vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('9'), violations: []})
      vi.mocked(batchService.postBatch).mockResolvedValue({batch: undefined, violations: [v('lines[0].analytic_set_id', 'error.batch_analytic_set_unknown', {id: '9'})]})
      await w.find('.batch-form').trigger('keydown', {key: 'Enter', ctrlKey: true, shiftKey: true})
      await flushPromises()
      expect(rows(w)[0]!.find('.cell-error').text()).toBe('Unknown analytic set: 9.')
      await choose(cpInput(w, 0), 'B')
      expect(rows(w)[0]!.findAll('.cell-error')).toHaveLength(0)
    })

    it('loads the analytic set of saved lines and shows it read-only in a posted operation', async () => {
      const lines = [{...line('1', '2', '10~01', '1050'), analytic_set: {id: '2', code: 'A~1', name: 'Alpha one'}}, line('2', '4', '20', '-1050')]
      const w = await open(batch('7', {posted: true, lines}))
      expect(rows(w)[0]!.findAll('td')[5]!.text()).toBe('A:1')
      expect(rows(w)[1]!.findAll('td')[5]!.text()).toBe('')
      w.unmount()
      const e = await open(batch('7', {lines}))
      expect(pickerLabel(cpInput(e, 0))).toBe('A:1')
    })

    describe('default analytic set', () => {
      const ref = (id: string, code: string) => ({id, code, name: 'n' + id})
      const withDefaults = [
        acc('1', '0', 0, {code: '10', has_children: true}),
        acc('2', '1', 1, {code: '01', name: 'Cash', default_analytic_set_effective: ref('1', 'A')}),
        acc('3', '1', 1, {code: '02', name: 'Som', currency: uzs, default_analytic_set_effective: ref('3', 'B')}),
        acc('4', '0', 0, {code: '20', name: 'Bank'}),
        acc('5', '0', 0, {code: '30', name: 'Other', default_analytic_set_effective: ref('1', 'A')}),
      ]
      // пусто, пока набор аналитик не выбран (вместо значения показана подсказка)
      const cpValue = (w: VueWrapper, i: number) => (cpInput(w, i).find('.picker-text.placeholder').exists() ? '' : pickerLabel(cpInput(w, i)))

      it('fills an empty cell with the default analytic set of the chosen account', async () => {
        const w = await open(undefined, withDefaults)
        await setAcct(w, 0, '10:01')
        expect(cpValue(w, 0)).toBe('A')
        await setAcct(w, 1, '20')
        expect(cpValue(w, 1)).toBe('')
        await setAcct(w, 1, '30')
        expect(cpValue(w, 1)).toBe('A')
      })

      it('replaces only an auto-filled value when the account changes', async () => {
        const w = await open(undefined, withDefaults)
        await setAcct(w, 0, '10:01')
        await setAcct(w, 0, '10:02')
        expect(cpValue(w, 0)).toBe('B')
        await setAcct(w, 0, '20')
        expect(cpValue(w, 0)).toBe('')
      })

      it('keeps a value the user entered or edited', async () => {
        const w = await open(undefined, withDefaults)
        await setAcct(w, 0, '10:01')
        await choose(cpInput(w, 0), 'A:1')
        await setAcct(w, 0, '10:02')
        expect(cpValue(w, 0)).toBe('A:1')
        await setAcct(w, 1, '10:01')
        await choose(cpInput(w, 1), '')
        expect(cpValue(w, 1)).toBe('')
        await setAcct(w, 1, '10:02')
        expect(cpValue(w, 1)).toBe('B')
      })

      it('sends the filled analytic set id', async () => {
        const w = await open(undefined, withDefaults)
        await fill(w, 0, '10:01', 'debit', '5')
        await fill(w, 1, '20', 'credit', '5')
        await choose(cpInput(w, 1), 'B')
        vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('9'), violations: []})
        await w.find('footer .btn').trigger('click')
        await flushPromises()
        expect(vi.mocked(batchService.saveBatch).mock.calls[0]![0].lines).toEqual([
          {...stockless('2', '500', '1')}, {...stockless('4', '-500', '3')},
        ])
      })

    })

  })

  describe('stock columns', () => {
    const cell = (w: VueWrapper, index: number, name: 'location' | 'item' | 'qty') => rows(w)[index]!.find(`[data-test=${name}]`)
    const unitText = (w: VueWrapper, index: number) => rows(w)[index]!.findAll('td')[9]!.text()
    const saveAndGetLines = async (w: VueWrapper) => {
      vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('9'), violations: []})
      await w.find('footer .btn').trigger('click')
      await flushPromises()
      return vi.mocked(batchService.saveBatch).mock.calls[0]![0].lines
    }

    it('orders the columns: the account columns, then analytic set, warehouse, item, qty, unit and lot', async () => {
      const w = await mountDialog()
      expect(w.findAll('thead th').map((h) => h.text())).toEqual(
        ['Account', 'Account name', 'Currency', 'Debit (income)', 'Credit (expense)', 'Analytics', 'Warehouse', 'Item/service', 'Qty', 'Unit', 'Lot', 'Note', ''],
      )
      expect(rows(w)[0]!.findAll('td')).toHaveLength(13)
    })

    it('edits and sends the line note; a posted operation shows it read-only', async () => {
      const w = await mountDialog()
      await fill(w, 0, '10:01', 'debit', '5')
      await rows(w)[0]!.find('[data-test=line-note]').setValue('card fee')
      expect(await saveAndGetLines(w)).toEqual([{...stockless('2', '500', '0'), note: 'card fee'}])
      const view = await mountDialog(batch('7', {posted: true, lines: [{...line('1', '2', '10~01', '1050'), note: 'fee'}, line('2', '4', '20', '-1050')]}))
      expect(rows(view)[0]!.find('[data-test=line-note]').text()).toBe('fee')
    })

    it('loads the items and locations once and offers them: items as "group / name" sorted by group, then name', async () => {
      const w = await mountDialog()
      expect(itemService.listItems).toHaveBeenCalledTimes(1)
      expect(itemService.listItems).toHaveBeenCalledWith({item_group_id: '0', include_subgroups: true, search: ''})
      expect(locationService.listLocations).toHaveBeenCalledTimes(1)
      await openPicker(cell(w, 0, 'item'))
      expect(pickerOptions()).toEqual(['— not set —', 'FOOD:DAIRY / Cheese', 'FOOD:DAIRY / MilkM-1', 'OFFICE / Pen', 'OFFICE / Rope'])
      await cell(w, 0, 'item').trigger('keydown', {key: 'Escape'})
      await openPicker(cell(w, 0, 'location'))
      expect(pickerOptions()).toEqual(['— not set —', 'W1Main warehouse', 'W2Shop'])
    })

    it('keeps the quantity disabled until an item is chosen and shows the unit of the item', async () => {
      const w = await mountDialog()
      expect(cell(w, 0, 'qty').attributes('disabled')).toBeDefined()
      expect(unitText(w, 0)).toBe('')
      await choose(cell(w, 0, 'item'), '5')
      expect(cell(w, 0, 'qty').attributes('disabled')).toBeUndefined()
      expect(unitText(w, 0)).toBe('l')
      expect(pickerLabel(cell(w, 0, 'item'))).toBe('FOOD:DAIRY / Milk')
      // выбор в строке добавляет пустую строку внизу
      expect(rows(w)).toHaveLength(2)
    })

    it('resets and disables the quantity when the item is cleared', async () => {
      const w = await mountDialog()
      await choose(cell(w, 0, 'item'), '5')
      await cell(w, 0, 'qty').setValue('2,5')
      expect((cell(w, 0, 'qty').element as HTMLInputElement).value).toBe('2,5')
      await choose(cell(w, 0, 'item'), '')
      expect((cell(w, 0, 'qty').element as HTMLInputElement).value).toBe('')
      expect(cell(w, 0, 'qty').attributes('disabled')).toBeDefined()
      expect(unitText(w, 0)).toBe('')
    })

    it.each([
      ['5', 'l', '1,5', '1500'],
      ['5', 'l', '-0,005', '-5'],
      ['7', 'm', '12,5', '1250'],
      ['6', 'pcs', '3', '3'],
    ])('sends the quantity of item %s (%s) typed as "%s" as %s minimal units', async (itemId, unit, typed, raw) => {
      const w = await mountDialog()
      await fill(w, 0, '10:01', 'debit', '5')
      await choose(cell(w, 0, 'location'), '1')
      await choose(cell(w, 0, 'item'), itemId)
      await cell(w, 0, 'qty').setValue(typed)
      expect(unitText(w, 0)).toBe(unit)
      expect(await saveAndGetLines(w)).toEqual([{...stockless('2', '500', '0'), location_id: '1', item_id: itemId, qty: raw}])
    })

    it('limits the quantity input to the fraction digits of the unit', async () => {
      const w = await mountDialog()
      await choose(cell(w, 0, 'item'), '6')
      await cell(w, 0, 'qty').setValue('3,7')
      expect((cell(w, 0, 'qty').element as HTMLInputElement).value).toBe('3')
      await choose(cell(w, 0, 'item'), '5')
      await cell(w, 0, 'qty').setValue('1,23456')
      expect((cell(w, 0, 'qty').element as HTMLInputElement).value).toBe('1,234')
      // смена номенклатуры на единицу с меньшей точностью обрезает введенное
      await choose(cell(w, 0, 'item'), '7')
      expect((cell(w, 0, 'qty').element as HTMLInputElement).value).toBe('1,23')
    })

    it('sends an empty quantity of a chosen item as 0', async () => {
      const w = await mountDialog()
      await fill(w, 0, '10:01', 'debit', '5')
      await choose(cell(w, 0, 'item'), '5')
      expect(await saveAndGetLines(w)).toEqual([{...stockless('2', '500', '0'), item_id: '5', qty: '0'}])
    })

    it('shows the saved location, item, quantity and unit in the editor (quantity by the unit denom)', async () => {
      const milk = {id: '5', sku: 'M-1', name: 'Milk', group_full_code: 'FOOD~DAIRY', type: {id: 'item', label: 'item'}, unit: {id: 'u5', code: 'l', name: 'l', denom: 1000}}
      const lines = [
        {...line('1', '2', '10~01', '1050'), location: {id: '1', code: 'W1', name: 'Main warehouse'}, item: milk, qty: '1500', account_is_trading: false, note: '', item_lot_id: '0'},
        {...line('2', '4', '20', '-1050'), location: {id: '1', code: 'W1', name: 'Main warehouse'}, item: milk, qty: '-1500', account_is_trading: false, note: '', item_lot_id: '0'},
        {...line('3', '4', '20', '0'), location: {id: '1', code: 'W1', name: 'Main warehouse'}, item: milk, qty: '0', account_is_trading: false, note: '', item_lot_id: '0'},
      ]
      const w = await mountDialog(batch('7', {lines}))
      expect([0, 1, 2].map((i) => (cell(w, i, 'qty').element as HTMLInputElement).value)).toEqual(['1,500', '-1,500', ''])
      expect(pickerLabel(cell(w, 0, 'location'))).toBe('W1')
      expect(pickerLabel(cell(w, 0, 'item'))).toBe('FOOD:DAIRY / Milk')
      expect(unitText(w, 0)).toBe('l')
    })

    it('shows the stock fields as text in a posted operation', async () => {
      const milk = {id: '5', sku: 'M-1', name: 'Milk', group_full_code: 'FOOD~DAIRY', type: {id: 'item', label: 'item'}, unit: {id: 'u5', code: 'l', name: 'l', denom: 1000}}
      const lines = [{...line('1', '2', '10~01', '1050'), location: {id: '1', code: 'W1', name: 'Main warehouse'}, item: milk, qty: '1500', account_is_trading: false, note: '', item_lot_id: '0'}]
      const w = await mountDialog(batch('7', {posted: true, lines}))
      expect(w.findAll('tbody input')).toHaveLength(0)
      expect(rows(w)[0]!.findAll('td').slice(6, 10).map((c) => c.text())).toEqual(['W1 Main warehouse', 'FOOD:DAIRY / Milk', '1,500', 'l'])
    })

    it('"..." opens the items window in pick mode, reloads the items and fills the cell with the picked one', async () => {
      const dialogs = useDialogs()
      const w = await mountDialog()
      await pressBrowse(cell(w, 0, 'item'))
      expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['items'])
      dialogs.finishPick(dialogs.pickers.value[0]!.key, '6')
      await flushPromises()
      expect(itemService.listItems).toHaveBeenCalledTimes(2)
      expect(pickerLabel(cell(w, 0, 'item'))).toBe('OFFICE / Pen')
      await pressBrowse(cell(w, 0, 'location'))
      expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['locations'])
      dialogs.finishPick(dialogs.pickers.value[0]!.key, '2')
      await flushPromises()
      expect(pickerLabel(cell(w, 0, 'location'))).toBe('W2')
    })

    it('shows the violations of the new fields at their cells and clears them on edit', async () => {
      const w = await mountDialog()
      await fill(w, 0, '10:01', 'debit', '5')
      await choose(cell(w, 0, 'item'), '5')
      vi.mocked(batchService.saveBatch).mockResolvedValue({
        batch: undefined,
        violations: [
          v('lines[0].item_id', 'error.line_item_unknown', {id: '5'}), v('lines[0].location_id', 'error.line_stock_incomplete'),
          v('lines[0].qty', 'error.line_qty_sign'),
        ],
      })
      await w.find('footer .btn').trigger('click')
      await flushPromises()
      const texts = rows(w)[0]!.findAll('.cell-error').map((e) => e.text())
      expect(texts).toEqual([
        'Choose both an item and a location: stock is tracked per location.', 'Unknown item: 5.', 'The quantity and the amount must have the same sign.',
      ])
      expect(w.find('.errors').exists()).toBe(false)
      await choose(cell(w, 0, 'location'), '1')
      await cell(w, 0, 'qty').setValue('1')
      expect(rows(w)[0]!.findAll('.cell-error').map((e) => e.text())).toEqual(['Unknown item: 5.'])
    })

    it('shows the stock violations of posting in the general list', async () => {
      const w = await mountDialog()
      await fill(w, 0, '10:01', 'debit', '5')
      vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('9'), violations: []})
      vi.mocked(batchService.postBatch).mockResolvedValue({
        batch: undefined, violations: [v('lines', 'error.stock_insufficient', {item: 'Milk', location: 'W1', account: '10', currency: 'USD'})],
      })
      await w.find('.batch-form').trigger('keydown', {key: 'Enter', ctrlKey: true, shiftKey: true})
      await flushPromises()
      expect(w.find('.errors').text()).toBe('Not enough stock of Milk in W1: the balance cannot become negative.')
    })
  })

  describe('lot column', () => {
    const milk = {id: '5', sku: 'M-1', name: 'Milk', group_full_code: 'FOOD~DAIRY', type: {id: 'item', label: 'item'}, unit: {id: 'u5', code: 'l', name: 'l', denom: 1000}}
    const lotLine = (lotId: string) => ({
      ...line('1', '2', '10~01', '-1050'), location: {id: '1', code: 'W1', name: 'Main warehouse'}, item: milk, qty: '-1500', item_lot_id: lotId,
    })

    it('shows the lot number of a posted line read-only', async () => {
      const w = await mountDialog(batch('7', {posted: true, lines: [lotLine('12')]}))
      expect(rows(w)[0]!.find('[data-test=lot]').text()).toBe('№12')
    })

    // Кофе (id 9) - номенклатура с оценкой FIFO; партии 31 и 12 - в порядке ответа сервера (сначала новые)
    const coffee = {...itemList[1]!, id: '9', name: 'Coffee', cost_method_effective_id: 'fifo'}
    const lotOf = (id: string, date: string, qty: string, amount: string, batchId: string, notes: string) => ({
      id, item: {id: '9', sku: '', name: 'Coffee', group_full_code: 'OFFICE'}, unit: {id: 'u9', code: 'pcs', name: 'pcs', denom: 1}, date_time: date,
      batch_id: batchId, batch_date_time: date, operation: {id: 'general', label: 'General operation', is_auto: false}, batch_notes: notes, posted: true,
      qty, amount, currency: {id: 'USD', denom: 100, symbol: '$'},
    })
    const lots = [lotOf('31', '20261102100000', '4', '4000', '70', 'Second'), lotOf('12', '20261101100000', '2', '1500', '60', 'First')]
    const lotCell = (w: VueWrapper, i: number) => rows(w)[i]!.find('[data-test=lot]')
    const mountFIFO = async (b?: Batch) => {
      vi.mocked(itemService.listItems).mockResolvedValue({items: [...itemList, coffee]})
      vi.mocked(itemLotService.listItemLots).mockResolvedValue({item_lots: lots})
      return mountDialog(b)
    }
    const fillStock = async (w: VueWrapper, item: string, qty: string) => {
      await fill(w, 0, '10:01', 'credit', '5')
      await choose(rows(w)[0]!.find('[data-test=location]'), '1')
      await choose(rows(w)[0]!.find('[data-test=item]'), item)
      await rows(w)[0]!.find('[data-test=qty]').setValue(qty)
      await flushPromises()
    }
    const savedLines = async (w: VueWrapper, response = batch('9')) => {
      vi.mocked(batchService.saveBatch).mockResolvedValue({batch: response, violations: []})
      await w.find('footer .btn').trigger('click')
      await flushPromises()
      return vi.mocked(batchService.saveBatch).mock.calls.at(-1)![0].lines
    }

    it('enables the lot picker only for a FIFO item and offers its lots newest first with stock and source', async () => {
      const w = await mountFIFO()
      expect(lotCell(w, 0).attributes('disabled')).toBeDefined()
      await fillStock(w, '6', '-1')
      expect(lotCell(w, 0).attributes('disabled')).toBeDefined()
      expect(itemLotService.listItemLots).not.toHaveBeenCalled()
      await choose(rows(w)[0]!.find('[data-test=item]'), '9')
      await flushPromises()
      expect(lotCell(w, 0).attributes('disabled')).toBeUndefined()
      // остаток партий считается по складу строки (склад 1)
      expect(itemLotService.listItemLots).toHaveBeenCalledWith({item_ids: ['9'], operation_ids: [], newest_first: true, location_id: '1'})
      await openPicker(lotCell(w, 0))
      // время партии показывается в местном часовом поясе: проверяется без него; тип операции - название из справочника
      // перечислений (здесь он не загружен, показывается код)
      const options = pickerOptions().map((o) => o.replace(/\d{2}:\d{2}/g, 'hh:mm'))
      expect(options).toEqual([
        '— not set —',
        '№31 02.11.2026 hh:mm4 pcs / 40,00 $ · general №70 02.11.2026 hh:mm Second',
        '№12 01.11.2026 hh:mm2 pcs / 15,00 $ · general №60 01.11.2026 hh:mm First',
      ])
    })

    it('shows no remaining stock in the lot options while the line has no location and reloads them for a chosen location', async () => {
      const w = await mountFIFO()
      await fill(w, 0, '10:01', 'credit', '5')
      await choose(rows(w)[0]!.find('[data-test=item]'), '9')
      await flushPromises()
      expect(itemLotService.listItemLots).toHaveBeenLastCalledWith({item_ids: ['9'], operation_ids: [], newest_first: true, location_id: '0'})
      await openPicker(lotCell(w, 0))
      expect(pickerOptions().map((o) => o.replace(/\d{2}:\d{2}/g, 'hh:mm'))).toEqual([
        '— not set —', '№31 02.11.2026 hh:mmgeneral №70 02.11.2026 hh:mm Second', '№12 01.11.2026 hh:mmgeneral №60 01.11.2026 hh:mm First',
      ])
      document.body.dispatchEvent(new KeyboardEvent('keydown', {key: 'Escape'}))
      await choose(rows(w)[0]!.find('[data-test=location]'), '1')
      await flushPromises()
      expect(itemLotService.listItemLots).toHaveBeenLastCalledWith({item_ids: ['9'], operation_ids: [], newest_first: true, location_id: '1'})
    })

    it('sends the chosen lot; changing the item clears it', async () => {
      const w = await mountFIFO()
      await fillStock(w, '9', '-1')
      await choose(lotCell(w, 0), '12')
      expect(pickerLabel(lotCell(w, 0))).toMatch(/^№12 01\.11\.2026 /)
      expect((await savedLines(w))[0]).toEqual({...stockless('2', '-500', '0'), location_id: '1', item_id: '9', qty: '-1', item_lot_id: '12'})
      await choose(rows(w)[0]!.find('[data-test=item]'), '6')
      expect((await savedLines(w))[0]!.item_lot_id).toBe('0')
    })

    it('sends a FIFO receipt without a lot as 0 and keeps the line as entered after the save', async () => {
      const w = await mountFIFO()
      await fillStock(w, '9', '2')
      expect(pickerLabel(lotCell(w, 0))).toBe('— not set —')
      expect((await savedLines(w))[0]!.item_lot_id).toBe('0')
      expect(pickerLabel(lotCell(w, 0))).toBe('— not set —')
    })

    it('"..." opens the lots of the line item and puts the picked lot into the line', async () => {
      const w = await mountFIFO()
      await fillStock(w, '9', '-1')
      const dialogs = useDialogs()
      await pressBrowse(lotCell(w, 0))
      // параметры окна: номенклатура и склад строки; операция еще не сохранена - партию создать нельзя
      expect(dialogs.pickers.value.map((p) => [p.kind, JSON.parse(p.context ?? '{}')])).toEqual([['itemLots', {itemId: '9', locationId: '1', batchId: ''}]])
      dialogs.finishPick(dialogs.pickers.value[0]!.key, '31')
      await flushPromises()
      expect(pickerLabel(lotCell(w, 0))).toMatch(/^№31 02\.11\.2026 /)
    })

    it('passes the saved batch id to the lots window so a lot of this batch can be created there', async () => {
      const w = await mountFIFO(batch('9', {lines: [{...lotLine('0'), item: {...milk, id: '9', name: 'Coffee'}, qty: '-1'}]}))
      const dialogs = useDialogs()
      await pressBrowse(lotCell(w, 0))
      expect(dialogs.pickers.value.map((p) => JSON.parse(p.context ?? '{}'))).toEqual([{itemId: '9', locationId: '1', batchId: '9'}])
      // созданная в окне партия выбирается в строку
      dialogs.finishPick(dialogs.pickers.value[0]!.key, '55')
      await flushPromises()
      expect(pickerLabel(lotCell(w, 0))).toBe('№55')
    })

    describe('automatic lot creation checkbox', () => {
      const checkbox = (w: VueWrapper) => w.find('[data-test=create-lots]')

      it('is off by default, is not stored and is sent with the save request', async () => {
        const w = await mountFIFO()
        expect(checkbox(w).exists()).toBe(true)
        expect((checkbox(w).element as HTMLInputElement).checked).toBe(false)
        await fillStock(w, '9', '2')
        vi.mocked(batchService.saveBatch).mockResolvedValue({batch: batch('9'), violations: []})
        await w.find('footer .btn').trigger('click')
        await flushPromises()
        expect(vi.mocked(batchService.saveBatch).mock.calls.at(-1)![0].create_lots).toBe(false)
        await checkbox(w).setValue(true)
        await w.find('footer .btn').trigger('click')
        await flushPromises()
        expect(vi.mocked(batchService.saveBatch).mock.calls.at(-1)![0].create_lots).toBe(true)
        // новое окно начинает с выключенного флажка
        const second = await mountFIFO()
        expect((checkbox(second).element as HTMLInputElement).checked).toBe(false)
      })

      it('puts the lots created by the save into the lot cells', async () => {
        const w = await mountFIFO()
        await fillStock(w, '9', '2')
        await checkbox(w).setValue(true)
        expect(pickerLabel(lotCell(w, 0))).toBe('— not set —')
        const saved = batch('9', {lines: [{...lotLine('77'), item: {...milk, id: '9', name: 'Coffee'}, qty: '2'}]})
        vi.mocked(batchService.saveBatch).mockResolvedValue({batch: saved, violations: []})
        await w.find('footer .btn').trigger('click')
        await flushPromises()
        expect(pickerLabel(lotCell(w, 0))).toBe('№77')
        // партии номенклатуры перечитаны
        expect(itemLotService.listItemLots).toHaveBeenLastCalledWith({item_ids: ['9'], operation_ids: [], newest_first: true, location_id: '1'})
      })

      it('is hidden for a posted batch', async () => {
        const w = await mountDialog(batch('7', {posted: true, lines: [lotLine('12')]}))
        expect(checkbox(w).exists()).toBe(false)
      })
    })

    it('shows lot violations at the lot cell', async () => {
      const w = await mountFIFO()
      await fillStock(w, '9', '-1')
      vi.mocked(batchService.saveBatch).mockResolvedValue({batch: undefined, violations: [v('lines[0].item_lot_id', 'error.item_lot_required', {item: 'Coffee', location: 'W1'})]})
      await w.find('footer .btn').trigger('click')
      await flushPromises()
      expect(rows(w)[0]!.find('.cell-error').text()).toContain('choose a lot')
    })
  })

  describe('trading and virtual accounts', () => {
    // TR - торговый счет UZS (id 9), VR - виртуальный счет (id 10)
    const extra = [...accounts, acc('9', '0', 0, {code: 'TR', name: 'Trading UZS', currency: uzs, is_trading: true}), acc('10', '0', 0, {code: 'VR', name: 'Virtual', is_virtual: true})]

    it('offers trading accounts but not virtual ones in the picker, and shows trading lines of a saved operation in the grid', async () => {
      const w = await mountDialog(undefined, extra)
      await openPicker(acctCell(w, 0))
      const texts = pickerOptions()
      expect(texts.some((t) => t.includes('Trading UZS'))).toBe(true)
      // виртуальный счет виден, но выбрать его нельзя
      const virtual = document.body.querySelector<HTMLElement>('.picker-popup li[data-value=VR]')
      expect(virtual?.getAttribute('aria-disabled')).toBe('true')
      virtual?.click()
      await flushPromises()
      expect(acctCell(w, 0).find('.picker-text.placeholder').exists()).toBe(true)
      const saved = batch('5', {lines: [line('1', '2', '10~01', '5'), line('2', '9', 'TR', '-5', uzs)]})
      const w2 = await mountDialog(saved, extra)
      expect(rows(w2)).toHaveLength(3)
    })
  })

  describe('account cell', () => {
    // Заглушка редактора счета: кнопки "created" и "cancel" заменяют заполнение формы
    const Stub = defineComponent({
      props: {accounts: {type: Array, default: () => []}},
      emits: ['close', 'saved'],
      setup: (_, {emit}) => () => h('div', {class: 'account-editor-stub'}, [
        h('button', {class: 'stub-save', onClick: () => emit('saved', '9')}),
        h('button', {class: 'stub-cancel', onClick: () => emit('close')}),
      ]),
    })
    const created = acc('9', '0', 0, {code: '90', name: 'Som cash', currency: uzs})
    const mountWith = async (reloadAccounts?: () => Promise<void>) => {
      const w = mount(BatchEditDialog, {props: {accounts, analyticSets, reloadAccounts}, global: {stubs: {AccountEditDialog: Stub}}, attachTo: document.body})
      mounted.push(w)
      await flushPromises()
      return w
    }

    it('picks an account by filtering by code or name and applies its currency', async () => {
      const w = await mountDialog(undefined, [...accounts, created])
      await openPicker(acctCell(w, 0))
      const filter = document.body.querySelector<HTMLInputElement>('.picker-filter')!
      expect(document.activeElement).toBe(filter)
      filter.value = 'SOM C'
      filter.dispatchEvent(new Event('input'))
      await flushPromises()
      expect(pickerOptions()).toHaveLength(1)
      filter.dispatchEvent(new KeyboardEvent('keydown', {key: 'Enter', bubbles: true}))
      await flushPromises()
      expect(pickerLabel(acctCell(w, 0))).toBe('90')
      expect(rows(w)[0]!.findAll('td')[2]!.text()).toBe('UZS')
      expect(rows(w)).toHaveLength(2)
    })

    it('has only the "..." button in the popup (no "+")', async () => {
      const w = await mountWith()
      await openPicker(acctCell(w, 0))
      expect(popupEl()!.querySelector('[data-test=picker-browse]')).not.toBeNull()
      expect(popupEl()!.querySelector('.picker-add')).toBeNull()
    })

    it('"..." opens the accounts window in pick mode, reloads the list and selects the picked account in that line', async () => {
      const dialogs = useDialogs()
      const w = await mountWith()
      const reload = vi.fn(async () => w.setProps({accounts: [...accounts, created]}))
      await w.setProps({reloadAccounts: reload})
      await pressBrowse(acctCell(w, 0))
      expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['accounts'])
      dialogs.finishPick(dialogs.pickers.value[0]!.key, '9')
      await flushPromises()
      expect(reload).toHaveBeenCalledTimes(1)
      expect(pickerLabel(acctCell(w, 0))).toBe('90')
      expect(rows(w)[0]!.findAll('td')[2]!.text()).toBe('UZS')
    })

    it('closing the accounts window without a choice leaves the line unchanged', async () => {
      const dialogs = useDialogs()
      const w = await mountWith(vi.fn())
      await choose(acctCell(w, 0), '10:01')
      await pressBrowse(acctCell(w, 0))
      dialogs.finishPick(dialogs.pickers.value[0]!.key, null)
      await flushPromises()
      expect(pickerLabel(acctCell(w, 0))).toBe('10:01')
    })

    it('shows the account as text only in a posted operation', async () => {
      const w = await mountDialog(batch('7', {posted: true, lines: [line('1', '2', '10~01', '5')]}))
      expect(w.find('[data-test=account]').exists()).toBe(false)
    })
  })

  it('shows post violations in a window with the line and column; OK focuses the cell of that line', async () => {
    const b = batch('9', {lines: [line('1', '2', '10~01', '1050'), line('2', '4', '20', '-500'), line('3', '4', '20', '-550')]})
    const w = await mountDialog(b)
    vi.mocked(batchService.saveBatch).mockResolvedValue({batch: b, violations: []})
    vi.mocked(batchService.postBatch).mockResolvedValue({batch: undefined, violations: [v('lines[2].account_id', 'error.batch_account_required')]})
    await w.find('[data-test=post]').trigger('click')
    await flushPromises()
    expect(document.body.textContent).toContain('The operation was not posted')
    const items = Array.from(document.body.querySelectorAll('[data-test=violations-list] li')).map((li) => li.textContent)
    expect(items).toEqual(['Line 3, Account: Choose an account.'])
    document.body.querySelector<HTMLButtonElement>('[data-test=violations-ok]')!.click()
    await flushPromises()
    expect(document.body.querySelector('[data-test=violations-list]')).toBeNull()
    expect(acctCell(w, 2).element.contains(document.activeElement)).toBe(true)
  })

  it('titles save violations of an operation as "not saved"', async () => {
    const w = await mountDialog()
    await fill(w, 0, '10:01', 'debit', '1')
    vi.mocked(batchService.saveBatch).mockResolvedValue({batch: undefined, violations: [v('lines', 'error.batch_lines_required')]})
    await w.find('[data-test=post]').trigger('click')
    await flushPromises()
    expect(document.body.textContent).toContain('The operation was not saved')
    expect(batchService.postBatch).not.toHaveBeenCalled()
  })
})
