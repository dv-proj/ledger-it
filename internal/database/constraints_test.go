package database

import (
	"strings"
	"testing"
)

func TestConstraints(t *testing.T) {
	tests := []struct {
		name    string
		query   string
		args    []any
		wantErr string // подстрока ошибки; пусто - запрос должен выполниться
	}{
		{"accounts protect a referenced currency", "DELETE FROM currency WHERE id = 'USD'", nil, "cannot delete a currency used by accounts"},
		{"unreferenced currency can be deleted", "DELETE FROM currency WHERE id = 'CHF'", nil, ""},
		{"currency name can change", "UPDATE currency SET name = 'Euro!' WHERE id = 'EUR'", nil, ""},
		{"currency id lower case", "INSERT INTO currency (id, name) VALUES ('usd2', 'a')", nil, "CHECK"},
		{"currency id starts with a digit", "INSERT INTO currency (id, name) VALUES ('1AB', 'a')", nil, "CHECK"},
		{"currency id with a symbol", "INSERT INTO currency (id, name) VALUES ('A-B', 'a')", nil, "CHECK"},
		{"currency id empty", "INSERT INTO currency (id, name) VALUES ('', 'a')", nil, "CHECK"},
		{"currency empty symbol", "INSERT INTO currency (id, symbol, name) VALUES ('AAA', '', 'a')", nil, "CHECK"},
		{"currency NULL symbols may repeat", "INSERT INTO currency (id, name) VALUES ('AAA', 'a'), ('AAB', 'b')", nil, ""},
		{"currency duplicate symbol is allowed", "INSERT INTO currency (id, symbol, name) VALUES ('AAA', '$', 'a')", nil, ""},
		{"currency duplicate name", "INSERT INTO currency (id, name) VALUES ('AAA', 'US Dollar')", nil, "UNIQUE"},
		{"currency denom zero", "INSERT INTO currency (id, name, denom) VALUES ('AAA', 'a', 0)", nil, "CHECK"},
		{"currency default denom", "INSERT INTO currency (id, name) VALUES ('AAA', 'a')", nil, ""},
		{"settings id must be 1", `INSERT INTO settings (id, created_at, title, default_currency_id, language, code_separator, date_format, time_format, decimal_separator)
			VALUES (2, 20260101000000, 't', 'USD', 'en_US', ':', 'YYYY-MM-DD', 'hh:mm:ss', '.')`, nil, "CHECK"},
		{"settings code separator tilde", "UPDATE settings SET code_separator = '~'", nil, "CHECK"},
		{"settings code separator two chars", "UPDATE settings SET code_separator = '::'", nil, "CHECK"},
		{"settings code separator can change", "UPDATE settings SET code_separator = '/'", nil, ""},
		{"settings date format empty", "UPDATE settings SET date_format = ''", nil, "CHECK"},
		{"settings time format empty", "UPDATE settings SET time_format = ''", nil, "CHECK"},
		{"settings decimal separator empty", "UPDATE settings SET decimal_separator = ''", nil, "CHECK"},
		{"settings decimal separator two chars", "UPDATE settings SET decimal_separator = '..'", nil, "CHECK"},
		{"settings decimal separator can change", "UPDATE settings SET decimal_separator = ','", nil, ""},
		{"settings title empty", "UPDATE settings SET title = ''", nil, "CHECK"},
		{"settings language empty", "UPDATE settings SET language = ''", nil, "CHECK"},
		{"settings unknown currency", "UPDATE settings SET default_currency_id = 'QQQ'", nil, "FOREIGN KEY"},
		{"kind name duplicate", "INSERT INTO account_kind (id, name) VALUES ('x', (SELECT name FROM account_kind LIMIT 1))", nil, "UNIQUE"},
		{"kind id empty", "INSERT INTO account_kind (id, name) VALUES ('', 'n')", nil, "CHECK"},
		{"kind referenced by accounts", "DELETE FROM account_kind WHERE id = 'assets'", nil, "FOREIGN KEY"},
		{"account duplicate full code", accountInsert(cAssets, 100, 101, 0, cAssets), nil, "UNIQUE"},
		{"account lft below 1", accountInsert("z", 0, 1, 0, "z"), nil, "CHECK"},
		{"account rgt not above lft", accountInsert("z", 100, 100, 0, "z"), nil, "CHECK"},
		{"account negative level", accountInsert("z", 100, 101, -1, "z"), nil, "CHECK"},
		{"account code with tilde", accountInsert("a~b", 100, 101, 0, "a~b"), nil, "CHECK"},
		{"account empty code", accountInsert("", 100, 101, 0, "z"), nil, "CHECK"},
		{"account unknown currency", strings.Replace(accountInsert("z", 100, 101, 0, "z"), "'USD'", "'QQQ'", 1), nil, "FOREIGN KEY"},
		{"account valid insert", accountInsert("z", 100, 101, 0, "z"), nil, ""},
		{"counterparty valid insert", counterpartyInsert("Z", 100, 101, 0, "Z"), nil, ""},
		{"counterparty duplicate full code", counterpartyInsert("Z", 100, 101, 0, "PARTNERS"), nil, "UNIQUE"},
		{"counterparty lft below 1", counterpartyInsert("Z", 0, 1, 0, "Z"), nil, "CHECK"},
		{"counterparty rgt not above lft", counterpartyInsert("Z", 100, 100, 0, "Z"), nil, "CHECK"},
		{"counterparty negative level", counterpartyInsert("Z", 100, 101, -1, "Z"), nil, "CHECK"},
		{"counterparty code with tilde", counterpartyInsert("a~b", 100, 101, 0, "a~b"), nil, "CHECK"},
		{"counterparty empty code", counterpartyInsert("", 100, 101, 0, "Z"), nil, "CHECK"},
		{"counterparty empty name", strings.Replace(counterpartyInsert("Z", 100, 101, 0, "Z"), "'n'", "''", 1), nil, "CHECK"},
		{"account counterparty_required 1", "UPDATE ledger_accounts SET counterparty_required = 1", nil, ""},
		{"account counterparty_required 0", "UPDATE ledger_accounts SET counterparty_required = 0", nil, ""},
		{"account counterparty_required NULL", "UPDATE ledger_accounts SET counterparty_required = NULL", nil, ""},
		{"account counterparty_required 2", "UPDATE ledger_accounts SET counterparty_required = 2", nil, "CHECK"},
		{"account counterparty_required -1", "UPDATE ledger_accounts SET counterparty_required = -1", nil, "CHECK"},
		{"referenced counterparty cannot be deleted", "DELETE FROM counterparty WHERE full_code = 'PARTNERS~LANDLORD'", nil, "FOREIGN KEY"},
		{"counterparty of a contract cannot be deleted", "DELETE FROM counterparty WHERE full_code = 'EMPLOYER'", nil, "FOREIGN KEY"},
		{"unreferenced counterparty can be deleted", "DELETE FROM counterparty WHERE full_code = 'PARTNERS'", nil, ""},
		{"line with an unknown counterparty", `INSERT INTO ledger_trans (ledger_batch_id, amount, counterparty_id)
			SELECT id, 1, 9999 FROM ledger_batch WHERE posted = 0 LIMIT 1`, nil, "FOREIGN KEY"},
		{"line with a counterparty in a draft", `INSERT INTO ledger_trans (ledger_batch_id, amount, counterparty_id)
			SELECT id, 1, (SELECT id FROM counterparty LIMIT 1) FROM ledger_batch WHERE posted = 0 LIMIT 1`, nil, ""},
		{"counterparty change in a posted line", `UPDATE ledger_trans SET counterparty_id = NULL WHERE counterparty_id IS NOT NULL
			AND ledger_batch_id IN (SELECT id FROM ledger_batch WHERE posted = 1)`, nil, "posted batch"},
		{"balance can change", "UPDATE ledger_accounts SET balance = 1050 WHERE full_code = " + q(cAssets), nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newTestEnv(t)
			p := env.params()
			p.TestData = true
			env.create("a.ledgerit", p, Options{})
			err := env.exec(tt.query, tt.args...)
			switch {
			case tt.wantErr == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
				t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

// accountInsert возвращает запрос добавления счета.
func accountInsert(code string, lft, rgt, level int, fullCode string) string {
	return "INSERT INTO ledger_accounts (lft, rgt, level, code, full_code, name, currency_id, account_kind_id) VALUES (" +
		itoa(int64(lft)) + ", " + itoa(int64(rgt)) + ", " + itoa(int64(level)) + ", '" + code + "', '" + fullCode +
		"', 'n', 'USD', 'assets')"
}

// counterpartyInsert возвращает запрос добавления контрагента.
func counterpartyInsert(code string, lft, rgt, level int, fullCode string) string {
	return "INSERT INTO counterparty (lft, rgt, level, code, full_code, name) VALUES (" + itoa(int64(lft)) + ", " +
		itoa(int64(rgt)) + ", " + itoa(int64(level)) + ", '" + code + "', '" + fullCode + "', 'n')"
}

func TestForeignKeysEnabledOnConnection(t *testing.T) {
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	if got := env.queryInt("PRAGMA foreign_keys"); got != 1 {
		t.Errorf("foreign_keys = %d", got)
	}
	if err := env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Open(env.ctx, env.path("a.ledgerit"), Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryInt("PRAGMA foreign_keys"); got != 1 {
		t.Errorf("foreign_keys after reopen = %d", got)
	}
}

// TestSchemaTriggers проверяет набор триггеров схемы: защита проведенных операций, виртуальных счетов и
// удаления валют, остатков услуг.
func TestSchemaTriggers(t *testing.T) {
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	if got := env.queryStr(`SELECT group_concat(name, ',') FROM (SELECT name FROM sqlite_master WHERE type = 'trigger'
	  AND name NOT LIKE 'ledger_batch_posted_%' AND name NOT LIKE 'ledger_trans_posted_%' ORDER BY name)`); got !=
		"account_movement_table_account_insert,account_movement_table_account_update,account_movement_table_batch_update,"+
			"account_movement_table_posted_delete,account_movement_table_posted_insert,account_movement_table_posted_update,"+
			"account_movement_table_same_update,account_movement_trans_account_insert,account_movement_trans_account_update,"+
			"account_movement_trans_posted_delete,account_movement_trans_posted_insert,account_movement_trans_posted_update,"+
			"account_movement_trans_same_insert,account_movement_trans_same_update,"+
			"analytic_set_item_delete,analytic_set_item_update,"+
			"contract_amend_posted_delete,contract_amend_posted_insert,contract_amend_posted_update,"+
			"contract_batch_account_insert,contract_batch_account_update,contract_batch_batch_update,contract_batch_posted_delete,"+
			"contract_batch_posted_flag_update,contract_batch_posted_insert,contract_batch_posted_update,"+
			"contract_deposit_account_insert,contract_deposit_account_update,"+
			"contract_deposit_amend_account_insert,contract_deposit_amend_account_update,contract_deposit_amend_posted_delete,"+
			"contract_deposit_amend_posted_insert,contract_deposit_amend_posted_update,"+
			"contract_loan_account_insert,contract_loan_account_update,contract_loan_amend_account_insert,"+
			"contract_loan_amend_account_update,contract_loan_amend_posted_delete,contract_loan_amend_posted_insert,"+
			"contract_loan_amend_posted_update,"+
			"contract_salary_account_account_insert,contract_salary_account_account_update,contract_salary_trans_payout_insert,"+
			"contract_salary_trans_posted_delete,"+
			"contract_salary_trans_posted_insert,contract_salary_trans_posted_update,contract_salary_trans_sign_insert,"+
			"contract_salary_trans_sign_update,contract_trans_account_insert,contract_trans_account_update,contract_trans_lines_insert,"+
			"contract_trans_posted_delete,contract_trans_posted_insert,contract_trans_posted_update,"+
			"contract_vendor_account_insert,contract_vendor_account_update,contract_vendor_amend_account_insert,"+
			"contract_vendor_amend_account_update,contract_vendor_amend_line_expensed_insert,contract_vendor_amend_line_expensed_update,"+
			"contract_vendor_amend_line_posted_delete,contract_vendor_amend_line_posted_insert,contract_vendor_amend_line_posted_update,"+
			"contract_vendor_amend_posted_delete,contract_vendor_amend_posted_insert,contract_vendor_amend_posted_update,"+
			"contract_vendor_delivery_posted_delete,contract_vendor_delivery_posted_insert,contract_vendor_delivery_posted_update,"+
			"contract_vendor_line_expensed_insert,contract_vendor_line_expensed_update,contract_vendor_line_posted_delete,"+
			"contract_vendor_line_posted_insert,contract_vendor_line_posted_update,contract_vendor_template_expensed_insert,"+
			"contract_vendor_template_expensed_update,"+
			"contract_work_account_insert,contract_work_account_update,contract_work_amend_account_insert,"+
			"contract_work_amend_account_update,contract_work_amend_posted_delete,contract_work_amend_posted_insert,"+
			"contract_work_amend_posted_update,"+
			"counterparty_income_account_insert,counterparty_income_account_update,counterparty_writeoff_account_insert,counterparty_writeoff_account_update,currency_delete_accounts,"+
			"exchange_table_account_currency_update,exchange_table_account_kind_update,"+
			"exchange_table_accounts_insert,exchange_table_accounts_update,exchange_table_batch_update,"+
			"exchange_table_currencies_insert,exchange_table_currencies_update,exchange_table_posted_delete,"+
			"exchange_table_posted_insert,exchange_table_posted_update,invent_account_kind_update,"+
			"invent_journal_account_insert,invent_journal_account_update,invent_journal_batch_update,"+
			"invent_journal_posted_delete,invent_journal_posted_insert,invent_journal_posted_update,"+
			"invent_journal_sign_insert,invent_journal_sign_update,"+
			"invent_trans_posted_delete,"+
			"invent_trans_posted_insert,invent_trans_posted_update,invent_trans_service_insert,"+
			"invent_trans_service_update,invent_trans_sign_insert,invent_trans_sign_update,item_group_account_kind_update,"+
			"item_group_cost_account_insert,item_group_cost_account_update,"+
			"item_group_expense_account_insert,item_group_expense_account_update,item_group_income_account_insert,item_group_income_account_update,"+
			"item_stocks_service_insert,item_stocks_service_update,item_type_expensed_update,item_type_service_invent_update,"+
			"item_type_service_update,item_type_vendor_expensed_update,ledger_accounts_virtual_update,"+
			"ledger_batch_auto_delete,ledger_batch_auto_insert,ledger_batch_auto_update,"+
			"ledger_batch_period_closed_insert,ledger_batch_period_closed_update,ledger_trans_auto_delete,"+
			"ledger_trans_auto_insert,ledger_trans_auto_update,ledger_trans_virtual_insert,ledger_trans_virtual_update,"+
			"location_account_insert,location_account_locked,location_account_update,"+
			"period_close_setting_account_kind_update,period_close_setting_kind_insert,period_close_setting_kind_update,"+
			"purch_line_expensed_insert,purch_line_expensed_update,purch_line_posted_delete,purch_line_posted_insert,purch_line_posted_update,"+
			"purch_table_account_insert,purch_table_account_update,purch_table_batch_update,purch_table_posted_delete,purch_table_posted_insert,"+
			"purch_table_posted_update,sales_line_posted_delete,sales_line_posted_insert,"+
			"sales_line_posted_update,sales_table_account_insert,"+
			"sales_table_account_update,sales_table_batch_update,sales_table_posted_delete,sales_table_posted_insert,sales_table_posted_update" {
		t.Errorf("triggers = %s", got)
	}
}
