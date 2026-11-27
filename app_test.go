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
	if _, vs, err := sh.CreateDatabase(app.ctx, path, dbtest.Params()); err != nil || len(vs) > 0 {
		t.Fatalf("err = %v, violations = %+v", err, vs)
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

func TestSetThemeBinding(t *testing.T) {
	app, _ := newTestApp(t)
	if got := app.ShellState().Theme; got != appstate.ThemeSystem {
		t.Errorf("default theme = %q", got)
	}
	if err := app.SetTheme("dark"); err != nil {
		t.Fatal(err)
	}
	if got := app.ShellState().Theme; got != "dark" {
		t.Errorf("theme = %q, want dark", got)
	}
	if err := app.SetTheme("blue"); err == nil {
		t.Error("expected an error for an unknown theme")
	}
}

func TestSetWAL(t *testing.T) {
	app, sh := newTestApp(t)
	if _, _, err := sh.CreateDatabase(app.ctx, dbtest.NewPath(t), dbtest.Params()); err != nil {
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

func TestOpenTabsBinding(t *testing.T) {
	app, _ := newTestApp(t)
	if got := app.GetOpenTabs(); len(got.IDs) != 0 {
		t.Errorf("empty tabs = %+v", got)
	}
	in := appstate.OpenTabs{DBPath: "/x.db", IDs: []string{"accounts", "batches"}, Active: "batches"}
	if err := app.SaveOpenTabs(in); err != nil {
		t.Fatal(err)
	}
	if got := app.GetOpenTabs(); got.DBPath != "/x.db" || len(got.IDs) != 2 || got.Active != "batches" {
		t.Errorf("tabs = %+v", got)
	}
	if err := app.SaveOpenTabs(appstate.OpenTabs{IDs: []string{""}}); err == nil {
		t.Error("empty tab id must fail")
	}
}
