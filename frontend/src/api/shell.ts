// Единственный модуль, импортирующий wailsjs: типизированный слой над бэкендом
import {
  CloseDatabase,
  GetColumnWidths,
  GetDialogBounds,
  OpenDatabase,
  PickNewDatabasePath,
  SaveColumnWidths,
  SaveDialogBounds,
  SetLanguage,
  SetWAL,
  ShellState,
} from '../../wailsjs/go/main/App'
import {appstate} from '../../wailsjs/go/models'
import type {main} from '../../wailsjs/go/models'
import type {Rect} from '@/dialogs/bounds'
import {Quit, WindowSetTitle} from '../../wailsjs/runtime/runtime'

export type ShellStateDto = main.ShellState

export const shellState = (): Promise<ShellStateDto> => ShellState()
export const setLanguage = (lang: string): Promise<void> => SetLanguage(lang)
// Пустая строка - пользователь отменил диалог
export const openDatabase = (): Promise<string> => OpenDatabase()
// Только нативный диалог сохранения, ничего не создаёт; пустая строка - отмена
export const pickNewDatabasePath = (): Promise<string> => PickNewDatabasePath()
export const closeDatabase = (): Promise<void> => CloseDatabase()
export const setWAL = (enabled: boolean): Promise<void> => SetWAL(enabled)
export const setWindowTitle = (title: string): void => WindowSetTitle(title)
export const quit = (): void => Quit()

// Границы диалога - необязательная настройка: без привязки (тесты, браузер) или при сбое диалог просто открывается по центру
export async function getDialogBounds(key: string): Promise<Rect | undefined> {
  try {
    const b = await GetDialogBounds(key)
    return b?.has_bounds ? {x: b.x, y: b.y, width: b.width, height: b.height} : undefined
  } catch {
    return undefined
  }
}

// Только корректные границы (положительные размеры); ошибка сохранения не мешает работе
export async function saveDialogBounds(key: string, r: Rect): Promise<void> {
  try {
    await SaveDialogBounds(key, appstate.DialogBounds.createFrom({...r, has_bounds: true}))
  } catch {
    // не критично: в следующий раз диалог откроется в прежнем месте
  }
}

// Ширины столбцов таблицы - необязательная настройка: без привязки или при сбое возвращается пусто (ширины по умолчанию)
export async function getColumnWidths(table: string): Promise<Record<string, number>> {
  try {
    return (await GetColumnWidths(table)) ?? {}
  } catch {
    return {}
  }
}

// Отправляются только положительные целые; ошибка сохранения не мешает работе
export async function saveColumnWidths(table: string, widths: Record<string, number>): Promise<void> {
  try {
    await SaveColumnWidths(table, widths)
  } catch {
    // не критично: в следующий раз будут прежние ширины
  }
}
