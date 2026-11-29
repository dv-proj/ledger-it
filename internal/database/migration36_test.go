package database

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// counterpartySchemaVersion - последняя схема со справочником контрагентов (00035): ссылки на контрагента и на набор
// аналитик стоят рядом.
const counterpartySchemaVersion = 35

// createV35 создает БД схемы 00035 с данными: контрагент, аналитика COUNTERPARTY со значением и набором, счет с
// контрагентом и набором по умолчанию, проведенная операция с проводкой по контрагенту, договор. linked - у всех ссылок
// на контрагента заполнена и ссылка на набор (перенос шага 1 выполнен); иначе у проводки набора нет. Возвращает путь.
func (e *testEnv) createV35(name string, linked bool) Path {
	e.t.Helper()
	path := e.path(name)
	db, err := openSQL(e.ctx, string(path))
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	p, err := newProvider(db)
	if err != nil {
		e.t.Fatal(err)
	}
	mustExecDB(e.t, e, db, "PRAGMA application_id = "+itoa(ApplicationID))
	if _, err = p.UpTo(e.ctx, counterpartySchemaVersion); err != nil {
		e.t.Fatal(err)
	}
	mustExecDB(e.t, e, db, "PRAGMA user_version = "+itoa(counterpartySchemaVersion))
	transSet := "NULL"
	if linked {
		transSet = "7"
	}
	for _, q := range []string{
		`INSERT INTO currency (id, symbol, name, denom) VALUES ('USD', '$', 'US Dollar', 100)`,
		`INSERT INTO settings (id, created_at, title, default_currency_id, language, code_separator, date_format,
		  time_format, decimal_separator) VALUES (1, 20260101000000, 'Home', 'USD', 'en_US', ':', 'YYYY.MM.DD', 'hh:mm:ss', ',')`,
		`INSERT INTO account_kind (id, name, sort_order) VALUES ('assets', 'Assets', 100), ('income', 'Income', 200)`,
		`INSERT INTO ledger_operation (id, label, sort_order) VALUES ('general', 'General', 100)`,
		`INSERT INTO contract_kind (id, label, sort_order) VALUES ('work', 'Work', 100)`,
		`INSERT INTO contract_state (id, label, sort_order) VALUES ('draft', 'Draft', 100)`,
		`INSERT INTO counterparty (id, lft, rgt, level, code, full_code, name) VALUES (3, 1, 2, 0, 'C', 'C', 'Client')`,
		`INSERT INTO analytic_table (id, code, name, sort_order) VALUES (5, 'COUNTERPARTY', 'Counterparty', 100)`,
		`INSERT INTO analytic_value (id, analytic_id, lft, rgt, level, code, full_code, name)
		  VALUES (6, 5, 1, 2, 0, 'C', 'COUNTERPARTY~C', 'Client')`,
		`INSERT INTO analytic_set (id, signature) VALUES (7, '5:6')`,
		`INSERT INTO analytic_set_item (set_id, analytic_id, value_id) VALUES (7, 5, 6)`,
		`INSERT INTO ledger_accounts (id, lft, rgt, level, code, full_code, name, currency_id, account_kind_id,
		  counterparty_required, default_counterparty_id, default_analytic_set_id)
		  VALUES (10, 1, 2, 0, 'A', 'A', 'Assets', 'USD', 'assets', 1, 3, 7),
		         (11, 3, 4, 0, 'B', 'B', 'Income', 'USD', 'income', NULL, NULL, NULL)`,
		// Удаленная строка оставляет счетчик AUTOINCREMENT выше максимального id: он должен сохраниться.
		`INSERT INTO ledger_accounts (id, lft, rgt, level, code, full_code, name, currency_id, account_kind_id)
		  VALUES (50, 5, 6, 0, 'X', 'X', 'Gone', 'USD', 'assets')`,
		`DELETE FROM ledger_accounts WHERE id = 50`,
		`INSERT INTO ledger_batch (id, date_time, notes, ledger_operation_id, posted) VALUES (20, 20260105100000, 'b', 'general', 0)`,
		`INSERT INTO ledger_trans (id, ledger_batch_id, ledger_account_id, currency_id, amount, counterparty_id, analytic_set_id)
		  VALUES (30, 20, 10, 'USD', 500, 3, ` + transSet + `), (31, 20, 11, 'USD', -500, NULL, NULL)`,
		`UPDATE ledger_batch SET posted = 1 WHERE id = 20`,
		`INSERT INTO contract_table (id, counterparty_id, analytic_set_id, kind_id, currency_id, note)
		  VALUES (40, 3, 7, 'work', 'USD', 'job')`,
	} {
		mustExecDB(e.t, e, db, q)
	}
	return path
}

