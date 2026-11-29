import {flushPromises} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {accountMovementService, accountService, analyticService, databaseService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {signedAmount, splitAmount, useMovementForm} from './movementForm'
import type {MovementCopy} from './movementList'
import {analyticSets, movement, movementAccounts, settings, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  analyticService: {listAnalyticSets: vi.fn().mockResolvedValue({sets: []})},
  accountMovementService: {createAccountMovement: vi.fn(), updateAccountMovement: vi.fn(), postAccountMovement: vi.fn(), unpostAccountMovement: vi.fn()},
}))

const make = async (doc?: ReturnType<typeof movement>, copy?: MovementCopy) => {
  const form = useMovementForm(doc, copy)
  await flushPromises()
  return form
}
const ok = (d = movement('1')) => ({account_movement: d, violations: []})

describe('signedAmount / splitAmount', () => {
  it('makes income positive and expense negative, empty fields give 0', () => {
    expect(signedAmount('10,5', '', 100, ',')).toBe('1050')
    expect(signedAmount('', '3', 100, ',')).toBe('-300')
    expect(signedAmount('', '', 100, ',')).toBe('0')
    expect(signedAmount('', '0', 100, ',')).toBe('0')
  })

  it('splits a signed amount back into the income or expense field', () => {
    expect(splitAmount('1050', 100, ',')).toEqual({income: '10,50', expense: ''})
    expect(splitAmount('-300', 100, ',')).toEqual({income: '', expense: '3,00'})
  })
})

