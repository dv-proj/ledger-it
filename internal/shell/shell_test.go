package shell

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/appstate"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/database/dbtest"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

type testEnv struct {
	t     *testing.T
	ctx   context.Context
	store *appstate.Store
	db    *database.Service
	shell *Shell
}

// newTestEnv создает оболочку с реальным хранилищем и сервисом БД во временном каталоге.
func newTestEnv(t *testing.T, init func(*appstate.State)) *testEnv {
	t.Helper()
	store := appstate.NewStore(filepath.Join(t.TempDir(), "state.json"))
	st := appstate.Default()
	st.Language = "en_US"
	if init != nil {
		init(&st)
	}
	db := database.New()
	t.Cleanup(func() { _ = db.Close() })
	return &testEnv{t: t, ctx: context.Background(), store: store, db: db,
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

// createDB создает БД с тестовыми данными через оболочку и возвращает путь.
func (e *testEnv) createDB(title string) database.Path {
	e.t.Helper()
	p := dbtest.Params()
	p.Title = title
	path := dbtest.NewPath(e.t)
	if _, vs, err := e.shell.CreateDatabase(e.ctx, path, p); err != nil || len(vs) > 0 {
		e.t.Fatalf("err = %v, violations = %+v", err, vs)
	}
	return path
}

// journalMode возвращает режим журнала открытой БД.
func (e *testEnv) journalMode() string {
	e.t.Helper()
	var mode string
	if err := e.db.DB().QueryRowContext(e.ctx, "PRAGMA journal_mode").Scan(&mode); err != nil {
		e.t.Fatal(err)
	}
	return mode
}

func TestSnapshot(t *testing.T) {
	env := newTestEnv(t, nil)
	s := env.shell.Snapshot()
	if s.Language != "en_US" || s.Version != "1.2.3" || s.DBPath != "" || s.DBTitle != "" || s.WAL ||
		s.StartupError != "" || len(s.Languages) < 2 {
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

func TestSetTheme(t *testing.T) {
	env := newTestEnv(t, nil)
	if got := env.shell.Snapshot().Theme; got != appstate.ThemeSystem {
		t.Errorf("default theme = %q", got)
	}
	if err := env.shell.SetTheme("blue"); err == nil {
		t.Fatal("expected an error for an unknown theme")
	}
	if err := env.shell.SetTheme(appstate.ThemeDark); err != nil {
		t.Fatal(err)
	}
	if env.shell.Snapshot().Theme != appstate.ThemeDark || env.reload().Theme != appstate.ThemeDark {
		t.Error("theme was not saved")
	}
}

func TestSetThemeRollback(t *testing.T) {
	env := newTestEnv(t, nil)
	// Путь состояния лежит внутри обычного файла - запись невозможна.
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	env.shell.store = appstate.NewStore(filepath.Join(blocker, "state.json"))
	if err := env.shell.SetTheme(appstate.ThemeLight); err == nil {
		t.Fatal("expected a save error")
	}
	if got := env.shell.Snapshot().Theme; got != appstate.ThemeSystem {
		t.Errorf("theme after failed save = %q, want system", got)
	}
}

func TestDatabaseLifecycle(t *testing.T) {
	env := newTestEnv(t, nil)
	first := env.createDB("First")
	if s := env.shell.Snapshot(); s.DBPath != first || s.DBTitle != "First" || env.reload().DBPath != first {
		t.Errorf("create: snapshot = %+v", s)
	}
	second := env.createDB("Second")
	if env.db.Path() != second || env.shell.Snapshot().DBTitle != "Second" {
		t.Error("create did not switch the database")
	}
	if err := env.shell.OpenDatabase(env.ctx, first); err != nil {
		t.Fatal(err)
	}
	if s := env.shell.Snapshot(); s.DBPath != first || s.DBTitle != "First" || env.reload().DBPath != first {
		t.Errorf("open: snapshot = %+v", s)
	}
	for name, bad := range map[string]database.Path{"empty": "", "missing": database.Path(filepath.Join(t.TempDir(), "x.ledgerit"))} {
		if err := env.shell.OpenDatabase(env.ctx, bad); err == nil {
			t.Errorf("%s path must return an error", name)
		}
	}
	if s := env.shell.Snapshot(); s.DBPath != first || s.DBTitle != "First" || env.db.Path() != first {
		t.Errorf("failed open changed the state: %+v", s)
	}
	if err := env.shell.CloseDatabase(); err != nil {
		t.Fatal(err)
	}
	if s := env.shell.Snapshot(); s.DBPath != "" || s.DBTitle != "" || env.db.Path() != "" || env.reload().DBPath != "" {
		t.Errorf("close: snapshot = %+v", s)
	}
}

func TestSwitchDatabase(t *testing.T) {
	env := newTestEnv(t, nil)
	first := env.createDB("First")
	second := env.createDB("Second")
	if got := env.shell.Snapshot().RecentDBs; len(got) != 2 || got[0] != second || got[1] != first {
		t.Errorf("recent after create = %v", got)
	}
	if err := env.shell.SwitchDatabase(env.ctx, first); err != nil {
		t.Fatal(err)
	}
	s := env.shell.Snapshot()
	if s.DBPath != first || s.DBTitle != "First" || env.db.Path() != first {
		t.Errorf("switch: snapshot = %+v", s)
	}
	if got := env.reload().RecentDBs; len(got) != 2 || got[0] != first || got[1] != second {
		t.Errorf("saved recent = %v", got)
	}
	// Ошибка открытия: прежняя БД закрыта, путь забыт, история не меняется
	missing := database.Path(filepath.Join(t.TempDir(), "x.ledgerit"))
	if err := env.shell.SwitchDatabase(env.ctx, missing); err == nil {
		t.Fatal("missing path must return an error")
	}
	s = env.shell.Snapshot()
	if s.DBPath != "" || s.DBTitle != "" || env.db.Path() != "" || env.reload().DBPath != "" {
		t.Errorf("failed switch: snapshot = %+v", s)
	}
	if len(s.RecentDBs) != 2 || s.RecentDBs[0] != first {
		t.Errorf("failed switch changed recent: %v", s.RecentDBs)
	}
}

func TestCreateDatabaseResult(t *testing.T) {
	env := newTestEnv(t, nil)
	path := dbtest.NewPath(t)
	info, vs, err := env.shell.CreateDatabase(env.ctx, path, dbtest.Params())
	if err != nil || len(vs) > 0 || info.Path != path || info.Title != "Test DB" {
		t.Errorf("info = %+v, violations = %+v, err = %v", info, vs, err)
	}
	bad := dbtest.Params()
	bad.Title = ""
	if _, vs, err = env.shell.CreateDatabase(env.ctx, dbtest.NewPath(t), bad); err != nil || len(vs) != 1 ||
		vs[0].Field != "title" {
		t.Errorf("violations = %+v, err = %v, want a title violation", vs, err)
	}
	if _, _, err = env.shell.CreateDatabase(env.ctx, "", dbtest.Params()); !errors.Is(err, database.ErrEmptyPath) {
		t.Errorf("err = %v, want ErrEmptyPath", err)
	}
	if env.shell.Snapshot().DBPath != path {
		t.Error("failed create changed the state")
	}
}

func TestWAL(t *testing.T) {
	env := newTestEnv(t, nil)
	if err := env.shell.SetWAL(env.ctx, true); err != nil {
		t.Fatalf("SetWAL without a database: %v", err)
	}
	if !env.shell.Snapshot().WAL || !env.reload().WAL {
		t.Error("the flag was not saved")
	}
	env.createDB("A")
	if env.journalMode() != "wal" {
		t.Errorf("a new database must use the saved flag, journal_mode = %q", env.journalMode())
	}
	if err := env.shell.SetWAL(env.ctx, false); err != nil {
		t.Fatal(err)
	}
	if env.journalMode() != "delete" || env.shell.Snapshot().WAL || env.reload().WAL {
		t.Errorf("switch off failed, journal_mode = %q", env.journalMode())
	}
	if err := env.shell.SetWAL(env.ctx, true); err != nil {
		t.Fatal(err)
	}
	if env.journalMode() != "wal" {
		t.Errorf("journal_mode = %q", env.journalMode())
	}
}

func TestOpenLastDatabase(t *testing.T) {
	src := newTestEnv(t, nil)
	path := src.createDB("Last")
	if err := src.shell.CloseDatabase(); err != nil {
		t.Fatal(err)
	}
	env := newTestEnv(t, func(s *appstate.State) { s.DBPath = path; s.WAL = true })
	env.shell.startupError = "stale"
	env.shell.OpenLastDatabase(env.ctx)
	if s := env.shell.Snapshot(); env.db.Path() != path || s.DBTitle != "Last" || s.StartupError != "" || !s.WAL {
		t.Errorf("snapshot = %+v", s)
	}
	if env.journalMode() != "wal" {
		t.Errorf("journal_mode = %q", env.journalMode())
	}
}

func TestOpenLastDatabaseEmpty(t *testing.T) {
	env := newTestEnv(t, nil)
	env.shell.OpenLastDatabase(env.ctx)
	if env.db.Path() != "" || env.shell.Snapshot().StartupError != "" {
		t.Error("database must not be opened")
	}
}

func TestOpenLastDatabaseFailureKeepsError(t *testing.T) {
	missing := database.Path(filepath.Join(t.TempDir(), "gone.ledgerit"))
	env := newTestEnv(t, func(s *appstate.State) { s.DBPath = missing })
	env.shell.OpenLastDatabase(env.ctx)
	s := env.shell.Snapshot()
	if s.DBPath != "" || env.reload().DBPath != "" {
		t.Error("path must be cleared")
	}
	if !strings.Contains(s.StartupError, "gone.ledgerit") {
		t.Errorf("StartupError = %q", s.StartupError)
	}
	// Успешное открытие сбрасывает ошибку запуска.
	env.createDB("Fresh")
	if env.shell.Snapshot().StartupError != "" {
		t.Error("StartupError must be cleared after a successful open")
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

func TestDialogBounds(t *testing.T) {
	env := newTestEnv(t, nil)
	if b := env.shell.DialogBounds("rates"); b.HasBounds {
		t.Errorf("unexpected bounds %+v", b)
	}
	in := appstate.DialogBounds{X: 5, Y: 6, Width: 300, Height: 200}
	if err := env.shell.SaveDialogBounds("rates", in); err != nil {
		t.Fatal(err)
	}
	want := in
	want.HasBounds = true
	if got := env.shell.DialogBounds("rates"); got != want {
		t.Errorf("got %+v want %+v", got, want)
	}
	if got := env.reload().Dialogs["rates"]; got != want {
		t.Errorf("persisted %+v want %+v", got, want)
	}
	if err := env.shell.SaveDialogBounds("", in); err == nil {
		t.Error("empty key must fail")
	}
	if err := env.shell.SaveDialogBounds("x", appstate.DialogBounds{Width: 0, Height: 10}); err == nil {
		t.Error("zero width must fail")
	}
}

func TestColumnWidths(t *testing.T) {
	env := newTestEnv(t, nil)
	if got := env.shell.ColumnWidths("t"); got == nil || len(got) != 0 {
		t.Errorf("want empty map, got %#v", got)
	}
	in := map[string]int{"a": 100, "b": 50}
	if err := env.shell.SaveColumnWidths("t", in); err != nil {
		t.Fatal(err)
	}
	in["a"] = 1 // изменение исходной карты не должно влиять на состояние
	got := env.shell.ColumnWidths("t")
	if got["a"] != 100 || got["b"] != 50 {
		t.Errorf("got %+v", got)
	}
	got["a"] = 7 // и копия тоже
	if env.shell.ColumnWidths("t")["a"] != 100 {
		t.Error("returned map must be a copy")
	}
	if p := env.reload().Columns["t"]; p["a"] != 100 || p["b"] != 50 {
		t.Errorf("persisted %+v", p)
	}
	if err := env.shell.SaveColumnWidths("", in); err == nil {
		t.Error("empty table key must fail")
	}
	if err := env.shell.SaveColumnWidths("t", map[string]int{"a": 0}); err == nil {
		t.Error("zero width must fail")
	}
	if env.shell.ColumnWidths("t")["a"] != 100 {
		t.Error("failed save must not change state")
	}
	if err := env.shell.SaveColumnWidths("t", map[string]int{}); err != nil {
		t.Fatal(err)
	}
	if _, ok := env.reload().Columns["t"]; ok || len(env.shell.ColumnWidths("t")) != 0 {
		t.Error("empty widths must remove the entry")
	}
}

func TestOpenAsTab(t *testing.T) {
	env := newTestEnv(t, nil)
	if got := env.shell.OpenAsTab(); got == nil || len(got) != 0 {
		t.Errorf("want empty map, got %#v", got)
	}
	if err := env.shell.SetOpenAsTab("currencies", true); err != nil {
		t.Fatal(err)
	}
	if err := env.shell.SetOpenAsTab("units", true); err != nil {
		t.Fatal(err)
	}
	got := env.shell.OpenAsTab()
	if !got["currencies"] || !got["units"] {
		t.Errorf("got %+v", got)
	}
	got["currencies"] = false // копия не влияет на состояние
	if !env.shell.OpenAsTab()["currencies"] {
		t.Error("returned map must be a copy")
	}
	if p := env.reload().OpenAsTab; len(p) != 2 || !p["units"] {
		t.Errorf("persisted %+v", p)
	}
	if err := env.shell.SetOpenAsTab("units", false); err != nil {
		t.Fatal(err)
	}
	if p := env.reload().OpenAsTab; len(p) != 1 || p["units"] {
		t.Errorf("false must remove the entry, persisted %+v", p)
	}
	if err := env.shell.SetOpenAsTab("", true); err == nil {
		t.Error("empty key must fail")
	}
}

func TestOpenTabs(t *testing.T) {
	env := newTestEnv(t, nil)
	if got := env.shell.OpenTabs(); len(got.IDs) != 0 || got.Active != "" {
		t.Errorf("want empty tabs, got %+v", got)
	}
	in := appstate.OpenTabs{DBPath: "/x.db", IDs: []string{"accounts", "batches", "batches"}, Active: "batches"}
	if err := env.shell.SaveOpenTabs(in); err != nil {
		t.Fatal(err)
	}
	in.IDs[0] = "changed" // изменение исходного среза не должно влиять на состояние
	got := env.shell.OpenTabs()
	if got.DBPath != "/x.db" || len(got.IDs) != 2 || got.IDs[0] != "accounts" || got.Active != "batches" {
		t.Errorf("got %+v", got)
	}
	got.IDs[0] = "changed" // и копия тоже
	if env.shell.OpenTabs().IDs[0] != "accounts" {
		t.Error("returned tabs must be a copy")
	}
	if p := env.reload().Tabs; len(p.IDs) != 2 || p.Active != "batches" {
		t.Errorf("persisted %+v", p)
	}
	if err := env.shell.SaveOpenTabs(appstate.OpenTabs{IDs: []string{"a", ""}}); err == nil {
		t.Error("empty tab id must fail")
	}
	if len(env.shell.OpenTabs().IDs) != 2 {
		t.Error("failed save must not change state")
	}
}

func TestSaveOpenTabsRollback(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// каталог состояния лежит внутри обычного файла, поэтому запись всегда завершается ошибкой
	store := appstate.NewStore(filepath.Join(blocker, "state.json"))
	st := appstate.Default()
	st.Tabs = appstate.OpenTabs{DBPath: "/x.db", IDs: []string{"accounts"}, Active: "accounts"}
	db := database.New()
	t.Cleanup(func() { _ = db.Close() })
	sh := New(store, db, st, "1", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := sh.SaveOpenTabs(appstate.OpenTabs{DBPath: "/y.db", IDs: []string{"batches"}}); err == nil {
		t.Fatal("write error expected")
	}
	if got := sh.OpenTabs(); got.DBPath != "/x.db" || len(got.IDs) != 1 || got.IDs[0] != "accounts" {
		t.Errorf("state must be rolled back, got %+v", got)
	}
}

// failingDB - БД, у которой Open и SetWAL всегда завершаются ошибкой.
type failingDB struct{ *database.Service }

func (*failingDB) Open(context.Context, database.Path, database.Options) error {
	return errors.New("boom")
}

func (*failingDB) SetWAL(context.Context, bool) error { return errors.New("wal boom") }

func TestFailingDatabase(t *testing.T) {
	env := newTestEnv(t, func(s *appstate.State) { s.DBPath = "/x/a.ledgerit" })
	env.shell.db = &failingDB{Service: database.New()}
	env.shell.OpenLastDatabase(env.ctx)
	if s := env.shell.Snapshot(); s.DBPath != "" || env.reload().DBPath != "" || !strings.Contains(s.StartupError, "boom") {
		t.Errorf("snapshot = %+v", s)
	}
	if err := env.shell.SetWAL(env.ctx, true); err == nil || env.shell.Snapshot().WAL || env.reload().WAL {
		t.Errorf("a failed SetWAL must not change the flag, err = %v", err)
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
			path := env.createDB("A")
			if s := env.shell.Snapshot(); s.Language != "ru_RU" || s.DBPath != path {
				t.Errorf("snapshot = %+v", s)
			}
			if err := env.shell.CloseDatabase(); err != nil || env.shell.Snapshot().DBPath != "" {
				t.Error("close")
			}
		})
	}
}

func TestUpdateSettingsRefreshesTitle(t *testing.T) {
	env := newTestEnv(t, nil)
	if _, err := env.shell.Settings(env.ctx); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("Settings without a database: err = %v", err)
	}
	env.createDB("First")
	st, err := env.shell.Settings(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	u := database.SettingsUpdate{Title: "", DefaultCurrency: st.DefaultCurrency, Language: st.Language,
		CodeSeparator: st.CodeSeparator, DateFormat: st.DateFormat, TimeFormat: st.TimeFormat,
		DecimalSeparator: st.DecimalSeparator}
	vs, err := env.shell.ValidateSettings(env.ctx, u)
	if err != nil || len(vs) != 1 {
		t.Fatalf("ValidateSettings: violations = %+v, err = %v", vs, err)
	}
	if vs, err = env.shell.UpdateSettings(env.ctx, u); err != nil || len(vs) != 1 || env.shell.Snapshot().DBTitle != "First" {
		t.Fatalf("invalid update: violations = %+v, err = %v, title = %q", vs, err, env.shell.Snapshot().DBTitle)
	}
	u.Title = "Second"
	if vs, err = env.shell.UpdateSettings(env.ctx, u); err != nil || len(vs) != 0 {
		t.Fatalf("UpdateSettings: violations = %+v, err = %v", vs, err)
	}
	if got := env.shell.Snapshot().DBTitle; got != "Second" {
		t.Errorf("title = %q", got)
	}
}

func TestExchangeRatesThroughShell(t *testing.T) {
	env := newTestEnv(t, nil)
	in := ledger.ExchangeRateInput{DateTime: 20260315123045, From: "USD", To: "EUR", FromAmount: 80, ToAmount: 100}
	if _, _, err := env.shell.CreateExchangeRate(env.ctx, in); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("create without database: err = %v", err)
	}
	if _, err := env.shell.ListCurrencies(env.ctx); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("currencies without database: err = %v", err)
	}
	env.createDB("Rates")
	// Тестовые данные уже содержат курсы EUR/USD, выведенные при проведении операций.
	seeded, err := env.shell.ListExchangeRates(env.ctx, ledger.RateFilter{Currency: "EUR"})
	if err != nil || len(seeded) == 0 {
		t.Fatalf("seeded rates = %+v, err = %v", seeded, err)
	}
	rate, vs, err := env.shell.CreateExchangeRate(env.ctx, in)
	if err != nil || len(vs) > 0 || rate.From.ID != "EUR" || rate.FromAmount != 5 || rate.ToAmount != 4 {
		t.Fatalf("create: rate = %+v, violations = %+v, err = %v", rate, vs, err)
	}
	in.FromAmount = 160
	if rate, vs, err = env.shell.UpdateExchangeRate(env.ctx, rate.ID, in); err != nil || len(vs) > 0 || rate.FromAmount != 5 ||
		rate.ToAmount != 8 {
		t.Fatalf("update: rate = %+v, violations = %+v, err = %v", rate, vs, err)
	}
	if list, err := env.shell.ListExchangeRates(env.ctx, ledger.RateFilter{Currency: "EUR"}); err != nil || len(list) != len(seeded)+1 {
		t.Errorf("list = %+v, err = %v", list, err)
	}
	if vs, err := env.shell.DeleteExchangeRate(env.ctx, rate.ID); err != nil || len(vs) > 0 {
		t.Errorf("delete: vs = %v, err = %v", vs, err)
	}
	if _, err := env.shell.DeleteExchangeRate(env.ctx, rate.ID); !errors.Is(err, database.ErrRateNotFound) {
		t.Errorf("delete again: err = %v", err)
	}
	if list, err := env.shell.ListCurrencies(env.ctx); err != nil || len(list) == 0 {
		t.Errorf("currencies: %d, err = %v", len(list), err)
	}
}

func TestCurrenciesThroughShell(t *testing.T) {
	env := newTestEnv(t, nil)
	coin := ledger.Currency{ID: "XYZ", Symbol: "X", Name: "My coin", Denom: 100}
	if _, err := env.shell.ListCurrencyRows(env.ctx); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("list without database: err = %v", err)
	}
	if _, _, err := env.shell.CreateCurrency(env.ctx, coin); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("create without database: err = %v", err)
	}
	if _, err := env.shell.DeleteCurrency(env.ctx, "XYZ"); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("delete without database: err = %v", err)
	}
	env.createDB("Currencies")
	if got, vs, err := env.shell.CreateCurrency(env.ctx, coin); err != nil || len(vs) > 0 || got != coin {
		t.Fatalf("create: currency = %+v, violations = %+v, err = %v", got, vs, err)
	}
	coin.Name = "Renamed coin"
	if got, vs, err := env.shell.UpdateCurrency(env.ctx, "XYZ", coin); err != nil || len(vs) > 0 || got != coin {
		t.Fatalf("update: currency = %+v, violations = %+v, err = %v", got, vs, err)
	}
	if vs, err := env.shell.DeleteCurrency(env.ctx, "USD"); err != nil || len(vs) != 1 || vs[0].Key != "error.currency_used" {
		t.Errorf("delete used: violations = %+v, err = %v", vs, err)
	}
	if vs, err := env.shell.DeleteCurrency(env.ctx, "XYZ"); err != nil || len(vs) > 0 {
		t.Errorf("delete: violations = %+v, err = %v", vs, err)
	}
	rows, err := env.shell.ListCurrencyRows(env.ctx)
	if err != nil || len(rows) == 0 {
		t.Errorf("rows: %d, err = %v", len(rows), err)
	}
	if list, err := env.shell.ListStandardCurrencies(env.ctx); err != nil || len(list) < 100 {
		t.Errorf("standard currencies: %d, err = %v", len(list), err)
	}
}

