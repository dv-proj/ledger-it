import {beforeEach, describe, expect, it, vi} from 'vitest'
import * as api from '@/api/shell'
import {applyTheme, initTheme} from './theme'

vi.mock('@/api/shell')

const root = document.documentElement

describe('applyTheme', () => {
  beforeEach(() => {
    root.removeAttribute('data-theme')
    root.style.colorScheme = ''
    vi.resetAllMocks()
  })

  it.each([
    ['light', 'light', 'light'],
    ['dark', 'dark', 'dark'],
  ])('%s sets the attribute and color-scheme', (theme, attr, scheme) => {
    applyTheme(theme)
    expect(root.getAttribute('data-theme')).toBe(attr)
    expect(root.style.colorScheme).toBe(scheme)
  })

  it('system and unknown values remove the attribute', () => {
    applyTheme('dark')
    applyTheme('system')
    expect(root.hasAttribute('data-theme')).toBe(false)
    expect(root.style.colorScheme).toBe('light dark')
    applyTheme('dark')
    applyTheme('blue')
    expect(root.hasAttribute('data-theme')).toBe(false)
  })

  it('initTheme applies the saved theme at load', async () => {
    vi.mocked(api.shellState).mockResolvedValue({theme: 'dark'} as api.ShellStateDto)
    await initTheme()
    expect(root.getAttribute('data-theme')).toBe('dark')
  })

  it('initTheme survives a backend failure', async () => {
    vi.mocked(api.shellState).mockRejectedValue(new Error('no binding'))
    await expect(initTheme()).resolves.toBeUndefined()
    expect(root.hasAttribute('data-theme')).toBe(false)
  })
})
