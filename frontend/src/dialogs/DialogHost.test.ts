import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {unitService} from '@/api/rpc'
import {setLanguage} from '@/i18n'
import DialogHost from './DialogHost.vue'
import {useDialogs} from './store'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  unitService: {listUnits: vi.fn(), createUnit: vi.fn(), updateUnit: vi.fn(), deleteUnit: vi.fn()},
}))

describe('DialogHost: pick windows', () => {
  const dialogs = useDialogs()
  beforeEach(() => {
    vi.resetAllMocks()
    setLanguage('en_US')
    vi.mocked(unitService.listUnits).mockResolvedValue({units: [{id: '1', code: 'pcs', name: 'Pieces', denom: 1, used: false}]})
  })

  it('shows the requested catalog window in pick mode, above the normal one, and resolves the choice', async () => {
    const w = mount(DialogHost, {attachTo: document.body})
    dialogs.openUnits()
    await flushPromises()
    expect(w.findAll('[role=dialog]')).toHaveLength(1)
    expect(w.find('[data-test=pick]').exists()).toBe(false)

    const result = dialogs.pick('units')
    await flushPromises()
    const dialogsShown = w.findAll('[role=dialog]')
    expect(dialogsShown).toHaveLength(2)
    // окно выбора идет последним, поэтому рисуется поверх
    expect(dialogsShown[1]!.find('[data-test=pick]').exists()).toBe(true)
    await dialogsShown[1]!.find('tbody tr').trigger('dblclick')
    expect(await result).toBe('1')
    await flushPromises()
    expect(w.findAll('[role=dialog]')).toHaveLength(1)
    dialogs.closeUnits()
    w.unmount()
  })

  it('resolves null when the pick window is closed with Escape; the window behind stays', async () => {
    const w = mount(DialogHost, {attachTo: document.body})
    dialogs.openUnits()
    const result = dialogs.pick('units')
    await flushPromises()
    await w.findAll('.overlay')[1]!.trigger('keydown', {key: 'Escape'})
    expect(await result).toBeNull()
    await flushPromises()
    expect(w.findAll('[role=dialog]')).toHaveLength(1)
    dialogs.closeUnits()
    w.unmount()
  })
})
