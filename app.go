package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/dv-proj/ledger-it/internal/appstate"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/shell"
)

// ShellState - состояние оболочки приложения, которое фронтенд получает при старте.
//
// Контракт с фронтендом: имена и типы полей менять только вместе с frontend/src/api.
type ShellState struct {
	// Language - текущий язык интерфейса (имя файла локали без расширения, например "en_US").
	Language string `json:"language"`
	// Languages - все доступные языки интерфейса.
	Languages []string `json:"languages"`
	// Theme - тема оформления: "system", "light" или "dark".
	Theme string `json:"theme"`
	// DBPath - путь к открытой БД; пустая строка, если БД не открыта.
	DBPath string `json:"db_path"`
	// DBTitle - название открытой БД (settings.title); пустая строка, если БД не открыта.
	DBTitle string `json:"db_title"`
	// WAL - включен ли режим Write-Ahead Log для БД.
	WAL bool `json:"wal"`
	// StartupError - ошибка открытия последней БД при старте; пустая строка, если ошибки не было.
	StartupError string `json:"startup_error"`
	// Version - версия приложения.
	Version string `json:"version"`
	// RecentDBs - ранее открытые БД (до 10), последняя открытая первой.
	RecentDBs []string `json:"recent_dbs"`
}

// App - оболочка приложения: тонкий адаптер Wails над shell.Shell.
type App struct {
	ctx   context.Context
	shell *shell.Shell
	log   *slog.Logger
}

// NewApp создает оболочку приложения.
func NewApp(sh *shell.Shell, log *slog.Logger) *App {
	return &App{shell: sh, log: log}
}

// startup запоминает контекст, восстанавливает позицию окна, подключает реакцию на фатальные ошибки и открывает
// последнюю БД.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.restorePosition()
	a.shell.SetFatalHandler(a.fatal)
	a.shell.OpenLastDatabase(ctx)
}

// fatal показывает объяснение message в системном окне ошибки и закрывает приложение. Работает в отдельной
// горутине: при старте (OnStartup) и во время запроса API цикл событий окна должен продолжаться, пока открыт диалог.
func (a *App) fatal(message string) {
	go func() {
		if _, err := runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{
			Type:    runtime.ErrorDialog,
			Title:   appTitle,
			Message: message,
		}); err != nil {
			a.log.Error("failed to show the fatal error dialog", "err", err)
		}
		runtime.Quit(a.ctx)
	}()
}

// restorePosition возвращает окно на сохраненную позицию, если она внутри одного из экранов.
func (a *App) restorePosition() {
	w := a.shell.Window(appstate.WindowMain)
	if !w.HasPosition {
		return
	}
	screens, err := runtime.ScreenGetAll(a.ctx)
	if err != nil {
		// Экраны недоступны: проверку пропускаем и позицию восстанавливаем как есть.
		a.log.Warn("failed to get the screen list", "err", err)
	} else if !insideScreens(w.X, w.Y, screens) {
		return
	}
	runtime.WindowSetPosition(a.ctx, w.X, w.Y)
}

// insideScreens проверяет, что точка попадает в экраны. Wails не отдает смещения экранов,
// поэтому экраны считаются расположенными в ряд от (0, 0).
func insideScreens(x, y int, screens []runtime.Screen) bool {
	left := 0
	for _, s := range screens {
		if x >= left && x < left+s.Size.Width && y >= 0 && y < s.Size.Height {
			return true
		}
		left += s.Size.Width
	}
	return false
}

// shutdown записывает накопленное за сеанс состояние (state.json) при закрытии приложения.
func (a *App) shutdown(context.Context) {
	if err := a.shell.SaveState(); err != nil {
		a.log.Error("failed to save state", "err", err)
	}
}

// beforeClose запоминает состояние окна перед выходом; всегда разрешает закрытие.
func (a *App) beforeClose(ctx context.Context) bool {
	if runtime.WindowIsMinimised(ctx) || runtime.WindowIsFullscreen(ctx) {
		return false
	}
	w := appstate.Window{Maximised: runtime.WindowIsMaximised(ctx)}
	if !w.Maximised {
		w.Width, w.Height = runtime.WindowGetSize(ctx)
		w.X, w.Y = runtime.WindowGetPosition(ctx)
	}
	a.shell.SaveWindow(appstate.WindowMain, w)
	return false
}

// ExternalLocales возвращает внешние переводы (из каталогов i18n) по языкам; фронтенд накладывает их
// на встроенные при запуске.
func (a *App) ExternalLocales() map[string]map[string]string {
	ext := i18n.External()
	res := make(map[string]map[string]string, len(ext))
	for l, m := range ext {
		res[string(l)] = m
	}
	return res
}

// ShellState возвращает текущее состояние оболочки.
func (a *App) ShellState() ShellState {
	s := a.shell.Snapshot()
	recent := make([]string, len(s.RecentDBs))
	for i, p := range s.RecentDBs {
		recent[i] = string(p)
	}
	langs := make([]string, len(s.Languages))
	for i, l := range s.Languages {
		langs[i] = string(l)
	}
	return ShellState{
		Language:     string(s.Language),
		Languages:    langs,
		Theme:        s.Theme,
		DBPath:       string(s.DBPath),
		DBTitle:      s.DBTitle,
		WAL:          s.WAL,
		StartupError: s.StartupError,
		Version:      s.Version,
		RecentDBs:    recent,
	}
}

