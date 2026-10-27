package desktop

import (
	_ "embed"
	"encoding/json"
	goruntime "runtime"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// События меню, на которые реагирует фронтенд (App.vue).
const (
	EventSettings       = "settings:open"
	EventAbout          = "about:open"
	EventCommodities    = "commodities:open"
	EventWarehouses     = "warehouses:open"
	EventCounterparties = "counterparties:open"
	EventKinds          = "kinds:open"
)

// tabIconsJSON — символы Unicode перед названиями вкладок и пунктов меню, которые их открывают (id вкладки →
// символ). Единственный источник: этот же файл импортирует фронтенд (frontend/src/tabIcons.ts). Id вкладки —
// имя события открытия без суффикса ":open".
//
//go:embed tab_icons.json
var tabIconsJSON []byte

// tabIcons разбирает tabIconsJSON.
var tabIcons = func() map[string]string {
	var m map[string]string
	if err := json.Unmarshal(tabIconsJSON, &m); err != nil {
		panic("tab_icons.json: " + err.Error())
	}

	return m
}()

// buildMenu строит меню окна. Пункты не включаются и не отключаются динамически (см. notify): обработчики
// без открытой БД ничего не делают.
func (a *App) buildMenu() *menu.Menu {
	root := menu.NewMenu()
	isMac := goruntime.GOOS == "darwin"

	if isMac {
		root.Append(menu.AppMenu())
	}

	file := root.AddSubmenu(textMenuFile)
	file.AddText(textMenuCreate, keys.CmdOrCtrl("n"), func(*menu.CallbackData) { a.CreateDB() })
	file.AddText(textMenuOpen, keys.CmdOrCtrl("o"), func(*menu.CallbackData) { a.OpenDB() })
	file.AddText(textMenuClose, keys.CmdOrCtrl("w"), func(*menu.CallbackData) { a.CloseDB() })
	file.AddSeparator()
	file.AddText(textMenuSettings, keys.CmdOrCtrl(","), func(*menu.CallbackData) { a.emitIfOpen(EventSettings) })
	file.AddSeparator()
	file.AddText(textMenuCreateTest, nil, func(*menu.CallbackData) { a.CreateTestDB() })

	if !isMac {
		file.AddSeparator()
		file.AddText(textMenuQuit, keys.CmdOrCtrl("q"), func(*menu.CallbackData) { runtime.Quit(a.ctx) })
	}

	if isMac {
		root.Append(menu.EditMenu())
	}

	dicts := root.AddSubmenu(textMenuDicts)
	a.addEventItem(dicts, textMenuCommodities, EventCommodities)
	a.addEventItem(dicts, textMenuWarehouses, EventWarehouses)
	a.addEventItem(dicts, textMenuCounterparties, EventCounterparties)
	dicts.AddSeparator()
	a.addEventItem(dicts, textMenuKinds, EventKinds)

	help := root.AddSubmenu(textMenuHelp)
	help.AddText(textMenuAbout, nil, func(*menu.CallbackData) { runtime.EventsEmit(a.ctx, EventAbout) })

	return root
}

// emitIfOpen посылает фронтенду событие event; без открытой БД ничего не делает.
// Для будущих пунктов меню, открывающих вкладки (frontend App.vue, tabEvents).
func (a *App) emitIfOpen(event string) {
	a.mu.Lock()
	opened := a.handler != nil
	a.mu.Unlock()

	if opened {
		runtime.EventsEmit(a.ctx, event)
	}
}

// addEventItem добавляет в подменю sub пункт с подписью text, который просит фронтенд открыть вкладку
// (событие event) — только при открытой БД.
func (a *App) addEventItem(sub *menu.Menu, text, event string) {
	sub.AddText(tabIcons[strings.TrimSuffix(event, ":open")]+" "+text, nil, func(*menu.CallbackData) { a.emitIfOpen(event) })
}
