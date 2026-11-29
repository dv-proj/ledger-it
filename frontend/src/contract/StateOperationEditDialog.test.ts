import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {contractService, databaseService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {useEnums} from '@/enums/store'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import StateOperationEditDialog from './StateOperationEditDialog.vue'
import type {StateOperationId} from './stateOperationForm'
import {contract, history, operations, settings, violation} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  contractService: {createStateOperation: vi.fn(), updateStateOperation: vi.fn(), postContractBatch: vi.fn(), unpostContractBatch: vi.fn()},
}))

const mounted: VueWrapper[] = []
const mountDialog = async (operation: StateOperationId, b?: ReturnType<typeof history>) => {
  const w = mount(StateOperationEditDialog, {props: {contract: contract('1'), operation, batch: b}, attachTo: document.body})
  mounted.push(w)
  await flushPromises()
  return w
}
const dateInput = (w: VueWrapper) => w.find('[data-test=date-time] input')
const save = async (w: VueWrapper) => {
  await w.find('footer button[type=submit]').trigger('click')
  await flushPromises()
}
const saveAndPost = async (w: VueWrapper) => {
  await w.find('[data-test=save-and-post]').trigger('click')
  await flushPromises()
}
const ok = (b = history('9')) => ({batch: b, violations: []})

describe('StateOperationEditDialog', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    // Названия операций - из кэша перечислений открытой БД
    useEnums().contractOperations.value = operations('')
    vi.resetAllMocks()
    setLanguage('en_US')
    useDialogs().closeMessage()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    await useShell().refreshSettings()
  })

  it('has only the date-time and the note and names the operation in the title', async () => {
    const w = await mountDialog('open')
    expect(w.find('.dialog-title-text').text()).toBe('New operation: Open')
    expect(w.findAll('.field')).toHaveLength(2)
    expect(w.find('[data-test=date-time]').exists()).toBe(true)
    expect(w.find('[data-test=note]').exists()).toBe(true)
    const w2 = await mountDialog('close')
    expect(w2.find('.dialog-title-text').text()).toBe('New operation: Close')
  })

  it('proposes the contract start date for a new opening and the current moment for a new closing', async () => {
    vi.mocked(contractService.createStateOperation).mockResolvedValue(ok())
    const shell = useShell()
    const start = new Date(2026, 10, 1)
    const w = await mountDialog('open')
    expect((dateInput(w).element as HTMLInputElement).value).toBe(`${shell.formatDate(start)} ${shell.formatTime(start)}`)
    await save(w)
    // местная полночь даты начала уходит в API как момент UTC
    const iso = start.toISOString()
    const utc = iso.slice(0, 4) + iso.slice(5, 7) + iso.slice(8, 10) + iso.slice(11, 13) + iso.slice(14, 16) + iso.slice(17, 19)
    expect(contractService.createStateOperation).toHaveBeenCalledWith(expect.objectContaining({operation_id: 'open', date_time: utc}))
    const now = new Date()
    const w2 = await mountDialog('close')
    expect((dateInput(w2).element as HTMLInputElement).value).toContain(shell.formatDate(now))
  })

  it('creates an unposted operation of the contract with the typed date-time and the note', async () => {
    vi.mocked(contractService.createStateOperation).mockResolvedValue(ok())
    const w = await mountDialog('close')
    await dateInput(w).setValue(useShell().formatDateTime('20261105103000'))
    await w.find('[data-test=note]').setValue('bye')
    await save(w)
    expect(contractService.createStateOperation).toHaveBeenCalledWith({contract_id: '1', operation_id: 'close', date_time: '20261105103000', note: 'bye'})
    expect(contractService.postContractBatch).not.toHaveBeenCalled()
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('sends an empty date as now and blocks the saving of an unreadable one with the format hint', async () => {
    vi.mocked(contractService.createStateOperation).mockResolvedValue(ok())
    const w = await mountDialog('open')
    await dateInput(w).setValue('bad')
    await flushPromises()
    expect(w.find('.datetime-field').classes()).toContain('invalid')
    expect(w.find('.error').text()).toMatch(/^Enter the date and time as /)
    await save(w)
    await saveAndPost(w)
    expect(contractService.createStateOperation).not.toHaveBeenCalled()
    await dateInput(w).setValue('')
    await save(w)
    expect(contractService.createStateOperation).toHaveBeenCalledWith(expect.objectContaining({date_time: '0'}))
  })

  it('updates an unposted operation by its id', async () => {
    vi.mocked(contractService.updateStateOperation).mockResolvedValue(ok(history('4', {note: 'x'})))
    const w = await mountDialog('open', history('4'))
    expect(w.find('.dialog-title-text').text()).toBe('Operation: Open')
    expect((dateInput(w).element as HTMLInputElement).value).toBe(useShell().formatDateTime('20261105103000'))
    await w.find('[data-test=note]').setValue('x')
    await save(w)
    expect(contractService.updateStateOperation).toHaveBeenCalledWith({id: '4', date_time: '20261105103000', note: 'x'})
    expect(contractService.createStateOperation).not.toHaveBeenCalled()
  })

  it('shows the backend violations of the date at the field and stays open', async () => {
    vi.mocked(contractService.createStateOperation).mockResolvedValue({batch: undefined, violations: [violation('date_time', 'error.contract_date_invalid')]})
    const w = await mountDialog('open')
    await save(w)
    expect(w.find('.error').text()).toBe('Invalid date or time.')
    expect(w.emitted('close')).toBeUndefined()
  })

  it('saves and posts, closing the dialog on success', async () => {
    vi.mocked(contractService.createStateOperation).mockResolvedValue(ok())
    vi.mocked(contractService.postContractBatch).mockResolvedValue(ok(history('9', {posted: true})))
    const w = await mountDialog('open')
    await saveAndPost(w)
    expect(contractService.postContractBatch).toHaveBeenCalledWith({id: '9'})
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.emitted('close')).toHaveLength(1)
  })

  it('stays open as an editor of the saved operation when posting is refused and shows the violation', async () => {
    vi.mocked(contractService.createStateOperation).mockResolvedValue(ok())
    vi.mocked(contractService.postContractBatch).mockResolvedValue({batch: undefined, violations: [violation('id', 'error.contract_not_draft')]})
    const w = await mountDialog('open')
    await saveAndPost(w)
    expect(w.emitted('close')).toBeUndefined()
    expect(w.emitted('saved')![0]).toEqual(['9'])
    expect(w.find('.dialog-title-text').text()).toBe('Operation: Open')
    expect(w.find('[data-test=general-errors]').text()).toContain('Draft')
    // повторное сохранение изменяет уже созданную операцию
    vi.mocked(contractService.updateStateOperation).mockResolvedValue(ok())
    await save(w)
    expect(contractService.updateStateOperation).toHaveBeenCalledWith(expect.objectContaining({id: '9'}))
  })

  it('opens a posted operation read-only and unposts it', async () => {
    vi.mocked(contractService.unpostContractBatch).mockResolvedValue(ok(history('1')))
    const w = await mountDialog('open', history('1', {posted: true}))
    expect(w.find('.dialog-title-text').text()).toBe('Operation: Open (posted)')
    expect(w.find('[data-test=view-notice]').exists()).toBe(true)
    expect(w.find('footer button[type=submit]').exists()).toBe(false)
    expect((w.find('[data-test=note]').element as HTMLInputElement).readOnly).toBe(true)
    expect((dateInput(w).element as HTMLInputElement).readOnly).toBe(true)
    await w.find('[data-test=unpost]').trigger('click')
    await flushPromises()
    expect(contractService.unpostContractBatch).toHaveBeenCalledWith({id: '1'})
    expect(w.emitted('saved')![0]).toEqual(['1'])
    expect(w.find('.dialog-title-text').text()).toBe('Operation: Open')
  })
})
