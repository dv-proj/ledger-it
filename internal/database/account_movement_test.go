package database

import (
	"errors"
	"reflect"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// amEnv - БД инвентарных тестов (счета ASSET, ASSET2 в USD, EUROS в EUR) со счетами расходов в USD: EXPD (ведется по
// контрагентам, контрагент по умолчанию DEF), EXPN (ведется по контрагентам, без умолчания), EXPF (не ведется) и
// контрагентами DEF и OTH.
type amEnv struct {
	*inventEnv
	def, oth         ledger.CounterpartyID
	expD, expN, expF ledger.AccountID
}

func newAMEnv(t *testing.T) *amEnv {
	t.Helper()
	env := newInventEnv(t)
	def, oth := env.newCounterparty("DEF"), env.newCounterparty("OTH")
	acc := func(code string, req ledger.CounterpartyRequirement, cp ledger.CounterpartyID) ledger.AccountID {
		return env.createOK(ledger.AccountInput{Code: ledger.AccountCode(code), Name: code, Currency: "USD", Kind: ledger.KindExpenses,
			CounterpartyRequired: req, DefaultCounterparty: cp}).ID
	}
	return &amEnv{inventEnv: env, def: def, oth: oth, expD: acc("EXPD", ledger.RequirementYes, def),
		expN: acc("EXPN", ledger.RequirementYes, 0), expF: acc("EXPF", ledger.RequirementNo, oth)}
}

// in возвращает документ по счету ASSET (USD) с переданными строками.
func (e *amEnv) in(lines ...ledger.AccountMovementLineInput) ledger.AccountMovementInput {
	return ledger.AccountMovementInput{DateTime: inventDT, Note: "statement", AccountID: e.usd, Lines: lines}
}

func amLn(acc ledger.AccountID, amount ledger.Amount, cp ledger.CounterpartyID, note string) ledger.AccountMovementLineInput {
	return ledger.AccountMovementLineInput{AccountID: acc, Amount: amount, CounterpartyID: cp, Note: note}
}

func (e *amEnv) newAM(in ledger.AccountMovementInput) ledger.AccountMovementTable {
	e.t.Helper()
	d, vs, err := e.svc.CreateAccountMovement(e.ctx, in)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create account movement: violations = %+v, err = %v", vs, err)
	}
	return d
}

func (e *amEnv) postAM(id ledger.AccountMovementID) ledger.AccountMovementTable {
	e.t.Helper()
	d, vs, err := e.svc.PostAccountMovement(e.ctx, id)
	if err != nil || len(vs) > 0 || !d.Posted || d.BatchID == 0 {
		e.t.Fatalf("post account movement %d: %+v, violations = %+v, err = %v", id, d, vs, err)
	}
	return d
}

// amBalance возвращает остаток счета.
func (e *amEnv) amBalance(id ledger.AccountID) int64 {
	e.t.Helper()
	return e.queryInt(`SELECT balance FROM ledger_accounts WHERE id = ?`, int64(id))
}

// amDump - снимок документов, строк, операций и остатков для проверки "ничего не изменилось".
func (e *amEnv) amDump() string {
	return e.queryStr(`SELECT ifnull(group_concat(x, ';'), '') FROM (
	  SELECT 'd' || id || '|' || date_time || '|' || note || '|' || account_id || '|' || currency_id || '|' || ifnull(ledger_batch_id, 'N') AS x
	  FROM account_movement_table
	  UNION ALL SELECT 'l' || id || '|' || batch_id || '|' || line_no || '|' || ifnull(account_id, 'N') || '|' || amount || '|' ||
	    ifnull(counterparty_id, 'N') || '|' || note FROM account_movement_trans
	  UNION ALL SELECT 'b' || id || '|' || posted FROM ledger_batch
	  UNION ALL SELECT 'a' || id || '|' || balance FROM ledger_accounts WHERE balance <> 0
	  ORDER BY 1)`)
}

func amFields(vs []ledger.Violation) [][2]string {
	res := make([][2]string, len(vs))
	for i, v := range vs {
		res[i] = [2]string{v.Field, v.Key}
	}
	return res
}

