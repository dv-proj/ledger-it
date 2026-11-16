import {beforeEach, describe, expect, it, vi} from 'vitest'
import * as api from '@/api/shell'
import {useDialogs} from '@/dialogs/store'
import {setLanguage, useI18n} from '@/i18n'
import {useShell} from './store'

vi.mock('@/api/shell')
const mocked = vi.mocked(api)
const {language} = useI18n()

const state = (over: Partial<api.ShellStateDto> = {}): api.ShellStateDto => ({
  language: 'en_US', languages: ['en_US', 'ru_RU'], db_path: '', db_title: '', wal: false,
  startup_error: '', version: '1.0', ...over,
}) as api.ShellStateDto

describe('shell actions', () => {
  const shell = useShell()
  const dialogs = useDialogs()

  beforeEach(async () => {
    vi.resetAllMocks()
    dialogs.closeMessage()
    setLanguage('en_US')
    mocked.closeDatabase.mockResolvedValue()
    mocked.openDatabase.mockResolvedValue('/tmp/a.ledgerit')
    mocked.shellState.mockResolvedValue(state({db_path: '/tmp/a.ledgerit', db_title: 'Home'}))
    await shell.openDatabase()
    vi.mocked(api.setWindowTitle).mockClear()
  })

  it('open records path and title and sets the window title', async () => {
    mocked.shellState.mockResolvedValue(state({db_path: '/tmp/b.ledgerit', db_title: 'Work', wal: true}))
    await shell.openDatabase()
    expect(shell.dbPath.value).toBe('/tmp/b.ledgerit')
    expect(shell.dbTitle.value).toBe('Work')
    expect(shell.wal.value).toBe(true)
    expect(shell.hasDatabase.value).toBe(true)
    expect(mocked.setWindowTitle).toHaveBeenLastCalledWith('Work — Ledger It')
  })

  it('cancelled open keeps the state', async () => {
    mocked.openDatabase.mockResolvedValue('')
    await shell.openDatabase()
    expect(shell.dbPath.value).toBe('/tmp/a.ledgerit')
    expect(mocked.setWindowTitle).not.toHaveBeenCalled()
    expect(dialogs.message.value).toBeNull()
  })

  it('create applies path, title and window title', async () => {
    mocked.shellState.mockResolvedValue(state({wal: true}))
    await shell.applyCreated({path: '/tmp/c.ledgerit', title: 'New'})
    expect(shell.dbPath.value).toBe('/tmp/c.ledgerit')
    expect(shell.dbTitle.value).toBe('New')
    expect(shell.wal.value).toBe(true)
    expect(mocked.setWindowTitle).toHaveBeenCalledWith('New — Ledger It')
  })

  it('close clears path and title and resets the window title', async () => {
    await shell.closeDatabase()
    expect(shell.dbPath.value).toBe('')
    expect(shell.dbTitle.value).toBe('')
    expect(mocked.setWindowTitle).toHaveBeenLastCalledWith('Ledger It')
  })

  it('backend error opens the error dialog', async () => {
    mocked.openDatabase.mockRejectedValue('boom')
    await shell.openDatabase()
    expect(dialogs.message.value).toEqual({title: 'Error', text: 'boom'})
  })

  it('language changes only after the backend succeeds', async () => {
    mocked.setLanguage.mockRejectedValue(new Error('fail'))
    await shell.setLanguage('ru_RU')
    expect(language.value).toBe('en_US')
    mocked.setLanguage.mockResolvedValue()
    await shell.setLanguage('ru_RU')
    expect(language.value).toBe('ru_RU')
  })

  it('WAL toggles after the backend succeeds', async () => {
    mocked.setWAL.mockResolvedValue()
    await shell.toggleWal()
    expect(mocked.setWAL).toHaveBeenLastCalledWith(true)
    expect(shell.wal.value).toBe(true)
    await shell.toggleWal()
    expect(mocked.setWAL).toHaveBeenLastCalledWith(false)
    expect(shell.wal.value).toBe(false)
  })

  it('WAL stays unchanged when the backend fails', async () => {
    mocked.setWAL.mockRejectedValue(new Error('no wal'))
    await shell.toggleWal()
    expect(shell.wal.value).toBe(false)
    expect(dialogs.message.value?.text).toBe('no wal')
  })

  it('init shows the startup error', async () => {
    mocked.shellState.mockResolvedValue(state({startup_error: 'cannot open last database'}))
    await shell.init()
    expect(dialogs.message.value).toEqual({title: 'Error', text: 'cannot open last database'})
    expect(shell.version.value).toBe('1.0')
    expect(shell.dbPath.value).toBe('')
  })

  it('init without a startup error shows no dialog', async () => {
    await shell.init()
    expect(dialogs.message.value).toBeNull()
  })
})