func TestListAccountsThroughShell(t *testing.T) {
	env := newTestEnv(t, nil)
	if _, err := env.shell.ListAccounts(env.ctx); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("accounts without database: err = %v", err)
	}
	env.createDB("Accounts")
	list, err := env.shell.ListAccounts(env.ctx)
	if err != nil || len(list) == 0 {
		t.Fatalf("accounts = %d, err = %v", len(list), err)
	}
	if list[0].ParentID != 0 || list[0].Currency.ID == "" {
		t.Errorf("first account = %+v", list[0])
	}
}

func TestAccountEditThroughShell(t *testing.T) {
	env := newTestEnv(t, nil)
	in := ledger.AccountInput{Code: "9", Name: "Savings", Currency: "USD", Kind: ledger.KindAssets}
	if _, _, err := env.shell.CreateAccount(env.ctx, in); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("create without database: err = %v", err)
	}
	if _, _, err := env.shell.UpdateAccount(env.ctx, 1, in); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("update without database: err = %v", err)
	}
	if _, err := env.shell.DeleteAccount(env.ctx, 1, 0); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("delete without database: err = %v", err)
	}
	if _, err := env.shell.GetAccountUsage(env.ctx, 1); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("usage without database: err = %v", err)
	}
	env.createDB("Accounts")
	acc, vs, err := env.shell.CreateAccount(env.ctx, in)
	if err != nil || len(vs) > 0 || acc.FullCode != "9" {
		t.Fatalf("create: %+v, violations = %+v, err = %v", acc, vs, err)
	}
	in.Name = "Renamed"
	if acc, vs, err = env.shell.UpdateAccount(env.ctx, acc.ID, in); err != nil || len(vs) > 0 || acc.Name != "Renamed" {
		t.Fatalf("update: %+v, violations = %+v, err = %v", acc, vs, err)
	}
	if u, uerr := env.shell.GetAccountUsage(env.ctx, acc.ID); uerr != nil || u.NeedsTarget || len(u.Items) != 0 {
		t.Fatalf("usage: %+v, err = %v", u, uerr)
	}
	if vs, err = env.shell.DeleteAccount(env.ctx, acc.ID, 0); err != nil || len(vs) > 0 {
		t.Fatalf("delete: violations = %+v, err = %v", vs, err)
	}
}

