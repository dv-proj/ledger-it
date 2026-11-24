package database

import (
	"database/sql"
	"reflect"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// inventEnv - БД на английском языке с обычными счетами USD (ASSET, ASSET2) и EUR (EUROS), местом хранения MAIN,
// группой GOODS с товаром и услугой.
type inventEnv struct {
	*testEnv
	usd, usd2, eur ledger.AccountID
	item, service  ledger.ItemID
	loc            int64
}

func newInventEnv(t *testing.T) *inventEnv {
	t.Helper()
	env := itemEnv(t)
	g := env.createGroup("GOODS")
	acc := func(code, cur string) ledger.AccountID {
		return env.createOK(ledger.AccountInput{Code: ledger.AccountCode(code), Name: code,
			Currency: ledger.CurrencyID(cur), Kind: ledger.KindAssets}).ID
	}
	svc := env.createItem(ledger.ItemInput{Group: g.ID, Name: "Service", Type: ledger.ItemTypeService, Unit: env.unitByCode("pcs")})
	return &inventEnv{testEnv: env, usd: acc("ASSET", "USD"), usd2: acc("ASSET2", "USD"), eur: acc("EUROS", "EUR"),
		item: env.goods(g.ID, "Goods").ID, service: svc.ID, loc: int64(env.mainLocation())}
}

// virtualAccount и tradingAccount возвращают виртуальный счет и торговый счет USD новой БД.
func (e *inventEnv) virtualAccount() int64 {
	e.t.Helper()
	return e.queryInt(`SELECT id FROM ledger_accounts WHERE is_virtual = 1 LIMIT 1`)
}

func (e *inventEnv) tradingAccount() int64 {
	e.t.Helper()
	return e.queryInt(`SELECT id FROM ledger_accounts WHERE account_kind_id = 'trading' AND is_virtual = 0 AND currency_id = 'USD'`)
}

// journal вставляет журнал поступления без счета шапки и возвращает его id.
func (e *inventEnv) journal() int64 {
	e.t.Helper()
	if err := e.exec(`INSERT INTO invent_journal (invent_operation_id, to_location_id) VALUES ('income', ?)`, e.loc); err != nil {
		e.t.Fatal(err)
	}
	return e.queryInt(`SELECT max(id) FROM invent_journal`)
}

// line вставляет строку журнала и возвращает id строки.
func (e *inventEnv) line(journal int64, item ledger.ItemID) int64 {
	e.t.Helper()
	if err := e.exec(`INSERT INTO invent_trans (invent_journal_id, item_id, qty, amount) VALUES (?, ?, 1, 1)`,
		journal, int64(item)); err != nil {
		e.t.Fatal(err)
	}
	return e.queryInt(`SELECT max(id) FROM invent_trans`)
}

// wantErr проверяет, что запрос завершился ошибкой с текстом part.
func (e *inventEnv) wantErr(name, part, q string, args ...any) {
	e.t.Helper()
	if err := e.exec(q, args...); err == nil || !strings.Contains(err.Error(), part) {
		e.t.Errorf("%s: err = %v, want %q", name, err, part)
	}
}

// post делает журнал разнесенным: операция главной книги создается под признаком обхода, как при разноске.
func (e *inventEnv) post(journal int64) {
	e.t.Helper()
	e.inTx(func(tx *sql.Tx) {
		err := withAutoBypass(e.ctx, tx, func() error {
			if _, err := tx.ExecContext(e.ctx, `INSERT INTO ledger_batch (ledger_operation_id) VALUES ('invent_income')`); err != nil {
				return err
			}
			_, err := tx.ExecContext(e.ctx, `UPDATE invent_journal SET ledger_batch_id = (SELECT max(id) FROM ledger_batch) WHERE id = ?`, journal)
			return err
		})
		if err != nil {
			e.t.Fatal(err)
		}
	})
}

func TestInventSchema(t *testing.T) {
	env := newInventEnv(t)
	for _, table := range []string{"invent_operation", "invent_journal", "invent_trans"} {
		if env.queryInt(`SELECT strict FROM pragma_table_list WHERE name = ?`, table) != 1 {
			t.Errorf("%s must be a STRICT table", table)
		}
	}
	// Все внешние ключи покрыты индексами.
	for table, cols := range map[string][]string{
		"invent_journal": {"invent_operation_id", "counterparty_id", "from_location_id", "to_location_id", "from_account_id",
			"from_currency_id", "to_account_id", "to_currency_id", "ledger_batch_id"},
		"invent_trans": {"invent_journal_id", "item_id", "ledger_account_id", "currency_id"},
		"counterparty": {"income_account_id"},
		"item_group":   {"default_ledger_account_id"},
	} {
		for _, c := range cols {
			if env.queryInt(`SELECT count(*) FROM pragma_index_list(?) l JOIN pragma_index_info(l.name) i
			  WHERE i.name = ? AND i.seqno = 0`, table, c) == 0 {
				t.Errorf("%s.%s has no index", table, c)
			}
		}
	}
	if env.queryInt(`SELECT count(*) FROM pragma_index_list('invent_journal') WHERE "unique" = 1 AND partial = 1`) != 1 {
		t.Error("partial unique index of ledger_batch_id is missing")
	}
	j := env.journal()
	if got := env.queryStr(`SELECT date_time > 20200101000000 AND note = '' AND amount_sum = 0 AND counterparty_id IS NULL
	  AND from_location_id IS NULL AND from_account_id IS NULL AND from_currency_id IS NULL AND to_account_id IS NULL
	  AND to_currency_id IS NULL AND ledger_batch_id IS NULL FROM invent_journal WHERE id = ?`, j); got != "1" {
		t.Errorf("journal defaults = %q", got)
	}
}

// Ограничения столбцов: знак по sign_mode (см. invent_sign_test.go), парность счета и валюты, составной внешний ключ, один журнал на операцию.
func TestInventConstraints(t *testing.T) {
	env := newInventEnv(t)
	j := env.journal()
	usd, eur := int64(env.usd), int64(env.eur)
	item := int64(env.item)
	for name, tc := range map[string]struct{ part, q string }{
		"negative amount":           {"sign of an inventory line", `INSERT INTO invent_trans (invent_journal_id, item_id, qty, amount) VALUES (` + itoa(j) + `, ` + itoa(item) + `, 1, -1)`},
		"negative amount_sum":       {"sign of an inventory journal", `UPDATE invent_journal SET amount_sum = -1`},
		"from account without cur":  {"CHECK", `UPDATE invent_journal SET from_account_id = ` + itoa(usd)},
		"from currency without acc": {"CHECK", `UPDATE invent_journal SET from_currency_id = 'USD'`},
		"from wrong currency":       {"FOREIGN KEY", `UPDATE invent_journal SET from_account_id = ` + itoa(usd) + `, from_currency_id = 'EUR'`},
		"to account without cur":    {"CHECK", `UPDATE invent_journal SET to_account_id = ` + itoa(usd)},
		"to currency without acc":   {"CHECK", `UPDATE invent_journal SET to_currency_id = 'USD'`},
		"to wrong currency":         {"FOREIGN KEY", `UPDATE invent_journal SET to_account_id = ` + itoa(usd) + `, to_currency_id = 'EUR'`},
		"line wrong currency": {"FOREIGN KEY", `INSERT INTO invent_trans (invent_journal_id, item_id, qty, ledger_account_id, currency_id)
		  VALUES (` + itoa(j) + `, ` + itoa(item) + `, 1, ` + itoa(eur) + `, 'USD')`},
		"line account without cur": {"CHECK", `INSERT INTO invent_trans (invent_journal_id, item_id, qty, ledger_account_id)
		  VALUES (` + itoa(j) + `, ` + itoa(item) + `, 1, ` + itoa(usd) + `)`},
		"unknown operation":     {"FOREIGN KEY", `INSERT INTO invent_journal (invent_operation_id, to_location_id) VALUES ('nope', ` + itoa(env.loc) + `)`},
		"unknown to location":   {"FOREIGN KEY", `INSERT INTO invent_journal (invent_operation_id, to_location_id) VALUES ('income', 9999)`},
		"unknown from location": {"FOREIGN KEY", `INSERT INTO invent_journal (invent_operation_id, from_location_id) VALUES ('writeoff', 9999)`},
		"unknown item":          {"FOREIGN KEY", `INSERT INTO invent_trans (invent_journal_id, item_id, qty) VALUES (` + itoa(j) + `, 9999, 1)`},
		"unknown journal":       {"FOREIGN KEY", `INSERT INTO invent_trans (invent_journal_id, item_id, qty) VALUES (9999, ` + itoa(item) + `, 1)`},
		"unknown counterparty": {"FOREIGN KEY", `INSERT INTO invent_journal (invent_operation_id, to_location_id, counterparty_id)
		  VALUES ('income', ` + itoa(env.loc) + `, 9999)`},
	} {
		env.wantErr(name, tc.part, tc.q)
	}
	// Корректные значения проходят; валюта строки равна валюте счета.
	if err := env.exec(`UPDATE invent_journal SET from_account_id = ?, from_currency_id = 'USD', to_account_id = ?,
	  to_currency_id = 'EUR', amount_sum = 500 WHERE id = ?`, usd, eur, j); err != nil {
		t.Errorf("valid header: %v", err)
	}
	// Места хранения не обязательны на уровне БД (неиспользуемые поля - NULL).
	if err := env.exec(`UPDATE invent_journal SET from_location_id = ?, to_location_id = NULL WHERE id = ?`, env.loc, j); err != nil {
		t.Errorf("from location only: %v", err)
	}
	if err := env.exec(`INSERT INTO invent_trans (invent_journal_id, item_id, qty, amount, ledger_account_id, currency_id)
	  VALUES (?, ?, 5, 100, ?, 'EUR')`, j, item, eur); err != nil {
		t.Errorf("valid line: %v", err)
	}
	// Валюту счета, на который ссылаются журнал или строка, менять нельзя (составной внешний ключ RESTRICT).
	env.wantErr("currency of header account", "FOREIGN KEY", `UPDATE ledger_accounts SET currency_id = 'EUR' WHERE id = ?`, usd)
	env.wantErr("currency of line account", "FOREIGN KEY", `UPDATE ledger_accounts SET currency_id = 'USD' WHERE id = ?`, eur)
	env.wantErr("currency of to account", "FOREIGN KEY", `UPDATE ledger_accounts SET currency_id = 'USD' WHERE id = ?`, eur)
	env.wantErr("delete from account", "FOREIGN KEY", `DELETE FROM ledger_accounts WHERE id = ?`, usd)
	// Строки удаляются вместе с журналом.
	if err := env.exec(`DELETE FROM invent_journal WHERE id = ?`, j); err != nil {
		t.Fatal(err)
	}
	if n := env.queryInt(`SELECT count(*) FROM invent_trans`); n != 0 {
		t.Errorf("lines after journal delete = %d, want 0", n)
	}
	// Один журнал на операцию главной книги.
	j1, j2 := env.journal(), env.journal()
	env.post(j1)
	env.inTx(func(tx *sql.Tx) {
		err := withAutoBypass(env.ctx, tx, func() error {
			_, e := tx.ExecContext(env.ctx, `UPDATE invent_journal SET ledger_batch_id = (SELECT ledger_batch_id FROM invent_journal
			  WHERE id = ?) WHERE id = ?`, j1, j2)
			return e
		})
		if err == nil || !strings.Contains(err.Error(), "UNIQUE") {
			t.Errorf("shared batch: err = %v, want UNIQUE", err)
		}
	})
}

// Триггеры: виртуальные и торговые счета, услуги.
func TestInventTriggers(t *testing.T) {
	env := newInventEnv(t)
	virt, trad := env.virtualAccount(), env.tradingAccount()
	if virt == 0 || trad == 0 {
		t.Fatalf("virtual = %d, trading = %d, want both", virt, trad)
	}
	j := env.journal()
	l := env.line(j, env.item)
	cp := env.newCounterparty("C1")
	g := env.createGroup("G1")
	for name, acc := range map[string]int64{"virtual": virt, "trading": trad} {
		env.wantErr(name+" from insert", "virtual or trading", `INSERT INTO invent_journal (invent_operation_id, to_location_id, from_account_id, from_currency_id)
		  VALUES ('income', ?, ?, 'USD')`, env.loc, acc)
		env.wantErr(name+" to insert", "virtual or trading", `INSERT INTO invent_journal (invent_operation_id, to_location_id, to_account_id, to_currency_id)
		  VALUES ('income', ?, ?, 'USD')`, env.loc, acc)
		env.wantErr(name+" from update", "virtual or trading", `UPDATE invent_journal SET from_account_id = ?, from_currency_id = 'USD' WHERE id = ?`, acc, j)
		env.wantErr(name+" to update", "virtual or trading", `UPDATE invent_journal SET to_account_id = ?, to_currency_id = 'USD' WHERE id = ?`, acc, j)
		env.wantErr(name+" line insert", "virtual or trading", `INSERT INTO invent_trans (invent_journal_id, item_id, qty, ledger_account_id, currency_id)
		  VALUES (?, ?, 1, ?, 'USD')`, j, int64(env.item), acc)
		env.wantErr(name+" line update", "virtual or trading", `UPDATE invent_trans SET ledger_account_id = ?, currency_id = 'USD' WHERE id = ?`, acc, l)
		env.wantErr(name+" counterparty insert", "virtual or trading", `INSERT INTO counterparty (lft, rgt, level, code, full_code, name, income_account_id)
		  VALUES (100, 101, 0, 'X', 'X', 'X', ?)`, acc)
		env.wantErr(name+" counterparty update", "virtual or trading", `UPDATE counterparty SET income_account_id = ? WHERE id = ?`, acc, int64(cp))
		env.wantErr(name+" group insert", "virtual or trading", `INSERT INTO item_group (lft, rgt, level, code, full_code, name, default_ledger_account_id)
		  VALUES (100, 101, 0, 'X', 'X', 'X', ?)`, acc)
		env.wantErr(name+" group update", "virtual or trading", `UPDATE item_group SET default_ledger_account_id = ? WHERE id = ?`, acc, int64(g.ID))
	}
	// Услуга в строке журнала.
	env.wantErr("service insert", "service", `INSERT INTO invent_trans (invent_journal_id, item_id, qty) VALUES (?, ?, 1)`, j, int64(env.service))
	env.wantErr("service update", "service", `UPDATE invent_trans SET item_id = ? WHERE id = ?`, int64(env.service), l)
	env.wantErr("item becomes service", "service", `UPDATE item SET item_type_id = 'service' WHERE id = ?`, int64(env.item))
}

// Счет, указанный в журнале, у контрагента или у группы, не становится виртуальным и торговым.
func TestInventAccountKindLock(t *testing.T) {
	env := newInventEnv(t)
	env.newCounterparty("C1")
	env.createGroup("G1")
	for name, setup := range map[string]string{
		"from":         `UPDATE invent_journal SET from_account_id = ?, from_currency_id = 'USD'`,
		"to":           `UPDATE invent_journal SET to_account_id = ?, to_currency_id = 'USD'`,
		"line":         `UPDATE invent_trans SET ledger_account_id = ?, currency_id = 'USD'`,
		"counterparty": `UPDATE counterparty SET income_account_id = ?`,
		"group":        `UPDATE item_group SET default_ledger_account_id = ?`,
	} {
		acc := env.createOK(ledger.AccountInput{Code: ledger.AccountCode("L" + name), Name: name, Currency: "USD", Kind: ledger.KindAssets}).ID
		if name == "line" {
			env.line(env.journal(), env.item)
		}
		if name == "from" || name == "to" {
			env.journal()
		}
		if err := env.exec(setup, int64(acc)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		env.wantErr(name+" virtual", "virtual or trading", `UPDATE ledger_accounts SET is_virtual = 1 WHERE id = ?`, int64(acc))
		env.wantErr(name+" trading", "virtual or trading", `UPDATE ledger_accounts SET account_kind_id = 'trading' WHERE id = ?`, int64(acc))
	}
}

// Разнесенный журнал не меняется и не удаляется, его строки тоже; обходит защиту только разноска.
func TestInventPostedProtection(t *testing.T) {
	env := newInventEnv(t)
	j := env.journal()
	l := env.line(j, env.item)
	free := env.journal() // неразнесенный журнал защитой не затронут
	env.line(free, env.item)
	env.post(j)
	id := itoa(j)
	for name, q := range map[string]string{
		"note":           `UPDATE invent_journal SET note = 'x' WHERE id = ` + id,
		"date":           `UPDATE invent_journal SET date_time = 20260101000000 WHERE id = ` + id,
		"amount sum":     `UPDATE invent_journal SET amount_sum = 5 WHERE id = ` + id,
		"unlink":         `UPDATE invent_journal SET ledger_batch_id = NULL WHERE id = ` + id,
		"relink":         `UPDATE invent_journal SET ledger_batch_id = ledger_batch_id + 1000 WHERE id = ` + id,
		"delete":         `DELETE FROM invent_journal WHERE id = ` + id,
		"insert posted":  `INSERT INTO invent_journal (invent_operation_id, to_location_id, ledger_batch_id) VALUES ('income', 1, 1)`,
		"from account":   `UPDATE invent_journal SET from_account_id = ` + itoa(int64(env.usd)) + `, from_currency_id = 'USD' WHERE id = ` + id,
		"to account":     `UPDATE invent_journal SET to_account_id = ` + itoa(int64(env.usd)) + `, to_currency_id = 'USD' WHERE id = ` + id,
		"from location":  `UPDATE invent_journal SET from_location_id = ` + itoa(env.loc) + ` WHERE id = ` + id,
		"to location":    `UPDATE invent_journal SET to_location_id = NULL WHERE id = ` + id,
		"line insert":    `INSERT INTO invent_trans (invent_journal_id, item_id, qty) VALUES (` + id + `, ` + itoa(int64(env.item)) + `, 1)`,
		"line update":    `UPDATE invent_trans SET qty = 2 WHERE id = ` + itoa(l),
		"line delete":    `DELETE FROM invent_trans WHERE id = ` + itoa(l),
		"line move":      `UPDATE invent_trans SET invent_journal_id = ` + itoa(free) + ` WHERE id = ` + itoa(l),
		"line to posted": `UPDATE invent_trans SET invent_journal_id = ` + id + ` WHERE invent_journal_id = ` + itoa(free),
	} {
		if err := env.exec(q); err == nil {
			t.Errorf("%s: expected a trigger error", name)
		}
	}
	if err := env.exec(`UPDATE invent_journal SET note = 'free' WHERE id = ?`, free); err != nil {
		t.Errorf("update of an unposted journal: %v", err)
	}
	// Под признаком обхода строки меняются, а ledger_batch_id - только отдельно и без перепривязки.
	env.inTx(func(tx *sql.Tx) {
		err := withAutoBypass(env.ctx, tx, func() error {
			if _, e := tx.ExecContext(env.ctx, `UPDATE invent_trans SET qty = 2 WHERE id = ?`, l); e != nil {
				t.Errorf("line update under the bypass: %v", e)
			}
			if _, e := tx.ExecContext(env.ctx, `UPDATE invent_journal SET ledger_batch_id = NULL, note = 'x' WHERE id = ?`, j); e == nil {
				t.Error("unlinking together with another change must fail")
			}
			if _, e := tx.ExecContext(env.ctx, `UPDATE invent_journal SET ledger_batch_id = ledger_batch_id + 1000 WHERE id = ?`, j); e == nil {
				t.Error("relinking must fail")
			}
			if _, e := tx.ExecContext(env.ctx, `UPDATE invent_journal SET ledger_batch_id = NULL WHERE id = ?`, j); e != nil {
				t.Errorf("unlinking under the bypass: %v", e)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
	if err := env.exec(`DELETE FROM invent_journal WHERE id = ?`, j); err != nil {
		t.Errorf("delete after unlinking: %v", err)
	}
}

// Строки ledger_operation и invent_operation добавляет код: на языке БД, с шагом sort_order 100.
func TestInventSeedsOnCreate(t *testing.T) {
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		t.Run(string(lang), func(t *testing.T) {
			env := newTestEnv(t)
			p := env.params()
			p.Language = lang
			env.create("a.ledgerit", p, Options{})
			want := "income=" + i18n.T(lang, "invent_operation.income") + "=100;transfer=" + i18n.T(lang, "invent_operation.transfer") + "=300;correction=" + i18n.T(lang, "invent_operation.correction") + "=400;writeoff=" + i18n.T(lang, "invent_operation.writeoff") + "=500"
			if got := env.queryStr(`SELECT group_concat(id || '=' || label || '=' || sort_order, ';') FROM invent_operation`); got != want {
				t.Errorf("invent_operation = %q, want %q", got, want)
			}
			if got := env.queryStr(`SELECT group_concat(id || '=' || sign_mode, ';') FROM (SELECT * FROM invent_operation ORDER BY sort_order)`); got !=
				"income=positive;transfer=positive;correction=signed;writeoff=negative" {
				t.Errorf("sign modes = %q", got)
			}
			if strings.Contains(want, "invent_operation.") {
				t.Error("invent operation label is not translated")
			}
			if got := env.queryStr(`SELECT label || '=' || is_auto FROM ledger_operation WHERE id = 'invent_income'`); got !=
				i18n.T(lang, "operation.invent_income")+"=1" {
				t.Errorf("ledger operation = %q", got)
			}
			if got := env.queryStr(`SELECT label || '=' || is_auto || '=' || sort_order FROM ledger_operation WHERE id = 'invent_writeoff'`); got !=
				i18n.T(lang, "operation.invent_writeoff")+"=1=600" {
				t.Errorf("writeoff ledger operation = %q", got)
			}
		})
	}
}

// При открытии БД недостающие строки добавляются, существующие и их названия не меняются.
func TestInventSeedsOnOpen(t *testing.T) {
	env := newTestEnv(t)
	path := env.create("a.ledgerit", env.params(), Options{})
	for _, q := range []string{`DELETE FROM invent_operation`, `DELETE FROM ledger_operation WHERE id IN ('invent_income', 'invent_transfer', 'invent_correction', 'invent_writeoff')`} {
		if err := env.exec(q); err != nil {
			t.Fatal(err)
		}
	}
	reopen := func() {
		t.Helper()
		if err := env.svc.Close(); err != nil {
			t.Fatal(err)
		}
		if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
			t.Fatal(err)
		}
	}
	reopen()
	if env.queryInt(`SELECT count(*) FROM invent_operation WHERE id = 'income' AND label = 'Receipt' AND sort_order = 100`) != 1 ||
		env.queryInt(`SELECT count(*) FROM ledger_operation WHERE id = 'invent_income' AND is_auto = 1 AND sort_order = 300`) != 1 ||
		env.queryInt(`SELECT count(*) FROM invent_operation WHERE id = 'writeoff' AND label = 'Writeoff' AND sort_order = 500`) != 1 ||
		env.queryInt(`SELECT count(*) FROM ledger_operation WHERE id = 'invent_writeoff' AND is_auto = 1 AND sort_order = 600`) != 1 ||
		env.queryInt(`SELECT count(*) FROM invent_operation WHERE id = 'correction' AND label = 'Correction' AND sort_order = 400`) != 1 ||
		env.queryInt(`SELECT count(*) FROM ledger_operation WHERE id = 'invent_correction' AND is_auto = 1 AND sort_order = 500`) != 1 ||
		env.queryInt(`SELECT count(*) FROM invent_operation WHERE id = 'transfer' AND label = 'Transfer' AND sort_order = 300`) != 1 ||
		env.queryInt(`SELECT count(*) FROM ledger_operation WHERE id = 'invent_transfer' AND is_auto = 1 AND sort_order = 400`) != 1 {
		t.Error("operations are not added on open")
	}
	if err := env.exec(`UPDATE invent_operation SET label = 'Custom ' || id`); err != nil {
		t.Fatal(err)
	}
	reopen()
	if got := env.queryStr(`SELECT group_concat(label) FROM invent_operation`); got != "Custom correction,Custom income,Custom transfer,Custom writeoff" || env.queryInt(`SELECT count(*) FROM invent_operation`) != 4 {
		t.Errorf("invent_operation after reopen = %q", got)
	}
}

// createV19 создает БД схемы предыдущей версии (до складского журнала).
func (e *testEnv) createV19(name string) Path {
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
	if _, err = p.UpTo(e.ctx, 19); err != nil {
		e.t.Fatal(err)
	}
	mustExecDB(e.t, e, db, "PRAGMA user_version = 19")
	mustExecDB(e.t, e, db, `INSERT INTO currency (id, symbol, name, denom) VALUES ('USD', '$', 'US Dollar', 100)`)
	mustExecDB(e.t, e, db, `INSERT INTO settings (id, created_at, title, default_currency_id, language, code_separator,
	  date_format, time_format, decimal_separator) VALUES (1, 20260101000000, 'Home', 'USD', 'ru_RU', ':', 'YYYY.MM.DD',
	  'hh:mm:ss', ',')`)
	mustExecDB(e.t, e, db, `INSERT INTO counterparty (lft, rgt, level, code, full_code, name) VALUES (1, 2, 0, 'C', 'C', 'Contractor')`)
	mustExecDB(e.t, e, db, `INSERT INTO item_group (lft, rgt, level, code, full_code, name) VALUES (1, 2, 0, 'G', 'G', 'Group')`)
	return path
}

func TestMigration20OnExistingDatabase(t *testing.T) {
	env := newTestEnv(t)
	path := env.createV19("old.ledgerit")
	if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatalf("open: %v", err)
	}
	if got := env.queryInt("PRAGMA user_version"); got != latestSchemaVersion {
		t.Errorf("user_version = %d", got)
	}
	// Названия - на языке БД (ru_RU), новая операция главной книги автоматическая.
	if got := env.queryStr(`SELECT label FROM invent_operation WHERE id = 'income'`); got != "Поступление" {
		t.Errorf("invent operation label = %q", got)
	}
	if got := env.queryStr(`SELECT label || '=' || is_auto FROM ledger_operation WHERE id = 'invent_income'`); got != "Поступление товаров=1" {
		t.Errorf("ledger operation = %q", got)
	}
	// Старые данные получили пустые счета по умолчанию.
	cs, err := env.svc.ListCounterparties(env.ctx)
	if err != nil || len(cs) != 1 || cs[0].IncomeAccount.ID != 0 || cs[0].IncomeAccountEffective.ID != 0 {
		t.Errorf("counterparties = %+v, err = %v", cs, err)
	}
	gs, err := env.svc.ListItemGroups(env.ctx)
	if err != nil || len(gs) != 1 || gs[0].DefaultAccount.ID != 0 || gs[0].DefaultAccountEffective.ID != 0 {
		t.Errorf("item groups = %+v, err = %v", gs, err)
	}
	if env.queryInt(`SELECT count(*) FROM invent_journal`)+env.queryInt(`SELECT count(*) FROM invent_trans`) != 0 {
		t.Error("new tables must be empty")
	}
}

// ref возвращает краткие сведения о счете для сравнения; пустой fullCode - счет не задан.
func ref(id ledger.AccountID, fullCode string) ledger.AccountRef {
	if fullCode == "" {
		return ledger.AccountRef{}
	}
	return ledger.AccountRef{ID: id, FullCode: fullCode, Name: fullCode}
}

// Счет источника поступлений контрагента: свое значение, иначе ближайшего предка.
func TestCounterpartyIncomeAccountInheritance(t *testing.T) {
	env := newInventEnv(t)
	root := env.createCounterparty(ledger.CounterpartyInput{Code: "R", Name: "R"})
	mid := env.createCounterparty(ledger.CounterpartyInput{Parent: root.ID, Code: "M", Name: "M"})
	leaf := env.createCounterparty(ledger.CounterpartyInput{Parent: mid.ID, Code: "L", Name: "L"})
	other := env.createCounterparty(ledger.CounterpartyInput{Code: "O", Name: "O"})
	check := func(step string, want map[string][2]ledger.AccountRef) {
		t.Helper()
		got := env.counterparties()
		for fc, w := range want {
			if got[fc].IncomeAccount != w[0] || got[fc].IncomeAccountEffective != w[1] {
				t.Errorf("%s: %s = own %+v, effective %+v, want %+v", step, fc, got[fc].IncomeAccount, got[fc].IncomeAccountEffective, w)
			}
		}
	}
	none := ledger.AccountRef{}
	usd, usd2 := ref(env.usd, "ASSET"), ref(env.usd2, "ASSET2")
	check("none", map[string][2]ledger.AccountRef{"R": {none, none}, "R~M": {none, none}, "R~M~L": {none, none}, "O": {none, none}})

	set := func(c ledger.Counterparty, acc ledger.AccountID) ledger.Counterparty {
		in := env.counterpartyInput(env.counterpartyByID(c.ID).FullCode)
		in.IncomeAccount = acc
		return env.updateCounterparty(c.ID, in)
	}
	got := set(root, env.usd)
	if got.IncomeAccount != usd || got.IncomeAccountEffective != usd {
		t.Errorf("update result = %+v / %+v, want %+v", got.IncomeAccount, got.IncomeAccountEffective, usd)
	}
	check("parent", map[string][2]ledger.AccountRef{"R": {usd, usd}, "R~M": {none, usd}, "R~M~L": {none, usd}, "O": {none, none}})
	set(leaf, env.usd2)
	check("own", map[string][2]ledger.AccountRef{"R": {usd, usd}, "R~M": {none, usd}, "R~M~L": {usd2, usd2}})
	set(mid, env.usd2)
	set(leaf, 0)
	check("nearest ancestor", map[string][2]ledger.AccountRef{"R~M": {usd2, usd2}, "R~M~L": {none, usd2}})
	// Перенос поддерева меняет действующее значение.
	in := env.counterpartyInput("R~M")
	in.Parent = other.ID
	env.updateCounterparty(mid.ID, in)
	check("moved", map[string][2]ledger.AccountRef{"O~M": {usd2, usd2}, "O~M~L": {none, usd2}})
	set(mid, 0)
	check("cleared", map[string][2]ledger.AccountRef{"O~M": {none, none}, "O~M~L": {none, none}, "R": {usd, usd}})
	if n := env.queryInt(`SELECT count(*) FROM counterparty WHERE income_account_id = 0`); n != 0 {
		t.Errorf("zero stored instead of NULL: %d", n)
	}
	// Создание сразу со счетом.
	c := env.createCounterparty(ledger.CounterpartyInput{Code: "N", Name: "N", IncomeAccount: env.eur})
	if c.IncomeAccount.ID != env.eur || c.IncomeAccount.FullCode != "EUROS" || c.IncomeAccountEffective != c.IncomeAccount {
		t.Errorf("created = %+v / %+v", c.IncomeAccount, c.IncomeAccountEffective)
	}
}

func TestCounterpartyIncomeAccountViolations(t *testing.T) {
	env := newInventEnv(t)
	c := env.newCounterparty("C")
	before := env.counterpartyDump()
	for name, tc := range map[string]struct {
		acc int64
		key string
	}{
		"unknown": {9999, ledger.KeyCounterpartyIncomeAccountUnknown},
		"virtual": {env.virtualAccount(), ledger.KeyCounterpartyIncomeAccountInvalid},
		"trading": {env.tradingAccount(), ledger.KeyCounterpartyIncomeAccountInvalid},
	} {
		in := ledger.CounterpartyInput{Code: "X", Name: "X", IncomeAccount: ledger.AccountID(tc.acc)}
		_, vs, err := env.svc.CreateCounterparty(env.ctx, in)
		want := [][2]string{{"income_account_id", tc.key}}
		if err != nil || !reflect.DeepEqual(violationPairs(vs), want) || vs[0].Params["id"] != itoa(tc.acc) {
			t.Errorf("%s create: violations = %+v, err = %v", name, vs, err)
		}
		in = env.counterpartyInput("C")
		in.IncomeAccount = ledger.AccountID(tc.acc)
		_, vs, err = env.svc.UpdateCounterparty(env.ctx, c, in)
		if err != nil || !reflect.DeepEqual(violationPairs(vs), want) {
			t.Errorf("%s update: violations = %+v, err = %v", name, vs, err)
		}
	}
	if after := env.counterpartyDump(); after != before {
		t.Errorf("counterparties changed after rejected saves:\nbefore %s\nafter  %s", before, after)
	}
	// Нарушения собираются вместе с остальными.
	_, vs, _ := env.svc.CreateCounterparty(env.ctx, ledger.CounterpartyInput{Code: "", Name: "", IncomeAccount: 9999})
	if len(vs) != 3 {
		t.Errorf("violations = %+v, want 3", vs)
	}
}

// Счет учета по умолчанию группы номенклатуры: свое значение, иначе ближайшего предка.
func TestItemGroupDefaultAccountInheritance(t *testing.T) {
	env := newInventEnv(t)
	root := env.group(0, "R")
	mid := env.group(root.ID, "M")
	leaf := env.group(mid.ID, "L")
	other := env.group(0, "O")
	check := func(step string, want map[string][2]ledger.AccountRef) {
		t.Helper()
		list, err := env.svc.ListItemGroups(env.ctx)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]ledger.ItemGroup{}
		for _, g := range list {
			got[g.FullCode] = g
		}
		for fc, w := range want {
			if got[fc].DefaultAccount != w[0] || got[fc].DefaultAccountEffective != w[1] {
				t.Errorf("%s: %s = own %+v, effective %+v, want %+v", step, fc, got[fc].DefaultAccount, got[fc].DefaultAccountEffective, w)
			}
		}
	}
	set := func(g ledger.ItemGroup, parent ledger.ItemGroupID, acc ledger.AccountID) ledger.ItemGroup {
		t.Helper()
		res, vs, err := env.svc.UpdateItemGroup(env.ctx, g.ID, ledger.ItemGroupInput{Parent: parent, Code: g.Code, Name: g.Name, DefaultAccount: acc})
		if err != nil || len(vs) > 0 {
			t.Fatalf("update item group %s: %+v, %v", g.FullCode, vs, err)
		}
		return res
	}
	none := ledger.AccountRef{}
	usd, usd2 := ref(env.usd, "ASSET"), ref(env.usd2, "ASSET2")
	check("none", map[string][2]ledger.AccountRef{"R": {none, none}, "R~M": {none, none}, "R~M~L": {none, none}})
	if got := set(root, 0, env.usd); got.DefaultAccount != usd || got.DefaultAccountEffective != usd {
		t.Errorf("update result = %+v / %+v", got.DefaultAccount, got.DefaultAccountEffective)
	}
	check("parent", map[string][2]ledger.AccountRef{"R": {usd, usd}, "R~M": {none, usd}, "R~M~L": {none, usd}, "O": {none, none}})
	set(leaf, mid.ID, env.usd2)
	check("own", map[string][2]ledger.AccountRef{"R~M~L": {usd2, usd2}, "R~M": {none, usd}})
	set(mid, root.ID, env.usd2)
	set(leaf, mid.ID, 0)
	check("nearest ancestor", map[string][2]ledger.AccountRef{"R~M": {usd2, usd2}, "R~M~L": {none, usd2}})
	set(mid, other.ID, env.usd2)
	check("moved", map[string][2]ledger.AccountRef{"O~M": {usd2, usd2}, "O~M~L": {none, usd2}})
	set(mid, other.ID, 0)
	check("cleared", map[string][2]ledger.AccountRef{"O~M": {none, none}, "O~M~L": {none, none}, "R": {usd, usd}})
	g, vs, err := env.svc.CreateItemGroup(env.ctx, ledger.ItemGroupInput{Code: "N", Name: "N", DefaultAccount: env.eur})
	if err != nil || len(vs) > 0 || g.DefaultAccount.FullCode != "EUROS" || g.DefaultAccountEffective != g.DefaultAccount {
		t.Errorf("created = %+v, %+v, %v", g, vs, err)
	}
}

func TestItemGroupDefaultAccountViolations(t *testing.T) {
	env := newInventEnv(t)
	g := env.group(0, "G")
	before := strings.Join(env.groupTree(), "|")
	for name, tc := range map[string]struct {
		acc int64
		key string
	}{
		"unknown": {9999, ledger.KeyItemGroupDefaultAccountUnknown},
		"virtual": {env.virtualAccount(), ledger.KeyItemGroupDefaultAccountInvalid},
		"trading": {env.tradingAccount(), ledger.KeyItemGroupDefaultAccountInvalid},
	} {
		want := [][2]string{{"default_account_id", tc.key}}
		in := ledger.ItemGroupInput{Code: "X", Name: "X", DefaultAccount: ledger.AccountID(tc.acc)}
		_, vs, err := env.svc.CreateItemGroup(env.ctx, in)
		if err != nil || !reflect.DeepEqual(violationPairs(vs), want) || vs[0].Params["id"] != itoa(tc.acc) {
			t.Errorf("%s create: violations = %+v, err = %v", name, vs, err)
		}
		in.Code = "G"
		_, vs, err = env.svc.UpdateItemGroup(env.ctx, g.ID, in)
		if err != nil || !reflect.DeepEqual(violationPairs(vs), want) {
			t.Errorf("%s update: violations = %+v, err = %v", name, vs, err)
		}
	}
	if after := strings.Join(env.groupTree(), "|"); after != before {
		t.Errorf("groups changed after rejected saves: %s -> %s", before, after)
	}
}

// Счет источника поступлений и счет учета по умолчанию нельзя удалить: нарушение с полным кодом первого
// контрагента или группы (по порядку обхода дерева), а не ошибка внешнего ключа.
func TestDeleteAccountUsedAsDefault(t *testing.T) {
	env := newInventEnv(t)
	acc := env.createOK(ledger.AccountInput{Code: "DEL", Name: "DEL", Currency: "USD", Kind: ledger.KindAssets}).ID
	free := env.createOK(ledger.AccountInput{Code: "FREE", Name: "FREE", Currency: "USD", Kind: ledger.KindAssets}).ID
	c1 := env.createCounterparty(ledger.CounterpartyInput{Code: "C1", Name: "C1"})
	env.createCounterparty(ledger.CounterpartyInput{Parent: c1.ID, Code: "C2", Name: "C2", IncomeAccount: acc})
	env.createCounterparty(ledger.CounterpartyInput{Code: "C0", Name: "C0", IncomeAccount: acc})
	g1 := env.group(0, "G1")
	if _, vs, err := env.svc.CreateItemGroup(env.ctx, ledger.ItemGroupInput{Parent: g1.ID, Code: "G2", Name: "G2", DefaultAccount: acc}); err != nil || len(vs) > 0 {
		t.Fatalf("create group: %+v, %v", vs, err)
	}
	vs, err := env.svc.DeleteAccount(env.ctx, acc)
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if len(vs) != 2 || vs[0].Field != "id" || vs[0].Key != "error.account_income_of_counterparty" || vs[0].Params["full_code"] != "C1~C2" ||
		vs[1].Field != "id" || vs[1].Key != "error.account_default_of_item_group" || vs[1].Params["full_code"] != "G1~G2" {
		t.Errorf("violations = %+v", vs)
	}
	if env.queryInt(`SELECT count(*) FROM ledger_accounts WHERE id = ?`, int64(acc)) != 1 {
		t.Error("the account was deleted")
	}
	// Счет, не заданный нигде, удаляется; после снятия значений удаляется и использованный.
	if vs, err = env.svc.DeleteAccount(env.ctx, free); err != nil || len(vs) > 0 {
		t.Errorf("delete free account: %+v, %v", vs, err)
	}
	if err = env.exec(`UPDATE counterparty SET income_account_id = NULL`); err != nil {
		t.Fatal(err)
	}
	vs, _ = env.svc.DeleteAccount(env.ctx, acc)
	if len(vs) != 1 || vs[0].Key != "error.account_default_of_item_group" {
		t.Errorf("violations after clearing counterparties = %+v", vs)
	}
	if err = env.exec(`UPDATE item_group SET default_ledger_account_id = NULL`); err != nil {
		t.Fatal(err)
	}
	if vs, err = env.svc.DeleteAccount(env.ctx, acc); err != nil || len(vs) > 0 {
		t.Errorf("delete after clearing: %+v, %v", vs, err)
	}
}

// Переводы нарушений есть во всех языках и содержат свои параметры.
func TestInventViolationTexts(t *testing.T) {
	keys := map[string]string{
		ledger.KeyCounterpartyIncomeAccountUnknown: "{id}", ledger.KeyItemGroupDefaultAccountUnknown: "{id}",
		ledger.KeyAccountIncomeOfCounterparty: "{full_code}", ledger.KeyAccountDefaultOfItemGroup: "{full_code}",
		ledger.KeyCounterpartyIncomeAccountInvalid: "", ledger.KeyItemGroupDefaultAccountInvalid: "",
	}
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		for key, param := range keys {
			if got := i18n.T(lang, key); got == key || !strings.Contains(got, param) {
				t.Errorf("%s %s = %q", lang, key, got)
			}
		}
	}
}
