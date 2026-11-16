package main

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/dv-proj/ledger-it/internal/appstate"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/database/dbtest"
	"github.com/dv-proj/ledger-it/internal/shell"
)

func screen(w, h int) runtime.Screen {
	var s runtime.Screen
	s.Size.Width, s.Size.Height = w, h
	return s
}

func TestInsideScreens(t *testing.T) {
	two := []runtime.Screen{screen(1920, 1080), screen(1280, 1024)}
	tests := []struct {
		name    string
		x, y    int
		screens []runtime.Screen
		want    bool
	}{
		{"первый экран", 100, 100, two, true},
		{"второй экран", 2000, 500, two, true},
		{"отрицательные", -10, 50, two, false},
		{"дальше последнего", 3200, 10, two, false},
		{"ниже второго экрана", 2000, 1050, two, false},
		{"нет экранов", 0, 0, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := insideScreens(tt.x, tt.y, tt.screens); got != tt.want {
				t.Errorf("got %v want %v", got, tt.want)
			}
		})
	}
}

// newTestApp создает приложение с реальной оболочкой и временным хранилищем состояния.
func newTestApp(t *testing.T) (*App, *shell.Shell) {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	st := appstate.Default()
	st.Language = "en_US"
	db := database.New()
	t.Cleanup(func() { _ = db.Close() })
	sh := shell.New(appstate.NewStore(filepath.Join(t.TempDir(), "state.json")), db, st, "9.9", logger)
	app := NewApp(sh, logger)
	app.ctx = context.Background()
	return app, sh
}

func TestShellState(t *testing.T) {
	app, sh := newTestApp(t)
	got := app.ShellState()
	if got.Language != "en_US" || got.Version != "9.9" || got.DBPath != "" || got.DBTitle != "" || got.WAL ||
		got.StartupError != "" || len(got.Languages) < 2 {
		t.Errorf("empty state = %+v", got)
	}
	if err := app.SetWAL(true); err != nil {
		t.Fatal(err)
	}
	path := dbtest.NewPath(t)
	if _, err := sh.CreateDatabase(app.ctx, path, dbtest.Params()); err != nil {
		t.Fatal(err)
	}
	got = app.ShellState()
	if got.DBPath != string(path) || got.DBTitle != "Test DB" || !got.WAL {
		t.Errorf("state with a database = %+v", got)
	}
	if err := app.CloseDatabase(); err != nil {
		t.Fatal(err)
	}
	if got = app.ShellState(); got.DBPath != "" || got.DBTitle != "" {
		t.Errorf("state after close = %+v", got)
	}
}

func TestSetWAL(t *testing.T) {
	app, sh := newTestApp(t)
	if _, err := sh.CreateDatabase(app.ctx, dbtest.NewPath(t), dbtest.Params()); err != nil {
		t.Fatal(err)
	}
	for _, enabled := range []bool{true, false} {
		if err := app.SetWAL(enabled); err != nil {
			t.Fatal(err)
		}
		if got := app.ShellState().WAL; got != enabled {
			t.Errorf("WAL = %v, want %v", got, enabled)
		}
	}
}