func TestBatchesThroughShell(t *testing.T) {
	env := newTestEnv(t, nil)
	if _, err := env.shell.ListOperations(env.ctx); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("operations without database: err = %v", err)
	}
	if _, err := env.shell.ListBatches(env.ctx, ledger.BatchFilter{}); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("batches without database: err = %v", err)
	}
	env.createDB("Batches")
	ops, err := env.shell.ListOperations(env.ctx)
	if err != nil || len(ops) != 20 || ops[0].ID != ledger.General || ops[0].IsAuto || ops[1].ID != ledger.CurrencyExchange || !ops[1].IsAuto {
		t.Fatalf("operations = %+v, err = %v", ops, err)
	}
	seeded, err := env.shell.ListBatches(env.ctx, ledger.BatchFilter{})
	if err != nil || len(seeded) == 0 {
		t.Fatalf("test data batches = %d, err = %v", len(seeded), err)
	}
	b, vs, err := env.shell.SaveBatch(env.ctx, ledger.BatchInput{Notes: "n"})
	if err != nil || len(vs) != 0 || b.ID == 0 {
		t.Fatalf("save: batch = %+v, violations = %v, err = %v", b, vs, err)
	}
	list, err := env.shell.ListBatches(env.ctx, ledger.BatchFilter{})
	if err != nil || len(list) != len(seeded)+1 || list[0].ID != b.ID {
		t.Fatalf("list = %+v, err = %v", list, err)
	}
	if _, vs, err = env.shell.PostBatch(env.ctx, b.ID); err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyBatchLinesRequired {
		t.Errorf("post: violations = %v, err = %v", vs, err)
	}
	if _, vs, err = env.shell.UnpostBatch(env.ctx, b.ID); err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyBatchNotPosted {
		t.Errorf("unpost: violations = %v, err = %v", vs, err)
	}
	if _, _, err = env.shell.PostBatch(env.ctx, b.ID+100); !errors.Is(err, database.ErrBatchNotFound) {
		t.Errorf("post unknown: err = %v", err)
	}
	if vs, err = env.shell.DeleteBatch(env.ctx, b.ID); err != nil || len(vs) > 0 {
		t.Errorf("delete: %v", err)
	}
}

