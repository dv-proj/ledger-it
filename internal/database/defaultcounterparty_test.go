package database

import (
	"reflect"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// refOf возвращает собственного и действующего контрагента по умолчанию счета с полным кодом fullCode.
func (e *testEnv) defaultsOf(fullCode string) (own, eff ledger.CounterpartyRef) {
	e.t.Helper()
	a, ok := e.accounts()[fullCode]
	if !ok {
		e.t.Fatalf("account %q not found", fullCode)
	}
	return a.DefaultCounterparty, a.DefaultCounterpartyEffective
}

func TestTestDataDefaultCounterparty(t *testing.T) {
	env := accountEnv(t)
	landlord := env.counterpartyID(cpLandlord)
	for _, tt := range []struct {
		code     string
		own, eff ledger.CounterpartyID
	}{
		{cAssets, 0, 0}, {cHousing, landlord, landlord}, {cRent, 0, landlord}, {cUtilities, 0, landlord}, {cLoans, 0, 0},
	} {
		own, eff := env.defaultsOf(tt.code)
		if own.ID != tt.own || eff.ID != tt.eff {
			t.Errorf("%s: own = %d, effective = %d, want %d, %d", tt.code, own.ID, eff.ID, tt.own, tt.eff)
		}
	}
	own, _ := env.defaultsOf(cHousing)
	if own.FullCode != cpLandlord || own.Name == "" {
		t.Errorf("housing default = %+v", own)
	}
}

// Действующее значение: корень NULL, группа задана, потомок наследует, другой переопределяет.
func TestEffectiveDefaultCounterparty(t *testing.T) {
	env := accountEnv(t)
	landlord, friend := env.counterpartyID(cpLandlord), env.counterpartyID(cpFriend)
	mk := func(parent ledger.AccountID, code string, cp ledger.CounterpartyID) ledger.Account {
		return env.createOK(ledger.AccountInput{Parent: parent, Code: ledger.AccountCode(code), Name: code, Currency: "USD",
			Kind: ledger.KindAssets, DefaultCounterparty: cp})
	}
	root := mk(0, "R", 0)
	group := mk(root.ID, "G", landlord)
	inherit := mk(group.ID, "I", 0)
	over := mk(group.ID, "O", friend)
	mk(inherit.ID, "II", 0)
	mk(over.ID, "OI", 0)
	for _, tt := range []struct {
		code     string
		own, eff ledger.CounterpartyID
	}{
		{"R", 0, 0}, {"R~G", landlord, landlord}, {"R~G~I", 0, landlord}, {"R~G~O", friend, friend},
		{"R~G~I~II", 0, landlord}, {"R~G~O~OI", 0, friend},
	} {
		own, eff := env.defaultsOf(tt.code)
		if own.ID != tt.own || eff.ID != tt.eff {
			t.Errorf("%s: own = %d, effective = %d, want %d, %d", tt.code, own.ID, eff.ID, tt.own, tt.eff)
		}
	}
	if v := env.queryStr(`SELECT ifnull(default_counterparty_id, 'NULL') FROM ledger_accounts WHERE full_code = 'R~G~I'`); v != "NULL" {
		t.Errorf("stored value = %q, want NULL", v)
	}
	// Изменение у группы меняет действующее значение наследующих, но не переопределивших.
	in := env.input("R~G")
	in.DefaultCounterparty = friend
	got := env.updateOK(group.ID, in)
	if got.DefaultCounterparty.ID != friend || got.DefaultCounterpartyEffective.ID != friend {
		t.Errorf("updated group = %+v", got)
	}
	if _, eff := env.defaultsOf("R~G~I~II"); eff.ID != friend {
		t.Errorf("descendant effective = %d, want %d", eff.ID, friend)
	}
	// Сброс в 0 - NULL.
	in.DefaultCounterparty = 0
	got = env.updateOK(group.ID, in)
	if got.DefaultCounterparty.ID != 0 || got.DefaultCounterpartyEffective.ID != 0 {
		t.Errorf("reset group = %+v", got)
	}
	if v := env.queryStr(`SELECT ifnull(default_counterparty_id, 'NULL') FROM ledger_accounts WHERE full_code = 'R~G'`); v != "NULL" {
		t.Errorf("stored value after reset = %q, want NULL", v)
	}
}

func TestAccountDefaultCounterpartyUnknown(t *testing.T) {
	env := accountEnv(t)
	in := ledger.AccountInput{Code: "X", Name: "x", Currency: "USD", Kind: ledger.KindAssets, DefaultCounterparty: 9999}
	_, vs, err := env.svc.CreateAccount(env.ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 || vs[0].Field != "default_counterparty_id" || vs[0].Key != "error.account_default_counterparty_unknown" ||
		vs[0].Params["id"] != "9999" {
		t.Fatalf("create violations = %+v", vs)
	}
	if _, ok := env.accounts()["X"]; ok {
		t.Error("account must not be created")
	}
	cur := env.input(cHousing)
	cur.DefaultCounterparty = 9999
	_, vs, err = env.svc.UpdateAccount(env.ctx, env.accountID(cHousing), cur)
	if err != nil || len(vs) != 1 || vs[0].Key != "error.account_default_counterparty_unknown" {
		t.Fatalf("update violations = %+v, err = %v", vs, err)
	}
	if own, _ := env.defaultsOf(cHousing); own.FullCode != cpLandlord {
		t.Errorf("housing default changed to %+v", own)
	}
}

// Контрагент, заданный по умолчанию у счета, не удаляется; нарушение вместе с остальными.
func TestDeleteCounterpartyDefaultOfAccount(t *testing.T) {
	env := accountEnv(t)
	// Свободный контрагент: только нарушение по счету.
	boss := env.createCounterparty(ledger.CounterpartyInput{Parent: env.counterpartyID(cpEmployer), Code: "BOSS", Name: "Boss"})
	in := env.input(cCash)
	in.DefaultCounterparty = boss.ID
	env.updateOK(env.accountID(cCash), in)
	before := env.counterpartyDump()
	vs, err := env.svc.DeleteCounterparty(env.ctx, boss.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 || vs[0].Field != "id" || vs[0].Key != "error.counterparty_default_of_account" ||
		vs[0].Params["full_code"] != cCash {
		t.Fatalf("violations = %+v", vs)
	}
	if env.counterpartyDump() != before {
		t.Error("counterparties changed after rejected delete")
	}
	// Вместе с остальными: LANDLORD - по умолчанию у housing и в проводках аренды.
	vs, _ = env.svc.DeleteCounterparty(env.ctx, env.counterpartyID(cpLandlord))
	want := [][2]string{{"id", "error.counterparty_has_operations"}, {"id", "error.counterparty_default_of_account"}}
	if got := violationPairs(vs); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
	if vs[1].Params["full_code"] != cHousing {
		t.Errorf("full_code = %q, want %q", vs[1].Params["full_code"], cHousing)
	}
	// После снятия значения контрагент удаляется.
	in.DefaultCounterparty = 0
	env.updateOK(env.accountID(cCash), in)
	if vs, err = env.svc.DeleteCounterparty(env.ctx, boss.ID); err != nil || len(vs) > 0 {
		t.Errorf("after reset: violations = %+v, err = %v", vs, err)
	}
}

// Миграция 14: столбец и индекс, внешний ключ RESTRICT; Down убирает их и сохраняет данные.
func TestMigration14UpDown(t *testing.T) {
	env := newTestEnv(t)
	path := buildOldDB(t, env, "v13.ledgerit", 13)
	old, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO currency (id, name) VALUES ('USD', 'US Dollar')`,
		`INSERT INTO account_kind (id, name) VALUES ('assets', 'Assets')`,
		`INSERT INTO ledger_accounts (lft, rgt, level, code, full_code, name, currency_id, account_kind_id)
		   VALUES (1, 2, 0, '1', '1', 'Assets', 'USD', 'assets')`,
	} {
		mustExecDB(t, env, old, q)
	}
	if err = old.Close(); err != nil {
		t.Fatal(err)
	}
	if err = env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryInt(`SELECT count(*) FROM pragma_table_info('ledger_accounts') WHERE name = 'default_counterparty_id'`); got != 1 {
		t.Fatal("default_counterparty_id must exist after upgrade")
	}
	if got := env.queryStr(`SELECT ifnull(default_counterparty_id, 'NULL') FROM ledger_accounts`); got != "NULL" {
		t.Errorf("value after upgrade = %q, want NULL", got)
	}
	if got := env.queryInt(`SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name = 'ledger_accounts_default_counterparty_id_idx'`); got != 1 {
		t.Error("index is missing")
	}
	if err = env.exec(`UPDATE ledger_accounts SET default_counterparty_id = 77`); err == nil {
		t.Error("unknown counterparty must be rejected by the foreign key")
	}
	p, err := newProvider(env.svc.DB())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.DownTo(env.ctx, 13); err != nil {
		t.Fatal(err)
	}
	if got := env.queryInt(`SELECT count(*) FROM pragma_table_info('ledger_accounts') WHERE name = 'default_counterparty_id'`); got != 0 {
		t.Error("column must be dropped by Down")
	}
	if got := env.queryStr(`SELECT name FROM ledger_accounts`); got != "Assets" {
		t.Errorf("account after Down = %q", got)
	}
}
