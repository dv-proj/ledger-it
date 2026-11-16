package database

import (
	"strings"
	"testing"
)

// TestMigration9UpgradeFromVersion8 проверяет, что существующие строки получают sort_order с шагом 100.
func TestMigration9UpgradeFromVersion8(t *testing.T) {
	env := newTestEnv(t)
	path := buildOldDB(t, env, "v8.ledgerit", 8)
	old, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO ledger_kind (id, name) VALUES ('expenses', 'E'), ('assets', 'A'), ('income', 'I'),
		 ('equity', 'Q'), ('liabilities', 'L')`,
		`INSERT INTO ledger_operation (id, label) VALUES ('money_move', 'Move')`,
	} {
		mustExecDB(t, env, old, q)
	}
	if err = old.Close(); err != nil {
		t.Fatal(err)
	}
	if err = env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryStr(`SELECT group_concat(id || '=' || sort_order) FROM
		(SELECT id, sort_order FROM account_kind ORDER BY sort_order)`); got !=
		"assets=100,liabilities=200,equity=300,income=400,expenses=500" {
		t.Errorf("kind sort_order = %s", got)
	}
	if got := env.queryInt(`SELECT sort_order FROM ledger_operation WHERE id = 'money_move'`); got != 100 {
		t.Errorf("operation sort_order = %d, want 100", got)
	}
}

func TestEnumSortOrderOnCreate(t *testing.T) {
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	if got := env.queryStr(`SELECT group_concat(id || '=' || sort_order) FROM
		(SELECT id, sort_order FROM account_kind ORDER BY sort_order)`); got !=
		"assets=100,liabilities=200,equity=300,income=400,expenses=500,trading=600" {
		t.Errorf("kind sort_order = %s", got)
	}
	if got := env.queryInt(`SELECT sort_order FROM ledger_operation WHERE id = 'money_move'`); got != 100 {
		t.Errorf("operation sort_order = %d, want 100", got)
	}
}

func TestEnumSortOrderNotNull(t *testing.T) {
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	for _, q := range []string{
		`INSERT INTO account_kind (id, name, sort_order) VALUES ('x', 'X', NULL)`,
		`INSERT INTO ledger_operation (id, label, sort_order) VALUES ('x', 'X', NULL)`,
	} {
		if err := env.exec(q); err == nil || !strings.Contains(err.Error(), "NOT NULL") {
			t.Errorf("%s: err = %v, want NOT NULL", q, err)
		}
	}
}

func TestListOperationsOrderBySortOrder(t *testing.T) {
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	if err := env.exec(`INSERT INTO ledger_operation (id, label, sort_order) VALUES ('aaa', 'A', 50)`); err != nil {
		t.Fatal(err)
	}
	ids := func() string {
		ops, err := env.svc.ListOperations(env.ctx)
		if err != nil {
			t.Fatal(err)
		}
		var s []string
		for _, o := range ops {
			s = append(s, string(o.ID))
		}
		return strings.Join(s, ",")
	}
	if got := ids(); got != "aaa,money_move,currency_exchange" {
		t.Errorf("order = %s", got)
	}
	if err := env.exec(`UPDATE ledger_operation SET sort_order = 500 WHERE id = 'aaa'`); err != nil {
		t.Fatal(err)
	}
	if got := ids(); got != "money_move,currency_exchange,aaa" {
		t.Errorf("order after change = %s", got)
	}
}