// Миграция 00036 на БД с перенесенными ссылками: ссылки на контрагентов и справочник удалены, данные, id, счетчики
// AUTOINCREMENT, индексы и внешние ключи сохранены; наборы аналитик на месте.
func TestMigration36OnExistingDatabase(t *testing.T) {
	env := newTestEnv(t)
	path := env.createV35("v35.ledgerit", true)
	if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatalf("open: %v", err)
	}
	if got := env.queryInt("PRAGMA user_version"); got != latestSchemaVersion {
		t.Errorf("user_version = %d", got)
	}
	if n := env.queryInt(`SELECT count(*) FROM sqlite_master WHERE name LIKE '%counterparty%' OR sql LIKE '%counterparty%'`); n != 0 {
		t.Errorf("schema objects mentioning counterparty: %d", n)
	}
	for q, want := range map[string]string{
		`SELECT group_concat(id || ':' || ifnull(default_analytic_set_id, '-'), ',' ORDER BY id) FROM ledger_accounts
		  WHERE account_kind_id <> 'trading'`: "10:7,11:-",
		`SELECT group_concat(id || ':' || ledger_batch_id || ':' || amount || ':' || ifnull(analytic_set_id, '-'), ',' ORDER BY id)
		  FROM ledger_trans`: "30:20:500:7,31:20:-500:-",
		`SELECT id || ':' || analytic_set_id || ':' || kind_id || ':' || note FROM contract_table`: "40:7:work:job",
		`SELECT seq FROM sqlite_sequence WHERE name = 'ledger_accounts'`:                           "50",
		`SELECT "notnull" FROM pragma_table_info('contract_table') WHERE name = 'analytic_set_id'`: "1",
		`SELECT count(*) FROM pragma_foreign_key_check`:                                            "0",
		`PRAGMA foreign_keys`: "1",
	} {
		if got := env.queryStr(q); got != want {
			t.Errorf("%s = %q, want %q", strings.Join(strings.Fields(q), " "), got, want)
		}
	}
	// Индексы на ссылках на наборы и внешний ключ на analytic_set сохранились.
	if n := env.queryInt(`SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name LIKE '%analytic_set_id_idx'`); n != 10 {
		t.Errorf("analytic set indexes = %d, want 10", n)
	}
	if err := env.exec(`UPDATE ledger_accounts SET default_analytic_set_id = 999 WHERE id = 11`); err == nil {
		t.Error("the foreign key to analytic_set is lost")
	}
	// Проводка проведенной операции защищает набор аналитик.
	if err := env.exec(`UPDATE ledger_trans SET analytic_set_id = NULL WHERE id = 30`); err == nil {
		t.Error("the analytic set of a posted line was changed")
	}
	// Договор без набора аналитик не сохраняется.
	if err := env.exec(`INSERT INTO contract_table (analytic_set_id, kind_id, currency_id) VALUES (NULL, 'work', 'USD')`); err == nil {
		t.Error("a contract without an analytic set was saved")
	}
}

// Ссылка на контрагента без набора аналитик (перенос шага 1 не выполнен) прерывает миграцию до изменений: БД остается
// в схеме 00035 со всеми данными.
func TestMigration36GuardAborts(t *testing.T) {
	env := newTestEnv(t)
	path := env.createV35("unlinked.ledgerit", false)
	if err := env.svc.Open(env.ctx, path, Options{}); err == nil || !strings.Contains(err.Error(), "CHECK constraint failed") {
		t.Fatalf("open: err = %v, want the guard violation", err)
	}
	db, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for q, want := range map[string]int64{
		"PRAGMA user_version":                                                                            counterpartySchemaVersion,
		`SELECT max(version_id) FROM goose_db_version`:                                                   counterpartySchemaVersion,
		`SELECT count(*) FROM counterparty`:                                                              1,
		`SELECT count(*) FROM ledger_trans WHERE counterparty_id = 3`:                                    1,
		`SELECT count(*) FROM ledger_accounts WHERE default_counterparty_id = 3`:                         1,
		`SELECT count(*) FROM pragma_table_info('ledger_accounts') WHERE name = 'counterparty_required'`: 1,
	} {
		if got := queryInt(t, db, q); got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}
}

