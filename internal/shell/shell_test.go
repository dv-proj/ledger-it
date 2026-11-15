package shell

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/dv-proj/ledger-it/internal/appstate"
	"github.com/dv-proj/ledger-it/internal/database"
)

type testEnv struct {
	t     *testing.T
	store *appstate.Store
	db    *database.Service
	shell *Shell
}

// newTestEnv создает оболочку с реальным хранилищем во временном каталоге.
func newTestEnv(t *testing.T, init func(*appstate.State)) *testEnv {
	t.Helper()
	store := appstate.NewStore(filepath.Join(t.TempDir(), "state.json"))
	st := appstate.Default()
	st.Language = "en_US"
	if init != nil {
		init(&st)
	}
	db := database.New()
	return &testEnv{t: t, store: store, db: db,
		shell: New(store, db, st, "1.2.3", slog.New(slog.NewTextHandler(io.Discard, nil)))}
}

// reload читает сохраненное состояние.
func (e *testEnv) reload() appstate.State {
	e.t.Helper()
	st, err := e.store.Load()
	if err != nil {
		e.t.Fatal(err)
	}
	return st
}

func TestSnapshot(t *testing.T) {
	env := newTestEnv(t, nil)
	s := env.shell.Snapshot()
	if s.Language != "en_US" || s.Version != "1.2.3" || s.DBPath != "" || len(s.Languages) < 2 {
		t.Errorf("snapshot = %+v", s)
	}
}

func TestSetLanguage(t *testing.T) {
	env := newTestEnv(t, nil)
	if err := env.shell.SetLanguage("xx_XX"); err == nil {
		t.Fatal("expected an error")
	}
	if err := env.shell.SetLanguage("ru_RU"); err != nil {
		t.Fatal(err)
	}
	if env.shell.Language() != "ru_RU" || env.reload().Language != "ru_RU" {
		t.Error("language was not saved")
	}
}

func TestDatabaseLifecycle(t *testing.T) {
	env := newTestEnv(t, nil)
	if err := env.shell.OpenDatabase("/x/a.ledger"); err != nil {
		t.Fatal(err)
	}
	if env.db.Path() != "/x/a.ledger" || env.reload().DBPath != "/x/a.ledger" {
		t.Error("open was not saved")
	}
	if err := env.shell.CreateDatabase("/x/b.ledger"); err != nil {
		t.Fatal(err)
	}
	if env.shell.Snapshot().DBPath != "/x/b.ledger" || env.reload().DBPath != "/x/b.ledger" {
		t.Error("create was not saved")
	}
	if err := env.shell.OpenDatabase(""); err == nil {
		t.Error("empty path must return an error")
	}
	if err := env.shell.CloseDatabase(); err != nil {
		t.Fatal(err)
	}
	if env.db.Path() != "" || env.reload().DBPath != "" {
		t.Error("close did not clear the path")
	}
}

func TestOpenLastDatabase(t *testing.T) {
	env := newTestEnv(t, func(s *appstate.State) { s.DBPath = "/x/a.ledger" })
	env.shell.OpenLastDatabase()
	if env.db.Path() != "/x/a.ledger" {
		t.Errorf("path = %q", env.db.Path())
	}
}

func TestOpenLastDatabaseEmpty(t *testing.T) {
	env := newTestEnv(t, nil)
	env.shell.OpenLastDatabase()
	if env.db.Path() != "" {
		t.Error("database must not be opened")
	}
}

func TestSaveWindow(t *testing.T) {
	env := newTestEnv(t, nil)
	normal := appstate.Window{X: 1, Y: 2, Width: 800, Height: 600}
	env.shell.SaveWindow(appstate.WindowMain, normal)
	want := normal
	want.HasPosition = true
	if got := env.reload().Window(appstate.WindowMain); got != want {
		t.Errorf("got %+v want %+v", got, want)
	}
	env.shell.SaveWindow(appstate.WindowMain, appstate.Window{Width: 1900, Height: 1000, Maximised: true})
	want.Maximised = true
	if got := env.shell.Window(appstate.WindowMain); got != want {
		t.Errorf("maximised: got %+v want %+v", got, want)
	}
}

// failingDB - БД, у которой Open всегда завершается ошибкой.
type failingDB struct{ database.Service }

func (*failingDB) Open(database.Path) error { return errors.New("boom") }

func TestOpenLastDatabaseFailureClearsPath(t *testing.T) {
	env := newTestEnv(t, func(s *appstate.State) { s.DBPath = "/x/a.ledger" })
	env.shell.db = &failingDB{}
	env.shell.OpenLastDatabase()
	if env.shell.Snapshot().DBPath != "" || env.reload().DBPath != "" {
		t.Error("path must be cleared")
	}
}

func TestSaveFailureDoesNotFailActions(t *testing.T) {
	for name, path := range map[string]string{"empty": "", "under file": ""} {
		t.Run(name, func(t *testing.T) {
			env := newTestEnv(t, nil)
			if name == "under file" {
				file := filepath.Join(t.TempDir(), "f")
				if err := os.WriteFile(file, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				path = filepath.Join(file, "state.json")
			}
			env.shell.store = appstate.NewStore(path)
			if err := env.shell.SetLanguage("ru_RU"); err != nil {
				t.Fatal(err)
			}
			if err := env.shell.OpenDatabase("/x/a.ledger"); err != nil {
				t.Fatal(err)
			}
			if s := env.shell.Snapshot(); s.Language != "ru_RU" || s.DBPath != "/x/a.ledger" {
				t.Errorf("snapshot = %+v", s)
			}
			if err := env.shell.CloseDatabase(); err != nil || env.shell.Snapshot().DBPath != "" {
				t.Error("close")
			}
		})
	}
}

func TestErrorsKeepState(t *testing.T) {
	env := newTestEnv(t, nil)
	_ = env.shell.OpenDatabase("/x/a.ledger")
	_ = env.shell.SetLanguage("xx_XX")
	_ = env.shell.OpenDatabase("")
	if s := env.shell.Snapshot(); s.Language != "en_US" || s.DBPath != "/x/a.ledger" {
		t.Errorf("snapshot = %+v", s)
	}
}
