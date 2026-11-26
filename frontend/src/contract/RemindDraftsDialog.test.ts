import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {contractService, databaseService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import RemindDraftsDialog from './RemindDraftsDialog.vue'
import {depositContract, depositOp, settings, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  contractService: {createRemindDrafts: vi.fn()},
}))

const c = depositContract('1', {remind_rules: [
  {id: '1', operation_id: 'topup', period_kind: 'month', day_no: '5'}, {id: '2', operation_id: 'topup', period_kind: 'month', day_no: '20'},
  {id: '3', operation_id: 'interest', period_kind: 'days', day_no: '30'},
]})
const mounted: VueWrapper[] = []
const mountDialog = async () => {
  const w = mount(RemindDraftsDialog, {props: {contract: c, sample: depositOp('7')}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const field = (w: VueWrapper, name: string) => w.find(`[data-test=${name}]`)
const create = async (w: VueWrapper) => {
  await field(w, 'create').trigger('click')
  await flushPromises()
}

describe('RemindDraftsDialog', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    await useShell().refreshSettings()
  })

  it('shows the sample and the rules of its operation, the period mode and 00:00 by default', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('Create drafts: Top-up')
    expect(field(w, 'sample').text()).toBe(`Operation 7 of ${useShell().formatDateTime('20261105103000')}`)
    expect(field(w, 'rules').text()).toBe('Day of the month: 5; Day of the month: 20')
    expect((field(w, 'mode-period').element as HTMLInputElement).checked).toBe(true)
    expect(field(w, 'date-to').exists()).toBe(true)
    expect(field(w, 'count').exists()).toBe(false)
    expect((field(w, 'time').find('input').element as HTMLInputElement).value).toBe('00:00')
  })

  it('creates the drafts for a period and shows the created count and the skipped dates with reasons', async () => {
    vi.mocked(contractService.createRemindDrafts).mockResolvedValue({created_ids: ['10', '11'], skipped: [
      {date: '20261205', reason: 'exists'}, {date: '20270105', reason: 'out_of_range'},
    ], violations: []})
    const w = await mountDialog()
    await field(w, 'date-from').find('input').setValue('01.11.2026')
    await field(w, 'date-to').find('input').setValue('31.01.2027')
    await field(w, 'time').find('input').setValue('09:30')
    await create(w)
    expect(contractService.createRemindDrafts).toHaveBeenCalledWith({
      contract_id: '1', operation_id: 'topup', mode: 'period', sample_id: '7', date_from: '20261101', date_to: '20270131', count: '0', time_of_day: '93000',
    })
    expect(field(w, 'created').text()).toBe('Drafts created: 2.')
    expect(w.findAll('[data-test=skipped]').map((e) => e.text())).toEqual([
      '05.12.2026 — An operation on this date already exists', '05.01.2027 — Outside the contract period',
    ])
    expect(w.emitted('created')![0]).toEqual([['10', '11']])
    expect(field(w, 'create').exists()).toBe(false)
    await field(w, 'close').trigger('click')
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('creates N repetitions from a date', async () => {
    vi.mocked(contractService.createRemindDrafts).mockResolvedValue({created_ids: ['10'], skipped: [], violations: []})
    const w = await mountDialog()
    await field(w, 'mode-count').setValue(true)
    expect(field(w, 'date-to').exists()).toBe(false)
    await field(w, 'date-from').find('input').setValue('01.11.2026')
    await field(w, 'count').setValue('3')
    await create(w)
    expect(contractService.createRemindDrafts).toHaveBeenCalledWith(expect.objectContaining({mode: 'count', date_from: '20261101', date_to: '0', count: '3', time_of_day: '0'}))
    expect(w.findAll('[data-test=skipped]')).toHaveLength(0)
  })

  it('shows the violations at the fields and the general ones below; nothing is created', async () => {
    vi.mocked(contractService.createRemindDrafts).mockResolvedValue({created_ids: [], skipped: [], violations: [
      violation('date_to', 'error.contract_remind_range_invalid'), violation('date_start', 'error.contract_remind_start_required'),
    ]})
    const w = await mountDialog()
    await create(w)
    expect(w.find('.error').text()).toBe('The period end is before its start.')
    expect(field(w, 'general-errors').text()).toBe('Set the contract start date for an "Every N days" rule.')
    expect(field(w, 'summary').exists()).toBe(false)
    expect(w.emitted('created')).toBeUndefined()
  })
})
