package database

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// testEnv - окружение тестов: сервис БД и временный каталог.
type testEnv struct {
	t   *testing.T
	ctx context.Context
	dir string
	svc *Service
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	svc := New()
	t.Cleanup(func() { _ = svc.Close() })
	pinLocation(t, time.UTC)
	return &testEnv{t: t, ctx: context.Background(), dir: t.TempDir(), svc: svc}
}

// pinLocation задает часовой пояс пользователя на время теста (по умолчанию тесты БД идут в UTC).
func pinLocation(t *testing.T, loc *time.Location) {
	t.Helper()
	prev := userLocation
	userLocation = loc
	t.Cleanup(func() { userLocation = prev })
}

// path возвращает путь к файлу в каталоге теста.
func (e *testEnv) path(name string) Path {
	return Path(filepath.Join(e.dir, name))
}

// params возвращает корректные параметры создания БД.
func (e *testEnv) params() CreateParams {
	return CreateParams{
		Title:            "Home",
		Language:         "en_US",
		Currency:         ledger.Currency{ID: "USD", Symbol: "$", Name: "US Dollar", Denom: 100},
		CodeSeparator:    ":",
		DateFormat:       "YYYY.MM.DD",
		TimeFormat:       "hh:mm:ss",
		DecimalSeparator: ",",
	}
}

// testExtraCurrencies - валюты ISO, которые тесты используют помимо валют новой БД.
var testExtraCurrencies = []ledger.CurrencyID{"CHF", "JPY", "EUR", "GBP"}

// create создает БД в каталоге теста, добавляет в справочник testExtraCurrencies (без торговых счетов:
// деревья счетов тестов остаются прежними, недостающий торговый счет создает проведение) и оставляет БД
// открытой в сервисе.
//
// Закрытие периода из тестовых данных отменяется: тесты проводят свои операции на фиксированные даты, которые оно
// закрыло бы. БД с закрытием создает createClosed.
func (e *testEnv) create(name string, p CreateParams, opts Options) Path {
	e.t.Helper()
	path := e.createClosed(name, p, opts)
	if p.TestData {
		if vs, err := e.svc.ReopenLastPeriod(e.ctx); err != nil || len(vs) > 0 {
			e.t.Fatalf("reopen the test data period: err = %v, violations = %+v", err, vs)
		}
	}
	return path
}

// createClosed - как create, но закрытие периода из тестовых данных остается.
func (e *testEnv) createClosed(name string, p CreateParams, opts Options) Path {
	e.t.Helper()
	path := e.createPlain(name, p, opts)
	e.addCurrencies(testExtraCurrencies...)
	return path
}

// createPlain создает БД в каталоге теста как есть и оставляет ее открытой в сервисе.
func (e *testEnv) createPlain(name string, p CreateParams, opts Options) Path {
	e.t.Helper()
	path := e.path(name)
	if vs, err := e.svc.Create(e.ctx, path, p, opts); err != nil || len(vs) > 0 {
		e.t.Fatalf("create database: err = %v, violations = %+v", err, vs)
	}
	return path
}

// addCurrencies добавляет в справочник отсутствующие валюты ISO напрямую (без торговых счетов).
func (e *testEnv) addCurrencies(ids ...ledger.CurrencyID) {
	e.t.Helper()
	for _, c := range ledger.ISOCurrencies("en_US") {
		for _, id := range ids {
			if c.ID != id {
				continue
			}
			if err := e.exec(`INSERT OR IGNORE INTO currency (id, symbol, name, denom) VALUES (?, ?, ?, ?)`,
				string(c.ID), symbolArg(c.Symbol), c.Name, int64(c.Denom)); err != nil {
				e.t.Fatalf("add currency %s: %v", id, err)
			}
		}
	}
}

// exec выполняет запрос к открытой БД.
func (e *testEnv) exec(q string, args ...any) error {
	e.t.Helper()
	_, err := e.svc.DB().ExecContext(e.ctx, q, args...)
	return err
}

// queryInt возвращает целое из первого столбца первой строки.
func (e *testEnv) queryInt(q string, args ...any) int64 {
	e.t.Helper()
	return queryInt(e.t, e.svc.DB(), q, args...)
}

// queryStr возвращает строку из первого столбца первой строки.
func (e *testEnv) queryStr(q string, args ...any) string {
	e.t.Helper()
	var s sql.NullString
	if err := e.svc.DB().QueryRowContext(e.ctx, q, args...).Scan(&s); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
	return s.String
}

