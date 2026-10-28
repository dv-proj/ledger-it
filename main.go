// Команда ledger-it — десктопное приложение «Legder It» (Wails). Композиционный корень №2:
// окно, меню и обработчик JSON-RPC находятся в internal/desktop.
package main

import (
	"embed"
	"io/fs"
	"log/slog"
	"os"

	"github.com/dv-proj/ledger-it/internal/demo"
	"github.com/dv-proj/ledger-it/internal/desktop"
)

//go:embed all:frontend/dist
var assets embed.FS

// Иконка окна; на Windows и macOS иконку вшивает wails build из того же файла.
//
//go:embed build/appicon.png
var icon []byte

func main() {
	if err := run(); err != nil {
		slog.Error("ledger-it", "err", err)
		os.Exit(1)
	}
}

func run() error {
	dist, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		return err //nolint:wrapcheck // ошибка встроенной ФС, контекст не нужен
	}

	desktop.BuildDemo = demo.BuildFile //nolint:reassign // внедрение построителя из composition root
	return desktop.Run(dist, icon)     //nolint:wrapcheck // уже содержит контекст
}
