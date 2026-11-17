package database

import (
	"bytes"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"strconv"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// buildOldDB создает БД приложения, в которой применены только миграции до версии upTo.
func buildOldDB(t *testing.T, env *testEnv, name string, upTo int64) Path {
	t.Helper()
	path := env.path(name)
	db, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	p, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}
	mustExecDB(t, env, db, "PRAGMA application_id = "+itoa(ApplicationID))
	if _, err = p.UpTo(env.ctx, upTo); err != nil {
		t.Fatal(err)
	}
	mustExecDB(t, env, db, "PRAGMA user_version = "+itoa(upTo))
	return path
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }

func mustExecDB(t *testing.T, env *testEnv, db *sql.DB, q string) {
	t.Helper()
	if _, err := db.ExecContext(env.ctx, q); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func TestOpenErrors(t *testing.T) {
	tests := []struct {
		name  string
		setup func(env *testEnv) Path
		check func(t *testing.T, err error)
	}{
		{"empty path", func(*testEnv) Path { return "" }, func(t *testing.T, err error) {
			if !errors.Is(err, ErrEmptyPath) {
				t.Errorf("err = %v", err)
			}
		}},
		{"missing file", func(env *testEnv) Path { return env.path("missing.ledgerit") }, func(t *testing.T, err error) {
			if !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("err = %v", err)
			}
		}},
		{"directory", func(env *testEnv) Path { return Path(env.dir) }, func(t *testing.T, err error) {
			if err == nil {
				t.Error("expected an error")
			}
		}},
		{"not SQLite", func(env *testEnv) Path {
			p := env.path("text.ledgerit")
			if err := os.WriteFile(string(p), []byte("this is definitely not a database file"), 0o600); err != nil {
				t.Fatal(err)
			}
			return p
		}, func(t *testing.T, err error) {
			if !errors.Is(err, ErrNotSQLite) {
				t.Errorf("err = %v", err)
			}
		}},
		{"foreign SQLite without application_id", func(env *testEnv) Path {
			return foreignDB(t, env, 0)
		}, func(t *testing.T, err error) {
			if !errors.Is(err, ErrForeignDatabase) {
				t.Errorf("err = %v", err)
			}
		}},
		{"foreign SQLite with another application_id", func(env *testEnv) Path {
			return foreignDB(t, env, 42)
		}, func(t *testing.T, err error) {
			if !errors.Is(err, ErrForeignDatabase) {
				t.Errorf("err = %v", err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newTestEnv(t)
			path := tt.setup(env)
			var before []byte
			if st, err := os.Stat(string(path)); err == nil && !st.IsDir() {
				before = readFile(t, string(path))
			}
			err := env.svc.Open(env.ctx, path, Options{})
			if err == nil {
				t.Fatal("expected an error")
			}
			tt.check(t, err)
			if env.svc.Path() != "" {
				t.Error("no database must be open after a failure")
			}
			if before != nil && !bytes.Equal(before, readFile(t, string(path))) {
				t.Error("the file must stay untouched")
			}
		})
	}
}

// foreignDB создает непустую БД SQLite, созданную не приложением.
func foreignDB(t *testing.T, env *testEnv, appID int) Path {
	t.Helper()
	path := env.path("foreign.ledgerit")
	db, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	mustExecDB(t, env, db, "CREATE TABLE t (x INTEGER)")
	mustExecDB(t, env, db, "PRAGMA application_id = "+itoa(int64(appID)))
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOpenNewerVersion(t *testing.T) {
	env := newTestEnv(t)
	path := env.create("a.ledgerit", env.params(), Options{})
	if err := env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	newer := latestVersionOfApp(t, db) + 3
	mustExecDB(t, env, db, "PRAGMA user_version = "+itoa(newer))
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	before := readFile(t, string(path))
	filesBefore := env.files()

	err = env.svc.Open(env.ctx, path, Options{WAL: true})
	var verr *NewerVersionError
	if !errors.As(err, &verr) {
		t.Fatalf("err = %v, want *NewerVersionError", err)
	}
	if verr.DBVersion != newer || verr.AppVersion != newer-3 {
		t.Errorf("versions = %+v", verr)
	}
	if want := "database schema version 17 is newer than supported version 14: update the application"; verr.Error() != want {
		t.Errorf("message = %q", verr.Error())
	}
	if !bytes.Equal(before, readFile(t, string(path))) {
		t.Error("the file must stay untouched")
	}
	if got := env.files(); len(got) != len(filesBefore) {
		t.Errorf("files = %v, want %v", got, filesBefore)
	}
}

func latestVersionOfApp(t *testing.T, db *sql.DB) int64 {
	t.Helper()
	p, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}
	return latestVersion(p)
}

func TestOpenUpgradesOlderVersion(t *testing.T) {
	env := newTestEnv(t)
	path := buildOldDB(t, env, "old.ledgerit", 2)
	if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"currency", "settings", "account_kind", "ledger_accounts"} {
		if env.queryInt("SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table) != 1 {
			t.Errorf("table %s is missing after the upgrade", table)
		}
	}
	if got := env.queryInt("PRAGMA user_version"); got != 14 {
		t.Errorf("user_version = %d", got)
	}
}

func TestOpenEmptyFileBecomesDatabase(t *testing.T) {
	env := newTestEnv(t)
	path := env.path("empty.ledgerit")
	if err := os.WriteFile(string(path), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if env.queryInt("PRAGMA application_id") != ApplicationID || env.queryInt("PRAGMA user_version") != 14 {
		t.Error("the empty file was not initialised")
	}
}

func TestMigrationsUpAndDown(t *testing.T) {
	env := newTestEnv(t)
	db, err := openSQL(env.ctx, string(env.path("m.ledgerit")))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	p, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}
	if err = migrate(env.ctx, db, p); err != nil {
		t.Fatal(err)
	}
	if got := queryInt(t, db, "PRAGMA user_version"); got != 14 {
		t.Errorf("user_version = %d", got)
	}
	if got := queryInt(t, db, "PRAGMA application_id"); got != ApplicationID {
		t.Errorf("application_id = %d", got)
	}
	strict := queryInt(t, db, "SELECT count(*) FROM pragma_table_list WHERE schema = 'main' AND strict = 1 "+
		"AND name IN ('currency', 'settings', 'account_kind', 'ledger_accounts', 'exchange_rates', "+
		"'ledger_operation', 'ledger_batch', 'ledger_trans', 'counterparty')")
	if strict != 9 {
		t.Errorf("strict tables = %d, want 9", strict)
	}
	if _, err = p.DownTo(env.ctx, 0); err != nil {
		t.Fatal(err)
	}
	left := queryInt(t, db, "SELECT count(*) FROM sqlite_master WHERE name NOT LIKE 'sqlite_%' AND name NOT LIKE 'goose_%'")
	if left != 0 {
		t.Errorf("%d schema objects left after Down", left)
	}
}

// TestMigrationKindInvertSign: миграция 10 на БД версии 9 с данными задает признак инверсии знака видов.
func TestMigrationKindInvertSign(t *testing.T) {
	env := newTestEnv(t)
	path := buildOldDB(t, env, "v9.ledgerit", 9)
	db, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	for i, k := range ledger.Kinds() {
		mustExecDB(t, env, db, "INSERT INTO ledger_kind (id, name, sort_order) VALUES ('"+string(k)+"', '"+string(k)+"', "+itoa(int64(i+1))+")")
	}
	mustExecDB(t, env, db, "INSERT INTO ledger_kind (id, name, sort_order) VALUES ('custom', 'Custom', 1000)")
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	if err = env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryInt("PRAGMA user_version"); got != 14 {
		t.Errorf("user_version = %d, want 14", got)
	}
	want := "assets=0,liabilities=1,equity=1,income=1,expenses=0,trading=0,custom=0"
	got := env.queryStr(`SELECT group_concat(id || '=' || invert_sign) FROM
		(SELECT id, invert_sign FROM account_kind ORDER BY sort_order)`)
	if got != want {
		t.Errorf("invert_sign = %q, want %q", got, want)
	}
	if err = env.exec(`UPDATE account_kind SET invert_sign = 2 WHERE id = 'assets'`); err == nil {
		t.Error("invert_sign = 2 must violate the CHECK constraint")
	}
}

// TestOpenFillsTradingKind: вид trading (название зависит от языка) дописывается при открытии существующей БД,
// повторное открытие ничего не меняет (в том числе уже измененное название).
func TestOpenFillsTradingKind(t *testing.T) {
	env := newTestEnv(t)
	p := env.params()
	p.Language = "ru_RU"
	path := env.create("a.ledgerit", p, Options{})
	if err := env.exec(`DELETE FROM account_kind WHERE id = 'trading'`); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	row := `SELECT name || '|' || sort_order || '|' || invert_sign FROM account_kind WHERE id = 'trading'`
	if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if got, want := env.queryStr(row), i18n.T("ru_RU", "account_kind.trading")+"|600|0"; got != want {
		t.Errorf("trading kind = %q, want %q", got, want)
	}
	if got := env.queryInt(`SELECT count(*) FROM account_kind`); got != int64(len(ledger.Kinds())) {
		t.Errorf("kinds = %d, want %d", got, len(ledger.Kinds()))
	}
	// Идемпотентность: повторное открытие не создает дубликатов и не затирает правки.
	if err := env.exec(`UPDATE account_kind SET name = 'Mine' WHERE id = 'trading'`); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryStr(row); got != "Mine|600|0" {
		t.Errorf("trading kind after reopening = %q", got)
	}
	if got := env.queryInt(`SELECT count(*) FROM account_kind`); got != int64(len(ledger.Kinds())) {
		t.Errorf("kinds after reopening = %d", got)
	}
}
