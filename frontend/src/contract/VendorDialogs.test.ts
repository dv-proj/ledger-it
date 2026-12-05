import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import type {Item} from '@/api/gen/item'
import {accountService, batchService, contractService, analyticService, databaseService, itemService, locationService} from '@/api/rpc'
import {choose, openPicker, pickerLabel, pickerValues} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {useEnums} from '@/enums/store'
import {itemList, locationList} from '@/batches/testData'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import AmendEditDialog from './AmendEditDialog.vue'
import ContractEditDialog from './ContractEditDialog.vue'
import OtherPaymentEditDialog from './OtherPaymentEditDialog.vue'
import VendorDeliveryEditDialog from './VendorDeliveryEditDialog.vue'
import VendorPaymentEditDialog from './VendorPaymentEditDialog.vue'
import {
  analyticSets, delivery, exchangeAccounts, kinds, operations, otherPayment, repaymentKinds, settings, states, usd, uzs, vendorContract, vendorKind, vendorLine,
  vendorPayment, violation,
} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  enumService: {listEnumItems: vi.fn(async () => ({items: []}))},
  databaseService: {getSettings: vi.fn(), listDatabaseCurrencies: vi.fn()},
  analyticService: {listAnalyticSets: vi.fn().mockResolvedValue({sets: []})},
  accountService: {listAccounts: vi.fn(), listKinds: vi.fn()},
  batchService: {listOperations: vi.fn()},
  locationService: {listLocations: vi.fn()},
  itemService: {listItems: vi.fn()},
  contractService: {
    listContractKinds: vi.fn(), listContractStates: vi.fn(), listContractOperations: vi.fn(), listContractRepaymentKinds: vi.fn(),
    createContract: vi.fn(), updateContract: vi.fn(), replaceContractRemindRules: vi.fn(),
    createVendorDelivery: vi.fn(), updateVendorDelivery: vi.fn(), createVendorPayment: vi.fn(), updateVendorPayment: vi.fn(), getVendorDefaults: vi.fn(),
    createOtherPayment: vi.fn(), updateOtherPayment: vi.fn(), createContractAmend: vi.fn(), updateContractAmend: vi.fn(),
    postContractBatch: vi.fn(), unpostContractBatch: vi.fn(),
  },
}))

// Услуга: признак «сразу в расход» у нее недоступен
const service: Item = {
  id: '9', sku: 'S-1', name: 'Delivery', group: {id: 'g9', full_code: 'SERV', name: 'SERV'}, type: {id: 'service', label: 'service'},
  unit: {id: 'u9', code: 'pcs', name: 'pcs', denom: 1}, has_stocks: false, has_operations: false, cost_method_effective_id: 'average',
}
const bank = {id: '4', full_code: '20', name: 'Bank'}

const mounted: VueWrapper[] = []
const track = async (w: VueWrapper): Promise<VueWrapper> => {
  mounted.push(w)
  await flushPromises()
  return w
}
const field = (w: VueWrapper, name: string) => w.find(`[data-test=${name}]`)
const lineRow = (w: VueWrapper, i = 0) => w.findAll('[data-test=vendor-line]')[i]!
const cell = (w: VueWrapper, name: string, i = 0) => lineRow(w, i).find(`[data-test=${name}]`)
const inputValue = (w: VueWrapper, name: string): string => (field(w, name).element as HTMLInputElement).value
const save = async (w: VueWrapper): Promise<void> => {
  await w.find('footer button[type=submit]').trigger('click')
  await flushPromises()
}

