import {beforeEach, describe, expect, it, vi} from 'vitest'
import * as api from '@/api/shell'
import {languages, setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {useMainMenu} from './mainMenu'
import {isSeparator, type MenuItem} from './types'

vi.mock('@/api/shell')

const shape = (nodes: ReturnType<typeof useMainMenu>['value']): unknown[] =>
  nodes.map((n) => (isSeparator(n) ? '-' : n.children ? {[n.id]: shape(n.children)} : n.id))

describe('useMainMenu', () => {
  beforeEach(async () => {
    vi.mocked(api.closeDatabase).mockResolvedValue()
    await useShell().closeDatabase()
    setLanguage('en_US')
  })

  it('структура соответствует спецификации', () => {
    const menu = useMainMenu()
    expect(shape(menu.value)).toEqual([
      {file: ['db.open', 'db.create', 'db.close', '-', {settings: [{language: languages.map((l) => `lang.${l}`)}, 'db.params']}, '-', 'app.exit']},
      'app.about',
    ])
  })

  it('отмечен только текущий язык', () => {
    const file = useMainMenu().value[0] as MenuItem
    const settings = file.children?.find((n) => n.id === 'settings') as MenuItem
    const langs = (settings.children?.[0] as MenuItem).children as MenuItem[]
    expect(langs.filter((l) => l.checked).map((l) => l.id)).toEqual(['lang.en_US'])
  })

  it('Close database недоступен без открытой базы', async () => {
    const menu = useMainMenu()
    const close = () => ((menu.value[0] as MenuItem).children?.[2] as MenuItem).enabled
    expect(close()).toBe(false)
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    await useShell().openDatabase()
    expect(close()).toBe(true)
  })
})
