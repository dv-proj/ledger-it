import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {databaseService, exchangeService} from '@/api/rpc'
import {choose, pickerLabel, pickerValues, openPicker, pressBrowse} from '@/components/pickerTest'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import ExchangeEditDialog from './ExchangeEditDialog.vue'
import {counterparties, exchange, exchangeAccounts, settings, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  accountService: {listKinds: vi.fn(), listAccounts: vi.fn()},
  exchangeService: {createExchange: vi.fn(), updateExchange: vi.fn(), postExchange: vi.fn()},
}))

const mounted: VueWrapper[] = []
const mountDialog = async (e?: ReturnType<typeof exchange>) => {
  const w = mount(ExchangeEditDialog, {props: {exchange: e, accounts: exchangeAccounts, counterparties}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const amount = (w: VueWrapper, side: 'from' | 'to') => w.find(`[data-test=${side}-amount]`)
const save = async (w: VueWrapper) => {
  await w.find('footer button[type=submit]').trigger('click')
  await flushPromises()
}

const saveAndPost = async (w: VueWrapper) => {
  await w.find('[data-test=save-and-post]').trigger('click')
  await flushPromises()
}
const fill = async (w: VueWrapper) => {
  await choose(w.find('[data-test=from-account]'), '10:01')
  await choose(w.find('[data-test=to-account]'), '30')
  await amount(w, 'from').setValue('12,5')
  await amount(w, 'to').setValue('3,2')
}

describe('ExchangeEditDialog', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    useDialogs().closeCounterparties()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    await useShell().refreshSettings()
  })

  it('starts with disabled amounts, today and no counterparty; the accounts picker hides virtual and trading accounts', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('New currency exchange')
    expect(amount(w, 'from').attributes('disabled')).toBeDefined()
    expect(amount(w, 'to').attributes('disabled')).toBeDefined()
    expect(pickerLabel(w.find('[data-test=counterparty]'))).toBe('— not set —')
    expect((w.find('input[type=text]').element as HTMLInputElement).value).toMatch(/^\d{2}\.\d{2}\.\d{4} \d{2}:\d{2}$/)
    await openPicker(w.find('[data-test=from-account]'))
    expect(pickerValues()).toEqual(['', '10', '10:01', '10:02', '20', '30'])
    // У полей счета, как у всех полей выбора, - кнопка "..." (окно счетов), кнопки "+" нет
    expect(document.body.querySelector('.picker-popup [data-test=picker-browse]')).not.toBeNull()
    expect(document.body.querySelector('.picker-popup .picker-add')).toBeNull()
  })

  it('enables an amount after choosing its account and shows the currency mark', async () => {
    const w = await mountDialog()
    await choose(w.find('[data-test=from-account]'), '10:01')
    await choose(w.find('[data-test=to-account]'), '30')
    expect(amount(w, 'from').attributes('disabled')).toBeUndefined()
    expect(amount(w, 'to').attributes('disabled')).toBeUndefined()
    expect(w.find('[data-test=from-mark]').text()).toBe('$')
    expect(w.find('[data-test=to-mark]').text()).toBe('KWD')
  })

  it('sends the amounts in minimal units and closes with the saved id', async () => {
    vi.mocked(exchangeService.createExchange).mockResolvedValue({exchange: exchange('9'), violations: []})
    const w = await mountDialog()
    await choose(w.find('[data-test=from-account]'), '10:01')
    await choose(w.find('[data-test=to-account]'), '30')
    await choose(w.find('[data-test=counterparty]'), 'A:1')
    await amount(w, 'from').setValue('12,5')
    await amount(w, 'to').setValue('3,2')
    await w.find('[data-test=note]').setValue('fx')
    await save(w)
    expect(vi.mocked(exchangeService.createExchange).mock.calls[0]![0]).toMatchObject({
      from_account_id: '2', from_amount: '1250', to_account_id: '5', to_amount: '3200', counterparty_id: '2', note: 'fx',
    })
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('shows violations next to the fields and stays open', async () => {
    vi.mocked(exchangeService.createExchange).mockResolvedValue({exchange: undefined, violations: [
      violation('from_account_id', 'error.exchange_account_required'),
      violation('to_account_id', 'error.exchange_accounts_same'),
      violation('from_amount', 'error.exchange_amount_invalid'),
      violation('lines[0].counterparty_id', 'error.batch_counterparty_required', {exchange_field: 'counterparty_id'}),
    ]})
    const w = await mountDialog()
    await save(w)
    const errors = w.findAll('.field').map((f) => f.find('.error').exists() ? f.find('.error').text() : '')
    expect(errors[1]).toContain('counterparty')
    expect(errors[2]).toBe('Select an account.')
    expect(errors[3]).toBe('The amount must be greater than zero.')
    expect(errors[4]).toBe('The source and destination accounts must differ.')
    expect(w.emitted('close')).toBeUndefined()
    // правка поля снимает его ошибку
    await choose(w.find('[data-test=from-account]'), '10:01')
    expect(w.findAll('.field')[2]!.find('.error').exists()).toBe(false)
  })

  it('edits an existing exchange by id', async () => {
    vi.mocked(exchangeService.updateExchange).mockResolvedValue({exchange: exchange('4'), violations: []})
    const w = await mountDialog(exchange('4'))
    expect(w.find('.dialog-title-text').text()).toBe('Currency exchange')
    expect((amount(w, 'from').element as HTMLInputElement).value).toBe('10,50')
    expect((amount(w, 'to').element as HTMLInputElement).value).toBe('130000')
    await save(w)
    expect(vi.mocked(exchangeService.updateExchange).mock.calls[0]![0]).toMatchObject({id: '4', exchange: {from_amount: '1050', to_amount: '130000'}})
  })

  it('opens the counterparties window in pick mode with "...", reloads the list and fills the field', async () => {
    const dialogs = useDialogs()
    const reloadCounterparties = vi.fn().mockResolvedValue(undefined)
    const w = await mountDialog()
    await w.setProps({reloadCounterparties})
    await pressBrowse(w.find('[data-test=counterparty]'))
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['counterparties'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '3')
    await flushPromises()
    expect(reloadCounterparties).toHaveBeenCalledTimes(1)
    expect(pickerLabel(w.find('[data-test=counterparty]'))).toBe('B')
  })

  describe('save and post', () => {
    it('saves, posts and closes with the saved id', async () => {
      vi.mocked(exchangeService.createExchange).mockResolvedValue({exchange: exchange('9'), violations: []})
      vi.mocked(exchangeService.postExchange).mockResolvedValue({exchange: exchange('9', {posted: true}), violations: []})
      const w = await mountDialog()
      await fill(w)
      await saveAndPost(w)
      expect(vi.mocked(exchangeService.postExchange).mock.calls[0]![0]).toEqual({id: '9'})
      expect(w.emitted('saved')![0]).toEqual(['9'])
      expect(w.emitted('close')).toHaveLength(1)
    })

    it('does not post when saving has violations', async () => {
      vi.mocked(exchangeService.createExchange).mockResolvedValue({exchange: undefined, violations: [violation('from_amount', 'error.exchange_amount_invalid')]})
      const w = await mountDialog()
      await saveAndPost(w)
      expect(exchangeService.postExchange).not.toHaveBeenCalled()
      expect(w.text()).toContain('The amount must be greater than zero.')
      expect(w.emitted('close')).toBeUndefined()
    })

    it('stays open on posting violations, maps exchange_field, lists the rest and retries by update', async () => {
      vi.mocked(exchangeService.createExchange).mockResolvedValue({exchange: exchange('9'), violations: []})
      vi.mocked(exchangeService.updateExchange).mockResolvedValue({exchange: exchange('9'), violations: []})
      vi.mocked(exchangeService.postExchange).mockResolvedValueOnce({exchange: undefined, violations: [
        violation('lines[0].counterparty_id', 'error.exchange_counterparty_unknown', {id: '5', exchange_field: 'counterparty_id'}),
        violation('from_account_id', 'error.exchange_trading_account_missing', {currency_id: 'USD'}),
        violation('lines[1].amount', 'error.exchange_amount_invalid'),
      ]}).mockResolvedValueOnce({exchange: exchange('9', {posted: true}), violations: []})
      const w = await mountDialog()
      await fill(w)
      await saveAndPost(w)
      expect(w.emitted('close')).toBeUndefined()
      expect(w.emitted('saved')![0]).toEqual(['9'])
      expect(w.find('.dialog-title-text').text()).toBe('Currency exchange')
      const errors = w.findAll('.field').map((f) => f.find('.error').exists() ? f.find('.error').text() : '')
      expect(errors[1]).toContain('Unknown counterparty')
      expect(errors[2]).toBe('Currency USD has no trading account.')
      expect(w.find('[data-test=general-errors]').text()).toBe('The amount must be greater than zero.')
      await saveAndPost(w)
      expect(exchangeService.createExchange).toHaveBeenCalledTimes(1)
      expect(vi.mocked(exchangeService.updateExchange).mock.calls[0]![0]).toMatchObject({id: '9'})
      expect(w.emitted('close')).toHaveLength(1)
    })

    it('Ctrl+Shift+Enter triggers save and post, Ctrl+Enter only saves', async () => {
      vi.mocked(exchangeService.createExchange).mockResolvedValue({exchange: exchange('9'), violations: []})
      vi.mocked(exchangeService.postExchange).mockResolvedValue({exchange: exchange('9', {posted: true}), violations: []})
      const w = await mountDialog()
      await fill(w)
      await w.find('[data-test=note]').trigger('keydown', {key: 'Enter', ctrlKey: true, shiftKey: true})
      await flushPromises()
      expect(exchangeService.postExchange).toHaveBeenCalledTimes(1)
      const w2 = await mountDialog()
      await fill(w2)
      vi.mocked(exchangeService.postExchange).mockClear()
      await w2.find('[data-test=note]').trigger('keydown', {key: 'Enter', ctrlKey: true})
      await flushPromises()
      expect(exchangeService.postExchange).not.toHaveBeenCalled()
    })
  })
})
