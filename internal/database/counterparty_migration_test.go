package database

import (
	"testing"
)

// seedV12 заполняет БД версии 12 счетом, операцией и проведенной проводкой.
func seedV12(t *testing.T, env *testEnv, path Path) {
	t.Helper()
	old, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO currency (id, name) VALUES ('USD', 'US Dollar')`,
		`INSERT INTO settings (id, created_at, title, default_currency_id, language, code_separator, date_format,
		   time_format, decimal_separator) VALUES (1, 20260101120000, 'Old', 'USD', 'en_US', ':', 'YYYY-MM-DD', 'hh:mm:ss', '.')`,
		`INSERT INTO account_kind (id, name) VALUES ('assets', 'Assets')`,
		`INSERT INTO ledger_accounts (lft, rgt, level, code, full_code, name, currency_id, account_kind_id)
		   VALUES (1, 2, 0, '1', '1', 'Assets', 'USD', 'assets')`,
		`INSERT INTO ledger_operation (id, label) VALUES ('money_move', 'Money')`,
		`INSERT INTO ledger_batch (date_time, ledger_operation_id, posted) VALUES (20260102030405, 'money_move', 0)`,
		`INSERT INTO ledger_trans (ledger_batch_id, ledger_account_id, amount) VALUES (1, 1, 100)`,
	} {
		mustExecDB(t, env, old, q)
	}
	if err = old.Close(); err != nil {
		t.Fatal(err)
	}
}

// Миграция 13 на БД версии 12 с данными: старые счета и проводки получают NULL, справочник пуст.
func TestMigration13UpgradeFromVersion12(t *testing.T) {
	env := newTestEnv(t)
	path := buildOldDB(t, env, "v12.ledgerit", 12)
	seedV12(t, env, path)
	if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryInt("PRAGMA user_version"); got != 14 {
		t.Errorf("user_version = %d, want 14", got)
	}
	if got := env.queryStr("SELECT ifnull(counterparty_required, '<null>') FROM ledger_accounts"); got != "<null>" {
		t.Errorf("counterparty_required after upgrade = %q, want NULL", got)
	}
	if got := env.queryStr("SELECT ifnull(counterparty_id, '<null>') FROM ledger_trans"); got != "<null>" {
		t.Errorf("counterparty_id after upgrade = %q, want NULL", got)
	}
	if got := env.queryInt("SELECT count(*) FROM counterparty"); got != 0 {
		t.Errorf("counterparties after upgrade = %d, want 0", got)
	}
	// Поведение до включения признака не меняется: счет "по умолчанию" - "нет".
	acc, err := env.svc.ListAccounts(env.ctx)
	if err != nil || len(acc) != 1 || acc[0].CounterpartyRequiredEffective {
		t.Fatalf("accounts = %+v, err = %v", acc, err)
	}
	if got := env.queryInt(`SELECT count(*) FROM pragma_table_list WHERE name = 'counterparty' AND strict = 1`); got != 1 {
		t.Error("counterparty must be a STRICT table")
	}
	for _, idx := range []string{"counterparty_lft_idx", "counterparty_rgt_idx", "ledger_trans_counterparty_id_idx"} {
		if got := env.queryInt(`SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, idx); got != 1 {
			t.Errorf("index %s is missing", idx)
		}
	}
}

// Down возвращает схему версии 12 и сохраняет остальные данные.
func TestMigration13Down(t *testing.T) {
	env := newTestEnv(t)
	path := buildOldDB(t, env, "v12.ledgerit", 12)
	seedV12(t, env, path)
	if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO counterparty (lft, rgt, level, code, full_code, name) VALUES (1, 2, 0, 'C', 'C', 'Client')`,
		`UPDATE ledger_trans SET counterparty_id = 1`,
		`UPDATE ledger_accounts SET counterparty_required = 1`,
	} {
		if err := env.exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	p, err := newProvider(env.svc.DB())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.DownTo(env.ctx, 12); err != nil {
		t.Fatal(err)
	}
	if got := env.queryInt(`SELECT count(*) FROM sqlite_master WHERE name LIKE '%counterpart%'`); got != 0 {
		t.Errorf("%d counterparty objects left after Down", got)
	}
	for table, column := range map[string]string{"ledger_trans": "counterparty_id", "ledger_accounts": "counterparty_required"} {
		if got := env.queryInt(`SELECT count(*) FROM pragma_table_info(?) WHERE name = ?`, table, column); got != 0 {
			t.Errorf("%s.%s must be dropped", table, column)
		}
	}
	if got := env.queryInt(`SELECT amount FROM ledger_trans`); got != 100 {
		t.Errorf("line amount after Down = %d, want 100", got)
	}
	if got := env.queryStr(`SELECT name FROM ledger_accounts`); got != "Assets" {
		t.Errorf("account after Down = %q", got)
	}
	// Триггеры проведенных операций остались на месте.
	if got := env.queryInt(`SELECT count(*) FROM sqlite_master WHERE type = 'trigger'`); got != 5 {
		t.Errorf("triggers after Down = %d, want 5", got)
	}
	// И снова вверх.
	if _, err = p.Up(env.ctx); err != nil {
		t.Fatal(err)
	}
	if got := env.queryInt(`SELECT count(*) FROM pragma_table_info('ledger_trans') WHERE name = 'counterparty_id'`); got != 1 {
		t.Error("counterparty_id must be back after Up")
	}
}
