import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {getOpenAsTab} from '@/api/shell'
import {setLanguage} from '@/i18n'
import OpenAsTabToggle from './OpenAsTabToggle.vue'
import {resetReferenceModes} from './references'

vi.mock('@/api/shell')

describe('OpenAsTabToggle', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    setLanguage('en_US')
    resetReferenceModes()
  })

  it('shows the saved mode when the tab is restored at startup, before any reference was opened from the menu', async () => {
    vi.mocked(getOpenAsTab).mockResolvedValue({units: true})
    const w = mount(OpenAsTabToggle, {props: {reference: 'units'}})
    await flushPromises()
    expect((w.find('[data-test=open-as-tab]').element as HTMLInputElement).checked).toBe(true)
  })
})
