import {flushPromises} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {databaseService, referenceService} from '@/api/rpc'
import * as api from '@/api/shell'
import {setLanguage} from '@/i18n'
import {useShell} from '@/shell/store'
import {useCreateDatabaseForm} from './createDatabaseForm'
import {useDialogs} from './store'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  databaseService: {createDatabase: vi.fn(), validateCreateDatabase: vi.fn(), getSettings: vi.fn()},
  referenceService: {listCurrencies: vi.fn()},
}))

const list = vi.mocked(referenceService.listCurrencies)
const create = vi.mocked(databaseService.createDatabase)
const validate = vi.mocked(databaseService.validateCreateDatabase)
const pick = vi.mocked(api.pickNewDatabasePath)

const en = [
  {id: 'EUR', symbol: '€', name: 'Euro', denom: 100},
  {id: 'JPY', symbol: '¥', name: 'Japanese Yen', denom: 1},
  {id: 'USD', symbol: '$', name: 'US Dollar', denom: 100},
]
const ru = [
  {id: 'EUR', symbol: '€', name: 'Евро', denom: 100},
  {id: 'JPY', symbol: '¥', name: 'Японская иена', denom: 1},
  {id: 'RUB', symbol: '₽', name: 'Российский рубль', denom: 100},
  {id: 'USD', symbol: '$', name: 'Доллар США', denom: 100},
]

async function makeForm() {
  const form = useCreateDatabaseForm()
  await form.loadCurrencies()
  return form
}

