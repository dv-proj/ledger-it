import {beforeEach, describe, expect, it, vi} from 'vitest'
import {accountService, batchService, databaseService} from '@/api/rpc'
import * as api from '@/api/shell'
import type {Settings} from '@/api/gen/database'
import {useDialogs} from '@/dialogs/store'
import {setLanguage, useI18n} from '@/i18n'
import {useShell} from './store'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  enumService: {listEnumItems: vi.fn(async () => ({items: []}))},
  // Перечисления договоров грузятся вместе с остальными (useEnums().load)
  contractService: {listContractKinds: vi.fn(async () => ({kinds: []})), listContractStates: vi.fn(async () => ({states: []})), listContractOperations: vi.fn(async () => ({operations: []})), listContractRepaymentKinds: vi.fn(async () => ({kinds: []}))},
  databaseService: {getSettings: vi.fn()},
  accountService: {listKinds: vi.fn()},
  batchService: {listOperations: vi.fn()},
}))
const mocked = vi.mocked(api)
const {language} = useI18n()

const state = (over: Partial<api.ShellStateDto> = {}): api.ShellStateDto => ({
  language: 'en_US', languages: ['en_US', 'ru_RU'], db_path: '', db_title: '', wal: false,
  startup_error: '', version: '1.0', theme: 'system', ...over,
}) as api.ShellStateDto

const settings = (over: Partial<Settings> = {}): Settings => ({
  created_at: '20261115102030', title: 'Home', default_currency_id: 'USD', language: 'en_US', code_separator: ':',
  date_format: 'YYYY-MM-DD', time_format: 'hh:mm:ss', decimal_separator: '.', ...over,
})

describe('shell actions', () => {
  const shell = useShell()
  const dialogs = useDialogs()

  beforeEach(async () => {
    vi.resetAllMocks()
    vi.mocked(accountService.listKinds).mockResolvedValue({kinds: []})
    vi.mocked(batchService.listOperations).mockResolvedValue({operations: []})
    dialogs.closeMessage()
    setLanguage('en_US')
    mocked.closeDatabase.mockResolvedValue()
    mocked.openDatabase.mockResolvedValue('/tmp/a.ledgerit')
    mocked.shellState.mockResolvedValue(state({db_path: '/tmp/a.ledgerit', db_title: 'Home'}))
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings())
    await shell.openDatabase()
    vi.mocked(api.setWindowTitle).mockClear()
  })

  it('open records path and title and sets the window title', async () => {
    mocked.shellState.mockResolvedValue(state({db_path: '/tmp/b.ledgerit', db_title: 'Work', wal: true}))
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings({title: 'Work'}))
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
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings({title: 'New'}))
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

  it('open loads the formats of the database and the helpers use them', async () => {
    vi.mocked(databaseService.getSettings).mockResolvedValue(
      settings({date_format: 'DD.MM.YYYY', time_format: 'hh:mm', decimal_separator: ','}))
    await shell.openDatabase()
    const moment = new Date(2026, 10, 5, 7, 8, 9)
    expect(shell.formatDate(moment)).toBe('05.11.2026')
    expect(shell.formatTime(moment)).toBe('07:08')
    expect(shell.formatDecimal(1234.5, 2)).toBe('1234,50')
    expect(shell.formatDateTime('20261115102030')).toMatch(/^\d{2}\.\d{2}\.\d{4} \d{2}:\d{2}$/)
  })

  it('close resets the formats to the defaults', async () => {
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings({date_format: 'DD.MM.YYYY', decimal_separator: ','}))
    await shell.openDatabase()
    await shell.closeDatabase()
    expect(shell.dateFormat.value).toBe('YYYY-MM-DD')
    expect(shell.decimalSeparator.value).toBe('.')
  })

  it('refreshSettings updates the formats and the window title', async () => {
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings({title: 'Renamed', time_format: 'hh:mm'}))
    await shell.refreshSettings()
    expect(shell.dbTitle.value).toBe('Renamed')
    expect(shell.timeFormat.value).toBe('hh:mm')
    expect(mocked.setWindowTitle).toHaveBeenLastCalledWith('Renamed — Ledger It')
  })

  it('settings load failure opens the error dialog', async () => {
    vi.mocked(databaseService.getSettings).mockRejectedValue(new Error('no settings'))
    await shell.refreshSettings()
    expect(dialogs.message.value?.text).toBe('no settings')
  })

  it('init loads the settings of the last opened database', async () => {
    mocked.shellState.mockResolvedValue(state({db_path: '/tmp/a.ledgerit', db_title: 'Home'}))
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings({decimal_separator: ','}))
    await shell.init()
    expect(shell.decimalSeparator.value).toBe(',')
  })

  it('opening a recent database switches path, title and history', async () => {
    mocked.openRecentDatabase.mockResolvedValue()
    mocked.shellState.mockResolvedValue(state({db_path: '/tmp/b.ledgerit', db_title: 'Work', recent_dbs: ['/tmp/b.ledgerit', '/tmp/a.ledgerit']}))
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings({title: 'Work'}))
    await shell.openRecentDatabase('/tmp/b.ledgerit')
    expect(mocked.openRecentDatabase).toHaveBeenCalledWith('/tmp/b.ledgerit')
    expect(shell.dbPath.value).toBe('/tmp/b.ledgerit')
    expect(shell.recentDbs.value).toEqual(['/tmp/b.ledgerit', '/tmp/a.ledgerit'])
    expect(mocked.setWindowTitle).toHaveBeenLastCalledWith('Work — Ledger It')
  })

  it('failed recent open shows the start screen and the error', async () => {
    mocked.openRecentDatabase.mockRejectedValue('gone')
    mocked.shellState.mockResolvedValue(state({recent_dbs: ['/tmp/x.ledgerit']}))
    await shell.openRecentDatabase('/tmp/x.ledgerit')
    expect(shell.hasDatabase.value).toBe(false)
    expect(shell.recentDbs.value).toEqual(['/tmp/x.ledgerit'])
    expect(mocked.setWindowTitle).toHaveBeenLastCalledWith('Ledger It')
    expect(dialogs.message.value).toEqual({title: 'Error', text: 'gone'})
  })

  it('backend error opens the error dialog', async () => {
    mocked.openDatabase.mockRejectedValue('boom')
    await shell.openDatabase()
    expect(dialogs.message.value).toEqual({title: 'Error', text: 'boom'})
  })

  it('theme is applied from the saved state and on change, only after the backend succeeds', async () => {
    mocked.shellState.mockResolvedValue(state({theme: 'dark'}))
    await shell.init()
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark')
    expect(shell.theme.value).toBe('dark')
    mocked.setTheme.mockRejectedValueOnce(new Error('boom'))
    await shell.setTheme('light')
    expect(shell.theme.value).toBe('dark')
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark')
    mocked.setTheme.mockResolvedValue()
    await shell.setTheme('light')
    expect(mocked.setTheme).toHaveBeenCalledWith('light')
    expect(document.documentElement.getAttribute('data-theme')).toBe('light')
    await shell.setTheme('system')
    expect(document.documentElement.hasAttribute('data-theme')).toBe(false)
    dialogs.closeMessage()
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
