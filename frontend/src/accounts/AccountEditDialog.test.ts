import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {useEnums} from '@/enums/store'
import {type Account, CounterpartyRequirement} from '@/api/gen/ledger'
import {accountService, batchService, counterpartyService, databaseService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import AccountEditDialog from './AccountEditDialog.vue'
import {acc, usd, uzs} from './testData'
import {optionsOf} from '@/components/comboTest'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  batchService: {listOperations: vi.fn()},
  accountService: {listKinds: vi.fn(), createAccount: vi.fn(), updateAccount: vi.fn()},
  counterpartyService: {listCounterparties: vi.fn()},
  databaseService: {getSettings: vi.fn(), listDatabaseCurrencies: vi.fn()},
}))

const accounts = [
  acc('1', '0', 0, {code: '10', has_children: true}),
  acc('2', '1', 1, {code: '01'}),
  acc('3', '0', 0, {code: '20', kind_id: 'income', kind_name: 'Revenue'}),
]

type Props = {accounts?: Account[]; account?: Account; parentId?: string; currencyId?: string; kindId?: string}
const mountDialog = (props: Props = {}) => mount(AccountEditDialog, {props: {accounts, ...props}, attachTo: document.body})
const inputs = (w: ReturnType<typeof mountDialog>) => {
  const i = w.findAll('input')
  return {parent: i[0]!, code: i[1]!, name: i[2]!, currency: i[3]!, kind: w.find('select:not([data-test=counterparty-required])'), kindText: i[4]}
}
const attrs = (el: {attributes(k: string): string | undefined}) => el.attributes('disabled') !== undefined

