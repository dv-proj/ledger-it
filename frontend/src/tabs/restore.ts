import type {OpenTabsDto} from '@/api/shell'
import {useTabs} from './store'

// Реестр восстанавливаемых вкладок: id вкладки -> как её открыть. Каждый вид вкладки регистрирует себя сам.
const openers = new Map<string, () => void>()

export function registerTab(id: string, open: () => void): void {
  openers.set(id, open)
}

export const isRestorable = (id: string): boolean => openers.has(id)

// Открывает сохранённые вкладки в сохранённом порядке и активирует сохранённую активную.
// Неизвестные id пропускаются; возвращает число открытых вкладок.
export function restoreTabs(saved: OpenTabsDto | undefined, dbPath: string): number {
  if (!saved || !dbPath || saved.db_path !== dbPath || !saved.ids?.length) return 0
  const tabs = useTabs()
  let count = 0
  for (const id of saved.ids) {
    const open = openers.get(id)
    if (!open) continue
    open()
    count++
  }
  if (count > 0 && saved.active) tabs.activate(saved.active)
  return count
}

// Id вкладок и активная в формате сохранения; нерегистрируемые вкладки не сохраняются
export function snapshotTabs(dbPath: string): OpenTabsDto {
  const tabs = useTabs()
  const ids = tabs.tabs.value.map((tab) => tab.id).filter(isRestorable)
  return {db_path: dbPath, ids, active: ids.includes(tabs.activeId.value) ? tabs.activeId.value : ''}
}
