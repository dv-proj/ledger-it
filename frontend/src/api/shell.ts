// Единственный модуль, импортирующий wailsjs: типизированный слой над бэкендом
import {
  CloseDatabase,
  ExternalLocales,
  GetColumnWidths,
  GetDialogBounds,
  GetOpenAsTab,
  GetOpenTabs,
  OpenDatabase,
  OpenRecentDatabase,
  PickNewDatabasePath,
  SaveColumnWidths,
  SaveDialogBounds,
  SaveHTMLReport,
  SaveOpenTabs,
  SetLanguage,
  SetOpenAsTab,
  SetTheme,
  SetWAL,
  ShellState,
} from '../../wailsjs/go/main/App'
import {appstate} from '../../wailsjs/go/models'
import type {main} from '../../wailsjs/go/models'
import type {Rect} from '@/dialogs/bounds'
import {Quit, WindowSetTitle} from '../../wailsjs/runtime/runtime'

export type ShellStateDto = main.ShellState

// Внешние переводы из каталогов i18n по языкам
export const externalLocales = (): Promise<Record<string, Record<string, string>>> => ExternalLocales()
export const shellState = (): Promise<ShellStateDto> => ShellState()
export const setLanguage = (lang: string): Promise<void> => SetLanguage(lang)
export const setTheme = (theme: string): Promise<void> => SetTheme(theme)
// Пустая строка - пользователь отменил диалог
export const openDatabase = (): Promise<string> => OpenDatabase()
// Закрывает открытую БД и открывает БД из истории; при ошибке БД остаётся закрытой
export const openRecentDatabase = (path: string): Promise<void> => OpenRecentDatabase(path)
// Только нативный диалог сохранения, ничего не создаёт; пустая строка - отмена
export const pickNewDatabasePath = (): Promise<string> => PickNewDatabasePath()
export const closeDatabase = (): Promise<void> => CloseDatabase()
// Сохраняет HTML-отчет через нативный диалог; пустая строка - отмена, иначе путь файла
export const saveHtmlReport = (defaultName: string, content: string): Promise<string> => SaveHTMLReport(defaultName, content)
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

export type OpenTabsDto = appstate.OpenTabs

// Вкладки прошлого сеанса - необязательная настройка: без привязки или при сбое ничего не восстанавливается
export async function getOpenTabs(): Promise<OpenTabsDto | undefined> {
  try {
    return await GetOpenTabs()
  } catch {
    return undefined
  }
}

// Ошибка сохранения не мешает работе
export async function saveOpenTabs(tabs: OpenTabsDto): Promise<void> {
  try {
    await SaveOpenTabs(appstate.OpenTabs.createFrom(tabs))
  } catch {
    // не критично: в следующий раз вкладки не восстановятся
  }
}

// Справочники, которые открываются вкладкой (ключ -> true) - необязательная настройка: без привязки или при сбое все справочники открываются диалогом
export async function getOpenAsTab(): Promise<Record<string, boolean>> {
  try {
    return (await GetOpenAsTab()) ?? {}
  } catch {
    return {}
  }
}

// Ошибка сохранения не мешает работе
export async function setOpenAsTab(kind: string, asTab: boolean): Promise<void> {
  try {
    await SetOpenAsTab(kind, asTab)
  } catch {
    // не критично: в следующий раз справочник откроется как раньше
  }
}
