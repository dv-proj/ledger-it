import {describe, expect, it, vi} from 'vitest'
import * as api from '@/api/shell'
import {languageName, languages, setLanguage, t, translate} from '.'
import {loadExternalLocales} from './external'

vi.mock('@/api/shell', () => ({externalLocales: vi.fn()}))

describe('внешние переводы', () => {
  it('добавляют язык и заменяют ключи встроенного; пропущенное берется из en_US', async () => {
    vi.mocked(api.externalLocales).mockResolvedValue({
      de_DE: {'language.name': 'Deutsch', 'menu.file': 'Datei'},
      ru_RU: {'menu.file': 'ФАЙЛ'},
    })
    await loadExternalLocales()
    expect(languages).toEqual(['de_DE', 'en_US', 'ru_RU'])
    expect(translate('de_DE', 'menu.file')).toBe('Datei')
    expect(translate('de_DE', 'menu.file.settings')).toBe('Settings')
    expect(translate('ru_RU', 'menu.file')).toBe('ФАЙЛ')
    expect(translate('ru_RU', 'menu.file.settings')).toBe('Настройки')
    setLanguage('de_DE')
    expect(t('menu.file')).toBe('Datei')
    setLanguage('en_US')
  })

  it('без бэкенда остаются встроенные', async () => {
    vi.mocked(api.externalLocales).mockRejectedValue(new Error('no binding'))
    vi.spyOn(console, 'warn').mockImplementation(() => {})
    await expect(loadExternalLocales()).resolves.toBeUndefined()
  })

  it('название языка - из его локали, иначе код', async () => {
    vi.mocked(api.externalLocales).mockResolvedValue({fr_FR: {'menu.file': 'Fichier'}})
    await loadExternalLocales()
    expect(languageName('ru_RU')).toBe('Русский')
    expect(languageName('fr_FR')).toBe('FR_FR')
  })
})
