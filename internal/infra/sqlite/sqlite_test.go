package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"sort"
	"testing"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/catalog"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

func openTemp(t *testing.T) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "t.ledger")
	db, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db, path
}

func mustExec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func TestPragmasAndRestartKeepsMigrations(t *testing.T) {
	ctx := context.Background()
	db, path := openTemp(t)
	var fk, busy int
	var mode string
	_ = db.QueryRow("PRAGMA foreign_keys").Scan(&fk)
	_ = db.QueryRow("PRAGMA busy_timeout").Scan(&busy)
	_ = db.QueryRow("PRAGMA journal_mode").Scan(&mode)
	if fk != 1 || busy != 5000 || mode != "wal" {
		t.Fatalf("pragmas: fk=%d busy=%d journal=%s", fk, busy, mode)
	}
	if db.Stats().MaxOpenConnections != 1 {
		t.Fatal("MaxOpenConns must be 1")
	}
	want, _ := LatestVersion()
	if v, _ := SchemaVersion(ctx, db); v != want || want < 1 {
		t.Fatalf("user_version = %d, want %d", v, want)
	}
	// правка seed: если миграции применились бы повторно, получим ошибку (дубликат PK) или откат правки
	mustExec(t, db, "UPDATE account_types SET name = 'Изменено' WHERE type = 'asset'")
	db.Close()
	db2, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer db2.Close()
	var name string
	_ = db2.QueryRow("SELECT name FROM account_types WHERE type = 'asset'").Scan(&name)
	if name != "Изменено" {
		t.Fatalf("migrations were applied again, name = %q", name)
	}
}

// Go-константы перечислений совпадают с seed справочных таблиц.
func TestEnumConstantsMatchSeed(t *testing.T) {
	db, _ := openTemp(t)
	for table, consts := range shared.EnumValues() {
		spec, ok := lookupSpecs[table]
		if !ok {
			t.Errorf("no lookup spec for %s", table)
			continue
		}
		rows, err := db.Query("SELECT DISTINCT " + spec.key + " FROM " + string(table))
		if err != nil {
			t.Fatal(err)
		}
		var seeded []string
		for rows.Next() {
			var k string
			_ = rows.Scan(&k)
			seeded = append(seeded, k)
		}
		rows.Close()
		got := slices.Clone(consts)
		sort.Strings(got)
		sort.Strings(seeded)
		if !slices.Equal(got, seeded) {
			t.Errorf("%s: constants %v != seeded %v", table, got, seeded)
		}
	}
	// ref_table видов назначения — тоже константы
	rows, _ := db.Query("SELECT DISTINCT ref_table FROM account_purpose_kinds")
	defer rows.Close()
	for rows.Next() {
		var ref string
		_ = rows.Scan(&ref)
		if shared.RefTable(ref) != shared.RefWarehouses && shared.RefTable(ref) != shared.RefCounterparties {
			t.Errorf("unexpected ref_table %q", ref)
		}
	}
}

func hasName(err error, want shared.ErrorName) bool {
	e, ok := shared.AsError(err)
	return ok && e.Name == want
}

func TestErrorMapping(t *testing.T) {
	db, _ := openTemp(t)
	ctx := context.Background()
	exec := func(q string, args ...any) error { _, err := db.ExecContext(ctx, q, args...); return mapErr(err) }

	// RAISE -> одноимённая ошибка
	if err := exec("UPDATE settings SET value = '|' WHERE key = 'account_separator'"); !hasName(err, shared.NameInvalidSeparator) {
		t.Errorf("separator: %v", err)
	}
	if err := exec("UPDATE settings SET value = 'ab' WHERE key = 'account_separator'"); !hasName(err, shared.NameInvalidSeparator) {
		t.Errorf("separator: %v", err)
	}
	// FK -> VALIDATION
	if err := exec(`INSERT INTO warehouses (code, name, is_active, created_at, updated_at) VALUES ('W', 'W', 1, 1, 1)`); err != nil {
		t.Fatal(err)
	}
	if err := exec(`INSERT INTO counterparties (code, name, kind, created_at, updated_at) VALUES ('C', 'C', 'nope', 1, 1)`); !hasName(err, shared.NameValidation) {
		t.Errorf("fk: %v", err)
	}
	// UNIQUE -> CONFLICT
	if err := exec(`INSERT INTO warehouses (code, name, created_at, updated_at) VALUES ('W', 'W2', 1, 1)`); !hasName(err, shared.NameConflict) {
		t.Errorf("unique: %v", err)
	}
	// CHECK -> VALIDATION
	if err := exec(`INSERT INTO warehouses (code, name, created_at, updated_at) VALUES ('A|B', 'W3', 1, 1)`); !hasName(err, shared.NameValidation) {
		t.Errorf("check: %v", err)
	}
	// неизвестные ошибки не маскируются
	if err := exec("SELECT * FROM no_such_table"); err == nil || hasName(err, shared.NameValidation) {
		t.Errorf("unknown: %v", err)
	}
}

