import {watch} from 'vue'
import {openAccountsTab} from '@/accounts/openTab'
// Импорты ради регистрации видов вкладок в реестре восстановления
import '@/batches/openTab'
import '@/catalog/references'
import '@/contract/openTab'
import '@/exchanges/openTab'
import '@/invent/openTab'
import '@/movement/openTab'
import '@/periodclose/openTab'
import '@/purch/openTab'
import '@/sales/openTab'
import '@/reports/openTab'
import {getOpenTabs, saveOpenTabs} from '@/api/shell'
import {useShell} from '@/shell/store'
import {restoreTabs, snapshotTabs} from './restore'
import {useTabs} from './store'

// Пауза перед сохранением: серия изменений вкладок сливается в одну запись
const SAVE_DELAY_MS = 300

// Вкладки зависят от открытой БД: после открытия/создания восстанавливаются вкладки прошлого раза
// (если они сохранены для этой же БД), иначе открывается "Счета учета"; после закрытия вкладок нет.
// Изменения набора, порядка и активной вкладки сохраняются, пока БД открыта.
export function useDatabaseTabs(): void {
  const tabs = useTabs()
  const {dbPath} = useShell()
  let restoring = false
  let timer: ReturnType<typeof setTimeout> | undefined

  const cancelSave = (): void => {
    clearTimeout(timer)
    timer = undefined
  }
  const scheduleSave = (): void => {
    cancelSave()
    if (restoring || !dbPath.value) return
    timer = setTimeout(() => {
      timer = undefined
      if (restoring || !dbPath.value) return
      void saveOpenTabs(snapshotTabs(dbPath.value))
    }, SAVE_DELAY_MS)
  }

  const sync = async (path: string): Promise<void> => {
    cancelSave()
    tabs.clear()
    if (!path) {
      restoring = false
      return
    }
    restoring = true
    const saved = await getOpenTabs()
    // БД успела смениться, пока читались сохранённые вкладки: этим вызовом займётся новый sync
    if (dbPath.value !== path) return
    if (restoreTabs(saved, path) === 0) openAccountsTab()
    restoring = false
    scheduleSave()
  }

  watch([tabs.tabs, tabs.activeId], scheduleSave)
  void sync(dbPath.value)
  watch(dbPath, (path) => void sync(path))
}
