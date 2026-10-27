package desktop

import (
	goruntime "runtime"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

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
	file.AddText(textMenuCreateTest, nil, func(*menu.CallbackData) { a.CreateTestDB() })

	if !isMac {
		file.AddSeparator()
		file.AddText(textMenuQuit, keys.CmdOrCtrl("q"), func(*menu.CallbackData) { runtime.Quit(a.ctx) })
	}

	if isMac {
		root.Append(menu.EditMenu())
	}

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
