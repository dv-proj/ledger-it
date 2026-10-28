// Package desktop связывает Go-часть приложения с окном Wails (композиционный корень №2): жизненный цикл окна,
// меню «Файл», открытие/закрытие БД и несколько методов, привязанных к JS, — только для действий ОС и окна
// (файловые диалоги, состояние окна). Данные фронтенд получает исключительно через JSON-RPC: обработчик
// internal/server обслуживает POST /rpc как AssetServer.Handler Wails.
package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"path/filepath"
	goruntime "runtime"
	"sync"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/dv-proj/ledger-it/internal/desktop/appstate"
	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/server"
)

const (
	appTitle = "Legder It"

	defaultWidth  = 1100
	defaultHeight = 760
	minWidth      = 720
	minHeight     = 480

	goosLinux = "linux"

	// EventDBChanged отправляется фронтенду при открытии/закрытии БД, данные — DBStatus.
	EventDBChanged = "db:changed"
)

// DemoBuilder создаёт тестовую БД по сценарию internal/demo на языке language в новом файле path (реализует internal/demo).
type DemoBuilder func(ctx context.Context, path, language string) error

// BuildDemo — построитель тестовой БД для пункта меню «Создать тестовую базу…».
// TODO: подключить internal/demo.Build, когда пакет появится (main.go присваивает эту переменную);
// пока nil, и пункт меню показывает сообщение «не реализовано».
var BuildDemo DemoBuilder

// DBStatus — состояние подключения к БД для фронтенда.
type DBStatus struct {
	// Path — путь к открытой БД; пусто, если БД не открыта.
	Path string `json:"path"`
	// Error — ошибка открытия последней БД при запуске.
	Error string `json:"error"`
}

// App — экземпляр приложения. Экспортируемые методы доступны фронтенду.
type App struct {
	ctx       context.Context //nolint:containedctx // контекст Wails нужен для вызовов runtime
	statePath string
	showOnce  sync.Once

	mu      sync.Mutex
	state   appstate.State
	handler http.Handler // обработчик /rpc открытой БД; nil — БД не открыта
	closer  io.Closer
	status  DBStatus
	restart bool // после закрытия окна запустить приложение заново (смена языка)
}

// New создаёт приложение, загружая сохранённое состояние из statePath.
func New(statePath string) *App {
	st, err := appstate.Load(statePath)
	if err != nil {
		slog.Warn("load app state", "err", err)
	}

	st.Language = i18n.Normalize(st.Language)

	return &App{statePath: statePath, state: st}
}

// Run создаёт приложение с состоянием из os.UserConfigDir()/ledger-it/state.json и запускает окно Wails.
// assets — собранный фронтенд, icon — иконка окна в PNG (используется на Linux). Блокирует до закрытия окна.
func Run(assets fs.FS, icon []byte) error {
	statePath, err := appstate.DefaultPath()
	if err != nil {
		return fmt.Errorf("state path: %w", err)
	}

	a := New(statePath)

	if err = wails.Run(a.options(assets, icon)); err != nil {
		return fmt.Errorf("run wails: %w", err)
	}

	a.mu.Lock()
	restart := a.restart
	a.mu.Unlock()

	// Смена языка: окно закрыто штатно (состояние сохранено, БД закрыта) — запускаем приложение заново.
	if restart {
		return restartProcess()
	}

	return nil
}