func TestItemCatalogsThroughShell(t *testing.T) {
	env := newTestEnv(t, nil)
	if _, err := env.shell.ListLocations(env.ctx); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("list locations without database: err = %v", err)
	}
	if _, err := env.shell.ListUnits(env.ctx); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("list units without database: err = %v", err)
	}
	if _, err := env.shell.ListItemGroups(env.ctx); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("list item groups without database: err = %v", err)
	}
	if _, err := env.shell.ListItems(env.ctx, ledger.ItemFilter{}); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("list items without database: err = %v", err)
	}
	if _, err := env.shell.ListItemStocks(env.ctx, ledger.ItemStockFilter{}); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("list item stocks without database: err = %v", err)
	}
	if _, _, err := env.shell.GetAccountActivity(env.ctx, ledger.AccountActivityFilter{Account: 1}); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("account activity without database: err = %v", err)
	}
	env.createDB("Items")
	if _, vs, err := env.shell.GetAccountActivity(env.ctx, ledger.AccountActivityFilter{}); err != nil || len(vs) != 1 ||
		vs[0].Key != ledger.KeyAccountActivityAccountRequired {
		t.Fatalf("account activity without account: %+v, %v", vs, err)
	}
	if _, vs, err := env.shell.GetTrialBalance(env.ctx, ledger.TrialBalanceFilter{Account: 999999}); err != nil ||
		len(vs) != 1 || vs[0].Key != ledger.KeyTrialBalanceAccountNotFound {
		t.Fatalf("trial balance with unknown account: %+v, %v", vs, err)
	}
	loc, vs, err := env.shell.CreateLocation(env.ctx, ledger.LocationInput{Code: "WH", Name: "Warehouse"})
	if err != nil || len(vs) > 0 || loc.Code != "WH" {
		t.Fatalf("create location: %+v, %v, %v", loc, vs, err)
	}
	units, err := env.shell.ListUnits(env.ctx)
	if err != nil || len(units) != 4 {
		t.Fatalf("units = %+v, err = %v", units, err)
	}
	g, vs, err := env.shell.CreateItemGroup(env.ctx, ledger.ItemGroupInput{Code: "G", Name: "Goods"})
	if err != nil || len(vs) > 0 {
		t.Fatalf("create item group: %v, %v", vs, err)
	}
	it, vs, err := env.shell.CreateItem(env.ctx, ledger.ItemInput{Group: g.ID, Name: "Pen", Type: ledger.ItemTypeItem, Unit: units[0].ID})
	if err != nil || len(vs) > 0 {
		t.Fatalf("create item: %v, %v", vs, err)
	}
	if items, err := env.shell.ListItems(env.ctx, ledger.ItemFilter{Group: g.ID}); err != nil || len(items) != 1 || items[0].ID != it.ID {
		t.Fatalf("items = %+v, err = %v", items, err)
	}
	if types, err := env.shell.ListItemTypes(env.ctx); err != nil || len(types) != 2 {
		t.Fatalf("item types = %+v, err = %v", types, err)
	}
	// У новой номенклатуры остатков нет (остатки тестовых данных зависят от их состава).
	if stocks, err := env.shell.ListItemStocks(env.ctx, ledger.ItemStockFilter{Item: it.ID}); err != nil || len(stocks) != 0 {
		t.Fatalf("stocks = %+v, err = %v", stocks, err)
	}
	if vs, err = env.shell.DeleteItem(env.ctx, it.ID); err != nil || len(vs) > 0 {
		t.Fatalf("delete item: %v, %v", vs, err)
	}
	if vs, err = env.shell.DeleteItemGroup(env.ctx, g.ID); err != nil || len(vs) > 0 {
		t.Fatalf("delete item group: %v, %v", vs, err)
	}
	if vs, err = env.shell.DeleteLocation(env.ctx, loc.ID); err != nil || len(vs) > 0 {
		t.Fatalf("delete location: %v, %v", vs, err)
	}
}

