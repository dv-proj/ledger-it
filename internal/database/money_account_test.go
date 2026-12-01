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
	// Счет верхнего уровня виртуальный: группа денежных счетов - субсчет корня R.
	root := env.createOK(ledger.AccountInput{Code: "R", Name: "R", Currency: "USD", Kind: ledger.KindAssets}).ID
	group := mk(root, "MONEY", ledger.FlagYes)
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
