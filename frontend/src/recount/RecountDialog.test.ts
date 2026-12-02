import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {recountService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import RecountDialog from './RecountDialog.vue'
import type {RecountPreset} from './recountForm'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  recountService: {recountAccountBalances: vi.fn(), recountItemStocks: vi.fn()},
}))

const mounted: VueWrapper[] = []
const mountDialog = async (preset: RecountPreset = {balances: true, stocks: true}) => {
  const w = mount(RecountDialog, {props: {preset}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const run = async (w: VueWrapper) => {
  await w.find('[data-test=run]').trigger('click')
  await flushPromises()
}
const balancesDiff = {account_id: '7', full_code: '1~2', was: '100', became: '150'}
const stockDiff = {item_id: '3', location_id: '4', lot_id: '5', was_qty: '10', was_amount: '1000', became_qty: '8', became_amount: '800'}

describe('RecountDialog', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(() => {
    vi.resetAllMocks()
    setLanguage('en_US')
    const dialogs = useDialogs()
    dialogs.closeMessage()
    dialogs.answerConfirm(false)
    vi.mocked(recountService.recountAccountBalances).mockResolvedValue({checked: '12', diffs: []})
    vi.mocked(recountService.recountItemStocks).mockResolvedValue({checked: '9', diffs: []})
  })

  it('explains the action and checks only the section of the opening command', async () => {
    const w = await mountDialog({balances: false, stocks: true})
    expect(w.find('[data-test=explain-what]').text()).toContain('derived values')
    expect(w.find('[data-test=explain-safe]').text()).toContain('never changed')
    expect((w.find('[data-test=balances]').element as HTMLInputElement).checked).toBe(false)
    expect((w.find('[data-test=stocks]').element as HTMLInputElement).checked).toBe(true)
    expect((w.find('[data-test=mode-check]').element as HTMLInputElement).checked).toBe(true)
  })

  it('disables Run while no section is checked', async () => {
    const w = await mountDialog({balances: false, stocks: false})
    expect(w.find('[data-test=run]').attributes('disabled')).toBeDefined()
    await w.find('[data-test=balances]').setValue(true)
    expect(w.find('[data-test=run]').attributes('disabled')).toBeUndefined()
  })

  it('checks without fixing and reports no discrepancies', async () => {
    const w = await mountDialog()
    await run(w)
    expect(recountService.recountAccountBalances).toHaveBeenCalledWith({fix: false})
    expect(recountService.recountItemStocks).toHaveBeenCalledWith({fix: false})
    expect(w.find('[data-test=balances-result] [data-test=checked]').text()).toBe('Checked: 12')
    expect(w.find('[data-test=stocks-result] [data-test=checked]').text()).toBe('Checked: 9')
    expect(w.findAll('[data-test=none]')).toHaveLength(2)
    expect(useDialogs().confirm.value).toBeNull()
  })

  it('lists discrepancies of the run sections only', async () => {
    vi.mocked(recountService.recountAccountBalances).mockResolvedValue({checked: '12', diffs: [balancesDiff]})
    const w = await mountDialog({balances: true, stocks: false})
    await run(w)
    expect(recountService.recountItemStocks).not.toHaveBeenCalled()
    expect(w.find('[data-test=found]').text()).toBe('Discrepancies found: 1')
    expect(w.findAll('[data-test=diff] td').map((c) => c.text())).toEqual(['1~2', '100', '150'])
    expect(w.find('[data-test=stocks-result]').exists()).toBe(false)
  })

  it('asks for confirmation before fixing and does nothing when declined', async () => {
    const w = await mountDialog()
    await w.find('[data-test=mode-fix]').setValue(true)
    await w.find('[data-test=run]').trigger('click')
    await flushPromises()
    expect(useDialogs().confirm.value).not.toBeNull()
    useDialogs().answerConfirm(false)
    await flushPromises()
    expect(recountService.recountAccountBalances).not.toHaveBeenCalled()
    expect(w.find('[data-test=balances-result]').exists()).toBe(false)
  })

  it('fixes after confirmation and reports fixed discrepancies', async () => {
    vi.mocked(recountService.recountItemStocks).mockResolvedValue({checked: '9', diffs: [stockDiff]})
    const w = await mountDialog()
    await w.find('[data-test=mode-fix]').setValue(true)
    await w.find('[data-test=run]').trigger('click')
    await flushPromises()
    useDialogs().answerConfirm(true)
    await flushPromises()
    expect(recountService.recountAccountBalances).toHaveBeenCalledWith({fix: true})
    expect(recountService.recountItemStocks).toHaveBeenCalledWith({fix: true})
    expect(w.find('[data-test=stocks-result] [data-test=found]').text()).toBe('Discrepancies fixed: 1')
    expect(w.findAll('[data-test=stocks-result] [data-test=diff] td').map((c) => c.text())).toEqual(['3', '4', '5', '10', '8', '1000', '800'])
  })

  it('shows an RPC error in the error dialog and keeps the dialog open', async () => {
    vi.mocked(recountService.recountAccountBalances).mockRejectedValue(new Error('no database is open'))
    const w = await mountDialog()
    await run(w)
    expect(useDialogs().message.value?.text).toBe('no database is open')
    expect(w.find('[data-test=balances-result]').exists()).toBe(false)
    expect(w.emitted('close')).toBeUndefined()
  })
})
