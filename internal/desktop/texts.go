package desktop

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Тексты нативных диалогов и меню (интерфейс только русский, docs/DECISIONS.md); тексты окна — в frontend/src/locales/ru.ts.
const (
	textMenuFile       = "Файл"
	textMenuCreate     = "Создать базу…"
	textMenuOpen       = "Открыть базу…"
	textMenuClose      = "Закрыть базу"
	textMenuCreateTest = "Создать тестовую базу…"
	textMenuQuit       = "Выход"
	textMenuSettings   = "Настройки…"

	textMenuOps            = "Операции"
	textMenuManual         = "Ручная операция…"
	textMenuAccounting     = "Учёт"
	textMenuPrices         = "Цены"
	textMenuPeriods        = "Периоды"
	textMenuReports        = "Отчёты"
	textMenuDicts          = "Справочники"
	textMenuCommodities    = "Товары и валюты"
	textMenuWarehouses     = "Склады"
	textMenuCounterparties = "Контрагенты"
	textMenuKinds          = "Значения перечислений"
	textMenuHelp           = "Помощь"
	textMenuAbout          = "О программе"

	textOpenTitle   = "Открыть базу"
	textCreateTitle = "Создать базу"
	textDemoTitle   = "Создать тестовую базу"

	textOpenError   = "Не удалось открыть базу"
	textCreateError = "Не удалось создать базу"
	textDemoError   = "Не удалось создать тестовую базу"
	textCloseError  = "Не удалось закрыть базу"

	textFilterDB  = "База HomeLedger (*.ledger)"
	textFilterAll = "Все файлы (*)"
)

// dbExt — расширение файлов БД.
const dbExt = ".ledger"

// withDBExt добавляет к пути расширение dbExt, если его нет.
func withDBExt(path string) string {
	if !strings.EqualFold(filepath.Ext(path), dbExt) {
		path += dbExt
	}

	return path
}

// defaultDBName — имя файла новой БД по умолчанию: «HomeLedger YYYY-MM-DD.ledger».
func defaultDBName() string {
	return appTitle + " " + time.Now().Format(time.DateOnly) + dbExt
}

func dbFilters() []runtime.FileFilter {
	return []runtime.FileFilter{
		{DisplayName: textFilterDB, Pattern: "*" + dbExt},
		{DisplayName: textFilterAll, Pattern: "*"},
	}
}
