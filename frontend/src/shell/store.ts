import {computed, ref} from 'vue'
import * as api from '@/api/shell'
import {useDialogs} from '@/dialogs/store'
import {languages, setLanguage as setUiLanguage, t} from '@/i18n'

const dbPath = ref('')
const dbTitle = ref('')
const wal = ref(false)
const version = ref('')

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
  applyDatabase(state.db_path, state.db_title)
}

async function init(): Promise<void> {
  await guarded(async () => {
    const state = await api.shellState()
    version.value = state.version
    if (languages.includes(state.language)) setUiLanguage(state.language)
    applyState(state)
    if (state.startup_error) useDialogs().showError(state.startup_error)
  })
}

// Отмена файлового диалога (пустой путь) состояние не меняет
const openDatabase = () =>
  guarded(async () => {
    if (await api.openDatabase()) applyState(await api.shellState())
  })

// БД уже создана и открыта через JSON-RPC: фиксируем путь и название, затем подтягиваем остальное состояние
const applyCreated = (info: {path: string; title: string}) =>
  guarded(async () => {
    applyDatabase(info.path, info.title)
    wal.value = (await api.shellState()).wal
  })

const closeDatabase = () =>
  guarded(async () => {
    await api.closeDatabase()
    applyDatabase('', '')
  })

// Язык в UI меняется только после успеха бэкенда
const setLanguage = (lang: string) =>
  guarded(async () => {
    await api.setLanguage(lang)
    setUiLanguage(lang)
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
    version,
    hasDatabase: computed(() => dbPath.value !== ''),
    init,
    openDatabase,
    applyCreated,
    closeDatabase,
    setLanguage,
    toggleWal,
    exit,
  }
}
