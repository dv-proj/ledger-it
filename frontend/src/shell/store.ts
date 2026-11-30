import {computed, ref} from 'vue'
import {databaseService} from '@/api/rpc'
import * as api from '@/api/shell'
import {useDialogs} from '@/dialogs/store'
import {formatDate as fmtDate, formatDecimal as fmtDecimal, formatStamp as fmtStamp, formatTime as fmtTime} from '@/format/datetime'
import {DEFAULT_DATE_FORMAT, DEFAULT_DECIMAL_SEPARATOR, DEFAULT_TIME_FORMAT} from '@/format/presets'
import {useEnums} from '@/enums/store'
import {applyTheme, isTheme, type Theme} from '@/theme'
import {languages, setLanguage as setUiLanguage, t} from '@/i18n'

const dbPath = ref('')
const dbTitle = ref('')
const wal = ref(false)
// Ранее открытые БД, последняя открытая первой
const recentDbs = ref<string[]>([])
const version = ref('')
const theme = ref<Theme>('system')

// Форматы открытой БД; без БД - значения по умолчанию
const dateFormat = ref(DEFAULT_DATE_FORMAT)
const timeFormat = ref(DEFAULT_TIME_FORMAT)
const decimalSeparator = ref(DEFAULT_DECIMAL_SEPARATOR)
// Разделитель сегментов кода счета (для полного кода)
const codeSeparator = ref(':')
// Валюта БД по умолчанию; '' - без БД
const defaultCurrencyId = ref('')

function resetFormats(): void {
  dateFormat.value = DEFAULT_DATE_FORMAT
  timeFormat.value = DEFAULT_TIME_FORMAT
  decimalSeparator.value = DEFAULT_DECIMAL_SEPARATOR
  codeSeparator.value = ':'
  defaultCurrencyId.value = ''
}

// Загружает настройки открытой БД (форматы, название) и применяет их; название попадает в заголовок окна
async function loadSettings(): Promise<void> {
  const settings = await databaseService.getSettings({})
  dateFormat.value = settings.date_format
  timeFormat.value = settings.time_format
  decimalSeparator.value = settings.decimal_separator
  codeSeparator.value = settings.code_separator || ':'
  defaultCurrencyId.value = settings.default_currency_id
  applyDatabase(dbPath.value, settings.title)
  // Справочники грузятся один раз на БД (смена пути - перезагрузка)
  await useEnums().sync(dbPath.value)
}

// Единая обработка ошибок бэкенда: показываем общий диалог ошибки
async function guarded(action: () => Promise<void>): Promise<void> {
  try {
    await action()
  } catch (err) {
    useDialogs().showError(err)
  }
}

// Название БД попадает в заголовок окна; без открытой БД - только название приложения
function applyDatabase(path: string, title: string): void {
  dbPath.value = path
  dbTitle.value = title
  api.setWindowTitle(path && title ? `${title} — ${t('app.title')}` : t('app.title'))
}

function applyState(state: api.ShellStateDto): void {
  wal.value = state.wal
  recentDbs.value = state.recent_dbs ?? []
  applyDatabase(state.db_path, state.db_title)
}

async function init(): Promise<void> {
  await guarded(async () => {
    const state = await api.shellState()
    version.value = state.version
    if (languages.includes(state.language)) setUiLanguage(state.language)
    applyTheme(state.theme)
    theme.value = isTheme(state.theme) ? state.theme : 'system'
    applyState(state)
    if (state.db_path) await loadSettings()
    if (state.startup_error) useDialogs().showError(state.startup_error)
  })
}

// Отмена файлового диалога (пустой путь) состояние не меняет
const openDatabase = () =>
  guarded(async () => {
    if (!(await api.openDatabase())) return
    applyState(await api.shellState())
    await loadSettings()
  })

// Без открытой БД: начальный экран, форматы по умолчанию, справочники сброшены
async function applyClosed(): Promise<void> {
  applyDatabase('', '')
  resetFormats()
  await useEnums().sync('')
}

// Выбор из истории: бэкенд закрывает текущую БД и открывает выбранную; при ошибке показываем начальный экран и ошибку
const openRecentDatabase = (path: string) =>
  guarded(async () => {
    try {
      await api.openRecentDatabase(path)
    } catch (err) {
      const state = await api.shellState()
      applyState(state)
      if (!state.db_path) await applyClosed()
      throw err
    }
    applyState(await api.shellState())
    await loadSettings()
  })

// БД уже создана и открыта через JSON-RPC: фиксируем путь и название, затем подтягиваем остальное состояние
const applyCreated = (info: {path: string; title: string}) =>
  guarded(async () => {
    applyDatabase(info.path, info.title)
    const state = await api.shellState()
    wal.value = state.wal
    recentDbs.value = state.recent_dbs ?? []
    await loadSettings()
  })

// Обновляет настройки из БД после их изменения (название, форматы)
const refreshSettings = () => guarded(loadSettings)

const closeDatabase = () =>
  guarded(async () => {
    await api.closeDatabase()
    await applyClosed()
  })

// Язык в UI меняется только после успеха бэкенда
const setLanguage = (lang: string) =>
  guarded(async () => {
    await api.setLanguage(lang)
    setUiLanguage(lang)
  })

// Тема применяется только после успеха бэкенда
const setTheme = (next: Theme) =>
  guarded(async () => {
    await api.setTheme(next)
    theme.value = next
    applyTheme(next)
  })

// Флаг WAL меняется только после успеха бэкенда
const toggleWal = () =>
  guarded(async () => {
    const next = !wal.value
    await api.setWAL(next)
    wal.value = next
  })

const exit = (): void => api.quit()

export function useShell() {
  return {
    dbPath,
    dbTitle,
    wal,
    recentDbs,
    theme,
    version,
    hasDatabase: computed(() => dbPath.value !== ''),
    dateFormat,
    timeFormat,
    defaultCurrencyId,
    decimalSeparator,
    codeSeparator,
    // Форматирование по настройкам активной БД
    formatDate: (date: Date): string => fmtDate(date, dateFormat.value),
    formatTime: (date: Date): string => fmtTime(date, timeFormat.value),
    formatDateTime: (stamp: string | number): string => fmtStamp(stamp, dateFormat.value, timeFormat.value),
    formatDecimal: (value: number, fractionDigits: number): string => fmtDecimal(value, fractionDigits, decimalSeparator.value),
    refreshSettings,
    init,
    openDatabase,
    openRecentDatabase,
    applyCreated,
    closeDatabase,
    setLanguage,
    setTheme,
    toggleWal,
    exit,
  }
}