describe('AccountEditDialog', () => {
  beforeEach(async () => {
    vi.resetAllMocks()
    vi.mocked(accountService.listKinds).mockResolvedValue({kinds: [{id: 'assets', name: 'Assets', invert_sign: false}, {id: 'equity', name: 'Equity', invert_sign: true}, {id: 'income', name: 'Revenue', invert_sign: true}]})
    vi.mocked(batchService.listOperations).mockResolvedValue({operations: [{id: 'other', label: 'Other'}, {id: 'general', label: 'General operation'}]})
    await useEnums().load()
    useDialogs().closeMessage()
    setLanguage('en_US')
    vi.mocked(databaseService.listDatabaseCurrencies).mockResolvedValue({currencies: [usd, uzs]})
    vi.mocked(accountService.createAccount).mockResolvedValue({account: acc('9', '0', 0), violations: []})
    vi.mocked(accountService.updateAccount).mockResolvedValue({account: acc('2', '1', 1), violations: []})
  })

  it('creates a top-level account with a chosen kind and emits the id', async () => {
    const w = mountDialog({currencyId: 'USD'})
    await flushPromises()
    expect(w.find('header').text()).toBe('New account')
    const f = inputs(w)
    expect((f.parent.element as HTMLInputElement).value).toBe('— top level —')
    expect(f.kind.exists()).toBe(true)
    await f.code.setValue('3~0')
    expect((f.code.element as HTMLInputElement).value).toBe('30')
    await f.name.setValue(' Capital ')
    await f.kind.setValue('equity')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(accountService.createAccount).toHaveBeenCalledWith({parent_id: '0', code: '30', name: 'Capital', currency_id: 'USD', kind_id: 'equity', counterparty_required: 0, default_counterparty_id: '0'})
    expect(w.emitted('saved')?.[0]).toEqual(['9'])
    w.unmount()
  })

  it('a child shows the parent kind read-only and sends it', async () => {
    const w = mountDialog({parentId: '3', currencyId: 'USD'})
    await flushPromises()
    const f = inputs(w)
    expect((f.parent.element as HTMLInputElement).value).toBe('20')
    expect(f.kind.exists()).toBe(false)
    expect((f.kindText!.element as HTMLInputElement).value).toBe('Revenue')
    expect(attrs(f.kindText!)).toBe(true)
    await f.code.setValue('01')
    await f.name.setValue('x')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(accountService.createAccount).toHaveBeenCalledWith({parent_id: '3', code: '01', name: 'x', currency_id: 'USD', kind_id: 'income', counterparty_required: 0, default_counterparty_id: '0'})
    w.unmount()
  })

  describe('counterparty required', () => {
    const select = (w: ReturnType<typeof mountDialog>) => w.find('select[data-test=counterparty-required]')
    const optionTexts = (w: ReturnType<typeof mountDialog>) => select(w).findAll('option').map((o) => o.text())
    // 10 (Да, действующее Да) -> 01 (Наследовать, действующее Да); 20 без признака
    const flagged = [
      acc('1', '0', 0, {code: '10', has_children: true, counterparty_required: CounterpartyRequirement.COUNTERPARTY_REQUIREMENT_YES, counterparty_required_effective: true}),
      acc('2', '1', 1, {code: '01', counterparty_required_effective: true}),
      acc('3', '0', 0, {code: '20'}),
    ]

    it('offers Inherit, Yes and No; inherit shows the effective value of the parent', async () => {
      const w = mountDialog({accounts: flagged, parentId: '1', currencyId: 'USD'})
      await flushPromises()
      expect(optionTexts(w)).toEqual(['Inherit (now: Yes)', 'Yes', 'No'])
      await w.findAll('input')[0]!.setValue('20')
      expect(optionTexts(w)[0]).toBe('Inherit (now: No)')
      w.unmount()
    })

    it('sends the chosen value', async () => {
      const w = mountDialog({accounts: flagged, parentId: '3', currencyId: 'USD'})
      await flushPromises()
      await select(w).setValue(String(CounterpartyRequirement.COUNTERPARTY_REQUIREMENT_NO))
      await w.findAll('input')[1]!.setValue('01')
      await w.findAll('input')[2]!.setValue('x')
      await w.find('form').trigger('submit')
      await flushPromises()
      expect(vi.mocked(accountService.createAccount).mock.calls[0]![0].counterparty_required).toBe(CounterpartyRequirement.COUNTERPARTY_REQUIREMENT_NO)
      w.unmount()
    })

    it('shows the stored value when editing and disables Yes for a trading account', async () => {
      const w = mountDialog({accounts: flagged, account: flagged[0]})
      await flushPromises()
      expect((select(w).element as HTMLSelectElement).value).toBe(String(CounterpartyRequirement.COUNTERPARTY_REQUIREMENT_YES))
      w.unmount()
      const trading = acc('5', '0', 0, {code: 'TR', is_trading: true})
      const t = mountDialog({accounts: [trading], account: trading})
      await flushPromises()
      expect(select(t).findAll('option')[1]!.attributes('disabled')).toBeDefined()
      expect(t.text()).toContain('A trading account cannot require a counterparty.')
      t.unmount()
    })

    it('shows the violation of the field', async () => {
      vi.mocked(accountService.updateAccount).mockResolvedValue({
        account: undefined, violations: [{field: 'counterparty_required', key: 'error.account_counterparty_trading', params: {}, message: 'x'}],
      })
      const w = mountDialog({accounts: flagged, account: flagged[1]})
      await flushPromises()
      await w.find('form').trigger('submit')
      await flushPromises()
      expect(w.find('.error').text()).toBe('A trading account cannot require a counterparty.')
      w.unmount()
    })
  })

  describe('default counterparty', () => {
    const cps = [
      {id: '1', level: 0, has_children: true, parent_id: '0', code: 'A', full_code: 'A', name: 'Alpha', has_operations: false},
      {id: '2', level: 1, has_children: false, parent_id: '1', code: '1', full_code: 'A~1', name: 'Alpha one', has_operations: false},
    ]
    const field = (w: ReturnType<typeof mountDialog>) => w.find('[data-test=default-counterparty] input')
    const list = [
      acc('1', '0', 0, {code: '10', has_children: true, default_counterparty: {id: '1', full_code: 'A', name: 'Alpha'}, default_counterparty_effective: {id: '1', full_code: 'A', name: 'Alpha'}}),
      acc('2', '1', 1, {code: '01', default_counterparty_effective: {id: '1', full_code: 'A', name: 'Alpha'}}),
    ]
    beforeEach(() => {
      vi.mocked(counterpartyService.listCounterparties).mockResolvedValue({counterparties: cps})
    })

    it('sends the chosen counterparty id, 0 when empty and -1 for unknown text', async () => {
      const w = mountDialog({currencyId: 'USD'})
      await flushPromises()
      await w.findAll('input')[1]!.setValue('01')
      await w.findAll('input')[2]!.setValue('x')
      await w.find('form').trigger('submit')
      await flushPromises()
      expect(vi.mocked(accountService.createAccount).mock.calls[0]![0].default_counterparty_id).toBe('0')
      await field(w).setValue('a:1')
      await field(w).setValue('A:1')
      await w.find('form').trigger('submit')
      await flushPromises()
      expect(vi.mocked(accountService.createAccount).mock.calls[1]![0].default_counterparty_id).toBe('2')
      await field(w).setValue('nope')
      await w.find('form').trigger('submit')
      await flushPromises()
      expect(vi.mocked(accountService.createAccount).mock.calls[2]![0].default_counterparty_id).toBe('-1')
      w.unmount()
    })

    it('shows the loaded own value when editing', async () => {
      const w = mountDialog({accounts: list, account: list[0]})
      await flushPromises()
      expect((field(w).element as HTMLInputElement).value).toBe('A')
      w.unmount()
    })

    it('shows the inherited value as a hint when the own value is empty', async () => {
      const w = mountDialog({accounts: list, account: list[1]})
      await flushPromises()
      expect((field(w).element as HTMLInputElement).value).toBe('')
      expect(w.text()).toContain('Inherit (now: A Alpha)')
      const top = mountDialog({accounts: list, parentId: '0', currencyId: 'USD'})
      await flushPromises()
      expect(top.text()).toContain('Inherit (now: none)')
      w.unmount()
      top.unmount()
    })

    it('shows the violation at the field', async () => {
      vi.mocked(accountService.updateAccount).mockResolvedValue({
        account: undefined, violations: [{field: 'default_counterparty_id', key: 'error.account_default_counterparty_unknown', params: {id: '-1'}, message: 'x'}],
      })
      const w = mountDialog({accounts: list, account: list[1]})
      await flushPromises()
      await w.find('form').trigger('submit')
      await flushPromises()
      expect(w.find('.error').text()).toBe('Unknown default counterparty -1.')
      w.unmount()
    })
  })

  it('edits an account and offers a parent list without it and its subtree', async () => {
    const w = mountDialog({account: accounts[0]})
    await flushPromises()
    expect(w.find('header').text()).toBe('Edit account')
    const f = inputs(w)
    expect((f.code.element as HTMLInputElement).value).toBe('10')
    await f.parent.trigger('focusin')
    await w.find('.combo .arrow').trigger('click')
    const values = optionsOf(w.findAll('.combo').at(0)!, '.value')
    expect(values).toEqual(['— top level —', '20'])
    await f.name.setValue('Renamed')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(accountService.updateAccount).toHaveBeenCalledWith({id: '1', account: {parent_id: '0', code: '10', name: 'Renamed', currency_id: 'USD', kind_id: '1', counterparty_required: 0, default_counterparty_id: '0'}})
    w.unmount()
  })

  it('moves an account under another parent via the parent field', async () => {
    const w = mountDialog({account: accounts[1]})
    await flushPromises()
    await inputs(w).parent.setValue('20')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(vi.mocked(accountService.updateAccount).mock.calls[0]![0].account!.parent_id).toBe('3')
    w.unmount()
  })

  it('locks the currency when the account has postings', async () => {
    const w = mountDialog({account: acc('2', '1', 1, {has_operations: true})})
    await flushPromises()
    expect(attrs(inputs(w).currency)).toBe(true)
    expect(w.text()).toContain('postings or is a trading account')
    expect(attrs(inputs(w).code)).toBe(false)
    w.unmount()
  })

  it('locks code, parent and currency of a trading account', async () => {
    const w = mountDialog({account: acc('2', '1', 1, {is_trading: true})})
    await flushPromises()
    const f = inputs(w)
    expect([attrs(f.parent), attrs(f.code), attrs(f.currency)]).toEqual([true, true, true])
    expect(w.text()).toContain('trading account; its code and parent')
    w.unmount()
  })

  it('shows violations next to the fields and does not emit saved', async () => {
    vi.mocked(accountService.createAccount).mockResolvedValue({
      account: undefined,
      violations: [
        {field: 'code', key: 'error.account_code_duplicate', params: {full_code: '10~01'}, message: ''},
        {field: 'name', key: 'error.account_name_required', params: {}, message: ''},
        {field: 'currency_id', key: 'error.account_currency_unknown', params: {id: 'XXX'}, message: ''},
      ],
    })
    const w = mountDialog({parentId: '1'})
    await flushPromises()
    await w.find('form').trigger('submit')
    await flushPromises()
    const errors = w.findAll('.error').map((e) => e.text())
    expect(errors).toEqual(['An account with the code 10~01 already exists.', 'The account name is required.', 'Unknown currency XXX.'])
    expect(w.emitted('saved')).toBeUndefined()
    w.unmount()
  })
})
