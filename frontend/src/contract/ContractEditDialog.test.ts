import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {contractService, counterpartyService, databaseService} from '@/api/rpc'
import {choose, openPicker, pickerLabel, pickerValues} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import ContractEditDialog from './ContractEditDialog.vue'
import {contract, counterparties, kinds, settings, usd, uzs, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn(), listDatabaseCurrencies: vi.fn()},
  counterpartyService: {listCounterparties: vi.fn()},
  contractService: {listContractKinds: vi.fn(), createContract: vi.fn(), updateContract: vi.fn()},
}))

const mounted: VueWrapper[] = []
const mountDialog = async (c?: ReturnType<typeof contract>) => {
  const w = mount(ContractEditDialog, {props: {contract: c}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const save = async (w: VueWrapper) => {
  await w.find('footer button[type=submit]').trigger('click')
  await flushPromises()
}
const field = (w: VueWrapper, name: string) => w.find(`[data-test=${name}]`)

describe('ContractEditDialog', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(databaseService.listDatabaseCurrencies).mockResolvedValue({currencies: [usd, uzs]})
    vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties})
    vi.mocked(contractService.listContractKinds).mockResolvedValue({kinds})
    await useShell().refreshSettings()
  })

  it('starts a new contract with the first kind, the draft state and empty dates', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('New contract')
    expect((field(w, 'kind').element as HTMLSelectElement).value).toBe('work')
    expect(field(w, 'state').text()).toBe('Draft')
    expect(pickerLabel(field(w, 'counterparty'))).toBe('— not set —')
    expect(pickerLabel(field(w, 'currency'))).toBe('— not set —')
    await openPicker(field(w, 'currency'))
    expect(pickerValues()).toEqual(['', 'USD', 'UZS'])
  })

  it('sends the chosen values with the dates as YYYYMMDD and closes with the saved id', async () => {
    vi.mocked(contractService.createContract).mockResolvedValue({contract: contract('9'), violations: []})
    const w = await mountDialog()
    await choose(field(w, 'counterparty'), '3')
    await choose(field(w, 'currency'), 'USD')
    await w.find('[data-test=date-start] input').setValue('01.11.2026')
    await w.find('[data-test=note]').setValue('hello')
    await save(w)
    expect(contractService.createContract).toHaveBeenCalledWith({counterparty_id: '3', kind_id: 'work', currency_id: 'USD', date_start: '20261101', date_end: '0', note: 'hello'})
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('fills the form from an existing contract and updates it', async () => {
    vi.mocked(contractService.updateContract).mockResolvedValue({contract: contract('4'), violations: []})
    const w = await mountDialog(contract('4'))
    expect(w.find('.dialog-title-text').text()).toBe('Contract')
    expect(pickerLabel(field(w, 'counterparty'))).toBe('A')
    expect(pickerLabel(field(w, 'currency'))).toBe('USD')
    expect(field(w, 'state').text()).toBe('Open')
    expect((w.find('[data-test=date-end] input').element as HTMLInputElement).value).toBe('31.12.2026')
    expect((field(w, 'note').element as HTMLInputElement).value).toBe('note4')
    await save(w)
    expect(contractService.updateContract).toHaveBeenCalledWith({
      id: '4', contract: {counterparty_id: '1', kind_id: 'work', currency_id: 'USD', date_start: '20261101', date_end: '20261231', note: 'note4'},
    })
  })

  it('locks the kind and the currency of a contract with operations', async () => {
    const w = await mountDialog(contract('4', {has_operations: true}))
    expect(field(w, 'kind').attributes('disabled')).toBeDefined()
    expect(field(w, 'currency').attributes('disabled')).toBeDefined()
    expect(w.text()).toContain('The contract has operations')
    const free = await mountDialog(contract('5'))
    expect(free.find('[data-test=kind]').attributes('disabled')).toBeUndefined()
  })

  it('shows the backend violations at the fields and keeps the dialog open until the field is edited', async () => {
    vi.mocked(contractService.createContract).mockResolvedValue({contract: undefined, violations: [
      violation('counterparty_id', 'error.contract_counterparty_required'),
      violation('currency_id', 'error.contract_currency_required'),
      violation('date_end', 'error.contract_dates_order'),
    ]})
    const w = await mountDialog()
    await save(w)
    expect(w.findAll('.error').map((e) => e.text())).toEqual([
      'Select a counterparty.', 'Select the contract currency.', 'The contract end date must not be earlier than the start date.',
    ])
    expect(w.emitted('close')).toBeUndefined()
    await choose(field(w, 'counterparty'), '1')
    expect(w.findAll('.error')).toHaveLength(2)
  })

  it('sends a value the backend rejects for an unrecognised date', async () => {
    vi.mocked(contractService.createContract).mockResolvedValue({contract: undefined, violations: [violation('date_start', 'error.contract_date_invalid')]})
    const w = await mountDialog()
    await w.find('[data-test=date-start] input').setValue('31.02.2026')
    await save(w)
    expect(vi.mocked(contractService.createContract).mock.calls[0]![0].date_start).toBe('1')
    expect(w.find('.error').text()).toBe('Invalid date or time.')
  })
})
