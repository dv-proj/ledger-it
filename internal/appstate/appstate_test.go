package appstate

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/i18n"
)

type testEnv struct {
	store *Store
	path  string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sub", "state.json")
	return &testEnv{store: NewStore(path), path: path}
}

func TestRoundTrip(t *testing.T) {
	env := newTestEnv(t)
	want := State{
		Language:  "ru_RU",
		Theme:     ThemeDark,
		DBPath:    "/x/a.ledgerit",
		WAL:       true,
		Columns:   map[string]map[string]int{"t": {"a": 120}},
		OpenAsTab: map[string]bool{"currencies": true},
		Tabs:      OpenTabs{DBPath: "/x/a.ledgerit", IDs: []string{"accounts", "batches"}, Active: "batches"},
		Dialogs:   map[string]DialogBounds{"rates": {X: 1, Y: 2, Width: 400, Height: 300, HasBounds: true}},
		Windows:   map[WindowKey]Window{WindowMain: {X: 10, Y: 20, Width: 800, Height: 600, Maximised: true, HasPosition: true}},
	}
	if err := env.store.Save(want); err != nil {
		t.Fatal(err)
	}
	got, err := env.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Tabs.DBPath != want.Tabs.DBPath || len(got.Tabs.IDs) != 2 || got.Tabs.Active != "batches" {
		t.Errorf("tabs: got %+v", got.Tabs)
	}
	if got.Columns["t"]["a"] != 120 {
		t.Errorf("columns: got %+v", got.Columns)
	}
	if len(got.OpenAsTab) != 1 || !got.OpenAsTab["currencies"] {
		t.Errorf("open as tab: got %+v", got.OpenAsTab)
	}
	if got.Dialogs["rates"] != want.Dialogs["rates"] {
		t.Errorf("dialogs: got %+v want %+v", got.Dialogs, want.Dialogs)
	}
	if got.Language != want.Language || got.DBPath != want.DBPath || got.WAL != want.WAL || got.Windows[WindowMain] != want.Windows[WindowMain] {
		t.Errorf("got %+v want %+v", got, want)
	}
	if got.Theme != ThemeDark {
		t.Errorf("theme = %q", got.Theme)
	}
	if entries, _ := os.ReadDir(filepath.Dir(env.path)); len(entries) != 1 {
		t.Errorf("temp files left behind: %v", entries)
	}
}

func TestLoadMissing(t *testing.T) {
	env := newTestEnv(t)
	got, err := env.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !i18n.Exists(got.Language) || got.Windows == nil || got.DBPath != "" || got.WAL {
		t.Errorf("got %+v", got)
	}
}

