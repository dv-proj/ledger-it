package database

import (
	"strings"
	"testing"
)

func TestEnumSortOrderOnCreate(t *testing.T) {
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	if got := env.queryStr(`SELECT group_concat(id || '=' || sort_order) FROM
		(SELECT id, sort_order FROM account_kind ORDER BY sort_order)`); got !=
		"assets=100,liabilities=200,equity=300,income=400,expenses=500,trading=600" {
		t.Errorf("kind sort_order = %s", got)
	}
	if got := env.queryInt(`SELECT sort_order FROM ledger_operation WHERE id = 'general'`); got != 100 {
		t.Errorf("operation sort_order = %d, want 100", got)
	}
}

func TestEnumSortOrderNotNull(t *testing.T) {
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	for _, q := range []string{
		`INSERT INTO account_kind (id, name, sort_order) VALUES ('x', 'X', NULL)`,
		`INSERT INTO ledger_operation (id, label, sort_order) VALUES ('x', 'X', NULL)`,
		`INSERT INTO item_type (id, label, sort_order) VALUES ('x', 'X', NULL)`,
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
	if got := ids(); got != "aaa,general,currency_exchange,invent_income,invent_transfer,invent_correction,invent_writeoff,purch,sales,contract_work_payout,contract_deposit_topup,contract_deposit_withdraw,contract_deposit_interest,contract_other_payment,contract_loan_drawdown,contract_loan_payment,account_movement,period_close,contract_vendor_delivery,contract_vendor_payment,contract_vendor_refund" {
		t.Errorf("order = %s", got)
	}
	if err := env.exec(`UPDATE ledger_operation SET sort_order = 1750 WHERE id = 'aaa'`); err != nil {
		t.Fatal(err)
	}
	if got := ids(); got != "general,currency_exchange,invent_income,invent_transfer,invent_correction,invent_writeoff,purch,sales,contract_work_payout,contract_deposit_topup,contract_deposit_withdraw,contract_deposit_interest,contract_other_payment,contract_loan_drawdown,contract_loan_payment,account_movement,period_close,aaa,contract_vendor_delivery,contract_vendor_payment,contract_vendor_refund" {
		t.Errorf("order after change = %s", got)
	}
}
