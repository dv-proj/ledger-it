import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {useEnums} from '@/enums/store'
import type {Account} from '@/api/gen/ledger'
import {accountService, batchService, databaseService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import AccountEditDialog from './AccountEditDialog.vue'
import {acc, usd, uzs} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  batchService: {listOperations: vi.fn()},
  accountService: {listKinds: vi.fn(), createAccount: vi.fn(), updateAccount: vi.fn()},
  databaseService: {getSettings: vi.fn(), listDatabaseCurrencies: vi.fn()},
}))

const accounts = [
  acc('1', '0', 0, {code: '10', has_children: true}),
  acc('2', '1', 1, {code: '01'}),
  acc('3', '0', 0, {code: '20', kind_id: 'income', kind_name: 'Revenue'}),
]

type Props = {account?: Account; parentId?: string; currencyId?: string; kindId?: string}
const mountDialog = (props: Props = {}) => mount(AccountEditDialog, {props: {accounts, ...props}, attachTo: document.body})
const inputs = (w: ReturnType<typeof mountDialog>) => {
  const i = w.findAll('input')
  return {parent: i[0]!, code: i[1]!, name: i[2]!, currency: i[3]!, kind: w.find('select'), kindText: i[4]}
}
const attrs = (el: {attributes(k: string): string | undefined}) => el.attributes('disabled') !== undefined

describe('AccountEditDialog', () => {
  beforeEach(async () => {
    vi.resetAllMocks()
    vi.mocked(accountService.listKinds).mockResolvedValue({kinds: [{id: 'assets', name: 'Assets', invert_sign: false}, {id: 'equity', name: 'Equity', invert_sign: true}, {id: 'income', name: 'Revenue', invert_sign: true}]})
    vi.mocked(batchService.listOperations).mockResolvedValue({operations: [{id: 'other', label: 'Other'}, {id: 'money_move', label: 'Money movement'}]})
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
    expect(accountService.createAccount).toHaveBeenCalledWith({parent_id: '0', code: '30', name: 'Capital', currency_id: 'USD', kind_id: 'equity'})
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
    expect(accountService.createAccount).toHaveBeenCalledWith({parent_id: '3', code: '01', name: 'x', currency_id: 'USD', kind_id: 'income'})
    w.unmount()
  })

  it('edits an account and offers a parent list without it and its subtree', async () => {
    const w = mountDialog({account: accounts[0]})
    await flushPromises()
    expect(w.find('header').text()).toBe('Edit account')
    const f = inputs(w)
    expect((f.code.element as HTMLInputElement).value).toBe('10')
    await f.parent.trigger('focusin')
    await w.find('.combo .arrow').trigger('click')
    const values = w.findAll('.combo').at(0)!.findAll('li .value').map((o) => o.text())
    expect(values).toEqual(['— top level —', '20'])
    await f.name.setValue('Renamed')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(accountService.updateAccount).toHaveBeenCalledWith({id: '1', account: {parent_id: '0', code: '10', name: 'Renamed', currency_id: 'USD', kind_id: '1'}})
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
