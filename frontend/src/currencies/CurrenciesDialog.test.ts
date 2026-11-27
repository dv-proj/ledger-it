import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import type {CurrencyRow} from '@/api/gen/currency'
import {currencyService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {saveColumnWidths} from '@/api/shell'
import {setLanguage} from '@/i18n'
import CurrenciesDialog from './CurrenciesDialog.vue'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  currencyService: {listCurrencyRows: vi.fn(), listStandardCurrencies: vi.fn(), createCurrency: vi.fn(), updateCurrency: vi.fn(), deleteCurrency: vi.fn()},
}))

const row = (id: string, used = false, denom = 100): CurrencyRow => ({currency: {id, symbol: id === 'USD' ? '$' : '', name: `Name ${id}`, denom}, used})

describe('CurrenciesDialog', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    useDialogs().answerConfirm(false)
    setLanguage('en_US')
    vi.mocked(currencyService.listStandardCurrencies).mockResolvedValue({currencies: []})
    vi.mocked(currencyService.listCurrencyRows).mockResolvedValue({currencies: [row('EUR'), row('JPY', false, 1), row('USD', true)]})
  })

  const mountDialog = async () => {
    const w = mount(CurrenciesDialog, {attachTo: document.body})
    await flushPromises()
    return w
  }

  it('focuses the table on open', async () => {
    const w = await mountDialog()
    expect(document.activeElement).toBe(w.find('.table-wrap').element)
    w.unmount()
  })

  it('renders rows in server order with precision and the used marker', async () => {
    const w = await mountDialog()
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Code', 'Symbol', 'Name', 'Precision', 'In use'])
    const rows = w.findAll('tbody tr')
    expect(rows.map((r) => r.findAll('td').map((c) => c.text()))).toEqual([
      ['EUR', '', 'Name EUR', '2 (100)', ''],
      ['JPY', '', 'Name JPY', '0 (1)', ''],
      ['USD', '$', 'Name USD', '2 (100)', '✓'],
    ])
    expect(rows[0]!.classes()).toContain('selected')
    w.unmount()
  })

  it('shows the empty-list text and disables Edit and Delete', async () => {
    vi.mocked(currencyService.listCurrencyRows).mockResolvedValue({currencies: []})
    const w = await mountDialog()
    expect(w.find('tr.empty').text()).toBe('No currencies.')
    expect(w.findAll('footer button')[1]!.attributes('disabled')).toBeDefined()
    expect(w.findAll('footer button')[2]!.attributes('disabled')).toBeDefined()
    w.unmount()
  })

  it('shows the hotkeys in the button labels', async () => {
    const w = await mountDialog()
    expect(w.findAll('footer button').map((b) => b.text())).toEqual(['New', 'Edit', 'Delete', 'Close'])
    w.unmount()
  })

  it('F2 opens the editor for a new currency, F7 and double click edit the selected one', async () => {
    const w = await mountDialog()
    await w.find('.currencies').trigger('keydown', {key: 'F2'})
    expect(document.body.querySelectorAll('header').length).toBe(2)
    expect(document.body.textContent).toContain('New currency')
    w.unmount()

    const w2 = await mountDialog()
    await w2.find('.currencies').trigger('keydown', {key: 'F7'})
    expect(document.body.textContent).toContain('Edit currency')
    w2.unmount()

    const w3 = await mountDialog()
    await w3.findAll('tbody tr')[2]!.trigger('dblclick')
    expect(document.body.textContent).toContain('Edit currency')
    expect((document.body.querySelector('input[type=text]:not(.filter-input)') as HTMLInputElement).value).toBe('USD')
    w3.unmount()
  })

  it('Enter on the table edits the selected row, arrows move the selection', async () => {
    const w = await mountDialog()
    const table = w.find('.table-wrap')
    await table.trigger('keydown', {key: 'ArrowDown'})
    expect(w.findAll('tbody tr')[1]!.classes()).toContain('selected')
    await table.trigger('keydown', {key: 'Enter'})
    expect(document.body.textContent).toContain('Edit currency')
    w.unmount()
  })

  it('reloads the list and selects the saved currency by its new id', async () => {
    vi.mocked(currencyService.createCurrency).mockResolvedValue({currency: {id: 'AAA', symbol: '', name: 'A', denom: 100}, violations: []})
    const w = await mountDialog()
    await w.find('.currencies').trigger('keydown', {key: 'F2'})
    vi.mocked(currencyService.listCurrencyRows).mockResolvedValue({currencies: [row('AAA'), row('EUR'), row('JPY', false, 1), row('USD', true)]})
    await w.findComponent({name: 'CurrencyEditDialog'}).find('form').trigger('submit')
    await flushPromises()
    expect(w.findAll('tbody tr')).toHaveLength(4)
    expect(w.findAll('tbody tr')[0]!.classes()).toContain('selected')
    expect(document.body.textContent).not.toContain('New currency')
    expect(document.activeElement).toBe(w.find('.table-wrap').element)
    w.unmount()
  })

  describe('deleting', () => {
    const answer = async (ok: boolean) => {
      await flushPromises()
      useDialogs().answerConfirm(ok)
      await flushPromises()
    }

    it('Delete key asks for confirmation, deletes the selected currency, reloads and returns focus to the table', async () => {
      vi.mocked(currencyService.deleteCurrency).mockResolvedValue({violations: []})
      const w = await mountDialog()
      await w.find('.currencies').trigger('keydown', {key: 'F8'})
      await flushPromises()
      expect(useDialogs().confirm.value?.text).toContain('EUR Name EUR')
      expect(useDialogs().confirm.value?.text).toContain('trading account will be deleted')
      expect(currencyService.deleteCurrency).not.toHaveBeenCalled()
      vi.mocked(currencyService.listCurrencyRows).mockResolvedValue({currencies: [row('JPY', false, 1), row('USD', true)]})
      await answer(true)
      expect(currencyService.deleteCurrency).toHaveBeenCalledWith({id: 'EUR'})
      expect(w.findAll('tbody tr')).toHaveLength(2)
      expect(w.findAll('tbody tr')[0]!.classes()).toContain('selected')
      expect(document.activeElement).toBe(w.find('.table-wrap').element)
      w.unmount()
    })

    it('the Delete button works the same and cancelling does nothing', async () => {
      const w = await mountDialog()
      await w.findAll('footer button')[2]!.trigger('click')
      await answer(false)
      expect(currencyService.deleteCurrency).not.toHaveBeenCalled()
      expect(w.findAll('tbody tr')).toHaveLength(3)
      w.unmount()
    })

    it('shows the used-currency violation in a message dialog instead of an error', async () => {
      vi.mocked(currencyService.deleteCurrency).mockResolvedValue({
        violations: [{field: 'id', key: 'error.currency_used', params: {tables: 'settings'}, message: 'raw'}],
      })
      const w = await mountDialog()
      await w.findAll('tbody tr')[2]!.trigger('click')
      await w.findAll('footer button')[2]!.trigger('click')
      await answer(true)
      expect(useDialogs().message.value).toEqual({title: 'Cannot delete the currency', text: 'The currency is in use in: settings.'})
      w.unmount()
    })

    it('handles F8 while typing in an input', async () => {
      const w = await mountDialog()
      const input = document.createElement('input')
      w.find('.currencies').element.appendChild(input)
      await w.find('.currencies input').trigger('keydown', {key: 'F8'})
      await flushPromises()
      expect(useDialogs().confirm.value).not.toBeNull()
      w.unmount()
    })

    it('ignores hotkeys while the editor is open or a message is shown', async () => {
      const w = await mountDialog()
      await w.find('.currencies').trigger('keydown', {key: 'F2'})
      await w.find('.currencies').trigger('keydown', {key: 'F8'})
      await flushPromises()
      expect(useDialogs().confirm.value).toBeNull()
      expect(document.body.querySelectorAll('header').length).toBe(2)
      w.unmount()

      const w2 = await mountDialog()
      useDialogs().showMessage('t', 'x')
      await w2.find('.currencies').trigger('keydown', {key: 'F8'})
      await flushPromises()
      expect(useDialogs().confirm.value).toBeNull()
      useDialogs().closeMessage()
      w2.unmount()
    })
  })

  it('renders a colgroup with resizer handles and a drag changes the column width', async () => {
    const w = await mountDialog()
    const cols = w.findAll('colgroup col')
    expect(cols).toHaveLength(w.findAll('th').length)
    expect(w.findAll('th .col-resizer')).toHaveLength(cols.length)
    const before = parseInt((cols[0]!.element as HTMLElement).style.width)
    const handle = w.findAll('th .col-resizer')[0]!
    await handle.trigger('pointerdown', {clientX: 100, button: 0})
    window.dispatchEvent(Object.assign(new Event('pointermove'), {clientX: 160}))
    window.dispatchEvent(new Event('pointerup'))
    await flushPromises()
    expect(parseInt((w.findAll('colgroup col')[0]!.element as HTMLElement).style.width)).toBe(before + 60)
    expect(saveColumnWidths).toHaveBeenCalledTimes(1)
    w.unmount()
  })

  it('pick mode: focuses the filter, hides non-matching rows and picks with Enter from the filter', async () => {
    const w = mount(CurrenciesDialog, {props: {pickMode: true}, attachTo: document.body})
    await flushPromises()
    const filter = w.find('[data-test=filter]')
    expect(document.activeElement).toBe(filter.element)
    await filter.setValue('jp')
    expect(w.findAll('tbody tr').map((r) => r.findAll('td')[0]!.text())).toEqual(['JPY'])
    expect(w.findAll('tbody tr')[0]!.classes()).toContain('selected')
    await filter.trigger('keydown', {key: 'Enter'})
    expect(w.emitted('pick')).toEqual([['JPY']])
    await filter.setValue('')
    await filter.trigger('keydown', {key: 'ArrowDown'})
    expect(w.findAll('tbody tr')).toHaveLength(3)
    w.unmount()
  })
})