func TestLoadBroken(t *testing.T) {
	env := newTestEnv(t)
	if err := os.MkdirAll(filepath.Dir(env.path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(env.path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := env.store.Load()
	if err == nil {
		t.Fatal("expected an error")
	}
	if !i18n.Exists(got.Language) || got.Windows == nil {
		t.Errorf("got %+v", got)
	}
}

func TestLoadNormalises(t *testing.T) {
	env := newTestEnv(t)
	bad := State{Language: "xx_XX", Windows: map[WindowKey]Window{WindowMain: {Width: 100, Height: 100, X: 5, HasPosition: true}}}
	if err := env.store.Save(bad); err != nil {
		t.Fatal(err)
	}
	got, err := env.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !i18n.Exists(got.Language) {
		t.Errorf("language %q", got.Language)
	}
	if w := got.Windows[WindowMain]; w.Width != DefaultWidth || w.Height != DefaultHeight || w.X != 5 {
		t.Errorf("window %+v", w)
	}
}

func TestSaveEmptyPath(t *testing.T) {
	if err := NewStore("").Save(Default()); err == nil {
		t.Fatal("expected an error")
	}
}

func TestWindowDefault(t *testing.T) {
	if w := Default().Window(WindowMain); w != DefaultWindow() {
		t.Errorf("got %+v", w)
	}
}

func TestSaveLeavesNoTempFiles(t *testing.T) {
	env := newTestEnv(t)
	for range 3 {
		if err := env.store.Save(Default()); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(filepath.Dir(env.path))
	if err != nil || len(entries) != 1 || entries[0].Name() != "state.json" {
		t.Errorf("entries = %v, err = %v", entries, err)
	}
}

func TestDialogsNormalise(t *testing.T) {
	env := newTestEnv(t)
	if err := os.MkdirAll(filepath.Dir(env.path), 0o750); err != nil {
		t.Fatal(err)
	}
	data := `{"language":"en_US","dialogs":{"ok":{"width":300,"height":200,"has_bounds":true},"zero":{"width":0,"height":200},"neg":{"width":300,"height":-1}}}`
	if err := os.WriteFile(env.path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := env.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Dialogs) != 1 || got.Dialogs["ok"].Width != 300 {
		t.Errorf("dialogs = %+v", got.Dialogs)
	}
	if err = os.WriteFile(env.path, []byte(`{"language":"en_US"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err = env.store.Load(); err != nil || got.Dialogs == nil {
		t.Errorf("nil dialogs map: %+v, err = %v", got.Dialogs, err)
	}
}

func TestColumnsNormalise(t *testing.T) {
	env := newTestEnv(t)
	if err := os.MkdirAll(filepath.Dir(env.path), 0o750); err != nil {
		t.Fatal(err)
	}
	data := `{"language":"en_US","columns":{"t":{"a":100,"b":0,"c":-5},"empty":{"x":0}}}`
	if err := os.WriteFile(env.path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := env.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Columns) != 1 || len(got.Columns["t"]) != 1 || got.Columns["t"]["a"] != 100 {
		t.Errorf("columns = %+v", got.Columns)
	}
	if err = os.WriteFile(env.path, []byte(`{"language":"en_US"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err = env.store.Load(); err != nil || got.Columns == nil {
		t.Errorf("nil columns map: %+v, err = %v", got.Columns, err)
	}
}

func TestTabsNormalise(t *testing.T) {
	env := newTestEnv(t)
	if err := os.MkdirAll(filepath.Dir(env.path), 0o750); err != nil {
		t.Fatal(err)
	}
	data := `{"language":"en_US","tabs":{"db_path":"/a","ids":["x","","y","x"],"active":"y"}}`
	if err := os.WriteFile(env.path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := env.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Tabs.IDs) != 2 || got.Tabs.IDs[0] != "x" || got.Tabs.IDs[1] != "y" || got.Tabs.Active != "y" {
		t.Errorf("tabs = %+v", got.Tabs)
	}
	data = `{"language":"en_US","tabs":{"db_path":"/a","ids":["x"],"active":"gone"}}`
	if err = os.WriteFile(env.path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err = env.store.Load(); err != nil || got.Tabs.Active != "" || got.Tabs.IDs == nil {
		t.Errorf("unknown active: %+v, err = %v", got.Tabs, err)
	}
}

func TestThemeNormalise(t *testing.T) {
	for _, tt := range []struct{ name, data, want string }{
		{"missing", `{"language":"en_US"}`, ThemeSystem},
		{"unknown", `{"language":"en_US","theme":"blue"}`, ThemeSystem},
		{"light", `{"language":"en_US","theme":"light"}`, ThemeLight},
		{"dark", `{"language":"en_US","theme":"dark"}`, ThemeDark},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := newTestEnv(t)
			if err := os.MkdirAll(filepath.Dir(env.path), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(env.path, []byte(tt.data), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := env.store.Load()
			if err != nil {
				t.Fatal(err)
			}
			if got.Theme != tt.want {
				t.Errorf("theme = %q, want %q", got.Theme, tt.want)
			}
		})
	}
	if Default().Theme != ThemeSystem {
		t.Error("default theme must be system")
	}
}

func TestOpenAsTabNormalise(t *testing.T) {
	env := newTestEnv(t)
	if err := os.MkdirAll(filepath.Dir(env.path), 0o750); err != nil {
		t.Fatal(err)
	}
	data := `{"language":"en_US","open_as_tab":{"units":true,"items":false,"":true}}`
	if err := os.WriteFile(env.path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := env.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.OpenAsTab) != 1 || !got.OpenAsTab["units"] {
		t.Errorf("open as tab = %+v", got.OpenAsTab)
	}
	// Старый файл без поля: пустая карта, не nil
	if err = os.WriteFile(env.path, []byte(`{"language":"en_US"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err = env.store.Load(); err != nil || got.OpenAsTab == nil || len(got.OpenAsTab) != 0 {
		t.Errorf("missing field: %+v, err = %v", got.OpenAsTab, err)
	}
}

func TestReadOnlyStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := NewReadOnlyStore(path).Save(Default()); err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("state file must not be written, stat err: %v", err)
	}
}

func TestRecentDBs(t *testing.T) {
	var st State
	for i := range MaxRecentDBs + 2 {
		st.AddRecentDB(database.Path(fmt.Sprintf("/db%d", i)))
	}
	st.AddRecentDB("/db5")
	st.AddRecentDB("")
	if len(st.RecentDBs) != MaxRecentDBs || st.RecentDBs[0] != "/db5" || st.RecentDBs[1] != "/db11" ||
		st.RecentDBs[MaxRecentDBs-1] != "/db2" {
		t.Errorf("recent = %v", st.RecentDBs)
	}

	env := newTestEnv(t)
	if err := os.MkdirAll(filepath.Dir(env.path), 0o750); err != nil {
		t.Fatal(err)
	}
	data := `{"language":"en_US","recent_dbs":["/a","","/b","/a"]}`
	if err := os.WriteFile(env.path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := env.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.RecentDBs) != 2 || got.RecentDBs[0] != "/a" || got.RecentDBs[1] != "/b" {
		t.Errorf("loaded recent = %v", got.RecentDBs)
	}
}
