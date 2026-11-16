// Единственный модуль, импортирующий wailsjs: типизированный слой над бэкендом
import {
  CloseDatabase,
  OpenDatabase,
  PickNewDatabasePath,
  SetLanguage,
  SetWAL,
  ShellState,
} from '../../wailsjs/go/main/App'
import type {main} from '../../wailsjs/go/models'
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
