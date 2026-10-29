package desktop

import (
	goruntime "runtime"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/dv-proj/ledger-it/internal/i18n"
)

// buildMenu строит меню окна. Пункты не включаются и не отключаются динамически (см. notify).
func (a *App) buildMenu() *menu.Menu {
	root := menu.NewMenu()
	isMac := goruntime.GOOS == "darwin"

	if isMac {
		root.Append(menu.AppMenu())
	}

	file := root.AddSubmenu(a.t("menu.file"))
	file.AddText(a.t("menu.open"), keys.CmdOrCtrl("o"), func(*menu.CallbackData) { a.OpenDB() })
	file.AddText(a.t("menu.create"), keys.CmdOrCtrl("n"), func(*menu.CallbackData) { a.CreateDB() })
	file.AddText(a.t("menu.close"), keys.CmdOrCtrl("w"), func(*menu.CallbackData) { a.CloseDB() })
	file.AddSeparator()
	a.addLanguageMenu(file.AddSubmenu(a.t("menu.language")))
	file.AddSeparator()
	file.AddText(a.t("menu.quit"), keys.CmdOrCtrl("q"), func(*menu.CallbackData) { runtime.Quit(a.ctx) })

	if isMac {
		root.Append(menu.EditMenu())
	}

	return root
}

// addLanguageMenu добавляет по пункту на каждый язык. Подписи — коды языков, они не переводятся.
func (a *App) addLanguageMenu(sub *menu.Menu) {
	current := a.lang()

	for _, lang := range i18n.Languages() {
		sub.AddRadio(lang, lang == current, nil, func(*menu.CallbackData) { a.SetLanguage(lang) })
	}
}