func TestExchangesThroughShell(t *testing.T) {
	env := newTestEnv(t, nil)
	if _, err := env.shell.ListExchanges(env.ctx, ledger.ExchangeFilter{}); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("exchanges without database: err = %v", err)
	}
	if _, _, err := env.shell.PostExchange(env.ctx, 1); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("post without database: err = %v", err)
	}
	env.createDB("Exchanges")
	list, err := env.shell.ListExchanges(env.ctx, ledger.ExchangeFilter{})
	if err != nil || len(list) != 4 { // примеры обменов из тестовых данных
		t.Fatalf("exchanges = %+v, err = %v", list, err)
	}
	// Нарушения возвращаются, а не ошибкой; неизвестный id - ошибка.
	if _, vs, cerr := env.shell.CreateExchange(env.ctx, ledger.ExchangeInput{}); cerr != nil || len(vs) == 0 {
		t.Errorf("create: violations = %+v, err = %v", vs, cerr)
	}
	if _, _, err = env.shell.UpdateExchange(env.ctx, 100, ledger.ExchangeInput{}); !errors.Is(err, database.ErrExchangeNotFound) {
		t.Errorf("update unknown: err = %v", err)
	}
	if _, err = env.shell.DeleteExchange(env.ctx, 100); !errors.Is(err, database.ErrExchangeNotFound) {
		t.Errorf("delete unknown: err = %v", err)
	}
	if _, _, err = env.shell.PostExchange(env.ctx, 100); !errors.Is(err, database.ErrExchangeNotFound) {
		t.Errorf("post unknown: err = %v", err)
	}
	if _, _, err = env.shell.UnpostExchange(env.ctx, 100); !errors.Is(err, database.ErrExchangeNotFound) {
		t.Errorf("unpost unknown: err = %v", err)
	}
}

