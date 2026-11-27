package database

import (
	"reflect"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// moneyFlag возвращает собственное и действующее значения признака «денежный счет» счета по полному коду.
func (e *testEnv) moneyFlag(fullCode string) (own ledger.InheritedFlag, eff bool) {
	e.t.Helper()
	a, ok := e.accounts()[fullCode]
	if !ok {
		e.t.Fatalf("account %q not found", fullCode)
	}
	return a.MoneyAccount, a.MoneyAccountEffective
}

// Тестовый план: касса, банковские счета (признак на группах, субсчета наследуют) и кредитная карта - денежные.
func TestTestDataMoneyAccounts(t *testing.T) {
	env := accountEnv(t)
	for _, tt := range []struct {
		code string
		own  ledger.InheritedFlag
		eff  bool
	}{
		{cAssets, ledger.FlagInherit, false},
		{cCash, ledger.FlagYes, true},
		{cBank, ledger.FlagYes, true},
		{cChecking, ledger.FlagInherit, true},
		{cSavings, ledger.FlagInherit, true},
		{cForeignA, ledger.FlagInherit, true},
		{cReceivables, ledger.FlagInherit, false},
		{cCreditCard, ledger.FlagYes, true},
		{cLoans, ledger.FlagInherit, false},
		{cFood, ledger.FlagInherit, false},
	} {
		if own, eff := env.moneyFlag(tt.code); own != tt.own || eff != tt.eff {
			t.Errorf("%s: own = %v, effective = %v, want %v, %v", tt.code, own, eff, tt.own, tt.eff)
		}
	}
}

// Действующее значение признака «денежный счет»: собственное либо ближайшего предка с заданным; изменение группы
// меняет действующее значение наследующих потомков.
func TestEffectiveMoneyAccount(t *testing.T) {
	env := accountEnv(t)
	mk := func(parent ledger.AccountID, code string, m ledger.InheritedFlag) ledger.Account {
		return env.createOK(ledger.AccountInput{Parent: parent, Code: ledger.AccountCode(code), Name: code, Currency: "USD",
			Kind: ledger.KindAssets, MoneyAccount: m})
	}
	root := mk(0, "R", ledger.FlagInherit)
	group := mk(root.ID, "G", ledger.FlagYes)
	mk(group.ID, "N", ledger.FlagNo)
	inherit := mk(group.ID, "I", ledger.FlagInherit)
	mk(inherit.ID, "II", ledger.FlagInherit)
	for _, tt := range []struct {
		code string
		own  ledger.InheritedFlag
		eff  bool
	}{
		{"R", ledger.FlagInherit, false}, {"R~G", ledger.FlagYes, true}, {"R~G~N", ledger.FlagNo, false},
		{"R~G~I", ledger.FlagInherit, true}, {"R~G~I~II", ledger.FlagInherit, true},
	} {
		if own, eff := env.moneyFlag(tt.code); own != tt.own || eff != tt.eff {
			t.Errorf("%s: own = %v, effective = %v, want %v, %v", tt.code, own, eff, tt.own, tt.eff)
		}
	}
	in := env.input("R~G")
	in.MoneyAccount = ledger.FlagNo
	if got := env.updateOK(group.ID, in); got.MoneyAccount != ledger.FlagNo || got.MoneyAccountEffective {
		t.Errorf("updated group = %+v", got)
	}
	if _, eff := env.moneyFlag("R~G~I~II"); eff {
		t.Error("descendant must follow the group")
	}
	if err := env.exec(`UPDATE ledger_accounts SET money_account = 2 WHERE id = ?`, int64(group.ID)); err == nil {
		t.Error("money_account must be 0, 1 or NULL")
	}
}

// Движение по счету: приход с денежного корр. счета (в том числе унаследовавшего признак) - нарушение при
// сохранении и разноске; расход на денежный счет и приход с обычного счета допустимы.
func TestAccountMovementMoneyIncome(t *testing.T) {
	env := newAMEnv(t)
	mk := func(parent ledger.AccountID, code string, m ledger.InheritedFlag) ledger.AccountID {
		return env.createOK(ledger.AccountInput{Parent: parent, Code: ledger.AccountCode(code), Name: code, Currency: "USD",
			Kind: ledger.KindAssets, MoneyAccount: m}).ID
	}
	group := mk(0, "MONEY", ledger.FlagYes)
	card := mk(group, "CARD", ledger.FlagInherit)
	notMoney := mk(group, "DEBT", ledger.FlagNo)
	before := env.amDump()
	_, vs, err := env.svc.CreateAccountMovement(env.ctx, env.in(amLn(card, 5, 0, ""), amLn(notMoney, 5, 0, ""),
		amLn(card, -5, 0, ""), amLn(group, 7, 0, "")))
	want := [][2]string{{"lines[0].account_id", ledger.KeyAccountMovementMoneyIncome},
		{"lines[3].account_id", ledger.KeyAccountMovementMoneyIncome}}
	if err != nil || !reflect.DeepEqual(amFields(vs), want) {
		t.Fatalf("save: %v, %v, want %v", amFields(vs), err, want)
	}
	if vs[0].Params["id"] != itoa(int64(card)) {
		t.Errorf("params = %v", vs[0].Params)
	}
	if got := env.amDump(); got != before {
		t.Errorf("violations must not change the database: %q -> %q", before, got)
	}
	// Счет шапки может быть денежным: расход с него на другой денежный счет допустим.
	transfer := ledger.AccountMovementInput{DateTime: inventDT, AccountID: card,
		Lines: []ledger.AccountMovementLineInput{amLn(group, -5, 0, ""), amLn(env.usd, 3, 0, "")}}
	env.postAM(env.newAM(transfer).ID)

	// Признак задан после сохранения: разноска проверяет его снова.
	d := env.newAM(env.in(amLn(env.usd2, 5, 0, ""), amLn(notMoney, -2, 0, "")))
	if err = env.exec(`UPDATE ledger_accounts SET money_account = 1 WHERE id = ?`, int64(env.usd2)); err != nil {
		t.Fatal(err)
	}
	before = env.amDump()
	_, vs, err = env.svc.PostAccountMovement(env.ctx, d.ID)
	if err != nil || !reflect.DeepEqual(amFields(vs), [][2]string{{"lines[0].account_id", ledger.KeyAccountMovementMoneyIncome}}) {
		t.Errorf("post: %v, %v", amFields(vs), err)
	}
	if got := env.amDump(); got != before {
		t.Errorf("violations must not change the database: %q -> %q", before, got)
	}
}

// Миграция 25 на БД с данными: счета и их признаки сохраняются, у существующих счетов признак не задан (NULL, т. е.
// «нет»); Down удаляет столбец, повторный Up проходит.
func TestMigration25OnExistingData(t *testing.T) {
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
	if _, err = p.UpTo(env.ctx, 24); err != nil {
		t.Fatal(err)
	}
	mustExecDB(t, env, db, "PRAGMA user_version = 24")
	mustExecDB(t, env, db, `INSERT INTO currency (id, symbol, name, denom) VALUES ('USD', '$', 'US Dollar', 100)`)
	mustExecDB(t, env, db, `INSERT INTO settings (id, created_at, title, default_currency_id, language, code_separator,
	  date_format, time_format, decimal_separator) VALUES (1, 20260101000000, 'Home', 'USD', 'en_US', ':', 'YYYY.MM.DD',
	  'hh:mm:ss', ',')`)
	mustExecDB(t, env, db, `INSERT INTO account_kind (id, name, sort_order) VALUES ('assets', 'Assets', 10)`)
	mustExecDB(t, env, db, `INSERT INTO ledger_accounts (id, lft, rgt, level, code, full_code, name, currency_id, balance,
	  account_kind_id, counterparty_required) VALUES (1, 1, 4, 0, 'A', 'A', 'Assets', 'USD', 0, 'assets', 1),
	  (2, 2, 3, 1, 'C', 'A~C', 'Cash', 'USD', 500, 'assets', NULL)`)
	dump := `SELECT group_concat(id || '/' || lft || '/' || rgt || '/' || full_code || '/' || name || '/' || balance || '/' ||
	  ifnull(counterparty_required, 'N'), ';') FROM (SELECT * FROM ledger_accounts ORDER BY id)`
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
		t.Errorf("accounts after migration = %q, want %q", got, before)
	}
	if n := env.queryInt(`SELECT count(*) FROM ledger_accounts WHERE money_account IS NOT NULL`); n != 0 {
		t.Errorf("accounts with the money flag set = %d, want 0", n)
	}
	if own, eff := env.moneyFlag("A~C"); own != ledger.FlagInherit || eff {
		t.Errorf("existing account: own = %v, effective = %v, want inherit and false", own, eff)
	}
	if err = env.svc.Close(); err != nil {
		t.Fatal(err)
	}

	// Down до 24 и снова Up.
	if db, err = openSQL(env.ctx, string(path)); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if p, err = newProvider(db); err != nil {
		t.Fatal(err)
	}
	if _, err = p.DownTo(env.ctx, 24); err != nil {
		t.Fatal(err)
	}
	if col := queryInt(t, db, `SELECT count(*) FROM pragma_table_info('ledger_accounts') WHERE name = 'money_account'`); col != 0 {
		t.Errorf("money_account column after Down: %d", col)
	}
	var after string
	if err = db.QueryRowContext(env.ctx, dump).Scan(&after); err != nil || after != before {
		t.Errorf("accounts after Down = %q, %v, want %q", after, err, before)
	}
	if _, err = p.UpTo(env.ctx, 25); err != nil {
		t.Fatalf("up again: %v", err)
	}
}
