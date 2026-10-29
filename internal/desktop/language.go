package desktop

import (
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/dv-proj/ledger-it/internal/i18n"
)

// Язык хранится в state.json; смена языка всегда перезапускает приложение (Run запускает его заново).

// lang возвращает код текущего языка интерфейса.
func (a *App) lang() string {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.state.Language
}

// t переводит key на текущий язык, см. i18n.T.
func (a *App) t(key string) string {
	return i18n.T(a.lang(), key)
}

// Messages возвращает словарь переводов текущего языка интерфейса.
func (a *App) Messages() map[string]string {
	return i18n.All(a.lang())
}

// SetLanguage сохраняет язык интерфейса и перезапускает приложение. Неизвестный код заменяется языком по умолчанию;
// совпадающий с текущим язык ничего не меняет.
func (a *App) SetLanguage(code string) {
	code = i18n.Normalize(code)

	a.mu.Lock()
	if a.state.Language == code {
		a.mu.Unlock()

		return
	}

	a.state.Language = code
	a.restart = true
	a.saveStateLocked()
	a.mu.Unlock()

	runtime.Quit(a.ctx)
}