func TestAccountMovementsThroughShell(t *testing.T) {
	env := newTestEnv(t, nil)
	if _, err := env.shell.ListAccountMovements(env.ctx, ledger.AccountMovementFilter{}); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("account movements without database: err = %v", err)
	}
	env.createDB("Movements")
	list, err := env.shell.ListAccountMovements(env.ctx, ledger.AccountMovementFilter{})
	if err != nil || len(list) != 4 { // движения по счету из тестовых данных: погашение карты и 3 по карте
		t.Fatalf("account movements = %d, err = %v", len(list), err)
	}
	if got, gerr := env.shell.GetAccountMovement(env.ctx, list[0].ID); gerr != nil || got.ID != list[0].ID {
		t.Errorf("get = %+v, err = %v", got, gerr)
	}
	// Нарушения возвращаются, а не ошибкой; неизвестный id - ошибка.
	if _, vs, cerr := env.shell.CreateAccountMovement(env.ctx, ledger.AccountMovementInput{}); cerr != nil || len(vs) == 0 {
		t.Errorf("create: violations = %+v, err = %v", vs, cerr)
	}
	if _, _, err = env.shell.UpdateAccountMovement(env.ctx, 100, ledger.AccountMovementInput{}); !errors.Is(err, database.ErrAccountMovementNotFound) {
		t.Errorf("update unknown: err = %v", err)
	}
	if _, err = env.shell.DeleteAccountMovement(env.ctx, 100); !errors.Is(err, database.ErrAccountMovementNotFound) {
		t.Errorf("delete unknown: err = %v", err)
	}
	if _, _, err = env.shell.PostAccountMovement(env.ctx, 100); !errors.Is(err, database.ErrAccountMovementNotFound) {
		t.Errorf("post unknown: err = %v", err)
	}
	if _, _, err = env.shell.UnpostAccountMovement(env.ctx, 100); !errors.Is(err, database.ErrAccountMovementNotFound) {
		t.Errorf("unpost unknown: err = %v", err)
	}
}

