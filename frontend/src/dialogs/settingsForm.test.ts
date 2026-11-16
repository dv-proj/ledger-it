import {flushPromises} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import type {Settings} from '@/api/gen/ledger'
import {databaseService, referenceService} from '@/api/rpc'
import * as api from '@/api/shell'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {useDialogs} from './store'
import {useSettingsForm} from './settingsForm'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {getSettings: vi.fn(), updateSettings: vi.fn()},
  referenceService: {listCurrencies: vi.fn()},
}))

const get = vi.mocked(databaseService.getSettings)
const update = vi.mocked(databaseService.updateSettings)
const list = vi.mocked(referenceService.listCurrencies)

const stored: Settings = {
  created_at: '20261115102030', title: 'Home', default_currency_id: 'USD', language: 'en_US', code_separator: ':',
  date_format: 'YYYY-MM-DD', time_format: 'hh:mm:ss', decimal_separator: '.',
}
const en = [{id: 'EUR', symbol: '€', name: 'Euro', denom: 100}, {id: 'USD', symbol: '$', name: 'US Dollar', denom: 100}]
const ru = [{id: 'RUB', symbol: '₽', name: 'Российский рубль', denom: 100}]

const viol = (field: string, key: string, params: Record<string, string> = {}, message = 'fallback') =>
  ({field, key, params, message})

async function makeForm() {
  const form = useSettingsForm()
  expect(await form.load()).toBe(true)
  return form
}

describe('settings form', () => {
  beforeEach(async () => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    setLanguage('en_US')
    get.mockResolvedValue(stored)
    update.mockResolvedValue({violations: []})
    // открытая БД: заголовок окна берётся из названия
    vi.mocked(api.openDatabase).mockResolvedValue('/tmp/a.ledgerit')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/tmp/a.ledgerit', db_title: 'Home', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    list.mockImplementation(async ({language}) => ({currencies: language === 'ru_RU' ? ru : en}))
  })

  it('loads the settings into the fields and the currency list for the database language', async () => {
    const form = await makeForm()
    expect(form.title.value).toBe('Home')
    expect(form.language.value).toBe('en_US')
    expect(form.defaultCurrency.value).toBe('USD')
    expect(form.codeSeparator.value).toBe(':')
    expect(form.dateFormat.value).toBe('YYYY-MM-DD')
    expect(form.timeFormat.value).toBe('hh:mm:ss')
    expect(form.decimalSeparator.value).toBe('.')
    expect(form.currencies.value).toEqual(en)
    expect(form.loaded.value).toBe(true)
    expect(list).toHaveBeenCalledWith({language: 'en_US'})
  })

  it('shows created_at read-only, formatted with the stored database formats', async () => {
    const form = await makeForm()
    const shell = useShell()
    expect(form.createdAt.value).toBe(shell.formatDateTime('20261115102030'))
    expect(form.createdAt.value).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/)
    // правка формата в форме не меняет отображение до сохранения
    form.dateFormat.value = 'DD.MM.YYYY'
    expect(form.createdAt.value).toMatch(/^\d{4}-\d{2}-\d{2} /)
  })

  it('load failure shows the error and reports false', async () => {
    get.mockRejectedValue(new Error('no db'))
    const form = useSettingsForm()
    expect(await form.load()).toBe(false)
    expect(form.loaded.value).toBe(false)
    expect(useDialogs().message.value?.text).toBe('no db')
    expect(await form.submit()).toBe(false)
    expect(update).not.toHaveBeenCalled()
  })

  it('language change reloads the currency list', async () => {
    const form = await makeForm()
    form.language.value = 'ru_RU'
    await flushPromises()
    expect(list).toHaveBeenLastCalledWith({language: 'ru_RU'})
    expect(form.currencies.value).toEqual(ru)
  })

  it('upper-cases the default currency code', async () => {
    const form = await makeForm()
    form.defaultCurrency.value = 'eur'
    expect(form.defaultCurrency.value).toBe('EUR')
  })

  describe('submit', () => {
    it('sends all editable fields', async () => {
      const form = await makeForm()
      form.title.value = ' Work '
      form.defaultCurrency.value = 'eur'
      form.codeSeparator.value = '/'
      form.dateFormat.value = 'DD.MM.YYYY'
      form.timeFormat.value = 'hh:mm'
      form.decimalSeparator.value = ','
      get.mockResolvedValue({...stored, title: 'Work'})
      expect(await form.submit()).toBe(true)
      expect(update).toHaveBeenCalledWith({
        title: 'Work', default_currency_id: 'EUR', language: 'en_US', code_separator: '/',
        date_format: 'DD.MM.YYYY', time_format: 'hh:mm', decimal_separator: ',',
      })
      expect(form.busy.value).toBe(false)
    })

    it('success refreshes the shell store and the window title', async () => {
      const form = await makeForm()
      get.mockResolvedValue({...stored, title: 'Renamed', date_format: 'DD/MM/YYYY', decimal_separator: ','})
      expect(await form.submit()).toBe(true)
      const shell = useShell()
      expect(shell.dbTitle.value).toBe('Renamed')
      expect(shell.dateFormat.value).toBe('DD/MM/YYYY')
      expect(shell.decimalSeparator.value).toBe(',')
      expect(api.setWindowTitle).toHaveBeenLastCalledWith(expect.stringContaining('Renamed'))
    })

    it('shows violations per field and does not refresh the store', async () => {
      const form = await makeForm()
      get.mockClear()
      update.mockResolvedValue({violations: [
        viol('date_format', 'error.date_format_invalid'),
        viol('default_currency_id', 'error.default_currency_unknown', {id: 'QQQ'}),
        viol('code_separator', 'error.code_separator_in_use', {code: 'a/b'}),
        viol('title', 'dialog.create_db.error.title_required'),
      ]})
      expect(await form.submit()).toBe(false)
      expect(Object.keys(form.errors.value).sort()).toEqual(['codeSeparator', 'dateFormat', 'defaultCurrency', 'title'])
      expect(form.errors.value.defaultCurrency).toBe('Currency QQQ is not in the database currency list.')
      expect(form.errors.value.codeSeparator).toContain('a/b')
      expect(get).not.toHaveBeenCalled()
      expect(form.busy.value).toBe(false)
    })

    it('editing a field clears only its errors', async () => {
      const form = await makeForm()
      update.mockResolvedValue({violations: [
        viol('time_format', 'error.time_format_invalid'),
        viol('decimal_separator', 'error.decimal_separator_invalid'),
      ]})
      await form.submit()
      form.timeFormat.value = 'hh:mm'
      expect(Object.keys(form.errors.value)).toEqual(['decimalSeparator'])
    })

    it('messages follow the interface language and fall back to the backend message', async () => {
      const form = await makeForm()
      update.mockResolvedValue({violations: [
        viol('title', 'dialog.create_db.error.title_required'),
        viol('language', 'no.such.key', {}, 'Bad language'),
      ]})
      setLanguage('ru_RU')
      await form.submit()
      expect(form.errors.value.title).toBe('Введите название.')
      expect(form.errors.value.language).toBe('Bad language')
    })

    it('RPC failure shows the error dialog and keeps the values', async () => {
      const form = await makeForm()
      update.mockRejectedValue(new Error('write failed'))
      expect(await form.submit()).toBe(false)
      expect(useDialogs().message.value?.text).toBe('write failed')
      expect(form.title.value).toBe('Home')
      expect(form.busy.value).toBe(false)
    })
  })
})
