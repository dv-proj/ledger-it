import {flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {batchService, databaseService} from '@/api/rpc'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {useTabs} from '@/tabs/store'
import GlEntriesButton from './GlEntriesButton.vue'
import {batchFocusRequest} from './focusRequest'
import {batch, settings} from './testData'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn()},
  batchService: {listBatches: vi.fn()},
}))

const mounted: VueWrapper[] = []
const mountButton = (props: { batchId: string; posted: boolean }) => {
  const w = mount(GlEntriesButton, {props, attrs: {'data-test': 'entries'}, attachTo: document.body})
  mounted.push(w)
  return w
}

describe('GlEntriesButton', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  beforeEach(async () => {
    vi.resetAllMocks()
    setLanguage('en_US')
    useTabs().clear()
    batchFocusRequest.value = null
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    await useShell().refreshSettings()
  })

  it('is disabled for a document that is not posted or has no batch', () => {
    expect(mountButton({batchId: '9', posted: false}).find('[data-test=entries]').attributes('disabled')).toBeDefined()
    expect(mountButton({batchId: '0', posted: true}).find('[data-test=entries]').attributes('disabled')).toBeDefined()
    expect(mountButton({batchId: '', posted: true}).find('[data-test=entries]').attributes('disabled')).toBeDefined()
    expect(mountButton({batchId: '9', posted: true}).find('[data-test=entries]').attributes('disabled')).toBeUndefined()
  })

  it('offers "Go to" and "Show" in the dropdown', async () => {
    const w = mountButton({batchId: '9', posted: true})
    expect(w.find('[data-test=entries]').text()).toContain('GL entries')
    await w.find('[data-test=entries]').trigger('click')
    expect(w.findAll('[role=menuitem]').map((i) => i.text())).toEqual(['Go to', 'Show'])
  })

  it('"Go to" opens the GL entries tab and posts the request to select the batch', async () => {
    const w = mountButton({batchId: '9', posted: true})
    await w.find('[data-test=entries]').trigger('click')
    await w.find('[data-test=entries-go]').trigger('click')
    expect(useTabs().activeId.value).toBe('batches')
    expect(batchFocusRequest.value?.id).toBe('9')
    expect(w.find('[role=menu]').exists()).toBe(false)
  })

  it('"Show" opens the read-only dialog of the batch and closes it', async () => {
    vi.mocked(batchService.listBatches).mockResolvedValue({batches: [batch('9', {posted: true})]})
    const w = mountButton({batchId: '9', posted: true})
    await w.find('[data-test=entries]').trigger('click')
    await w.find('[data-test=entries-show]').trigger('click')
    await flushPromises()
    expect(w.find('.dialog-title-text').text()).toBe('GL entry #9')
    expect(useTabs().activeId.value).toBe('')
    await w.find('footer .btn').trigger('click')
    expect(w.find('.dialog-title-text').exists()).toBe(false)
  })
})
