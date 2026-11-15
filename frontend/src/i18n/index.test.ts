import {beforeEach, describe, expect, it} from 'vitest'
import {dictionaries, languages, setLanguage, t, translate} from './index'

describe('i18n', () => {
  beforeEach(() => setLanguage('en_US'))

  it('находит языки по файлам локалей', () => {
    expect(languages).toEqual(expect.arrayContaining(['en_US', 'ru_RU']))
  })

  it('переключает язык и html lang', () => {
    setLanguage('ru_RU')
    expect(t('menu.file')).toBe('Файл')
    expect(document.documentElement.lang).toBe('ru-RU')
  })

  it('подставляет параметры', () => {
    expect(t('dialog.about.version', {version: '1.2'})).toBe('Version 1.2')
  })

  it('откатывается на en_US, затем на ключ', () => {
    expect(translate('xx_XX', 'menu.file')).toBe('File')
    expect(translate('ru_RU', 'no.such.key')).toBe('no.such.key')
  })

  it('отвергает неизвестный язык', () => {
    expect(() => setLanguage('xx_XX')).toThrow()
  })

  it('в каждом языке есть все ключи en_US', () => {
    const keys = Object.keys(dictionaries['en_US'] ?? {}).sort()
    for (const lang of languages) expect(Object.keys(dictionaries[lang] ?? {}).sort(), lang).toEqual(keys)
  })
})
