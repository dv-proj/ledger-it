// Единственный модуль, импортирующий wailsjs: типизированный слой над бэкендом
import {
  CloseDatabase,
  CreateDatabase,
  OpenDatabase,
  SetLanguage,
  ShellState,
} from '../../wailsjs/go/main/App'
import type {main} from '../../wailsjs/go/models'
import {Quit} from '../../wailsjs/runtime/runtime'

export type ShellStateDto = main.ShellState

export const shellState = (): Promise<ShellStateDto> => ShellState()
export const setLanguage = (lang: string): Promise<void> => SetLanguage(lang)
// Пустая строка - пользователь отменил диалог
export const openDatabase = (): Promise<string> => OpenDatabase()
export const createDatabase = (): Promise<string> => CreateDatabase()
export const closeDatabase = (): Promise<void> => CloseDatabase()
export const quit = (): void => Quit()