// Триггеры схемы работают: остатки, неизменяемость, группы, закрытые периоды, код со спец. символом.
func TestSchemaTriggers(t *testing.T) {
	db, _ := openTemp(t)
	ctx := context.Background()
	mustExec(t, db, `INSERT INTO commodities (code, name, kind, unit, scale, created_at, updated_at) VALUES ('RUB','Рубль','currency','RUB',2,1,1)`)
	mustExec(t, db, `INSERT INTO accounts (lft, rgt, depth, code, full_code, name, type, role, is_group, created_at, updated_at)
		VALUES (1, 2, 0, 'G', 'G', 'Группа', 'asset', 'group', 1, 1, 1)`)
	for i, code := range []string{"A", "B"} {
		mustExec(t, db, `INSERT INTO accounts (lft, rgt, depth, code, full_code, name, type, role, commodity_id, created_at, updated_at)
			VALUES (?, ?, 0, ?, ?, 'x', 'asset', 'cash', 1, 1, 1)`, 3+2*i, 4+2*i, code, code)
	}
	mustExec(t, db, `INSERT INTO transactions (date, kind, operation_type, created_at, updated_at) VALUES (20261001, 'regular', 'manual', 1, 1)`)
	ins := func(line, acc int, qty int64) error {
		_, err := db.ExecContext(ctx, `INSERT INTO postings (txn_id, line_no, date, account_id, commodity_id, qty, value) VALUES (1, ?, 20261001, ?, 1, ?, ?)`,
			line, acc, qty, qty)
		return mapErr(err)
	}
	if err := ins(1, 2, 500); err != nil {
		t.Fatal(err)
	}
	if err := ins(2, 3, -500); err != nil {
		t.Fatal(err)
	}
	var qty int64
	_ = db.QueryRow("SELECT balance_qty FROM accounts WHERE code = 'A'").Scan(&qty)
	if qty != 500 {
		t.Errorf("balance = %d", qty)
	}
	if err := ins(3, 1, 1); !hasName(err, shared.NameValidation) { // ACCOUNT_IS_GROUP
		t.Errorf("group posting: %v", err)
	}
	_, err := db.Exec("UPDATE postings SET qty = 1 WHERE line_no = 1")
	if err = mapErr(err); !hasName(err, shared.NameImmutable) {
		t.Errorf("immutable: %v", err)
	}
	mustExec(t, db, `INSERT INTO periods (date_from, date_to, status) VALUES (20260101, 20261231, 'closed')`)
	_, err = db.Exec(`INSERT INTO transactions (date, kind, operation_type, created_at, updated_at) VALUES (20261001, 'regular', 'manual', 1, 1)`)
	if err = mapErr(err); !hasName(err, shared.NamePeriodClosed) {
		t.Errorf("closed period: %v", err)
	}
	_, err = db.Exec(`INSERT INTO accounts (lft, rgt, depth, code, full_code, name, type, role, commodity_id, created_at, updated_at)
		VALUES (9, 10, 0, 'a:b', 'a:b', 'x', 'asset', 'cash', 1, 1, 1)`)
	if err = mapErr(err); !hasName(err, shared.NameInvalidCode) {
		t.Errorf("code with separator: %v", err)
	}
	// закрытие остатка: балансовые триггеры при удалении операции недоступны в закрытом периоде
	_, err = db.Exec("DELETE FROM transactions WHERE id = 1")
	if err = mapErr(err); !hasName(err, shared.NamePeriodClosed) {
		t.Errorf("delete in closed period: %v", err)
	}
}

func TestUnitOfWorkRollbackAndCommit(t *testing.T) {
	db, _ := openTemp(t)
	uow := NewUnitOfWork(db)
	ctx := context.Background()
	add := func(r app.Repositories, code shared.Code) error {
		w, err := catalog.NewWarehouse(code, shared.Name(code), "", 1)
		if err != nil {
			return err
		}
		_, err = r.Warehouses().Insert(ctx, w)
		return err
	}
	boom := errors.New("boom")
	err := uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if err := add(r, "W1"); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	count := func() (n int) { _ = db.QueryRow("SELECT count(*) FROM warehouses").Scan(&n); return }
	if count() != 0 {
		t.Fatal("rollback did not undo the insert")
	}
	if err := uow.Do(ctx, func(ctx context.Context, r app.Repositories) error { return add(r, "W1") }); err != nil || count() != 1 {
		t.Fatalf("commit: %v, count %d", err, count())
	}
	// дубликат внутри транзакции -> CONFLICT и откат всего
	err = uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if err := add(r, "W2"); err != nil {
			return err
		}
		return add(r, "W1")
	})
	if !hasName(err, shared.NameConflict) || count() != 1 {
		t.Fatalf("duplicate: %v, count %d", err, count())
	}
	// View видит данные и не мешает следующей записи
	if err := uow.View(ctx, func(ctx context.Context, r app.Repositories) error {
		ws, err := r.Warehouses().List(ctx, catalog.WarehouseFilter{})
		if len(ws) != 1 {
			t.Errorf("view: %d", len(ws))
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := uow.Do(ctx, func(ctx context.Context, r app.Repositories) error { return add(r, "W3") }); err != nil {
		t.Fatal(err)
	}
}

func TestLookupListsAllTables(t *testing.T) {
	db, _ := openTemp(t)
	for table := range shared.EnumValues() {
		items, err := lookupRepo{db}.List(context.Background(), table)
		if err != nil || len(items) == 0 {
			t.Errorf("%s: %d items, err %v", table, len(items), err)
		}
	}
}