// Схема: таблицы STRICT, составные ключи валюты, примечание проводки, тип операции добавлен кодом.
func TestAccountMovementSchema(t *testing.T) {
	env := newAMEnv(t)
	for _, table := range []string{"account_movement_table", "account_movement_trans"} {
		if got := env.queryInt(`SELECT count(*) FROM pragma_table_list WHERE name = ? AND strict = 1`, table); got != 1 {
			t.Errorf("%s must be a STRICT table", table)
		}
	}
	if got := env.queryInt(`SELECT count(*) FROM pragma_foreign_key_list('account_movement_trans') WHERE "table" = 'account_movement_table'`); got != 2 {
		t.Errorf("line -> header composite key columns = %d, want 2", got)
	}
	if got := env.queryInt(`SELECT count(*) FROM pragma_foreign_key_list('account_movement_table') WHERE "table" = 'ledger_accounts'`); got != 2 {
		t.Errorf("header -> account composite key columns = %d, want 2", got)
	}
	if got := env.queryStr(`SELECT "notnull" || ':' || dflt_value FROM pragma_table_info('ledger_trans') WHERE name = 'note'`); got != "1:''" {
		t.Errorf("ledger_trans.note = %q", got)
	}
	if got := env.queryStr(`SELECT is_auto || '|' || sort_order || '|' || label FROM ledger_operation WHERE id = 'account_movement'`); got !=
		"1|1600|"+i18n.T("en_US", "operation.account_movement") {
		t.Errorf("operation = %q", got)
	}
}

