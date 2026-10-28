package sqlite

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// WAL по умолчанию выключен: DSN всегда задаёт journal_mode явно (в том числе DELETE, чтобы вернуть БД из WAL).
func TestDSNJournalMode(t *testing.T) {
	if got := dsn("/x.ledger", false); !strings.Contains(got, "journal_mode%28DELETE%29") || strings.Contains(got, "WAL") {
		t.Fatalf("dsn without WAL = %q", got)
	}
	if got := dsn("/x.ledger", true); !strings.Contains(got, "journal_mode%28WAL%29") || strings.Contains(got, "DELETE") {
		t.Fatalf("dsn with WAL = %q", got)
	}
}

// БД новее программы не мигрируется и не открывается (ErrNewerDB); миграции не зависят от способа подключения.
func TestMigrateNewerDB(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	latest, err := LatestVersion()
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, "PRAGMA user_version = "+strconv.Itoa(latest+1))
	if err = Migrate(ctx, db); !errors.Is(err, ErrNewerDB) {
		t.Fatalf("Migrate: err = %v; want ErrNewerDB", err)
	}
	if v, _ := SchemaVersion(ctx, db); v != latest+1 {
		t.Fatalf("version changed to %d", v)
	}
}

func TestMigrateOlderDB(t *testing.T) {
	ctx := context.Background()
	db, err := openMemoryRaw(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = MigrateTo(ctx, db, 1); err != nil {
		t.Fatal(err)
	}
	if v, _ := SchemaVersion(ctx, db); v != 1 {
		t.Fatalf("setup version = %d; want 1", v)
	}
	if err = Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	latest, _ := LatestVersion()
	if v, _ := SchemaVersion(ctx, db); v != latest {
		t.Fatalf("version = %d; want %d", v, latest)
	}
}

// Файл, не являющийся базой SQLite, не открывается и не портится.
func TestOpenNotSQLite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.ledger")
	content := []byte("hello, this is not a database at all, definitely not one")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(context.Background(), path); !errors.Is(err, ErrNotLedgerDB) {
		t.Fatalf("err = %v; want ErrNotLedgerDB", err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, content) {
		t.Fatal("file changed by refused Open")
	}
}

// Миграция 0002 переносит виды контрагентов на одно значение: контрагенты, ссылки на них и счётчик id сохраняются.
func TestMigrateCounterpartyKindsSingleColumn(t *testing.T) {
	ctx := context.Background()
	db, err := openMemoryRaw(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = MigrateTo(ctx, db, 1); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO counterparty_kinds (kind, name, sort_order) VALUES ('bank', 'Банк', 2), ('person', 'Частное лицо', 4)`)
	mustExec(t, db, `INSERT INTO counterparties (code, name, kind, created_at, updated_at) VALUES ('SBER', 'Сбер', 'bank', 1, 1), ('IVAN', 'Иван', 'person', 1, 1)`)
	mustExec(t, db, `DELETE FROM counterparties WHERE code = 'IVAN'`) // счётчик id должен остаться 2
	if err = MigrateTo(ctx, db, 2); err != nil {
		t.Fatal(err)
	}
	var kind string
	if err = db.QueryRow(`SELECT kind FROM counterparties WHERE code = 'SBER'`).Scan(&kind); err != nil || kind != "Банк" {
		t.Fatalf("counterparty kind = %q, err %v", kind, err)
	}
	var n int
	_ = db.QueryRow(`SELECT count(*) FROM pragma_table_info('counterparty_kinds')`).Scan(&n)
	if n != 1 {
		t.Fatalf("counterparty_kinds has %d columns; want 1", n)
	}
	_ = db.QueryRow(`SELECT count(*) FROM counterparty_kinds WHERE kind IN ('Банк', 'Частное лицо')`).Scan(&n)
	if n != 2 {
		t.Fatalf("kinds not carried over: %d", n)
	}
	mustExec(t, db, `INSERT INTO counterparties (code, name, kind, created_at, updated_at) VALUES ('NEW', 'Новый', 'Банк', 1, 1)`)
	var id int
	_ = db.QueryRow(`SELECT id FROM counterparties WHERE code = 'NEW'`).Scan(&id)
	if id != 3 {
		t.Fatalf("id = %d; AUTOINCREMENT counter lost (want 3)", id)
	}
	// переименование вида переносится на контрагентов; внешний ключ включён обратно
	mustExec(t, db, `UPDATE counterparty_kinds SET kind = 'Банки' WHERE kind = 'Банк'`)
	_ = db.QueryRow(`SELECT count(*) FROM counterparties WHERE kind = 'Банки'`).Scan(&n)
	if n != 2 {
		t.Fatalf("rename not cascaded: %d", n)
	}
	if _, err = db.Exec(`INSERT INTO counterparties (code, name, kind, created_at, updated_at) VALUES ('BAD', 'Bad', 'нет такого', 1, 1)`); err == nil {
		t.Fatal("foreign key not enforced after migration")
	}
}

// Миграция 0003: у видов контрагентов суррогатный id и наименование, контрагенты ссылаются на kind_id.
func TestMigrateCounterpartyKindsID(t *testing.T) {
	ctx := context.Background()
	db, err := openMemoryRaw(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = MigrateTo(ctx, db, 2); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO counterparty_kinds (kind) VALUES ('Банк'), ('Частное лицо')`)
	mustExec(t, db, `INSERT INTO counterparties (code, name, kind, created_at, updated_at) VALUES ('SBER', 'Сбер', 'Банк', 1, 1), ('IVAN', 'Иван', 'Частное лицо', 1, 1)`)
	mustExec(t, db, `DELETE FROM counterparties WHERE code = 'IVAN'`)
	if err = Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	var name string
	if err = db.QueryRow(`SELECT k.name FROM counterparties c JOIN counterparty_kinds k ON k.id = c.kind_id WHERE c.code = 'SBER'`).Scan(&name); err != nil || name != "Банк" {
		t.Fatalf("kind name = %q, err %v", name, err)
	}
	var id int
	if err = db.QueryRow(`SELECT id FROM counterparty_kinds WHERE name = 'Частное лицо'`).Scan(&id); err != nil || id != 2 {
		t.Fatalf("kind id = %d, err %v", id, err)
	}
	mustExec(t, db, `INSERT INTO counterparties (code, name, kind_id, created_at, updated_at) VALUES ('NEW', 'Новый', 1, 1, 1)`)
	_ = db.QueryRow(`SELECT id FROM counterparties WHERE code = 'NEW'`).Scan(&id)
	if id != 3 {
		t.Fatalf("AUTOINCREMENT counter lost: id = %d", id)
	}
	if _, err = db.Exec(`INSERT INTO counterparties (code, name, kind_id, created_at, updated_at) VALUES ('BAD', 'Bad', 99, 1, 1)`); err == nil {
		t.Fatal("foreign key not enforced after migration")
	}
	if _, err = db.Exec(`INSERT INTO counterparty_kinds (name) VALUES ('Банк')`); err == nil {
		t.Fatal("duplicate name accepted")
	}
}

func TestMigrateSettingsSingleRow(t *testing.T) {
	ctx := context.Background()
	db, err := openMemoryRaw(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = MigrateTo(ctx, db, 4); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO setting_value_types (value_type, name) VALUES ('char', 'c'), ('string', 's'), ('ref_commodity', 'r'), ('datetime', 'd')`)
	mustExec(t, db, `INSERT INTO setting_keys (key, name, value_type) VALUES ('account_separator', 'a', 'char'), ('data_language', 'l', 'string'),
		('base_commodity_id', 'b', 'ref_commodity'), ('initialized_at', 'i', 'datetime')`)
	mustExec(t, db, `INSERT INTO commodity_kinds (kind, name) VALUES ('currency', 'c')`)
	mustExec(t, db, `INSERT INTO commodities (id, code, name, kind, unit, scale, created_at, updated_at) VALUES (7, 'RUB', 'Рубль', 'currency', 'RUB', 2, 1, 1)`)
	mustExec(t, db, `INSERT INTO settings (key, value, updated_at) VALUES ('account_separator', '/', 5), ('data_language', 'EN_us', 6),
		('base_commodity_id', '7', 7), ('initialized_at', '20260101120000', 8)`)
	if err = Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	var sep, lang, df, tf string
	var base, at, upd int64
	if err = db.QueryRow(`SELECT account_separator, data_language, date_format, time_format, base_commodity_id, initialized_at, updated_at
		FROM settings`).Scan(&sep, &lang, &df, &tf, &base, &at, &upd); err != nil {
		t.Fatal(err)
	}
	if sep != "/" || lang != "EN_us" || df != "DD.MM.YYYY" || tf != "HH:mm:ss" || base != 7 || at != 20260101120000 || upd != 8 {
		t.Fatalf("settings = %q %q %q %q %d %d %d", sep, lang, df, tf, base, at, upd)
	}
	if _, err = db.Exec(`INSERT INTO settings (id, account_separator, data_language, date_format, time_format, updated_at)
		VALUES (2, ':', 'RU_ru', 'DD.MM.YYYY', 'HH:mm', 1)`); err == nil {
		t.Fatal("second settings row accepted")
	}
	if _, err = db.Exec(`SELECT 1 FROM setting_keys`); err == nil {
		t.Fatal("setting_keys not dropped")
	}
	if _, err = db.Exec(`UPDATE settings SET account_separator = '|'`); !hasName(mapErr(err), shared.NameInvalidSeparator) {
		t.Fatalf("separator trigger: %v", err)
	}
}