describe('create database form', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    setLanguage('en_US')
    validate.mockResolvedValue({violations: []})
    list.mockImplementation(async ({language}) => ({currencies: language === 'ru_RU' ? ru : en}))
  })

  it('fills the default currency from the list', async () => {
    const form = await makeForm()
    expect(list).toHaveBeenCalledWith({language: 'en_US'})
    expect(form.code.value).toBe('USD')
    expect(form.symbol.value).toBe('$')
    expect(form.name.value).toBe('US Dollar')
    expect(form.denom.value).toBe(100)
    expect(form.codeSeparator.value).toBe(':')
    expect([form.dateFormat.value, form.timeFormat.value, form.decimalSeparator.value])
      .toEqual(['YYYY-MM-DD', 'hh:mm:ss', '.'])
  })

  it('upper-cases the code and autofills on a known code', async () => {
    const form = await makeForm()
    form.code.value = 'jpy'
    expect(form.code.value).toBe('JPY')
    expect([form.symbol.value, form.name.value, form.denom.value]).toEqual(['¥', 'Japanese Yen', 1])
  })

  it('keeps manual values for a custom code', async () => {
    const form = await makeForm()
    form.code.value = 'XYZ'
    form.name.value = 'My coin'
    form.symbol.value = 'M'
    form.denom.value = 1000
    expect([form.symbol.value, form.name.value, form.denom.value]).toEqual(['M', 'My coin', 1000])
  })

  it('language switch re-localizes the name and reloads the list', async () => {
    const form = await makeForm()
    form.language.value = 'ru_RU'
    await flushPromises()
    expect(list).toHaveBeenLastCalledWith({language: 'ru_RU'})
    expect(form.name.value).toBe('Доллар США')
    expect(form.tr('dialog.create_db.field.title')).toBe('Название')
  })

  it('language switch keeps a manually edited name', async () => {
    const form = await makeForm()
    form.name.value = 'Buck'
    form.language.value = 'ru_RU'
    await flushPromises()
    expect(form.name.value).toBe('Buck')
  })

  it('picking a known code again resets the manual-edit flag', async () => {
    const form = await makeForm()
    form.name.value = 'Buck'
    form.code.value = 'EUR'
    form.language.value = 'ru_RU'
    await flushPromises()
    expect(form.name.value).toBe('Евро')
  })

  it('uses the language default currency code', async () => {
    setLanguage('ru_RU')
    const form = await makeForm()
    expect(form.code.value).toBe('RUB')
    expect(form.name.value).toBe('Российский рубль')
  })

  it('currency list failure shows the error dialog and the form stays usable', async () => {
    list.mockRejectedValue(new Error('list failed'))
    const form = await makeForm()
    expect(useDialogs().message.value?.text).toBe('list failed')
    form.code.value = 'ABC'
    expect(form.code.value).toBe('ABC')
  })

  describe('backend validation', () => {
    const viol = (field: string, key: string, params: Record<string, string> = {}, message = 'fallback') =>
      ({field, key, params, message})

    it('sends the form values with an empty path', async () => {
      const form = await makeForm()
      form.title.value = ' Home '
      await form.submit()
      expect(validate).toHaveBeenCalledWith({
        path: '', title: 'Home', language: 'en_US',
        currency: {id: 'USD', symbol: '$', name: 'US Dollar', denom: 100},
        code_separator: ':', test_data: false,
        date_format: 'YYYY-MM-DD', time_format: 'hh:mm:ss', decimal_separator: '.',
      })
    })

    it('shows violations per field and stops', async () => {
      const form = await makeForm()
      validate.mockResolvedValue({violations: [
        viol('title', 'dialog.create_db.error.title_required'),
        viol('currency.id', 'dialog.create_db.error.code_invalid'),
        viol('currency.name', 'dialog.create_db.error.name_conflict', {id: 'EUR'}),
      ]})
      expect(await form.submit()).toBe(false)
      expect(Object.keys(form.errors.value).sort()).toEqual(['code', 'name', 'title'])
      expect(form.errors.value.name).toBe('This name is already used by currency EUR.')
      expect(pick).not.toHaveBeenCalled()
      expect(create).not.toHaveBeenCalled()
      expect(form.busy.value).toBe(false)
    })

    it('messages follow the dialog language', async () => {
      const form = await makeForm()
      validate.mockResolvedValue({violations: [viol('title', 'dialog.create_db.error.title_required')]})
      await form.submit()
      form.language.value = 'ru_RU'
      await flushPromises()
      expect(form.errors.value.title).toBe('Введите название.')
    })

    it('falls back to the message for an untranslated key', async () => {
      const form = await makeForm()
      validate.mockResolvedValue({violations: [viol('code_separator', 'no.such.key', {}, 'Bad separator')]})
      await form.submit()
      expect(form.errors.value.codeSeparator).toBe('Bad separator')
    })

    it('shows a violation of an unknown field in the general line', async () => {
      const form = await makeForm()
      validate.mockResolvedValue({violations: [viol('other', 'no.such.key', {}, 'Something wrong')]})
      await form.submit()
      expect(form.errors.value).toEqual({})
      expect(form.generalError.value).toBe('Something wrong')
    })

    it('editing a field clears only its errors', async () => {
      const form = await makeForm()
      validate.mockResolvedValue({violations: [
        viol('title', 'dialog.create_db.error.title_required'),
        viol('code_separator', 'dialog.create_db.error.separator_invalid'),
        viol('currency.id', 'dialog.create_db.error.code_invalid'),
      ]})
      await form.submit()
      form.title.value = 'Home'
      form.code.value = 'abc'
      expect(Object.keys(form.errors.value)).toEqual(['codeSeparator'])
    })

    it('sends edited formats and maps their violations to the fields', async () => {
      const form = await makeForm()
      form.dateFormat.value = 'DD.MM.YYYY'
      form.timeFormat.value = 'hh:mm'
      form.decimalSeparator.value = ','
      validate.mockResolvedValue({violations: [
        viol('date_format', 'error.date_format_invalid'),
        viol('time_format', 'error.time_format_invalid'),
        viol('decimal_separator', 'error.decimal_separator_invalid'),
      ]})
      expect(await form.submit()).toBe(false)
      expect(validate).toHaveBeenCalledWith(expect.objectContaining({
        date_format: 'DD.MM.YYYY', time_format: 'hh:mm', decimal_separator: ',',
      }))
      expect(Object.keys(form.errors.value).sort()).toEqual(['dateFormat', 'decimalSeparator', 'timeFormat'])
      form.dateFormat.value = 'YYYY'
      expect(form.errors.value.dateFormat).toBeUndefined()
    })

    it('validate RPC failure shows the error dialog', async () => {
      const form = await makeForm()
      validate.mockRejectedValue(new Error('validate failed'))
      expect(await form.submit()).toBe(false)
      expect(useDialogs().message.value?.text).toBe('validate failed')
      expect(pick).not.toHaveBeenCalled()
      expect(form.busy.value).toBe(false)
    })
  })

  describe('submit', () => {
    it('cancelled path picker does not call RPC', async () => {
      const form = await makeForm()
      form.title.value = 'Home'
      pick.mockResolvedValue('')
      expect(await form.submit()).toBe(false)
      expect(create).not.toHaveBeenCalled()
      expect(form.busy.value).toBe(false)
    })

    it('success sends the request, updates the shell and reports done', async () => {
      const form = await makeForm()
      form.title.value = ' Home '
      form.testData.value = true
      pick.mockResolvedValue('/tmp/h.ledgerit')
      create.mockResolvedValue({info: {path: '/tmp/h.ledgerit', title: 'Home'}, violations: []})
      vi.mocked(api.shellState).mockResolvedValue({wal: true} as api.ShellStateDto)
      vi.mocked(databaseService.getSettings).mockResolvedValue(
        {created_at: '0', title: 'Home', default_currency_id: 'USD', language: 'en_US', code_separator: ':',
          date_format: 'YYYY-MM-DD', time_format: 'hh:mm:ss', decimal_separator: '.'})
      expect(await form.submit()).toBe(true)
      expect(validate.mock.invocationCallOrder[0]).toBeLessThan(pick.mock.invocationCallOrder[0]!)
      expect(pick.mock.invocationCallOrder[0]).toBeLessThan(create.mock.invocationCallOrder[0]!)
      expect(create).toHaveBeenCalledWith({
        path: '/tmp/h.ledgerit', title: 'Home', language: 'en_US',
        currency: {id: 'USD', symbol: '$', name: 'US Dollar', denom: 100},
        code_separator: ':', test_data: true,
        date_format: 'YYYY-MM-DD', time_format: 'hh:mm:ss', decimal_separator: '.',
      })
      const shell = useShell()
      expect(shell.dbPath.value).toBe('/tmp/h.ledgerit')
      expect(shell.dbTitle.value).toBe('Home')
      expect(api.setWindowTitle).toHaveBeenCalledWith('Home — Ledger It')
    })

    it('violations returned by create are bound to the fields', async () => {
      const form = await makeForm()
      form.title.value = 'Home'
      pick.mockResolvedValue('/tmp/h.ledgerit')
      create.mockResolvedValue({info: undefined, violations: [
        {field: 'code_separator', key: 'dialog.create_db.error.separator_invalid', params: {}, message: 'x'}]})
      expect(await form.submit()).toBe(false)
      expect(Object.keys(form.errors.value)).toEqual(['codeSeparator'])
      expect(useDialogs().message.value).toBeFalsy()
      expect(databaseService.getSettings).not.toHaveBeenCalled()
      expect(form.busy.value).toBe(false)
    })

    it('RPC failure shows the error and keeps the values', async () => {
      const form = await makeForm()
      form.title.value = 'Home'
      pick.mockResolvedValue('/tmp/h.ledgerit')
      create.mockRejectedValue(new Error('exists'))
      expect(await form.submit()).toBe(false)
      expect(useDialogs().message.value?.text).toBe('exists')
      expect(form.title.value).toBe('Home')
      expect(form.busy.value).toBe(false)
    })

    it('OK is disabled while the request is running', async () => {
      const form = await makeForm()
      form.title.value = 'Home'
      let release: (path: string) => void = () => {}
      pick.mockReturnValue(new Promise<string>((r) => (release = r)))
      const running = form.submit()
      expect(form.busy.value).toBe(true)
      release('')
      await running
      expect(form.busy.value).toBe(false)
    })
  })
})
