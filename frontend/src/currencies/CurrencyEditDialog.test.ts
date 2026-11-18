import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import type {CurrencyRow} from '@/api/gen/currency'
import {currencyService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import CurrencyEditDialog from './CurrencyEditDialog.vue'
import {limitCurrencyId} from './currencyForm'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  currencyService: {listStandardCurrencies: vi.fn(), createCurrency: vi.fn(), updateCurrency: vi.fn()},
}))

const row = (used: boolean): CurrencyRow => ({currency: {id: 'USD', symbol: '$', name: 'US Dollar', denom: 100}, used})

const mountDialog = (r?: CurrencyRow) => mount(CurrencyEditDialog, {props: {row: r}, attachTo: document.body})

describe('limitCurrencyId', () => {
  it('uppercases, drops everything but A-Z and digits and cuts to 10 characters', () => {
    expect(limitCurrencyId('usd-1 ä')).toBe('USD1')
    expect(limitCurrencyId('abcdefghijklmnop')).toBe('ABCDEFGHIJ')
  })
})

describe('CurrencyEditDialog', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    setLanguage('en_US')
    vi.mocked(currencyService.listStandardCurrencies).mockResolvedValue({currencies: [{id: 'EUR', symbol: '€', name: 'Euro', denom: 100}, {id: 'JPY', symbol: '¥', name: 'Yen', denom: 1}]})
    vi.mocked(currencyService.createCurrency).mockResolvedValue({currency: {id: 'EUR', symbol: '€', name: 'Euro', denom: 100}, violations: []})
    vi.mocked(currencyService.updateCurrency).mockResolvedValue({currency: {id: 'USD', symbol: '$', name: 'US Dollar', denom: 100}, violations: []})
  })

  const inputs = (w: ReturnType<typeof mountDialog>) => {
    const i = w.findAll('input')
    return {id: i[0]!, symbol: i[1]!, name: i[2]!, denom: w.find('select')}
  }

  it('creates a currency with a restricted uppercase code and emits the saved id', async () => {
    const w = mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('New currency')
    const f = inputs(w)
    expect(f.id.attributes('maxlength')).toBe('10')
    await f.id.setValue('eu-r')
    expect((f.id.element as HTMLInputElement).value).toBe('EUR')
    await f.symbol.setValue(' € ')
    await f.name.setValue('Euro')
    await f.denom.setValue('1000')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(currencyService.createCurrency).toHaveBeenCalledWith({id: 'EUR', symbol: '€', name: 'Euro', denom: 1000})
    expect(w.emitted('saved')?.[0]).toEqual(['EUR'])
    w.unmount()
  })

  it('fills symbol, name and precision from the standard list when a code is picked, and the fields stay editable', async () => {
    const w = mountDialog()
    await flushPromises()
    const f = inputs(w)
    await f.id.setValue('jpy')
    expect((f.symbol.element as HTMLInputElement).value).toBe('¥')
    expect((f.name.element as HTMLInputElement).value).toBe('Yen')
    expect((f.denom.element as HTMLSelectElement).value).toBe('1')
    await f.name.setValue('Own')
    expect((f.name.element as HTMLInputElement).value).toBe('Own')
    expect(currencyService.listStandardCurrencies).toHaveBeenCalledTimes(1)
    w.unmount()
  })

  it('does not load the standard list when editing', async () => {
    const w = mountDialog(row(false))
    await flushPromises()
    expect(currencyService.listStandardCurrencies).not.toHaveBeenCalled()
    w.unmount()
  })

  it('offers the allowed denoms', () => {
    const w = mountDialog()
    expect(w.findAll('option').map((o) => o.text())).toEqual(['1', '10', '100', '1000', '10000', '100000', '1000000'])
    expect((inputs(w).denom.element as HTMLSelectElement).value).toBe('100')
    w.unmount()
  })

  it('edits an unused currency by its old id, allowing a new code and denom', async () => {
    const w = mountDialog(row(false))
    const f = inputs(w)
    expect(w.find('.dialog-title-text').text()).toBe('Edit currency')
    expect(f.id.attributes('disabled')).toBeUndefined()
    expect(f.denom.attributes('disabled')).toBeUndefined()
    expect((f.id.element as HTMLInputElement).value).toBe('USD')
    await f.id.setValue('usx')
    await f.denom.setValue('10')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(currencyService.updateCurrency).toHaveBeenCalledWith({id: 'USD', currency: {id: 'USX', symbol: '$', name: 'US Dollar', denom: 10}})
    expect(w.emitted('saved')?.[0]).toEqual(['USD'])
    w.unmount()
  })

  it('disables the code and denom of a used currency with a hint, symbol and name stay editable', async () => {
    const w = mountDialog(row(true))
    const f = inputs(w)
    expect(f.id.attributes('disabled')).toBeDefined()
    expect(f.denom.attributes('disabled')).toBeDefined()
    expect(f.symbol.attributes('disabled')).toBeUndefined()
    expect(f.name.attributes('disabled')).toBeUndefined()
    expect(w.findAll('.hint').map((h) => h.text())).toEqual(Array(2).fill('The currency is in use, so this field cannot be changed.'))
    await f.name.setValue('Dollar')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(currencyService.updateCurrency).toHaveBeenCalledWith({id: 'USD', currency: {id: 'USD', symbol: '$', name: 'Dollar', denom: 100}})
    w.unmount()
  })

  it('shows no lock hint for a new or unused currency', () => {
    expect(mountDialog().findAll('.hint')).toHaveLength(0)
    expect(mountDialog(row(false)).findAll('.hint')).toHaveLength(0)
  })

  it('maps violations to the fields, translating params, and does not emit saved', async () => {
    vi.mocked(currencyService.createCurrency).mockResolvedValue({
      currency: undefined,
      violations: [
        {field: 'id', key: 'error.currency_id_duplicate', params: {id: 'EUR'}, message: 'm'},
        {field: 'name', key: 'dialog.create_db.error.name_required', params: {}, message: 'm'},
        {field: 'denom', key: 'error.currency_used', params: {tables: 'settings'}, message: 'm'},
      ],
    })
    const w = mountDialog()
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.findAll('[role="alert"]').map((a) => a.text())).toEqual([
      'Currency EUR already exists.', 'Enter a name.', 'The currency is in use in: settings.',
    ])
    expect(w.emitted('saved')).toBeUndefined()
    // правка поля снимает его ошибку
    await inputs(w).name.setValue('Euro')
    expect(w.findAll('[role="alert"]')).toHaveLength(2)
    w.unmount()
  })

  it('saves on Ctrl+Enter with the hotkey in the button label', async () => {
    const w = mountDialog(row(false))
    expect(w.find('button[type=submit]').text()).toBe('Save (Ctrl+Enter)')
    await inputs(w).name.trigger('keydown', {key: 'Enter', ctrlKey: true})
    await flushPromises()
    expect(currencyService.updateCurrency).toHaveBeenCalledTimes(1)
    await inputs(w).name.trigger('keydown', {key: 'Enter'})
    await flushPromises()
    expect(currencyService.updateCurrency).toHaveBeenCalledTimes(1)
    w.unmount()
  })

  it('shows an RPC error in a message dialog', async () => {
    vi.mocked(currencyService.createCurrency).mockRejectedValue(new Error('boom'))
    const w = mountDialog()
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(useDialogs().message.value?.text).toBe('boom')
    expect(w.emitted('saved')).toBeUndefined()
    w.unmount()
  })
})