// Триггеры защиты проведенных строк защищают набор аналитик так же, как прежде контрагента: у каждой таблицы с
// проведенной строкой тестовых данных изменение analytic_set_id отклоняется.
func TestPostedRowsProtectAnalyticSet(t *testing.T) {
	env := newTestEnv(t)
	p := env.params()
	p.TestData = true
	env.create("posted.ledgerit", p, Options{})
	other := int64(env.newAnalyticSet("OTHER"))
	for table, posted := range map[string]string{
		"ledger_trans": `SELECT t.id FROM ledger_trans t JOIN ledger_batch b ON b.id = t.ledger_batch_id
		  WHERE b.posted = 1 AND t.analytic_set_id IS NOT NULL LIMIT 1`,
		"exchange_table": `SELECT id FROM exchange_table WHERE ledger_batch_id IS NOT NULL LIMIT 1`,
		"invent_journal": `SELECT id FROM invent_journal WHERE ledger_batch_id IS NOT NULL
		  AND invent_operation_id <> 'transfer' LIMIT 1`,
		"purch_table": `SELECT id FROM purch_table WHERE ledger_batch_id IS NOT NULL LIMIT 1`,
		"sales_table": `SELECT id FROM sales_table WHERE ledger_batch_id IS NOT NULL LIMIT 1`,
		"contract_trans": `SELECT t.id FROM contract_trans t JOIN contract_batch b ON b.id = t.batch_id
		  WHERE b.posted = 1 LIMIT 1`,
		"account_movement_trans": `SELECT t.id FROM account_movement_trans t JOIN account_movement_table d ON d.id = t.batch_id
		  WHERE d.ledger_batch_id IS NOT NULL LIMIT 1`,
	} {
		var id int64
		if err := env.svc.DB().QueryRowContext(env.ctx, posted).Scan(&id); err != nil {
			if err == sql.ErrNoRows {
				t.Errorf("%s: no posted rows in the test data", table)
				continue
			}
			t.Fatal(err)
		}
		// Признак обхода (перенос ссылок при удалении счета) набор аналитик не освобождает.
		for _, bypass := range []bool{false, true} {
			err := withBypass(t, env, bypass, `UPDATE `+table+` SET analytic_set_id = ? WHERE id = ?`, other, id)
			if err == nil || !strings.Contains(err.Error(), "cannot") {
				t.Errorf("%s %d (bypass %v): err = %v, want the posted protection", table, id, bypass, err)
			}
		}
	}
}

