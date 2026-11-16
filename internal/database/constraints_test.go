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
		{"FK protects a referenced currency", "DELETE FROM currency WHERE id = 'USD'", nil, "FOREIGN KEY"},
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
		{"referenced currency cannot be deleted from accounts", "DELETE FROM currency WHERE id = 'USD'", nil, "FOREIGN KEY"},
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

// TestOnlyBatchTriggers проверяет, что триггеры есть только у операций (защита проведенных операций).
func TestOnlyBatchTriggers(t *testing.T) {
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	if got := env.queryInt("SELECT count(*) FROM sqlite_master WHERE type = 'trigger' AND name NOT LIKE 'ledger_batch_posted_%' AND name NOT LIKE 'ledger_trans_posted_%'"); got != 0 {
		t.Errorf("unexpected triggers in schema: %d", got)
	}
}
