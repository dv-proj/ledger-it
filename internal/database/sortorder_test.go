package database

import (
	"strconv"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// sort_order уникален у всех таблиц с порядком показа.
func TestSortOrderUnique(t *testing.T) {
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	for _, q := range []string{
		`UPDATE account_kind SET sort_order = 200 WHERE id = 'assets'`,
		`UPDATE ledger_operation SET sort_order = 200 WHERE id = 'general'`,
		`UPDATE item_type SET sort_order = (SELECT max(sort_order) FROM item_type) WHERE sort_order = (SELECT min(sort_order) FROM item_type)`,
		`UPDATE invent_operation SET sort_order = 300 WHERE sort_order = 100`,
		`UPDATE contract_kind SET sort_order = (SELECT max(sort_order) FROM contract_kind) WHERE sort_order = 100`,
		`UPDATE contract_state SET sort_order = 200 WHERE sort_order = 100`,
		`UPDATE contract_operation SET sort_order = 200 WHERE sort_order = 100`,
		`UPDATE contract_repayment_kind SET sort_order = 200 WHERE sort_order = 100`,
		`UPDATE analytic_table SET sort_order = 200 WHERE sort_order = 100`,
	} {
		if err := env.exec(q); err == nil || !strings.Contains(err.Error(), "UNIQUE") {
			t.Errorf("%s: err = %v, want UNIQUE", q, err)
		}
	}
}

// Заполнение перечислений не меняет порядок существующих строк, а недостающая строка, чей порядок из кода уже
// занят, встает последней.
func TestSeedTakesFreeSortOrder(t *testing.T) {
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	last := env.queryStr(`SELECT id FROM item_type ORDER BY sort_order DESC LIMIT 1`)
	lastOrder := env.queryInt(`SELECT max(sort_order) FROM item_type`)
	first := env.queryStr(`SELECT id FROM item_type ORDER BY sort_order LIMIT 1`)
	for _, q := range []string{
		`DELETE FROM item_type WHERE id = '` + last + `'`,
		`UPDATE item_type SET sort_order = ` + strconv.FormatInt(lastOrder, 10) + ` WHERE id = '` + first + `'`,
	} {
		if err := env.exec(q); err != nil {
			t.Fatal(err)
		}
	}
	before := env.queryStr(`SELECT group_concat(id || '=' || sort_order) FROM (SELECT * FROM item_type ORDER BY id)`)
	if err := seedItemTypes(env.ctx, env.svc.DB(), i18n.Lang("ru_RU")); err != nil {
		t.Fatal(err)
	}
	if got := env.queryInt(`SELECT sort_order FROM item_type WHERE id = '` + last + `'`); got != lastOrder+sortOrderStep {
		t.Errorf("%s sort_order = %d, want %d", last, got, lastOrder+sortOrderStep)
	}
	if got := env.queryStr(`SELECT group_concat(id || '=' || sort_order) FROM (SELECT * FROM item_type WHERE id <> '` + last +
		`' ORDER BY id)`); got != before {
		t.Errorf("existing rows changed: %s, want %s", got, before)
	}
}

// MoveAnalytic меняет местами соседние аналитики при уникальном sort_order.
func TestMoveAnalyticUniqueOrder(t *testing.T) {
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	before := env.queryStr(`SELECT group_concat(code, ',') FROM (SELECT code FROM analytic_table ORDER BY sort_order)`)
	id := env.queryInt(`SELECT id FROM analytic_table ORDER BY sort_order LIMIT 1 OFFSET 1`)
	list, err := env.svc.MoveAnalytic(env.ctx, ledger.AnalyticID(id), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 || int64(list[0].ID) != id {
		t.Fatalf("moved list = %+v (before %s)", list, before)
	}
	if got := env.queryInt(`SELECT count(DISTINCT sort_order) FROM analytic_table WHERE sort_order > 0`); got != 3 {
		t.Errorf("distinct positive sort orders = %d, want 3", got)
	}
}