// withBypass выполняет запрос в транзакции, при bypass - с признаком обхода ledger_auto_bypass; транзакция
// откатывается.
func withBypass(t *testing.T, env *testEnv, bypass bool, q string, args ...any) error {
	t.Helper()
	tx, err := env.svc.DB().BeginTx(env.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if bypass {
		if _, err = tx.ExecContext(env.ctx, `INSERT INTO ledger_auto_bypass DEFAULT VALUES`); err != nil {
			t.Fatal(err)
		}
	}
	_, err = tx.ExecContext(env.ctx, q, args...)
	return err
}

// Аналитику и значение, наборы с которыми используются, удалить нельзя: нарушение вместо ошибки внешнего ключа;
// неиспользуемые удаляются.
func TestDeleteAnalyticInUse(t *testing.T) {
	env := newTestEnv(t)
	p := env.params()
	p.TestData = true
	env.create("inuse.ledgerit", p, Options{})
	counterparty := env.counterpartyAnalytic()
	vs, err := env.svc.DeleteAnalytic(env.ctx, counterparty)
	if err != nil || len(vs) != 1 || vs[0].Field != ledger.FieldAnalyticID || vs[0].Key != ledger.KeyAnalyticInUse {
		t.Errorf("delete analytic: violations = %+v, err = %v", vs, err)
	}
	landlord := env.analyticSetValue(env.analyticSetID(cpLandlord))
	vs, err = env.svc.DeleteAnalyticValue(env.ctx, landlord)
	if err != nil || len(vs) != 1 || vs[0].Field != ledger.FieldAnalyticID || vs[0].Key != ledger.KeyAnalyticValueInUse {
		t.Errorf("delete value: violations = %+v, err = %v", vs, err)
	}
	if n := env.queryInt(`SELECT count(*) FROM analytic_value WHERE id = ?`, int64(landlord)); n != 1 {
		t.Error("the used value was deleted")
	}
	// Значение с набором, на который никто не ссылается, удаляется вместе с набором.
	free := env.newAnalyticSet("FREE")
	value := env.analyticSetValue(free)
	if vs, err = env.svc.DeleteAnalyticValue(env.ctx, value); err != nil || len(vs) > 0 {
		t.Errorf("delete a free value: violations = %+v, err = %v", vs, err)
	}
	if n := env.queryInt(`SELECT count(*) FROM analytic_set WHERE id = ?`, int64(free)); n != 0 {
		t.Error("the set of a deleted value is left")
	}
	// Аналитика без используемых наборов удаляется.
	analytics, err := env.svc.ListAnalytics(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range analytics {
		if a.ID == counterparty {
			continue
		}
		if vs, err = env.svc.DeleteAnalytic(env.ctx, a.ID); err != nil || len(vs) > 0 {
			t.Errorf("delete unused analytic %s: violations = %+v, err = %v", a.Code, vs, err)
		}
	}
	// Тот же запрет для набора, на который ссылается только счет (набор по умолчанию).
	set := env.newAnalyticSet("ACC")
	if err = env.exec(`UPDATE ledger_accounts SET default_analytic_set_id = ? WHERE full_code = ?`, int64(set), cFood); err != nil {
		t.Fatal(err)
	}
	if vs, err = env.svc.DeleteAnalyticValue(env.ctx, env.analyticSetValue(set)); err != nil || len(vs) != 1 ||
		vs[0].Key != ledger.KeyAnalyticValueInUse {
		t.Errorf("delete the default set value: violations = %+v, err = %v", vs, err)
	}
}

// relinkCounterpartiesV35 доводит БД db до схемы 00035 и выполняет перенос шага 1 (как бывшая процедура при открытии):
// контрагенты становятся значениями аналитики COUNTERPARTY с теми же id, у каждого - набор из одного значения с тем же
// id, ссылки на набор заполняются по ссылкам на контрагента. Нужен тестам, которые откатывают схему ниже 00035 на
// данных с контрагентами и снова открывают БД.
func relinkCounterpartiesV35(t *testing.T, env *testEnv, db *sql.DB) {
	t.Helper()
	p, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.UpTo(env.ctx, counterpartySchemaVersion); err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`INSERT INTO analytic_table (code, name, sort_order)
		  SELECT 'COUNTERPARTY', 'Counterparty', ifnull(max(sort_order), 0) + 100 FROM analytic_table
		  WHERE NOT EXISTS (SELECT 1 FROM analytic_table WHERE code = 'COUNTERPARTY')`,
		`INSERT INTO analytic_value (id, analytic_id, lft, rgt, level, code, full_code, name)
		  SELECT c.id, a.id, c.lft, c.rgt, c.level, c.code, 'COUNTERPARTY~' || c.full_code, c.name
		  FROM counterparty c JOIN analytic_table a ON a.code = 'COUNTERPARTY'`,
		`INSERT INTO analytic_set (id, signature) SELECT v.id, v.analytic_id || ':' || v.id FROM analytic_value v
		  JOIN analytic_table a ON a.id = v.analytic_id WHERE a.code = 'COUNTERPARTY'`,
		`INSERT INTO analytic_set_item (set_id, analytic_id, value_id) SELECT v.id, v.analytic_id, v.id FROM analytic_value v
		  JOIN analytic_table a ON a.id = v.analytic_id WHERE a.code = 'COUNTERPARTY'`,
		`INSERT INTO ledger_auto_bypass (id) VALUES (1)`,
		`UPDATE ledger_accounts SET default_analytic_set_id = default_counterparty_id`,
	}
	for _, table := range []string{"ledger_trans", "exchange_table", "invent_journal", "purch_table", "sales_table",
		"contract_table", "contract_trans", "contract_salary_account", "account_movement_trans"} {
		stmts = append(stmts, `UPDATE `+table+` SET analytic_set_id = counterparty_id WHERE counterparty_id IS NOT NULL`)
	}
	stmts = append(stmts, `DELETE FROM ledger_auto_bypass`)
	// Признак обхода живет только внутри транзакции (отложенный внешний ключ guard).
	tx, err := db.BeginTx(env.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range stmts {
		if _, err = tx.ExecContext(env.ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
}