describe('useMovementForm', () => {
  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts: movementAccounts})
    vi.mocked(analyticService.listAnalyticSets).mockResolvedValue({sets: analyticSets})
    await useShell().refreshSettings()
  })

  it('offers non-virtual, non-trading header accounts and line accounts of the header currency only, without the header account', async () => {
    const form = await make()
    expect(form.accountChoices.value.map((o) => o.value)).toEqual(['1', '2', '3', '4', '5', '8'])
    form.setAccount('4') // USD
    expect(form.currency.value?.id).toBe('USD')
    expect(form.currencyText.value).toBe('USD US Dollar')
    expect(form.lineAccountChoices(form.lines.value[0]!).map((o) => o.value)).toEqual(['1', '2', '8'])
  })

  it('warns at once about a line account of another currency and keeps it in the line choices', async () => {
    const form = await make()
    form.setAccount('4')
    const line = form.lines.value[0]!
    form.setLineAccount(line, '3') // UZS, например выбран в окне справочника
    expect(form.lineAccountWarning(line)).toBe('The account currency UZS differs from the document currency USD')
    expect(form.lineAccountChoices(line).map((o) => o.value)).toContain('3')
    form.setLineAccount(line, '2')
    expect(form.lineAccountWarning(line)).toBe('')
  })

  it('warns at once about an income from a money account, but not about an expense to it', async () => {
    const form = await make()
    form.setAccount('4')
    const line = form.lines.value[0]!
    form.setLineAccount(line, '8') // денежный счет
    expect(form.lineAccountWarning(line)).toBe('')
    form.setIncome(line, '5')
    expect(form.lineAccountWarning(line)).toBe('Income from a money account: enter the transfer in the document of the sending account')
    form.setExpense(line, '5')
    expect(form.lineAccountWarning(line)).toBe('')
    form.setIncome(line, '5')
    form.setLineAccount(line, '2') // не денежный счет
    expect(form.lineAccountWarning(line)).toBe('')
  })

  it('sends signed amounts, the line analytic set and note; the trailing empty line is not sent', async () => {
    vi.mocked(accountMovementService.createAccountMovement).mockResolvedValue(ok())
    const form = await make()
    form.setAccount('4')
    const a = form.lines.value[0]!
    form.setLineAccount(a, '2')
    form.setIncome(a, '10,5')
    form.setLineNote(a, 'salary')
    const b = form.lines.value[1]!
    form.setLineAccount(b, '1')
    form.setExpense(b, '3')
    form.setLineAnalyticSet(b, '1')
    expect(form.lines.value).toHaveLength(3)
    await form.submit()
    const input = vi.mocked(accountMovementService.createAccountMovement).mock.calls[0]![0]
    expect(input).toMatchObject({account_id: '4', note: ''})
    expect(input.lines).toEqual([
      {account_id: '2', amount: '1050', analytic_set_id: '0', note: 'salary'},
      {account_id: '1', amount: '-300', analytic_set_id: '1', note: ''},
    ])
  })

  it('typing into one amount column clears the other', async () => {
    const form = await make()
    const line = form.lines.value[0]!
    form.setIncome(line, '5')
    form.setExpense(line, '2')
    expect(line.income).toBe('')
    expect(line.expense).toBe('2')
  })

  it('computes the totals of the document only', async () => {
    const form = await make()
    form.setAccount('4')
    form.setIncome(form.lines.value[0]!, '1000')
    form.setExpense(form.lines.value[1]!, '250,5')
    form.setExpense(form.lines.value[2]!, '0,5')
    expect(form.totalsMinor.value).toEqual({income: '100000', expense: '25100', saldo: '74900'})
    expect(form.totals.value).toEqual({income: '1 000,00', expense: '251,00', saldo: '749,00'})
  })

  it('fills the default analytic set of the line account, replaces only an auto-filled one', async () => {
    const form = await make()
    form.setAccount('4')
    const line = form.lines.value[0]!
    form.setLineAccount(line, '8') // счет с набором аналитик по умолчанию Beta
    expect(line.analyticSet).toBe('3')
    form.setLineAccount(line, '2') // у счета нет набора аналитик: подставленный убирается
    expect(line.analyticSet).toBe('')
    form.setLineAnalyticSet(line, '1')
    form.setLineAccount(line, '8') // выбор пользователя не трогается
    expect(line.analyticSet).toBe('1')
  })

  it('loads a saved document: signed amounts split into the columns', async () => {
    const form = await make(movement('5'))
    expect(form.account.value).toBe('4')
    expect(form.lines.value.map((l) => [l.account, l.income, l.expense, l.analyticSet, l.note])).toEqual([
      ['2', '10,50', '', '', 'line1'], ['2', '', '3,00', '1', 'line2'], ['', '', '', '', ''],
    ])
    expect(form.totals.value.saldo).toBe('7,50')
  })

  it('a posted document is view only without the trailing empty line', async () => {
    const form = await make(movement('5', {posted: true, ledger_batch_id: '9'}))
    expect(form.viewOnly.value).toBe(true)
    expect(form.lines.value).toHaveLength(2)
    expect(await form.submit()).toBeUndefined()
    expect(accountMovementService.updateAccountMovement).not.toHaveBeenCalled()
  })

  it('duplicate: a new unsaved document with the lines of the source, the current moment and the copy note', async () => {
    vi.mocked(accountMovementService.createAccountMovement).mockResolvedValue(ok())
    const src = movement('5', {posted: true, ledger_batch_id: '9', date_time: '20200101000000'})
    const form = await make(undefined, {doc: src, note: 'copy of 5'})
    expect(form.current.value).toBeUndefined()
    expect(form.viewOnly.value).toBe(false)
    expect(form.note.value).toBe('copy of 5')
    expect(form.dateTime.value).not.toContain('2020')
    expect(createCalls()).toBe(0)
    await form.submit()
    const input = vi.mocked(accountMovementService.createAccountMovement).mock.calls[0]![0]
    expect(input).toMatchObject({account_id: '4', note: 'copy of 5'})
    expect(input.lines.map((l) => l.amount)).toEqual(['1050', '-300'])
  })

  it('binds backend violations to the header and line fields; the rest are general', async () => {
    vi.mocked(accountMovementService.updateAccountMovement).mockResolvedValue({account_movement: undefined, violations: [
      violation('account_id', 'error.x'), violation('lines[1].amount', 'error.y'), violation('lines[0].analytic_set_id', 'error.z'), violation('lines', 'error.w'),
    ]})
    const form = await make(movement('5'))
    expect(await form.submit()).toBeUndefined()
    const [a, b] = form.lines.value
    expect(form.headerError('account_id')).toBe('error.x')
    expect(form.lineError(b!, 'amount')).toBe('error.y')
    expect(form.lineError(a!, 'analytic_set_id')).toBe('error.z')
    expect(form.generalErrors.value).toEqual(['error.w'])
    form.setExpense(b!, '4')
    expect(form.lineError(b!, 'amount')).toBe('')
  })
})

const createCalls = (): number => vi.mocked(accountMovementService.createAccountMovement).mock.calls.length
