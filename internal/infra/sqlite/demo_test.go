package sqlite_test

// Тесты на копии тестовой БД (internal/testdb): данные сценария internal/demo + остальные типы операций.
// Внешний пакет: testdb → demo → server → sqlite, внутренний тестовый пакет дал бы цикл импортов.

import (
	"context"
	"database/sql"
	"slices"
	"sort"
	"testing"

	"github.com/dv-proj/ledger-it/internal/app/commands"
	"github.com/dv-proj/ledger-it/internal/app/queries"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
	"github.com/dv-proj/ledger-it/internal/infra/sqlite"
	"github.com/dv-proj/ledger-it/internal/testdb"
	_ "modernc.org/sqlite"
)

// openCopy возвращает копию тестовой БД в памяти (EN_us: полные коды счетов без перевода).
func openCopy(t *testing.T) *sql.DB { return testdb.DB(t, testdb.EN) }

func exec(t *testing.T, db *sql.DB, q string) {
	t.Helper()
	if _, err := db.Exec(q); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

// Константы перечислений совпадают со строками справочников тестовой БД.
func TestEnumConstantsMatchDemoDB(t *testing.T) {
	db := openCopy(t)
	for table, consts := range shared.EnumValues() {
		key, ok := sqlite.LookupKeyColumn(table)
		if !ok {
			t.Errorf("no lookup spec for %s", table)
			continue
		}
		rows, err := db.Query("SELECT DISTINCT " + key + " FROM " + string(table))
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
	rows, err := db.Query("SELECT DISTINCT ref_table FROM account_purpose_kinds")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var ref string
		_ = rows.Scan(&ref)
		if shared.RefTable(ref) != shared.RefWarehouses && shared.RefTable(ref) != shared.RefCounterparties {
			t.Errorf("unexpected ref_table %q", ref)
		}
	}
}

func TestLookupListsAllTablesDemoDB(t *testing.T) {
	db := openCopy(t)
	for table := range shared.EnumValues() {
		items, err := sqlite.LookupList(db, table)
		if err != nil || len(items) == 0 {
			t.Errorf("%s: %d items, err %v", table, len(items), err)
		}
	}
}

// Все 25 типов и 6 видов операций из справочников представлены в журнале тестовой БД.
func TestDemoDBCoversOperationTypesAndKinds(t *testing.T) {
	db := openCopy(t)
	for _, c := range [][2]string{{"operation_types", "operation_type"}, {"transaction_kinds", "kind"}} {
		rows, err := db.Query("SELECT " + c[1] + " FROM " + c[0] + " WHERE " + c[1] + " NOT IN (SELECT DISTINCT " + c[1] + " FROM transactions)")
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var k string
			_ = rows.Scan(&k)
			t.Errorf("%s: no transaction for %s", c[0], k)
		}
		rows.Close()
	}
}

// Испорченное дерево счетов тестовой БД обнаруживается CheckIntegrity и чинится RebuildTree.
func TestRebuildTreeRepairsCorruptionDemoDB(t *testing.T) {
	db := openCopy(t)
	ctx, uow := context.Background(), sqlite.NewUnitOfWork(db)
	q := queries.NewSystem(uow)
	if issues, err := q.CheckIntegrity(ctx); err != nil || len(issues) != 0 {
		t.Fatalf("clean demo DB: %v %v", issues, err)
	}
	exec(t, db, "UPDATE accounts SET lft = lft + 7, rgt = rgt + 7 WHERE code IN ('FOOD', 'FEES')")
	exec(t, db, "UPDATE accounts SET full_code = 'BROKEN' WHERE code = 'SALARY'")
	exec(t, db, "UPDATE accounts SET depth = 5 WHERE code = 'OTHER'")
	issues, err := q.CheckIntegrity(ctx)
	if err != nil || len(issues) < 4 {
		t.Fatalf("issues: %v %v", issues, err)
	}
	clock := shared.FixedClock(20261115120000)
	n, err := commands.NewSystem(uow, clock).RebuildTree(ctx)
	if err != nil || n == 0 {
		t.Fatalf("rebuild: %d %v", n, err)
	}
	if issues, _ := q.CheckIntegrity(ctx); len(issues) != 0 {
		t.Fatalf("after rebuild: %v", issues)
	}
	var full string
	if err := db.QueryRow("SELECT full_code FROM accounts WHERE code = 'SALARY'").Scan(&full); err != nil || full != "INCOME|SALARY" {
		t.Errorf("salary full_code = %q, %v", full, err)
	}
	if n, _ := commands.NewSystem(uow, clock).RebuildTree(ctx); n != 0 {
		t.Errorf("second rebuild changed %d", n)
	}
}
