package database

import (
	"bytes"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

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
	if want := "database schema version 39 is newer than supported version 36: update the application"; verr.Error() != want {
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

// БД предварительной версии схемы (номер ниже начальной миграции) не открывается и не меняется.
func TestOpenRejectsPreReleaseSchema(t *testing.T) {
	env := newTestEnv(t)
	path := env.path("old.ledgerit")
	db, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	mustExecDB(t, env, db, "PRAGMA application_id = "+itoa(ApplicationID))
	mustExecDB(t, env, db, "CREATE TABLE currency (id TEXT PRIMARY KEY)")
	mustExecDB(t, env, db, "PRAGMA user_version = 14")
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	before := readFile(t, string(path))
	err = env.svc.Open(env.ctx, path, Options{})
	var uerr *UnsupportedSchemaError
	if !errors.As(err, &uerr) || uerr.DBVersion != 14 || uerr.MinVersion != latestSchemaVersion {
		t.Fatalf("err = %v, want *UnsupportedSchemaError for version 14", err)
	}
	if !strings.Contains(err.Error(), "pre-release") {
		t.Errorf("message = %q", err.Error())
	}
	if !bytes.Equal(before, readFile(t, string(path))) {
		t.Error("the file must stay untouched")
	}
}

// БД версии 36, созданная цепочкой миграций 15-36 (в goose_db_version записаны все их номера), открывается
// со сведенной схемой без изменений.
func TestOpenDatabaseFromMigrationChain(t *testing.T) {
	env := newTestEnv(t)
	path := env.createPlain("chain.ledgerit", env.params(), Options{})
	if err := env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	for v := int64(15); v < latestSchemaVersion; v++ {
		mustExecDB(t, env, db, "INSERT INTO goose_db_version (version_id, is_applied) VALUES ("+itoa(v)+", 1)")
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	if err = env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryInt("PRAGMA user_version"); got != latestSchemaVersion {
		t.Errorf("user_version = %d, want %d", got, latestSchemaVersion)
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
	if env.queryInt("PRAGMA application_id") != ApplicationID || env.queryInt("PRAGMA user_version") != latestSchemaVersion {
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
	if got := queryInt(t, db, "PRAGMA user_version"); got != latestSchemaVersion {
		t.Errorf("user_version = %d", got)
	}
	if got := queryInt(t, db, "PRAGMA application_id"); got != ApplicationID {
		t.Errorf("application_id = %d", got)
	}
	strict := queryInt(t, db, "SELECT count(*) FROM pragma_table_list WHERE schema = 'main' AND strict = 1 "+
		"AND name IN ('currency', 'settings', 'account_kind', 'ledger_accounts', 'exchange_rates', "+
		"'ledger_operation', 'ledger_batch', 'ledger_trans', 'location', 'item_group', 'item_type', 'unit', "+
		"'item', 'item_stocks', 'invent_operation', 'invent_journal', 'invent_trans')")
	if strict != 17 {
		t.Errorf("strict tables = %d, want 17", strict)
	}
	if _, err = p.DownTo(env.ctx, 0); err != nil {
		t.Fatal(err)
	}
	left := queryInt(t, db, "SELECT count(*) FROM sqlite_master WHERE name NOT LIKE 'sqlite_%' AND name NOT LIKE 'goose_%'")
	if left != 0 {
		t.Errorf("%d schema objects left after Down", left)
	}
}

// TestOpenFillsTradingKind: вид trading (название зависит от языка) дописывается при открытии существующей БД,
// повторное открытие ничего не меняет (в том числе уже измененное название).
func TestOpenFillsTradingKind(t *testing.T) {
	env := newTestEnv(t)
	p := env.params()
	p.Language = "ru_RU"
	path := env.create("a.ledgerit", p, Options{})
	env.dropTradingAccounts()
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