// Закрытие периода через оболочку: без БД - ErrNoDatabase; в тестовых данных одно закрытие, его можно отменить и
// выполнить снова.
func TestPeriodClosesThroughShell(t *testing.T) {
	env := newTestEnv(t, nil)
	if _, err := env.shell.ListPeriodCloses(env.ctx); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("period closes without database: err = %v", err)
	}
	env.createDB("Closes")
	list, err := env.shell.ListPeriodCloses(env.ctx)
	if err != nil || len(list.Closes) != 1 || list.ClosedThrough != list.Closes[0].CloseDate {
		t.Fatalf("period closes = %+v, err = %v", list, err)
	}
	in := ledger.PeriodCloseInput{CloseDate: list.ClosedThrough}
	if p, perr := env.shell.PreviewPeriodClose(env.ctx, in); perr != nil || len(p.Violations) != 1 ||
		p.Violations[0].Key != ledger.KeyPeriodCloseDateNotAfterLast {
		t.Errorf("preview = %+v, err = %v", p.Violations, perr)
	}
	if vs, rerr := env.shell.ReopenLastPeriod(env.ctx); rerr != nil || len(vs) > 0 {
		t.Fatalf("reopen: %+v, %v", vs, rerr)
	}
	if c, vs, cerr := env.shell.ClosePeriod(env.ctx, in); cerr != nil || len(vs) > 0 || c.CloseDate != in.CloseDate {
		t.Errorf("close again = %+v, %+v, %v", c, vs, cerr)
	}
}