func queryInt(t *testing.T, db *sql.DB, q string, args ...any) int64 {
	t.Helper()
	var v int64
	if err := db.QueryRowContext(context.Background(), q, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return v
}

// files возвращает имена файлов каталога теста.
func (e *testEnv) files() []string {
	e.t.Helper()
	entries, err := os.ReadDir(e.dir)
	if err != nil {
		e.t.Fatal(err)
	}
	names := make([]string, len(entries))
	for i, en := range entries {
		names[i] = en.Name()
	}
	return names
}

// fixNow фиксирует текущее время для created_at.
func fixNow(t *testing.T, tm time.Time) {
	t.Helper()
	prev := now
	now = func() time.Time { return tm }
	t.Cleanup(func() { now = prev })
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestWithExtension(t *testing.T) {
	for in, want := range map[string]Path{
		"a": "a.ledgerit", "a.ledgerit": "a.ledgerit", "a.LEDGERIT": "a.LEDGERIT", "": "", "a.db": "a.db.ledgerit",
		"a.ledger": "a.ledger.ledgerit",
	} {
		if got := WithExtension(Path(in)); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestServiceLifecycle(t *testing.T) {
	env := newTestEnv(t)
	if env.svc.Path() != "" || env.svc.DB() != nil {
		t.Fatal("a new service must have no open database")
	}
	if err := env.svc.Close(); err != nil {
		t.Fatalf("Close with no database: %v", err)
	}
	if _, err := env.svc.Settings(env.ctx); err == nil {
		t.Error("Settings without a database must fail")
	}
	fixNow(t, time.Date(2026, 11, 15, 10, 20, 30, 0, time.UTC))
	path := env.create("a.ledgerit", env.params(), Options{})
	if env.svc.Path() != path {
		t.Errorf("path = %q", env.svc.Path())
	}
	st, err := env.svc.Settings(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := Settings{
		CreatedAt: time.Date(2026, 11, 15, 10, 20, 30, 0, time.UTC), Title: "Home", DefaultCurrency: "USD",
		Language: "en_US", CodeSeparator: ":", DateFormat: "YYYY.MM.DD", TimeFormat: "hh:mm:ss", DecimalSeparator: ",",
	}
	if st != want {
		t.Errorf("settings = %+v, want %+v", st, want)
	}
	if err = env.svc.Close(); err != nil || env.svc.Path() != "" || env.svc.DB() != nil {
		t.Fatalf("Close: err = %v, path = %q", err, env.svc.Path())
	}
	// Повторное открытие после закрытия.
	if err = env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryStr("SELECT title FROM settings"); got != "Home" {
		t.Errorf("title after reopen = %q", got)
	}
}

func TestOpenSwitchesDatabases(t *testing.T) {
	env := newTestEnv(t)
	first := env.create("a.ledgerit", env.params(), Options{})
	p := env.params()
	p.Title = "Second"
	second := env.create("b.ledgerit", p, Options{})
	if env.svc.Path() != second {
		t.Fatalf("path = %q", env.svc.Path())
	}
	// Неудачное открытие оставляет прежнюю БД открытой.
	if err := env.svc.Open(env.ctx, env.path("missing.ledgerit"), Options{}); err == nil {
		t.Fatal("expected an error")
	}
	if env.svc.Path() != second || env.queryStr("SELECT title FROM settings") != "Second" {
		t.Error("the previous database must stay open")
	}
	if err := env.svc.Open(env.ctx, first, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryStr("SELECT title FROM settings"); got != "Home" {
		t.Errorf("title = %q", got)
	}
}

func TestDateTime(t *testing.T) {
	tm := time.Date(2026, 10, 31, 14, 25, 30, 999, time.FixedZone("x", 3*3600))
	v := FormatDateTime(tm)
	if v != 20261031112530 {
		t.Errorf("FormatDateTime = %d", v)
	}
	back, err := ParseDateTime(v)
	if err != nil || !back.Equal(tm.Truncate(time.Second)) {
		t.Errorf("ParseDateTime = %v, %v", back, err)
	}
	for _, bad := range []int64{0, 123, 20261331000000} {
		if _, err = ParseDateTime(bad); err == nil {
			t.Errorf("ParseDateTime(%d) must fail", bad)
		}
	}
}