describe('vendor contract dialogs', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    useEnums().clear()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(databaseService.listDatabaseCurrencies).mockResolvedValue({currencies: [usd, uzs]})
    vi.mocked(analyticService.listAnalyticSets).mockResolvedValue({sets: analyticSets})
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: exchangeAccounts})
    vi.mocked(accountService.listKinds).mockResolvedValue({kinds: []})
    vi.mocked(batchService.listOperations).mockResolvedValue({operations: []})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: locationList})
    vi.mocked(itemService.listItems).mockResolvedValue({items: [...itemList, service]})
    vi.mocked(contractService.listContractKinds).mockResolvedValue({kinds: [...kinds, vendorKind]})
    vi.mocked(contractService.listContractStates).mockResolvedValue({states})
    vi.mocked(contractService.listContractRepaymentKinds).mockResolvedValue({kinds: repaymentKinds})
    vi.mocked(contractService.listContractOperations).mockImplementation(async (req) => ({operations: operations(req.kind_id)}))
    vi.mocked(contractService.replaceContractRemindRules).mockImplementation(async (req) => ({rules: req.rules.map((r, i) => ({id: String(i + 1), ...r})), violations: []}))
    vi.mocked(contractService.getVendorDefaults).mockResolvedValue({payment_account: bank, debt: '10000', advance: '0'})
    await useShell().refreshSettings()
  })

  // Названия операций в заголовках диалогов операций - из кэша перечислений открытой БД
  const withOperationLabels = (): void => void (useEnums().contractOperations.value = operations(''))

  describe('contract', () => {
    const mountContract = (c?: ReturnType<typeof vendorContract>) =>
      track(mount(ContractEditDialog, {props: {contract: c, kind: c ? '' : 'vendor'}, attachTo: document.body}))

    it('splits the vendor contract into the general, template and reminder tabs', async () => {
      const visible = (w: VueWrapper, page: string): boolean => (field(w, `tab-page-${page}`).element as HTMLElement).style.display !== 'none'
      const pages = (w: VueWrapper): boolean[] => ['main', 'template', 'remind'].map((p) => visible(w, p))
      const w = await mountContract()
      expect(w.find('.dialog-title-text').text()).toBe('New contract: Vendor')
      expect(w.findAll('[role=tab]').map((t) => t.text())).toEqual(['General', 'Delivery template', 'Reminders'])
      expect(pages(w)).toEqual([true, false, false])
      expect(field(w, 'tab-page-main').find('[data-test=vendor-block]').exists()).toBe(true)
      expect(field(w, 'tab-page-template').find('[data-test=vendor-template]').exists()).toBe(true)
      await field(w, 'tab-template').trigger('click')
      expect(pages(w)).toEqual([false, true, false])
      await field(w, 'tab-remind').trigger('click')
      expect(pages(w)).toEqual([false, false, true])
    })

    it('sends the vendor requisites with the template lines and shows the expected costs', async () => {
      vi.mocked(contractService.createContract).mockResolvedValue({contract: vendorContract('9'), violations: [], warnings: []})
      const w = await mountContract()
      expect(field(w, 'vendor-block').exists()).toBe(true)
      expect(field(w, 'vendor-balance').exists()).toBe(false)
      await choose(field(w, 'currency'), 'USD')
      // счета - в валюте договора: счета в UZS и KWD не предлагаются
      await openPicker(field(w, 'balance-account'))
      expect(pickerValues()).toEqual(expect.arrayContaining(['2', '4']))
      expect(pickerValues()).not.toContain('3')
      expect(pickerValues()).not.toContain('5')
      await choose(field(w, 'balance-account'), '4')
      await choose(field(w, 'expense-account'), '2')
      await choose(field(w, 'location'), '1')
      await choose(cell(w, 'item'), '5')
      await cell(w, 'qty').setValue('2,5')
      await cell(w, 'amount').setValue('10,5')
      await choose(cell(w, 'item', 1), '9')
      expect((cell(w, 'expensed', 1).element as HTMLInputElement).disabled).toBe(true)
      await cell(w, 'amount', 1).setValue('4,5')
      expect(field(w, 'amount-sum').text()).toBe('15,00 $')
      // напоминания - только для поставки
      expect(w.findAll('[data-test=rule-operation] option').map((o) => o.attributes('value'))).toEqual(['', 'delivery'])
      await save(w)
      expect(contractService.createContract).toHaveBeenCalledWith(expect.objectContaining({
        contract: expect.objectContaining({
          kind_id: 'vendor', currency_id: 'USD',
          vendor: {
            balance_account_id: '4', expense_account_id: '2', location_id: '1',
            template: [{item_id: '5', qty: '2500', amount: '1050', expensed: false}, {item_id: '9', qty: '0', amount: '450', expensed: false}],
          },
        }),
      }))
      expect(w.emitted('saved')![0]).toEqual(['9'])
    })

    it('shows the vendor violations at the fields and at the template lines', async () => {
      vi.mocked(contractService.createContract).mockResolvedValue({contract: undefined, warnings: [], violations: [
        violation('vendor.balance_account_id', 'error.contract_vendor_balance_account_required'),
        violation('vendor.template[0].item_id', 'error.contract_vendor_line_item_unknown'),
        violation('vendor', 'error.contract_vendor_required'),
      ]})
      const w = await mountContract()
      await choose(cell(w, 'item'), '5')
      await cell(w, 'amount').setValue('1')
      await save(w)
      expect(w.findAll('.error').map((e) => e.text())).toEqual(['Select the balance account.'])
      expect(lineRow(w).find('.cell-error').text()).toBe('Item not found.')
      expect(field(w, 'general-errors').text()).not.toContain('Item not found.')
      // правка строки снимает ее ошибку
      await choose(cell(w, 'item'), '6')
      expect(lineRow(w).find('.cell-error').exists()).toBe(false)
    })

    it('shows the balance of a saved contract, highlights a debt and locks the balance account by the backend flag', async () => {
      const base = vendorContract('1', {state: states[0], has_operations: true})
      const w = await mountContract({...base, vendor: {...base.vendor!, balance_account_locked: true}})
      expect(field(w, 'vendor-balance').text()).toBe('100,00 $ (debt)')
      expect(field(w, 'vendor-balance').classes()).toContain('negative')
      expect(field(w, 'balance-account').attributes('disabled')).toBeDefined()
      expect(field(w, 'expense-account').attributes('disabled')).toBeUndefined()
      expect(pickerLabel(field(w, 'balance-account'))).toBe('20')
      expect(pickerLabel(field(w, 'location'))).toBe('W1')
      expect((cell(w, 'qty').element as HTMLInputElement).value).toBe('2,500')
      expect(field(w, 'amount-sum').text()).toBe('10,50 $')
      const advance = await mountContract(vendorContract('2', {balance: '5000'}))
      expect(field(advance, 'vendor-balance').text()).toBe('50,00 $ (advance)')
      expect(field(advance, 'vendor-balance').classes()).not.toContain('negative')
    })
  })

  describe('delivery', () => {
    it('prefills a new delivery from the contract and keeps the payment amount at the lines total until it is edited', async () => {
      withOperationLabels()
      vi.mocked(contractService.createVendorDelivery).mockResolvedValue({batch: delivery('9'), violations: []})
      const w = await track(mount(VendorDeliveryEditDialog, {props: {contract: vendorContract('1')}, attachTo: document.body}))
      expect(w.find('.dialog-title-text').text()).toBe('New operation: Delivery')
      expect(pickerLabel(field(w, 'location'))).toBe('W1')
      expect(pickerLabel(field(w, 'account'))).toBe('20')
      expect(field(w, 'location').exists()).toBe(true)
      expect(w.text()).toContain('Account: 10:01 Cash')
      expect(pickerLabel(cell(w, 'item'))).toContain('Milk')
      expect(inputValue(w, 'amount')).toBe('10,50')
      // сумма оплаты следует за суммой строк
      await cell(w, 'amount').setValue('20')
      expect(inputValue(w, 'amount')).toBe('20,00')
      expect(field(w, 'lines-sum').text()).toBe('20,00 $')
      // после правки пользователем - остается введенной (0 - отложенная оплата)
      await field(w, 'amount').setValue('0')
      await cell(w, 'amount').setValue('30')
      expect(inputValue(w, 'amount')).toBe('0')
      await choose(field(w, 'location'), '2')
      await save(w)
      expect(contractService.getVendorDefaults).toHaveBeenCalledWith({id: '1'})
      expect(contractService.createVendorDelivery).toHaveBeenCalledWith({contract_id: '1', delivery: expect.objectContaining({
        location_id: '2', account_id: '4', amount: '0', lines: [{item_id: '5', qty: '2500', amount: '3000', expensed: false}],
      })})
      expect(w.emitted('saved')![0]).toEqual(['9'])
    })

    it('shows the line and header violations of a delivery and a posted delivery read-only', async () => {
      vi.mocked(contractService.updateVendorDelivery).mockResolvedValue({batch: undefined, violations: [
        violation('lines[0].amount', 'error.contract_vendor_line_amount_invalid'), violation('location_id', 'error.contract_vendor_location_required'),
        violation('lines', 'error.contract_vendor_lines_required'),
      ]})
      const b = delivery('5', {account: bank})
      const w = await track(mount(VendorDeliveryEditDialog, {props: {contract: vendorContract('1'), batch: b}, attachTo: document.body}))
      expect(contractService.getVendorDefaults).not.toHaveBeenCalled()
      await save(w)
      expect(contractService.updateVendorDelivery).toHaveBeenCalledWith({id: '5', delivery: expect.objectContaining({amount: '1050', location_id: '1', account_id: '4'})})
      expect(w.findAll('.error').map((e) => e.text())).toEqual(['Select the receiving warehouse: the lines contain goods.'])
      expect(lineRow(w).find('.cell-error').text()).toBe('The amount cannot be negative.')
      expect(field(w, 'general-errors').text()).toBe('Add a line with an amount greater than zero.')
      const posted = await track(mount(VendorDeliveryEditDialog, {props: {contract: vendorContract('1'), batch: delivery('6', {posted: true, account: bank})}, attachTo: document.body}))
      expect(posted.find('.dialog-title-text').text()).toBe('Operation: Delivery (posted)')
      expect(field(posted, 'location').text()).toBe('W1 Main warehouse')
      expect(field(posted, 'account').text()).toBe('20 Bank')
      expect(cell(posted, 'amount').text()).toBe('10,50')
      expect(posted.find('[data-test=add-line]').exists()).toBe(false)
      expect(posted.find('footer button[type=submit]').exists()).toBe(false)
    })
  })

  describe('payment and refund', () => {
    it('creates a payment with the debt and the last payment account by default', async () => {
      withOperationLabels()
      vi.mocked(contractService.createVendorPayment).mockResolvedValue({batch: vendorPayment('9'), violations: []})
      const w = await track(mount(VendorPaymentEditDialog, {props: {contract: vendorContract('1'), operation: 'payment'}, attachTo: document.body}))
      expect(w.find('.dialog-title-text').text()).toBe('New operation: Payment')
      expect(w.findAll('.field > label').map((l) => l.text())).toEqual(['Date and time', 'Amount', 'Pay from account', 'Note'])
      expect(inputValue(w, 'amount')).toBe('100,00')
      expect(pickerLabel(field(w, 'account'))).toBe('20')
      await save(w)
      expect(contractService.createVendorPayment).toHaveBeenCalledWith({contract_id: '1', operation_id: 'payment', payment: expect.objectContaining({account_id: '4', amount: '10000'})})
    })

    it('creates a refund with the advance by default and shows the violations', async () => {
      vi.mocked(contractService.getVendorDefaults).mockResolvedValue({payment_account: undefined, debt: '0', advance: '2500'})
      vi.mocked(contractService.createVendorPayment).mockResolvedValue({batch: undefined, violations: [violation('account_id', 'error.contract_vendor_account_same_as_balance')]})
      const w = await track(mount(VendorPaymentEditDialog, {props: {contract: vendorContract('1', {balance: '2500'}), operation: 'refund'}, attachTo: document.body}))
      expect(w.findAll('.field > label').map((l) => l.text())).toContain('Credit to account')
      expect(inputValue(w, 'amount')).toBe('25,00')
      expect(pickerLabel(field(w, 'account'))).toBe('— not set —')
      await choose(field(w, 'account'), '4')
      await save(w)
      expect(contractService.createVendorPayment).toHaveBeenCalledWith({contract_id: '1', operation_id: 'refund', payment: expect.objectContaining({account_id: '4', amount: '2500'})})
      expect(w.findAll('.error').map((e) => e.text())).toEqual(['The account is the contract balance account.'])
    })

    it('updates a payment without the defaults and shows a posted one read-only', async () => {
      vi.mocked(contractService.updateVendorPayment).mockResolvedValue({batch: vendorPayment('5'), violations: []})
      const w = await track(mount(VendorPaymentEditDialog, {props: {contract: vendorContract('1'), operation: 'payment', batch: vendorPayment('5')}, attachTo: document.body}))
      expect(contractService.getVendorDefaults).not.toHaveBeenCalled()
      await save(w)
      expect(contractService.updateVendorPayment).toHaveBeenCalledWith({id: '5', payment: expect.objectContaining({account_id: '4', amount: '10000', note: 'note5'})})
      const posted = await track(mount(VendorPaymentEditDialog, {props: {contract: vendorContract('1'), operation: 'payment', batch: vendorPayment('6', {posted: true})}, attachTo: document.body}))
      expect(field(posted, 'amount').text()).toBe('100,00')
      expect(field(posted, 'account').text()).toBe('20 Bank')
    })
  })

  it('defaults the expense account of an other payment to the contract expense account', async () => {
    vi.mocked(contractService.createOtherPayment).mockResolvedValue({batch: otherPayment('9'), violations: []})
    const w = await track(mount(OtherPaymentEditDialog, {props: {contract: vendorContract('1')}, attachTo: document.body}))
    expect(pickerLabel(field(w, 'expense-account'))).toBe('10:01')
    expect(pickerLabel(field(w, 'account'))).toBe('— not set —')
    expect(w.text()).not.toContain('Empty - the payment account from the contract terms')
    await field(w, 'amount').setValue('5')
    await choose(field(w, 'account'), '4')
    await save(w)
    expect(contractService.createOtherPayment).toHaveBeenCalledWith({contract_id: '1', other_payment: expect.objectContaining({expense_account_id: '2', account_id: '4', amount: '500'})})
  })

  describe('amend', () => {
    const term = (w: VueWrapper, key: string) => w.find(`[data-test=term-${key}]`)
    const labels = (w: VueWrapper) => w.findAll('tr.term td.label').map((c) => c.text())
    const changed = (w: VueWrapper) => w.findAll('tr.term.changed td.label').map((c) => c.text())

    it('changes the expense account, the warehouse and the template, not the balance account', async () => {
      vi.mocked(contractService.createContractAmend).mockResolvedValue({batch: undefined, violations: [
        violation('vendor.template[0].qty', 'error.contract_vendor_line_qty_invalid'), violation('vendor.location_id', 'error.contract_vendor_location_unknown'),
      ]})
      const w = await track(mount(AmendEditDialog, {props: {contract: vendorContract('1')}, attachTo: document.body}))
      expect(labels(w)).toEqual(['End date', 'Expense account', 'Receiving warehouse', 'Delivery template'])
      expect(term(w, 'template').find('[data-test=shown]').text()).toBe('lines: 1, total 10,50 $')
      expect(changed(w)).toEqual([])
      await choose(term(w, 'location').find('[data-test=input]'), '2')
      await cell(w, 'amount').setValue('12')
      expect(changed(w)).toEqual(['Receiving warehouse', 'Delivery template'])
      expect(term(w, 'template').find('[data-test=input]').text()).toBe('lines: 1, total 12,00 $')
      await save(w)
      expect(contractService.createContractAmend).toHaveBeenCalledWith({contract_id: '1', amend: expect.objectContaining({
        terms: expect.objectContaining({
          vendor: {expense_account_id: '2', location_id: '2', template: [{item_id: '5', qty: '2500', amount: '1200', expensed: false}]},
        }),
      })})
      expect(term(w, 'location').find('[data-test=term-error]').text()).toBe('Warehouse not found.')
      expect(lineRow(w).find('.cell-error').text()).toBe('The quantity cannot be negative.')
    })

    it('shows a posted amendment with the new template read-only', async () => {
      const c = vendorContract('1')
      const old = {date_end: c.date_end, deposit: undefined, work: undefined, loan: undefined,
        vendor: {expense_account: c.vendor!.expense_account, location: c.vendor!.location, template: c.vendor!.template}}
      const b = delivery('7', {operation: {id: 'amend', label: 'Amend'}, vendor_lines: [], location: undefined, posted: true,
        amend: {old_terms: old, new_terms: {...old, vendor: {...old.vendor, template: [vendorLine('2', {amount: '2000'})]}}}})
      const w = await track(mount(AmendEditDialog, {props: {contract: c, batch: b}, attachTo: document.body}))
      expect(changed(w)).toEqual(['Delivery template'])
      expect(term(w, 'template').find('[data-test=new]').text()).toBe('lines: 1, total 20,00 $')
      expect(cell(w, 'amount').text()).toBe('20,00')
      expect(w.find('[data-test=add-line]').exists()).toBe(false)
    })
  })
})