// Миграция 00024 на БД версии 23 с данными: проводки получают пустое примечание, данные не теряются; Down убирает
// таблицы и столбец, восстанавливает триггер 00023 и допускает повторное применение.
func TestMigration24OnExistingData(t *testing.T) {
	env := newTestEnv(t)
	path := env.path("old.ledgerit")
	db, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	p, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}
	mustExecDB(t, env, db, "PRAGMA application_id = "+itoa(ApplicationID))
	if _, err = p.UpTo(env.ctx, 23); err != nil {
		t.Fatal(err)
	}
	mustExecDB(t, env, db, "PRAGMA user_version = 23")
	mustExecDB(t, env, db, `INSERT INTO currency (id, symbol, name, denom) VALUES ('USD', '$', 'US Dollar', 100)`)
	mustExecDB(t, env, db, `INSERT INTO settings (id, created_at, title, default_currency_id, language, code_separator,
	  date_format, time_format, decimal_separator) VALUES (1, 20260101000000, 'Home', 'USD', 'en_US', ':', 'YYYY.MM.DD',
	  'hh:mm:ss', ',')`)
	mustExecDB(t, env, db, `INSERT INTO ledger_operation (id, label, sort_order) VALUES ('general', 'General', 100)`)
	mustExecDB(t, env, db, `INSERT INTO ledger_batch (id, date_time, notes, ledger_operation_id, posted) VALUES (1, 20260101000000, 'draft', 'general', 0)`)
	mustExecDB(t, env, db, `INSERT INTO ledger_trans (ledger_batch_id, amount, qty) VALUES (1, 700, 3)`)
	mustExecDB(t, env, db, `INSERT INTO ledger_batch (id, date_time, notes, ledger_operation_id, posted) VALUES (2, 20260102000000, 'posted', 'general', 0)`)
	mustExecDB(t, env, db, `INSERT INTO ledger_trans (ledger_batch_id, amount) VALUES (2, 900)`)
	mustExecDB(t, env, db, `INSERT INTO ledger_trans (ledger_batch_id, amount) VALUES (2, -900)`)
	mustExecDB(t, env, db, `UPDATE ledger_batch SET posted = 1 WHERE id = 2`)
	dump := `SELECT group_concat(b.id || '/' || b.notes || '/' || b.posted || '/' || t.id || '/' || t.amount || '/' || t.qty, ';')
	  FROM ledger_batch b JOIN ledger_trans t ON t.ledger_batch_id = b.id ORDER BY t.id`
	var before string
	if err = db.QueryRowContext(env.ctx, dump).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}

	if err = env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatalf("open: %v", err)
	}
	if got := env.queryInt("PRAGMA user_version"); got != latestSchemaVersion {
		t.Errorf("user_version = %d", got)
	}
	if got := env.queryStr(dump); got != before {
		t.Errorf("lines after migration = %q, want %q", got, before)
	}
	if got := env.queryStr(`SELECT group_concat('[' || note || ']') FROM ledger_trans`); got != "[],[],[]" {
		t.Errorf("notes of existing lines = %q", got)
	}
	if got := env.queryStr(`SELECT is_auto || '|' || label FROM ledger_operation WHERE id = 'account_movement'`); got != "1|Account movement" {
		t.Errorf("seeded operation = %q", got)
	}
	// Проводка проведенной операции по-прежнему защищена, в том числе ее примечание.
	if err = env.exec(`UPDATE ledger_trans SET note = 'x' WHERE ledger_batch_id = 2`); err == nil {
		t.Error("the note of a posted line must not change")
	}
	if err = env.exec(`UPDATE ledger_trans SET note = 'memo' WHERE ledger_batch_id = 1`); err != nil {
		t.Errorf("the note of a draft line must change: %v", err)
	}
	if err = env.svc.Close(); err != nil {
		t.Fatal(err)
	}

	// Down до 23 и снова Up.
	if db, err = openSQL(env.ctx, string(path)); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if p, err = newProvider(db); err != nil {
		t.Fatal(err)
	}
	if _, err = p.DownTo(env.ctx, 23); err != nil {
		t.Fatal(err)
	}
	left := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE name LIKE 'account\_movement\_%' ESCAPE '\'`)
	col := queryInt(t, db, `SELECT count(*) FROM pragma_table_info('ledger_trans') WHERE name = 'note'`)
	kind := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE name = 'invent_account_kind_update'
	  AND sql NOT LIKE '%account_movement%' AND sql LIKE '%contract_loan_amend%'`)
	if left != 0 || col != 0 || kind != 1 {
		t.Errorf("objects left after Down: %d, note column: %d, old trigger restored: %d", left, col, kind)
	}
	var after string
	if err = db.QueryRowContext(env.ctx, dump).Scan(&after); err != nil || after != before {
		t.Errorf("lines after Down = %q, %v, want %q", after, err, before)
	}
	if _, err = p.UpTo(env.ctx, 24); err != nil {
		t.Fatalf("up again: %v", err)
	}
}

// Создание, чтение, изменение (строки заменяются целиком, счет шапки меняется), список с фильтрами и удаление.
func TestAccountMovementCreateUpdateDeleteList(t *testing.T) {
	env := newAMEnv(t)
	d := env.newAM(env.in(amLn(env.usd2, 300, 0, "in"), amLn(0, -50, env.oth, "draft line"), amLn(env.expF, -70, env.oth, "")))
	if d.ID == 0 || d.DateTime != inventDT || d.Note != "statement" || d.Account.ID != env.usd || d.Account.Currency.ID != "USD" ||
		d.Posted || d.BatchID != 0 || len(d.Lines) != 3 {
		t.Fatalf("created = %+v", d)
	}
	l := d.Lines
	if l[0].Account.ID != env.usd2 || l[0].Account.Currency.ID != "USD" || l[0].Amount != 300 || l[0].Note != "in" ||
		l[1].Account.ID != 0 || l[1].Amount != -50 || l[1].Counterparty.ID != env.oth || l[1].Counterparty.Name != "Name OTH" ||
		l[2].Account.ID != env.expF || l[2].Amount != -70 {
		t.Errorf("lines = %+v", l)
	}
	if tot, err := d.Totals(); err != nil || tot != (ledger.AccountMovementTotals{Income: 300, Expense: 120, Saldo: 180}) {
		t.Errorf("totals = %+v, %v", tot, err)
	}
	if got := env.queryStr(`SELECT group_concat(line_no || ':' || currency_id) FROM (SELECT * FROM account_movement_trans ORDER BY id)`); got !=
		"1:USD,2:USD,3:USD" {
		t.Errorf("stored lines = %q", got)
	}
	// Текущий момент вместо нулевой даты.
	now2 := env.newAM(ledger.AccountMovementInput{AccountID: env.usd2, Lines: []ledger.AccountMovementLineInput{amLn(env.expF, 1, 0, "")}})
	if !ledger.ValidDateTime(now2.DateTime) {
		t.Errorf("default date-time = %d", now2.DateTime)
	}

	upd, vs, err := env.svc.UpdateAccountMovement(env.ctx, d.ID, ledger.AccountMovementInput{DateTime: inventDT + 100, Note: "new",
		AccountID: env.usd2, Lines: []ledger.AccountMovementLineInput{amLn(env.usd, -10, 0, "back")}})
	if err != nil || len(vs) > 0 || upd.Account.ID != env.usd2 || upd.Note != "new" || len(upd.Lines) != 1 ||
		upd.Lines[0].Account.ID != env.usd || upd.Lines[0].Note != "back" {
		t.Fatalf("updated = %+v, %v, %v", upd, vs, err)
	}
	// Смена валюты документа: строки без счета принимают новую валюту.
	eurDoc, vs, err := env.svc.UpdateAccountMovement(env.ctx, d.ID, ledger.AccountMovementInput{DateTime: inventDT, AccountID: env.eur,
		Lines: []ledger.AccountMovementLineInput{amLn(0, 5, 0, "")}})
	if err != nil || len(vs) > 0 || eurDoc.Account.Currency.ID != "EUR" ||
		env.queryStr(`SELECT currency_id FROM account_movement_trans WHERE batch_id = ?`, int64(d.ID)) != "EUR" {
		t.Fatalf("currency change = %+v, %v, %v", eurDoc, vs, err)
	}
	got, err := env.svc.GetAccountMovement(env.ctx, d.ID)
	if err != nil || !reflect.DeepEqual(got, eurDoc) {
		t.Errorf("get = %+v, %v, want %+v", got, err, eurDoc)
	}
	posted := env.postAM(env.newAM(env.in(amLn(env.expF, 1, 0, ""))).ID)

	ids := func(f ledger.AccountMovementFilter) []ledger.AccountMovementID {
		t.Helper()
		list, lerr := env.svc.ListAccountMovements(env.ctx, f)
		if lerr != nil {
			t.Fatal(lerr)
		}
		res := []ledger.AccountMovementID{}
		for _, x := range list {
			res = append(res, x.ID)
		}
		return res
	}
	for name, tc := range map[string]struct {
		f    ledger.AccountMovementFilter
		want []ledger.AccountMovementID
	}{
		"all (date desc, id desc)": {ledger.AccountMovementFilter{}, []ledger.AccountMovementID{now2.ID, posted.ID, d.ID}},
		"account":                  {ledger.AccountMovementFilter{Account: env.usd}, []ledger.AccountMovementID{posted.ID}},
		"posted":                   {ledger.AccountMovementFilter{Posted: ledger.PostedYes}, []ledger.AccountMovementID{posted.ID}},
		"not posted":               {ledger.AccountMovementFilter{Posted: ledger.PostedNo}, []ledger.AccountMovementID{now2.ID, d.ID}},
		"dates":                    {ledger.AccountMovementFilter{DateFrom: inventDT, DateTo: inventDT}, []ledger.AccountMovementID{posted.ID, d.ID}},
		"number":                   {ledger.AccountMovementFilter{Number: " " + itoa(int64(posted.ID)) + " "}, []ledger.AccountMovementID{posted.ID}},
		"no number":                {ledger.AccountMovementFilter{Number: "x"}, []ledger.AccountMovementID{}},
	} {
		if got := ids(tc.f); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}

	if vs, err = env.svc.DeleteAccountMovement(env.ctx, d.ID); err != nil || len(vs) > 0 {
		t.Fatalf("delete: %v, %v", vs, err)
	}
	if n := env.queryInt(`SELECT count(*) FROM account_movement_trans WHERE batch_id = ?`, int64(d.ID)); n != 0 {
		t.Errorf("lines left after delete: %d", n)
	}
	for name, err := range map[string]error{
		"get":    func() error { _, e := env.svc.GetAccountMovement(env.ctx, d.ID); return e }(),
		"update": func() error { _, _, e := env.svc.UpdateAccountMovement(env.ctx, d.ID, env.in()); return e }(),
		"delete": func() error { _, e := env.svc.DeleteAccountMovement(env.ctx, d.ID); return e }(),
		"post":   func() error { _, _, e := env.svc.PostAccountMovement(env.ctx, d.ID); return e }(),
		"unpost": func() error { _, _, e := env.svc.UnpostAccountMovement(env.ctx, d.ID); return e }(),
		"zero":   func() error { _, _, e := env.svc.UpdateAccountMovement(env.ctx, 0, env.in()); return e }(),
	} {
		if !errors.Is(err, ErrAccountMovementNotFound) {
			t.Errorf("%s: err = %v, want ErrAccountMovementNotFound", name, err)
		}
	}
}

// Нарушения сохранения: возвращаются все, ничего не сохраняется.
func TestAccountMovementSaveViolations(t *testing.T) {
	env := newAMEnv(t)
	before := env.amDump()
	virtual, trading := ledger.AccountID(env.virtualAccount()), ledger.AccountID(env.tradingAccount())
	cases := map[string]struct {
		in   ledger.AccountMovementInput
		want [][2]string
	}{
		"header": {ledger.AccountMovementInput{DateTime: 7}, [][2]string{{"date_time", ledger.KeyAccountMovementDateInvalid},
			{"account_id", ledger.KeyAccountMovementAccountRequired}}},
		"unknown header": {ledger.AccountMovementInput{DateTime: inventDT, AccountID: 99999},
			[][2]string{{"account_id", ledger.KeyAccountMovementAccountUnknown}}},
		"virtual header": {ledger.AccountMovementInput{DateTime: inventDT, AccountID: virtual},
			[][2]string{{"account_id", ledger.KeyAccountMovementAccountInvalid}}},
		"trading header": {ledger.AccountMovementInput{DateTime: inventDT, AccountID: trading},
			[][2]string{{"account_id", ledger.KeyAccountMovementAccountInvalid}}},
		"lines": {env.in(amLn(99999, 1, 0, ""), amLn(env.eur, 1, 0, ""), amLn(env.usd, 1, 0, ""), amLn(trading, 1, 0, ""),
			amLn(env.usd2, 0, 99999, ""), amLn(virtual, 1, 0, "")),
			[][2]string{{"lines[4].amount", ledger.KeyAccountMovementAmountRequired},
				{"lines[0].account_id", ledger.KeyAccountMovementAccountUnknown},
				{"lines[1].account_id", ledger.KeyAccountMovementCurrencyMismatch},
				{"lines[2].account_id", ledger.KeyAccountMovementAccountSame},
				{"lines[3].account_id", ledger.KeyAccountMovementAccountInvalid},
				{"lines[4].counterparty_id", ledger.KeyAccountMovementCounterpartyUnknown},
				{"lines[5].account_id", ledger.KeyAccountMovementAccountInvalid}}},
	}
	for name, tc := range cases {
		d, vs, err := env.svc.CreateAccountMovement(env.ctx, tc.in)
		if err != nil || d.ID != 0 || !reflect.DeepEqual(amFields(vs), tc.want) {
			t.Errorf("%s: violations = %v, err = %v, want %v", name, amFields(vs), err, tc.want)
		}
	}
	if got := env.amDump(); got != before {
		t.Errorf("violations must not change the database: %q -> %q", before, got)
	}
	// Смена счета шапки на счет другой валюты при строках в прежней валюте - нарушение (раньше внешнего ключа).
	d := env.newAM(env.in(amLn(env.usd2, 5, 0, "")))
	_, vs, err := env.svc.UpdateAccountMovement(env.ctx, d.ID, ledger.AccountMovementInput{DateTime: inventDT, AccountID: env.eur,
		Lines: []ledger.AccountMovementLineInput{amLn(env.usd2, 5, 0, "")}})
	if err != nil || !reflect.DeepEqual(amFields(vs), [][2]string{{"lines[0].account_id", ledger.KeyAccountMovementCurrencyMismatch}}) {
		t.Errorf("header currency change: %v, %v", amFields(vs), err)
	}
}

// Ограничения БД: валюта строк и шапки, сумма не 0, виртуальные и торговые счета, счет шапки в строке.
func TestAccountMovementDatabaseConstraints(t *testing.T) {
	env := newAMEnv(t)
	d := env.newAM(env.in(amLn(env.usd2, 5, 0, "")))
	virtual, trading := env.virtualAccount(), env.tradingAccount()
	id := int64(d.ID)
	ins := `INSERT INTO account_movement_trans (batch_id, line_no, account_id, currency_id, amount) VALUES (?, ?, ?, ?, ?)`
	env.wantErr("line in another currency", "FOREIGN KEY", ins, id, 9, int64(env.eur), "EUR", 1)
	env.wantErr("line account currency differs", "FOREIGN KEY", ins, id, 9, int64(env.eur), "USD", 1)
	env.wantErr("zero amount", "CHECK", ins, id, 9, int64(env.usd2), "USD", 0)
	env.wantErr("line number", "CHECK", ins, id, 0, int64(env.usd2), "USD", 1)
	env.wantErr("duplicate line number", "UNIQUE", ins, id, 1, int64(env.usd2), "USD", 1)
	env.wantErr("header account in a line", "header account", ins, id, 9, int64(env.usd), "USD", 1)
	env.wantErr("virtual line", "virtual or trading", `INSERT INTO account_movement_trans (batch_id, line_no, account_id, currency_id, amount)
	  SELECT ?, 9, id, currency_id, 1 FROM ledger_accounts WHERE id = ?`, id, virtual)
	env.wantErr("trading line", "virtual or trading", ins, id, 9, trading, "USD", 1)
	env.wantErr("header currency change with lines", "FOREIGN KEY",
		`UPDATE account_movement_table SET account_id = ?, currency_id = 'EUR' WHERE id = ?`, int64(env.eur), id)
	env.wantErr("header account equals a line", "header account",
		`UPDATE account_movement_table SET account_id = ? WHERE id = ?`, int64(env.usd2), id)
	env.wantErr("trading header", "virtual or trading", `UPDATE account_movement_table SET account_id = ? WHERE id = ?`, trading, id)
	env.wantErr("header currency mismatch", "FOREIGN KEY",
		`INSERT INTO account_movement_table (date_time, account_id, currency_id) VALUES (?, ?, 'EUR')`, inventDT, int64(env.usd))
	env.wantErr("header without account", "NOT NULL",
		`INSERT INTO account_movement_table (date_time, currency_id) VALUES (?, 'USD')`, inventDT)
	// Вид счета документа не становится торговым; валюта счета документа не меняется.
	env.wantErr("account kind", "cannot make an account used", `UPDATE ledger_accounts SET is_virtual = 1 WHERE id = ?`, int64(env.usd2))
	_, vs, err := env.svc.UpdateAccount(env.ctx, env.usd2, ledger.AccountInput{Code: "ASSET2", Name: "ASSET2", Currency: "EUR"})
	if err != nil || len(vs) == 0 {
		t.Errorf("currency of an account used in a document must not change: %v, %v", vs, err)
	}
}

// Разноска: одна операция account_movement, пара проводок на строку с примечанием строки, контрагенты по правилам,
// остатки; отмена разноски удаляет операцию.
func TestAccountMovementPostUnpost(t *testing.T) {
	env := newAMEnv(t)
	// Счет шапки ведется по контрагентам с контрагентом по умолчанию OTH.
	if err := env.exec(`UPDATE ledger_accounts SET counterparty_required = 1, default_counterparty_id = ? WHERE id = ?`,
		int64(env.oth), int64(env.usd)); err != nil {
		t.Fatal(err)
	}
	d := env.newAM(env.in(amLn(env.usd2, 300, 0, "transfer in"), amLn(env.expD, -50, 0, "default cp"),
		amLn(env.expN, -20, env.oth, "chosen cp"), amLn(env.expF, -7, env.def, "")))
	baseUSD, baseUSD2 := env.amBalance(env.usd), env.amBalance(env.usd2)
	p := env.postAM(d.ID)
	b, err := loadBatch(env.ctx, env.svc.DB(), p.BatchID)
	if err != nil {
		t.Fatal(err)
	}
	if b.Operation.ID != ledger.AccountMovement || !b.Operation.IsAuto || !b.Posted || b.DateTime != inventDT ||
		b.Notes != "№"+itoa(int64(d.ID))+" statement" {
		t.Errorf("batch = %+v", b)
	}
	type gl struct {
		acc  ledger.AccountID
		amt  ledger.Amount
		cp   ledger.CounterpartyID
		note string
	}
	var got []gl
	for _, l := range b.Lines {
		got = append(got, gl{l.AccountID, l.Amount, l.Counterparty.ID, l.Note})
	}
	want := []gl{{env.usd2, -300, 0, "transfer in"}, {env.usd, 300, env.oth, "transfer in"},
		{env.expD, 50, env.def, "default cp"}, {env.usd, -50, env.oth, "default cp"},
		{env.expN, 20, env.oth, "chosen cp"}, {env.usd, -20, env.oth, "chosen cp"},
		{env.expF, 7, 0, ""}, {env.usd, -7, env.oth, ""}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %+v, want %+v", got, want)
	}
	if env.amBalance(env.usd) != baseUSD+223 || env.amBalance(env.usd2) != baseUSD2-300 || env.amBalance(env.expD) != 50 {
		t.Errorf("balances = %d, %d, %d", env.amBalance(env.usd), env.amBalance(env.usd2), env.amBalance(env.expD))
	}
	// Повторная разноска - нарушение.
	if _, vs, err := env.svc.PostAccountMovement(env.ctx, d.ID); err != nil ||
		!reflect.DeepEqual(amFields(vs), [][2]string{{"id", ledger.KeyAccountMovementAlreadyPosted}}) {
		t.Errorf("post again: %v, %v", amFields(vs), err)
	}

	u, vs, err := env.svc.UnpostAccountMovement(env.ctx, d.ID)
	if err != nil || len(vs) > 0 || u.Posted || u.BatchID != 0 {
		t.Fatalf("unpost = %+v, %v, %v", u, vs, err)
	}
	if n := env.queryInt(`SELECT count(*) FROM ledger_batch WHERE id = ?`, int64(p.BatchID)); n != 0 {
		t.Error("unposting must delete the batch")
	}
	if env.amBalance(env.usd) != baseUSD || env.amBalance(env.usd2) != baseUSD2 || env.amBalance(env.expD) != 0 {
		t.Error("unposting must restore the balances")
	}
	if _, vs, err = env.svc.UnpostAccountMovement(env.ctx, d.ID); err != nil ||
		!reflect.DeepEqual(amFields(vs), [][2]string{{"id", ledger.KeyAccountMovementNotPosted}}) {
		t.Errorf("unpost again: %v, %v", amFields(vs), err)
	}
	// Документ снова изменяется.
	if _, vs, err = env.svc.UpdateAccountMovement(env.ctx, d.ID, env.in(amLn(env.usd2, 1, 0, ""))); err != nil || len(vs) > 0 {
		t.Errorf("update after unpost: %v, %v", vs, err)
	}
}

// Нарушения разноски: ничего не создается.
func TestAccountMovementPostViolations(t *testing.T) {
	env := newAMEnv(t)
	empty := env.newAM(env.in())
	incomplete := env.newAM(env.in(amLn(0, 5, 0, ""), amLn(env.expN, 5, 0, ""), amLn(env.expD, 1, 0, "")))
	before := env.amDump()
	defer func() {
		if n := env.queryInt(`SELECT count(*) FROM ledger_batch WHERE ledger_operation_id = 'account_movement'`); n != 0 {
			t.Errorf("batches created: %d", n)
		}
	}()
	cases := map[ledger.AccountMovementID][][2]string{
		empty.ID: {{"lines", ledger.KeyAccountMovementLinesRequired}},
		incomplete.ID: {{"lines[0].account_id", ledger.KeyAccountMovementLineAccountRequired},
			{"lines[1].counterparty_id", ledger.KeyAccountMovementCounterpartyRequired}},
	}
	for id, want := range cases {
		if d, vs, err := env.svc.PostAccountMovement(env.ctx, id); err != nil || d.ID != 0 || !reflect.DeepEqual(amFields(vs), want) {
			t.Errorf("post %d: %v, %v, want %v", id, amFields(vs), err, want)
		}
	}
	if got := env.amDump(); got != before {
		t.Errorf("violations must not change the database: %q -> %q", before, got)
	}
	// Счет шапки ведется по контрагентам, контрагента по умолчанию нет.
	if err := env.exec(`UPDATE ledger_accounts SET counterparty_required = 1 WHERE id = ?`, int64(env.usd)); err != nil {
		t.Fatal(err)
	}
	ok := env.newAM(env.in(amLn(env.expD, 1, 0, "")))
	before2 := env.amDump()
	if _, vs, err := env.svc.PostAccountMovement(env.ctx, ok.ID); err != nil ||
		!reflect.DeepEqual(amFields(vs), [][2]string{{"account_id", ledger.KeyAccountMovementAccountCounterpartyRequired}}) {
		t.Errorf("header counterparty: %v, %v", amFields(vs), err)
	}
	if got := env.amDump(); got != before2 {
		t.Errorf("violations must not change the database: %q -> %q", before2, got)
	}
}

// Разнесенный документ: изменение и удаление - нарушения; прямые изменения отклоняет БД.
func TestAccountMovementPostedImmutable(t *testing.T) {
	env := newAMEnv(t)
	d := env.postAM(env.newAM(env.in(amLn(env.usd2, 5, 0, "x"))).ID)
	before := env.amDump()
	if _, vs, err := env.svc.UpdateAccountMovement(env.ctx, d.ID, env.in()); err != nil ||
		!reflect.DeepEqual(amFields(vs), [][2]string{{"id", ledger.KeyAccountMovementPosted}}) {
		t.Errorf("update posted: %v, %v", amFields(vs), err)
	}
	if vs, err := env.svc.DeleteAccountMovement(env.ctx, d.ID); err != nil ||
		!reflect.DeepEqual(amFields(vs), [][2]string{{"id", ledger.KeyAccountMovementPosted}}) {
		t.Errorf("delete posted: %v, %v", amFields(vs), err)
	}
	id := int64(d.ID)
	env.wantErr("header note", "posted", `UPDATE account_movement_table SET note = 'n' WHERE id = ?`, id)
	env.wantErr("header batch", "only by posting", `UPDATE account_movement_table SET ledger_batch_id = NULL WHERE id = ?`, id)
	env.wantErr("header delete", "posted", `DELETE FROM account_movement_table WHERE id = ?`, id)
	env.wantErr("line update", "posted", `UPDATE account_movement_trans SET note = 'n' WHERE batch_id = ?`, id)
	env.wantErr("line delete", "posted", `DELETE FROM account_movement_trans WHERE batch_id = ?`, id)
	env.wantErr("line insert", "posted", `INSERT INTO account_movement_trans (batch_id, line_no, currency_id, amount) VALUES (?, 9, 'USD', 1)`, id)
	env.wantErr("posted insert", "posted", `INSERT INTO account_movement_table (date_time, account_id, currency_id, ledger_batch_id)
	  VALUES (?, ?, 'USD', ?)`, inventDT, int64(env.usd), int64(d.BatchID))
	env.wantErr("GL line note", "automatic operation", `UPDATE ledger_trans SET note = 'n' WHERE ledger_batch_id = ?`, int64(d.BatchID))
	if got := env.amDump(); got != before {
		t.Errorf("posted document changed: %q -> %q", before, got)
	}
}

// Примечание проводки общей операции: сохраняется, читается и меняется только у непроведенной операции.
func TestBatchLineNote(t *testing.T) {
	env := newAMEnv(t)
	b, vs, err := env.svc.SaveBatch(env.ctx, ledger.BatchInput{DateTime: inventDT, Lines: []ledger.BatchLineInput{
		{AccountID: env.usd, Amount: 10, Note: "debit"}, {AccountID: env.usd2, Amount: -10}, {Note: "memo only"}, {}}})
	if err != nil || len(vs) > 0 || len(b.Lines) != 3 || b.Lines[0].Note != "debit" || b.Lines[1].Note != "" || b.Lines[2].Note != "memo only" {
		t.Fatalf("saved = %+v, %v, %v", b, vs, err)
	}
	b, _, err = env.svc.SaveBatch(env.ctx, ledger.BatchInput{ID: b.ID, DateTime: inventDT, Lines: []ledger.BatchLineInput{
		{AccountID: env.usd, Amount: 10, Note: "changed"}, {AccountID: env.usd2, Amount: -10, Note: "credit"}}})
	if err != nil {
		t.Fatal(err)
	}
	list, err := env.svc.ListBatches(env.ctx, ledger.BatchFilter{Number: itoa(int64(b.ID))})
	if err != nil || len(list) != 1 || list[0].Lines[0].Note != "changed" || list[0].Lines[1].Note != "credit" {
		t.Fatalf("listed = %+v, %v", list, err)
	}
	env.testEnv.post(b.ID)
	if _, vs, err := env.svc.SaveBatch(env.ctx, ledger.BatchInput{ID: b.ID, DateTime: inventDT}); err != nil ||
		len(vs) != 1 || vs[0].Key != ledger.KeyBatchPosted {
		t.Errorf("save posted: err = %v, violations = %v", err, vs)
	}
	env.wantErr("posted line note", "posted batch", `UPDATE ledger_trans SET note = 'x' WHERE ledger_batch_id = ?`, int64(b.ID))
	// Автоматические операции других документов примечание проводки не заполняют.
	var docs int64
	for _, op := range []string{"purch", "sales", "currency_exchange"} {
		docs += env.queryInt(`SELECT count(*) FROM ledger_trans t JOIN ledger_batch x ON x.id = t.ledger_batch_id
		  WHERE x.ledger_operation_id = ? AND t.note <> ''`, op)
	}
	if docs != 0 {
		t.Errorf("other automatic operations have line notes: %d", docs)
	}
}

// Контрагент строки документа помечается использованным и не удаляется.
func TestAccountMovementCounterpartyUsed(t *testing.T) {
	env := newAMEnv(t)
	cp := env.newCounterparty("USED")
	env.newAM(env.in(amLn(env.usd2, 5, cp, "")))
	if vs, err := env.svc.DeleteCounterparty(env.ctx, cp); err != nil || len(vs) == 0 {
		t.Errorf("delete counterparty used in a document: %v, %v", vs, err)
	}
	if got := env.counterpartyID("USED"); got != cp {
		t.Errorf("counterparty = %d", got)
	}
}

// Ключи переводов документа есть в обоих языках.
func TestAccountMovementTexts(t *testing.T) {
	keys := []string{ledger.AccountMovement.NameKey(), ledger.KeyAccountMovementDateInvalid, ledger.KeyAccountMovementAccountRequired,
		ledger.KeyAccountMovementAccountUnknown, ledger.KeyAccountMovementAccountInvalid, ledger.KeyAccountMovementAccountSame,
		ledger.KeyAccountMovementCurrencyMismatch, ledger.KeyAccountMovementCounterpartyUnknown, ledger.KeyAccountMovementAmountRequired,
		ledger.KeyAccountMovementAmountInvalid, ledger.KeyAccountMovementLineAccountRequired, ledger.KeyAccountMovementCounterpartyRequired,
		ledger.KeyAccountMovementAccountCounterpartyRequired, ledger.KeyAccountMovementLinesRequired, ledger.KeyAccountMovementPosted,
		ledger.KeyAccountMovementAlreadyPosted, ledger.KeyAccountMovementNotPosted}
	for _, lang := range i18n.Languages() {
		for _, k := range keys {
			if i18n.T(lang, k) == k {
				t.Errorf("%s: no translation of %s", lang, k)
			}
		}
	}
}

func TestAccountMovementNoDatabase(t *testing.T) {
	env := newTestEnv(t)
	_, err1 := env.svc.ListAccountMovements(env.ctx, ledger.AccountMovementFilter{})
	_, err2 := env.svc.GetAccountMovement(env.ctx, 1)
	_, _, err3 := env.svc.CreateAccountMovement(env.ctx, ledger.AccountMovementInput{})
	_, err4 := env.svc.DeleteAccountMovement(env.ctx, 1)
	_, _, err5 := env.svc.PostAccountMovement(env.ctx, 1)
	_, _, err6 := env.svc.UnpostAccountMovement(env.ctx, 1)
	for i, err := range []error{err1, err2, err3, err4, err5, err6} {
		if !errors.Is(err, ErrNoDatabase) {
			t.Errorf("%d: err = %v, want ErrNoDatabase", i, err)
		}
	}
}