// SetLanguage переключает язык интерфейса и запоминает его между запусками.
func (a *App) SetLanguage(lang string) error {
	return a.shell.SetLanguage(i18n.Lang(lang))
}

// SetTheme переключает тему оформления ("system", "light", "dark") и запоминает ее между запусками.
func (a *App) SetTheme(theme string) error {
	return a.shell.SetTheme(theme)
}

// GetDialogBounds возвращает сохраненные положение и размер диалога; HasBounds=false, если ничего не сохранено.
func (a *App) GetDialogBounds(key string) appstate.DialogBounds {
	return a.shell.DialogBounds(key)
}

// SaveDialogBounds запоминает положение и размер диалога между запусками.
func (a *App) SaveDialogBounds(key string, b appstate.DialogBounds) error {
	return a.shell.SaveDialogBounds(key, b)
}

// GetColumnWidths возвращает сохраненные ширины столбцов таблицы (px) по ключам столбцов.
func (a *App) GetColumnWidths(table string) map[string]int {
	return a.shell.ColumnWidths(table)
}

// GetOpenTabs возвращает вкладки, открытые в прошлый раз.
func (a *App) GetOpenTabs() appstate.OpenTabs {
	return a.shell.OpenTabs()
}

// SaveOpenTabs запоминает открытые вкладки между запусками.
func (a *App) SaveOpenTabs(t appstate.OpenTabs) error {
	return a.shell.SaveOpenTabs(t)
}

// GetOpenAsTab возвращает справочники, которые открываются вкладкой (ключ справочника -> true).
func (a *App) GetOpenAsTab() map[string]bool {
	return a.shell.OpenAsTab()
}

// SetOpenAsTab запоминает, открывать ли справочник вкладкой (true) или диалогом (false).
func (a *App) SetOpenAsTab(kind string, asTab bool) error {
	return a.shell.SetOpenAsTab(kind, asTab)
}

// SaveColumnWidths запоминает ширины столбцов таблицы между запусками.
func (a *App) SaveColumnWidths(table string, widths map[string]int) error {
	return a.shell.SaveColumnWidths(table, widths)
}

// dbFilter возвращает фильтр файлов БД для диалогов.
func (a *App) dbFilter() []runtime.FileFilter {
	return []runtime.FileFilter{{
		DisplayName: i18n.T(a.shell.Language(), "dialog.db_filter"),
		Pattern:     "*" + database.Extension,
	}}
}

// OpenDatabase показывает диалог выбора файла и открывает выбранную БД.
// Возвращает путь к открытой БД или пустую строку, если пользователь отменил выбор.
func (a *App) OpenDatabase() (string, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   i18n.T(a.shell.Language(), "dialog.open_db.title"),
		Filters: a.dbFilter(),
	})
	if err != nil {
		return "", fmt.Errorf("open database dialog: %w", err)
	}
	if path == "" {
		return "", nil
	}
	if err = a.shell.OpenDatabase(a.ctx, database.Path(path)); err != nil {
		return "", err
	}
	return path, nil
}

// OpenRecentDatabase закрывает открытую БД и открывает БД path из истории открытых. При ошибке БД остается
// закрытой.
func (a *App) OpenRecentDatabase(path string) error {
	return a.shell.SwitchDatabase(a.ctx, database.Path(path))
}

// PickNewDatabasePath показывает диалог сохранения файла для новой БД. Сам файл не создается:
// БД создает rpc ledger.DatabaseService.CreateDatabase. Возвращает путь с расширением БД
// или пустую строку, если пользователь отменил выбор.
func (a *App) PickNewDatabasePath() (string, error) {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:   i18n.T(a.shell.Language(), "dialog.create_db.title"),
		Filters: a.dbFilter(),
	})
	if err != nil {
		return "", fmt.Errorf("create database dialog: %w", err)
	}
	return string(database.WithExtension(database.Path(path))), nil
}

// SaveHTMLReport показывает диалог сохранения HTML-файла (имя по умолчанию defaultName) и записывает в него content.
// Возвращает путь сохраненного файла или пустую строку, если пользователь отменил выбор.
func (a *App) SaveHTMLReport(defaultName, content string) (string, error) {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           i18n.T(a.shell.Language(), "dialog.save_report.title"),
		DefaultFilename: defaultName,
		Filters: []runtime.FileFilter{{
			DisplayName: i18n.T(a.shell.Language(), "dialog.save_report.filter"),
			Pattern:     "*.html;*.htm",
		}},
	})
	if err != nil {
		return "", fmt.Errorf("save report dialog: %w", err)
	}
	if path == "" {
		return "", nil
	}
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".html" && ext != ".htm" {
		path += ".html"
	}
	if err = os.WriteFile(path, []byte(content), 0o644); err != nil { //nolint:gosec // отчет читает пользователь
		return "", fmt.Errorf("write report %s: %w", path, err)
	}
	return path, nil
}

// SetWAL включает или выключает режим Write-Ahead Log и запоминает флаг между запусками.
// К открытой БД применяется сразу.
func (a *App) SetWAL(enabled bool) error {
	return a.shell.SetWAL(a.ctx, enabled)
}

// CloseDatabase закрывает открытую БД.
func (a *App) CloseDatabase() error {
	return a.shell.CloseDatabase()
}