// options — параметры окна Wails; a.rpcHandler обслуживает HTTP-вызовы API фронтенда (POST /rpc).
func (a *App) options(assets fs.FS, icon []byte) *options.App {
	win := a.state.Window

	width, height := defaultWidth, defaultHeight
	if win.HasGeometry() {
		width, height = win.Width, win.Height
	}

	startState := options.Normal
	if win.Maximised {
		startState = options.Maximised
	}

	return &options.App{
		Title:            appTitle,
		Width:            width,
		Height:           height,
		MinWidth:         minWidth,
		MinHeight:        minHeight,
		WindowStartState: startState,
		// Окно показывается в onDomReady, после восстановления положения.
		StartHidden:   true,
		AssetServer:   &assetserver.Options{Assets: assets, Handler: a.rpcHandler()},
		Menu:          a.buildMenu(),
		OnStartup:     a.onStartup,
		OnDomReady:    a.onDomReady,
		OnBeforeClose: a.onBeforeClose,
		OnShutdown:    a.onShutdown,
		Linux:         &linux.Options{ProgramName: appTitle, Icon: icon},
		Bind:          []any{a},
	}
}

func (a *App) onStartup(ctx context.Context) {
	a.ctx = ctx

	a.mu.Lock()
	lastDB := a.state.LastDB
	a.mu.Unlock()

	if lastDB == "" {
		return
	}

	if err := a.open(lastDB); err != nil {
		a.mu.Lock()
		a.status.Error = fmt.Sprintf("%s: %s", lastDB, a.errText(err))
		a.mu.Unlock()
	}
}

func (a *App) onDomReady(ctx context.Context) {
	// В режиме разработки DOM перезагружается, позицию восстанавливаем один раз.
	a.showOnce.Do(func() {
		a.mu.Lock()
		win := a.state.Window
		a.mu.Unlock()

		restore := win.HasGeometry() && !win.Maximised

		// На Linux позицию можно задать только показанному окну (см. internal/desktop/AGENTS.md).
		if restore && goruntime.GOOS != goosLinux {
			runtime.WindowSetPosition(ctx, win.X, win.Y)
		}

		runtime.WindowShow(ctx)

		if restore && goruntime.GOOS == goosLinux {
			runtime.WindowSetPosition(ctx, win.X, win.Y)
		}
	})
}

func (a *App) onBeforeClose(ctx context.Context) bool {
	maximised := runtime.WindowIsMaximised(ctx)

	a.mu.Lock()
	defer a.mu.Unlock()

	// Для развёрнутого окна сохраняем прежнюю «нормальную» геометрию.
	a.state.Window.Maximised = maximised
	if !maximised && !runtime.WindowIsMinimised(ctx) {
		a.state.Window.X, a.state.Window.Y = runtime.WindowGetPosition(ctx)
		a.state.Window.Width, a.state.Window.Height = runtime.WindowGetSize(ctx)
	}

	return false
}

func (a *App) onShutdown(_ context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if err := a.closeLocked(); err != nil {
		slog.Error("close db", "err", err)
	}

	a.saveStateLocked()
}

// Status возвращает текущее состояние подключения к БД.
func (a *App) Status() DBStatus {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.status
}

// OpenDB показывает диалог выбора файла и открывает выбранную БД.
func (a *App) OpenDB() {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            a.t("native.openTitle"),
		DefaultDirectory: documentsDir(),
		Filters:          a.dbFilters(),
	})
	if err != nil || path == "" {
		return
	}

	if err = a.open(path); err != nil {
		a.showError("native.openError", err)
	}
}

// CreateDB показывает диалог сохранения и создаёт в выбранном файле новую БД.
func (a *App) CreateDB() {
	path := a.chooseNewPath(a.t("native.createTitle"))
	if path == "" {
		return
	}

	if err := a.open(path); err != nil {
		a.showError("native.createError", err)
	}
}

// CreateTestDB показывает диалог сохранения, строит в выбранном файле тестовую БД (BuildDemo) и открывает её.
func (a *App) CreateTestDB() {
	path := a.chooseNewPath(a.t("native.demoTitle"))
	if path == "" {
		return
	}

	if BuildDemo == nil {
		a.showError("native.demoError", errors.New(a.t("native.demoNotImplemented")))

		return
	}

	if err := BuildDemo(a.ctx, path, a.lang()); err != nil {
		a.showError("native.demoError", err)

		return
	}

	if err := a.open(path); err != nil {
		a.showError("native.demoError", err)
	}
}