// Пересчет остатков через оболочку: без БД - ErrNoDatabase; в тестовых данных остатки согласованы, расхождений нет.
func TestRecountThroughShell(t *testing.T) {
	env := newTestEnv(t, nil)
	if _, err := env.shell.RecountAccountBalances(env.ctx, ledger.RecountCheck); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("balances without database: err = %v", err)
	}
	if _, err := env.shell.RecountItemStocks(env.ctx, ledger.RecountFix); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("stocks without database: err = %v", err)
	}
	env.createDB("Recount")
	if r, err := env.shell.RecountAccountBalances(env.ctx, ledger.RecountCheck); err != nil || r.Checked == 0 || len(r.Diffs) != 0 {
		t.Errorf("balances = %+v, err = %v", r, err)
	}
	if r, err := env.shell.RecountItemStocks(env.ctx, ledger.RecountFix); err != nil || len(r.Diffs) != 0 {
		t.Errorf("stocks = %+v, err = %v", r, err)
	}
}

// ResolveRate передает запрос в БД: без БД - ошибка, одинаковые валюты - курс 1:1.
func TestResolveRateThroughShell(t *testing.T) {
	env := newTestEnv(t, nil)
	if _, _, _, err := env.shell.ResolveRate(env.ctx, "USD", "USD", 0); !errors.Is(err, database.ErrNoDatabase) {
		t.Fatalf("without database: err = %v", err)
	}
	env.createDB("Rates")
	cur := dbtest.Params().Currency.ID
	if from, to, found, err := env.shell.ResolveRate(env.ctx, cur, cur, 20260101000000); err != nil || !found || from != 1 || to != 1 {
		t.Errorf("rate = %d/%d, found = %v, err = %v", from, to, found, err)
	}
}
