import {computed, ref} from 'vue'
import * as api from '@/api/shell'
import {useDialogs} from '@/dialogs/store'
import {languages, setLanguage as setUiLanguage} from '@/i18n'

const dbPath = ref('')
const version = ref('')

// Единая обработка ошибок бэкенда: показываем общий диалог ошибки
async function guarded(action: () => Promise<void>): Promise<void> {
  try {
    await action()
  } catch (err) {
    useDialogs().showError(err)
  }
}

async function init(): Promise<void> {
  await guarded(async () => {
    const state = await api.shellState()
    dbPath.value = state.db_path
    version.value = state.version
    if (languages.includes(state.language)) setUiLanguage(state.language)
  })
}

// Отмена файлового диалога (пустой путь) состояние не меняет
async function pickDatabase(call: () => Promise<string>): Promise<void> {
  await guarded(async () => {
    const path = await call()
    if (path) dbPath.value = path
  })
}

const openDatabase = () => pickDatabase(api.openDatabase)
const createDatabase = () => pickDatabase(api.createDatabase)

const closeDatabase = () =>
  guarded(async () => {
    await api.closeDatabase()
    dbPath.value = ''
  })

// Язык в UI меняется только после успеха бэкенда
const setLanguage = (lang: string) =>
  guarded(async () => {
    await api.setLanguage(lang)
    setUiLanguage(lang)
  })

const exit = (): void => api.quit()

export function useShell() {
  return {
    dbPath,
    version,
    hasDatabase: computed(() => dbPath.value !== ''),
    init,
    openDatabase,
    createDatabase,
    closeDatabase,
    setLanguage,
    exit,
  }
}