// CloseDB закрывает текущую БД. Если БД не открыта, ничего не делает.
func (a *App) CloseDB() {
	a.mu.Lock()
	if a.handler == nil {
		a.mu.Unlock()

		return
	}

	err := a.closeLocked()
	a.state.LastDB = ""
	a.saveStateLocked()
	a.mu.Unlock()

	if err != nil {
		a.showError("native.closeError", err)
	}

	a.notify()
}

// chooseNewPath спрашивает у пользователя файл для новой БД; пустая строка — отказ.
func (a *App) chooseNewPath(title string) string {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:            title,
		DefaultDirectory: documentsDir(),
		DefaultFilename:  defaultDBName(),
		Filters:          a.dbFilters(),
	})
	if err != nil || path == "" {
		return ""
	}

	return withDBExt(path)
}

// ChooseExportPath открывает диалог сохранения файла экспорта с именем по умолчанию defaultName и фильтром по
// расширению ext (без точки); пустая строка — отказ. Каталог по умолчанию — каталог последнего экспорта, иначе документы.
func (a *App) ChooseExportPath(defaultName, ext string) string {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:            a.t("native.exportTitle"),
		DefaultDirectory: a.exportDir(),
		DefaultFilename:  defaultName,
		Filters:          a.exportFilters(ext),
	})
	if err != nil {
		return ""
	}

	return path
}

// ChooseImportPath открывает диалог выбора json-файла для импорта; пустая строка — отказ.
func (a *App) ChooseImportPath() string {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            a.t("native.importTitle"),
		DefaultDirectory: a.exportDir(),
		Filters:          a.exportFilters("json"),
	})
	if err != nil {
		return ""
	}

	return path
}

// DocumentsDir возвращает каталог документов пользователя (для пути экспорта по умолчанию).
func (a *App) DocumentsDir() string {
	return documentsDir()
}

// open открывает (или создаёт) БД и делает её текущей. Текущая закрывается только после успешного открытия новой.
func (a *App) open(path string) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("abs path: %w", err)
	}

	handler, closer, err := server.New(server.Config{DBPath: path, WAL: a.WAL(), UILanguage: a.Language()})
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}

	a.mu.Lock()
	if cerr := a.closeLocked(); cerr != nil {
		slog.Error("close previous db", "err", cerr)
	}

	a.handler, a.closer = handler, closer
	a.status = DBStatus{Path: path}
	a.state.LastDB = path
	a.saveStateLocked()
	a.mu.Unlock()

	a.notify()

	return nil
}

func (a *App) closeLocked() error {
	a.status = DBStatus{}
	a.handler = nil

	if a.closer == nil {
		return nil
	}

	err := a.closer.Close()
	a.closer = nil

	if err != nil {
		return fmt.Errorf("close db: %w", err)
	}

	return nil
}

func (a *App) saveStateLocked() {
	if err := appstate.Save(a.statePath, a.state); err != nil {
		slog.Error("save app state", "err", err)
	}
}

// notify обновляет заголовок окна и сообщает фронтенду о смене БД.
//
// Меню не обновляется: в Wails v2 на Linux MenuUpdateApplicationMenu создаёт
// новую панель меню, не прикрепляя её к окну, и дублирует горячие клавиши.
func (a *App) notify() {
	st := a.Status()

	title := appTitle
	if st.Path != "" {
		title = filepath.Base(st.Path) + " — " + appTitle
	}

	runtime.WindowSetTitle(a.ctx, title)
	runtime.EventsEmit(a.ctx, EventDBChanged, st)
}

// showError показывает нативный диалог ошибки; titleKey — ключ перевода заголовка.
func (a *App) showError(titleKey string, err error) {
	_, derr := runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{
		Type:    runtime.ErrorDialog,
		Title:   a.t(titleKey),
		Message: a.errText(err),
	})
	if derr != nil {
		slog.Error("show error dialog", "err", derr, "message", err)
	}
}
