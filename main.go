package main

import (
	"embed"
	"log"
	"log/slog"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

	"github.com/dv-proj/ledger-it/internal/appstate"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/shell"
)

//go:embed all:frontend/dist
var assets embed.FS

// appTitle - заголовок главного окна.
const appTitle = "Ledger It"

// version - версия приложения; подставляется при сборке через -ldflags "-X main.version=...".
var version = "dev"

// loadState загружает сохраненное состояние; при ошибке пишет в лог и возвращает значения по умолчанию.
func loadState(logger *slog.Logger) (*appstate.Store, appstate.State) {
	path, err := appstate.DefaultPath()
	if err != nil {
		logger.Error("state path is unavailable, state will not be saved", "err", err)
	}
	store := appstate.NewStore(path)
	state, err := store.Load()
	if err != nil {
		logger.Error("failed to load state, using defaults", "err", err)
	}
	return store, state
}

func main() {
	logger := slog.Default()
	store, state := loadState(logger)
	app := NewApp(shell.New(store, database.New(), state, version, logger), logger)

	win := state.Window(appstate.WindowMain)
	startState := options.Normal
	if win.Maximised {
		startState = options.Maximised
	}

	err := wails.Run(&options.App{
		Title:            appTitle,
		Width:            win.Width,
		Height:           win.Height,
		MinWidth:         appstate.MinWidth,
		MinHeight:        appstate.MinHeight,
		WindowStartState: startState,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup:     app.startup,
		OnBeforeClose: app.beforeClose,
		Bind: []any{
			app,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
