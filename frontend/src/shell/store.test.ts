import {beforeEach, describe, expect, it, vi} from 'vitest'
import * as api from '@/api/shell'
import {useDialogs} from '@/dialogs/store'
import {useI18n, setLanguage} from '@/i18n'
import {useShell} from './store'

vi.mock('@/api/shell')
const mocked = vi.mocked(api)
const {language} = useI18n()

describe('shell actions', () => {
  const shell = useShell()
  const dialogs = useDialogs()

  beforeEach(async () => {
    vi.resetAllMocks()
    dialogs.closeMessage()
    setLanguage('en_US')
    mocked.closeDatabase.mockResolvedValue()
    mocked.openDatabase.mockResolvedValue('/tmp/a.ledger')
    await shell.openDatabase()
  })

  it('open записывает путь', () => {
    expect(shell.dbPath.value).toBe('/tmp/a.ledger')
    expect(shell.hasDatabase.value).toBe(true)
  })

  it('отмена диалога оставляет состояние', async () => {
    mocked.createDatabase.mockResolvedValue('')
    await shell.createDatabase()
    expect(shell.dbPath.value).toBe('/tmp/a.ledger')
    expect(dialogs.message.value).toBeNull()
  })

  it('close очищает путь', async () => {
    await shell.closeDatabase()
    expect(shell.dbPath.value).toBe('')
  })

  it('ошибка бэкенда открывает диалог ошибки', async () => {
    mocked.openDatabase.mockRejectedValue('boom')
    await shell.openDatabase()
    expect(dialogs.message.value).toEqual({title: 'Error', text: 'boom'})
  })

  it('язык меняется только после успеха бэкенда', async () => {
    mocked.setLanguage.mockRejectedValue(new Error('fail'))
    await shell.setLanguage('ru_RU')
    expect(language.value).toBe('en_US')
    mocked.setLanguage.mockResolvedValue()
    await shell.setLanguage('ru_RU')
    expect(language.value).toBe('ru_RU')
  })
})
