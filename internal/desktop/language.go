package desktop

import (
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/dv-proj/ledger-it/internal/i18n"
)

// Язык влияет только на интерфейс (меню, диалоги, тексты окна); данные БД не переводятся и язык в БД не пишется.
// Хранится в state.json; смена языка всегда перезапускает приложение (Run запускает его заново).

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

// Language возвращает код текущего языка интерфейса (RU_ru, EN_us, …).
func (a *App) Language() string {
	return a.lang()
}

// Languages возвращает коды доступных языков, базовый — первым.
func (a *App) Languages() []string {
	return i18n.Languages()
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

	// Окно закрывается штатно (сохраняются геометрия и состояние, закрывается БД), затем Run запускает приложение заново.
	runtime.Quit(a.ctx)
}
