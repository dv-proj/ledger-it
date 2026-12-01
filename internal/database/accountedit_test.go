package database

import (
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ind добавляет к полному коду отступ уровня level (как tree): ind(1, "A~B") == ".A~B".
func ind(level int, fullCode string) string { return strings.Repeat(".", level) + fullCode }

// tree возвращает полные коды счетов в порядке lft с отступом по уровню: "ASSETS", ".ASSETS~BANK",
// "..ASSETS~BANK~CHECKING".
func (e *testEnv) tree() []string {
	e.t.Helper()
	list, err := e.svc.ListAccounts(e.ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	res := make([]string, len(list))
	for i, a := range list {
		res[i] = strings.Repeat(".", int(a.Level)) + a.FullCode
	}
	return res
}

// subtreeOf возвращает фрагмент tree: счет с полным кодом root и его потомки.
func (e *testEnv) subtreeOf(root string) []string {
	e.t.Helper()
	var res []string
	rootLevel := -1
	for _, line := range e.tree() {
		level := len(line) - len(strings.TrimLeft(line, "."))
		switch {
		case rootLevel < 0 && strings.TrimLeft(line, ".") == root:
			rootLevel = level
			res = append(res, line)
		case rootLevel >= 0 && level > rootLevel:
			res = append(res, line)
		case rootLevel >= 0:
			return res
		}
	}
	return res
}

// accountDump возвращает содержимое счетов целиком: по нему проверяется, что отклоненная правка ничего не меняет.
func (e *testEnv) accountDump() string {
	e.t.Helper()
	return e.queryStr(`SELECT group_concat(x, ';') FROM (SELECT id || '|' || lft || '|' || rgt || '|' || level || '|' ||
	  code || '|' || full_code || '|' || name || '|' || currency_id || '|' || balance || '|' || account_kind_id || '|' ||
	  ifnull((CASE WHEN account_kind_id = 'trading' AND is_virtual = 0 THEN currency_id END), '') AS x FROM ledger_accounts ORDER BY id)`)
}

// input возвращает значения счета с полным кодом fullCode для изменения отдельных полей.
func (e *testEnv) input(fullCode string) ledger.AccountInput {
	e.t.Helper()
	a, ok := e.accounts()[fullCode]
	if !ok {
		e.t.Fatalf("account %q not found", fullCode)
	}
	return ledger.AccountInput{Parent: a.ParentID, Code: a.Code, Name: a.Name, Currency: a.Currency.ID, Kind: a.Kind, Virtual: a.IsVirtual}
}

// createOK создает счет и проверяет отсутствие нарушений и инварианты дерева.
func (e *testEnv) createOK(in ledger.AccountInput) ledger.Account {
	e.t.Helper()
	a, vs, err := e.svc.CreateAccount(e.ctx, in)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create account %+v: violations = %+v, err = %v", in, vs, err)
	}
	assertNestedSet(e.t, e)
	return a
}

// postableOK создает счет для проводок. Счет верхнего уровня (in.Parent == 0) всегда виртуальный, поэтому
// тогда создается группа верхнего уровня с кодом in.Code и под ней субсчет с кодом "1"; возвращается субсчет.
func (e *testEnv) postableOK(in ledger.AccountInput) ledger.Account {
	e.t.Helper()
	if in.Parent != 0 {
		return e.createOK(in)
	}
	g := e.createOK(in)
	return e.createOK(ledger.AccountInput{Parent: g.ID, Code: "1", Name: in.Name, Currency: in.Currency,
		MoneyAccount: in.MoneyAccount, DefaultAnalyticSet: in.DefaultAnalyticSet})
}

// updateOK изменяет счет и проверяет отсутствие нарушений и инварианты дерева.
func (e *testEnv) updateOK(id ledger.AccountID, in ledger.AccountInput) ledger.Account {
	e.t.Helper()
	a, vs, err := e.svc.UpdateAccount(e.ctx, id, in)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("update account %d: violations = %+v, err = %v", id, vs, err)
	}
	assertNestedSet(e.t, e)
	return a
}

// updateRejected изменяет счет, ожидая нарушения, и проверяет, что БД не изменилась.
func (e *testEnv) updateRejected(id ledger.AccountID, in ledger.AccountInput) []ledger.Violation {
	e.t.Helper()
	before := e.accountDump()
	_, vs, err := e.svc.UpdateAccount(e.ctx, id, in)
	if err != nil || len(vs) == 0 {
		e.t.Fatalf("update account %d: violations = %+v, err = %v, want violations", id, vs, err)
	}
	if after := e.accountDump(); after != before {
		e.t.Errorf("accounts changed after a rejected update:\nbefore %s\nafter  %s", before, after)
	}
	return vs
}

// draftOperation сохраняет черновую операцию с проводками по счетам (они считаются проводками по счету).
func (e *testEnv) draftOperation(codes ...string) {
	e.t.Helper()
	lines := make([]ledger.BatchLineInput, len(codes))
	for i, c := range codes {
		lines[i] = e.line(c, ledger.Amount(i+1))
	}
	e.saveBatch(ledger.BatchInput{DateTime: postDT, Lines: lines})
}

func TestAccountEditNoDatabase(t *testing.T) {
	svc := New()
	if _, _, err := svc.CreateAccount(t.Context(), ledger.AccountInput{}); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("create: err = %v", err)
	}
	if _, _, err := svc.UpdateAccount(t.Context(), 1, ledger.AccountInput{}); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("update: err = %v", err)
	}
	if _, err := svc.DeleteAccount(t.Context(), 1, 0); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("delete: err = %v", err)
	}
}

func TestCreateAccount(t *testing.T) {
	env := accountEnv(t)
	// Счет верхнего уровня встает среди корней по коду: "6" меньше всех кодов плана, поэтому он первый.
	top := env.createOK(ledger.AccountInput{Code: "6", Name: " Memo ", Currency: "EUR", Kind: ledger.KindAssets})
	if top.FullCode != "6" || top.Level != 0 || top.ParentID != 0 || top.HasChildren || top.Name != "Memo" ||
		top.Currency.ID != "EUR" || top.Kind != ledger.KindAssets || top.KindName == "" ||
		top.Balance != 0 || top.TotalBalance != 0 || top.HasOperations || top.IsTrading || len(top.MissingRates) != 0 {
		t.Errorf("top = %+v", top)
	}
	if top.Lft != 1 || top.Rgt != 2 {
		t.Errorf("top bounds = [%d, %d], want [1, 2]", top.Lft, top.Rgt)
	}
	if tree := env.tree(); tree[0] != "6" || tree[1] != cAssets {
		t.Errorf("first accounts = %v", tree[:2])
	}
	// Потомок встает у родителя по коду: "03" меньше CHECKING и SAVINGS, поэтому он первый, а не последний.
	child := env.createOK(ledger.AccountInput{Parent: env.accountID(cBank), Code: "03", Name: "N", Currency: "USD"})
	if child.FullCode != cBank+"~03" || child.Level != 2 || child.ParentID != env.accountID(cBank) ||
		child.Kind != ledger.KindAssets {
		t.Errorf("child = %+v", child)
	}
	if got := env.subtreeOf(cBank); !reflect.DeepEqual(got, []string{ind(1, cBank), ind(2, cBank+"~03"), ind(2, cChecking), ind(2, cSavings)}) {
		t.Errorf("subtree = %v", got)
	}
	// Дочерний счет бывшего листа, совпадающий вид родителя допустим.
	env.createOK(ledger.AccountInput{Parent: env.accountID(cOpening), Code: "a", Name: "A", Currency: "USD", Kind: ledger.KindEquity})
	if !env.accounts()[cOpening].HasChildren {
		t.Error("the opening balances account must have children")
	}
}

// Счет верхнего уровня создается виртуальным, субсчет - нет; на виртуальный счет проводить нельзя.
func TestCreateAccountTopLevelIsVirtual(t *testing.T) {
	env := accountEnv(t)
	root := env.createOK(ledger.AccountInput{Code: "V", Name: "Root", Currency: "USD", Kind: ledger.KindAssets})
	sub := env.createOK(ledger.AccountInput{Parent: root.ID, Code: "A", Name: "Sub", Currency: "USD"})
	if !root.IsVirtual || sub.IsVirtual {
		t.Errorf("is_virtual: root %v, subaccount %v, want true, false", root.IsVirtual, sub.IsVirtual)
	}
	if got := env.accounts()["V"]; !got.IsVirtual {
		t.Errorf("listed root = %+v, want virtual", got)
	}
	_, vs, err := env.svc.SaveBatch(env.ctx, ledger.BatchInput{Notes: "x", Lines: []ledger.BatchLineInput{{AccountID: root.ID, Amount: 1}}})
	if err != nil || !slicesContainsKey(vs, ledger.KeyBatchVirtualAccount) {
		t.Errorf("posting to a top-level account: %v, %v", vs, err)
	}
}

// Смена родителя счета верхнего уровня на ненулевой и субсчета на нулевой отклоняется, БД не меняется.
func TestUpdateAccountTopLevelMove(t *testing.T) {
	env := accountEnv(t)
	in := env.input(cCash)
	in.Parent = 0
	if got := violationKeys(env.updateRejected(env.accountID(cCash), in)); !reflect.DeepEqual(got,
		[][2]string{{ledger.FieldAccountParent, ledger.KeyAccountTopLevelMove}}) {
		t.Errorf("subaccount to the top level: %v", got)
	}
	in = env.input(cExpenses)
	in.Parent = env.accountID(cAssets)
	if got := violationKeys(env.updateRejected(env.accountID(cExpenses), in)); !reflect.DeepEqual(got,
		[][2]string{{ledger.FieldAccountKind, ledger.KeyAccountKindMismatch}, {ledger.FieldAccountParent, ledger.KeyAccountTopLevelMove}}) {
		t.Errorf("root under another root: %v", got)
	}
}

// Признак «виртуальный» у субсчета ставится и снимается, у счета верхнего уровня всегда установлен.
func TestUpdateAccountVirtual(t *testing.T) {
	env := accountEnv(t)
	// Свежий субсчет без операций: у cCash в тестовых данных операции есть.
	fresh := env.createOK(ledger.AccountInput{Parent: env.accountID(cAssets), Code: "V1", Name: "V1", Currency: "USD", Kind: ledger.KindAssets})
	id := fresh.ID
	in := ledger.AccountInput{Parent: env.accountID(cAssets), Code: "V1", Name: "V1", Currency: "USD", Kind: ledger.KindAssets, Virtual: true}
	if a := env.updateOK(id, in); !a.IsVirtual {
		t.Error("subaccount must become virtual")
	}
	in.Virtual = false
	if a := env.updateOK(id, in); a.IsVirtual {
		t.Error("subaccount must stop being virtual")
	}
	top := env.input(cAssets)
	top.Virtual = false
	if a := env.updateOK(env.accountID(cAssets), top); !a.IsVirtual {
		t.Error("top-level account must stay virtual")
	}
	created := env.createOK(ledger.AccountInput{Parent: env.accountID(cAssets), Code: "V9", Name: "V", Currency: "USD", Kind: ledger.KindAssets, Virtual: true})
	if !created.IsVirtual {
		t.Error("created virtual subaccount must be virtual")
	}
}

func TestCreateAccountViolations(t *testing.T) {
	tests := []struct {
		name string
		in   func(e *testEnv) ledger.AccountInput
		want [][2]string
	}{
		{"empty code", func(*testEnv) ledger.AccountInput {
			return ledger.AccountInput{Code: "", Name: "N", Currency: "USD", Kind: ledger.KindAssets}
		}, [][2]string{{"code", "error.account_code_invalid"}}},
		{"separator in code", func(*testEnv) ledger.AccountInput {
			return ledger.AccountInput{Code: "a~b", Name: "N", Currency: "USD", Kind: ledger.KindAssets}
		}, [][2]string{{"code", "error.account_code_invalid"}}},
		{"blank name", func(*testEnv) ledger.AccountInput {
			return ledger.AccountInput{Code: "9", Name: "  ", Currency: "USD", Kind: ledger.KindAssets}
		}, [][2]string{{"name", "error.account_name_required"}}},
		{"unknown currency", func(*testEnv) ledger.AccountInput {
			return ledger.AccountInput{Code: "9", Name: "N", Currency: "ZZZ", Kind: ledger.KindAssets}
		}, [][2]string{{"currency_id", "error.account_currency_unknown"}}},
		{"unknown parent", func(*testEnv) ledger.AccountInput {
			return ledger.AccountInput{Parent: 99999, Code: "9", Name: "N", Currency: "USD"}
		}, [][2]string{{"parent_id", "error.account_parent_unknown"}}},
		{"unknown kind of a root", func(*testEnv) ledger.AccountInput {
			return ledger.AccountInput{Code: "9", Name: "N", Currency: "USD", Kind: "wealth"}
		}, [][2]string{{"kind_id", "error.account_kind_unknown"}}},
		{"empty kind of a root", func(*testEnv) ledger.AccountInput {
			return ledger.AccountInput{Code: "9", Name: "N", Currency: "USD"}
		}, [][2]string{{"kind_id", "error.account_kind_unknown"}}},
		{"kind mismatch with the parent", func(e *testEnv) ledger.AccountInput {
			return ledger.AccountInput{Parent: e.accountID(cAssets), Code: "9", Name: "N", Currency: "USD", Kind: ledger.KindIncome}
		}, [][2]string{{"kind_id", "error.account_kind_mismatch"}}},
		{"duplicate root code", func(*testEnv) ledger.AccountInput {
			return ledger.AccountInput{Code: "EQUITY", Name: "N", Currency: "USD", Kind: ledger.KindEquity}
		}, [][2]string{{"code", "error.account_code_duplicate"}}},
		{"duplicate child code", func(e *testEnv) ledger.AccountInput {
			return ledger.AccountInput{Parent: e.accountID(cBank), Code: "CHECKING", Name: "N", Currency: "USD"}
		}, [][2]string{{"code", "error.account_code_duplicate"}}},
		{"all at once", func(*testEnv) ledger.AccountInput {
			return ledger.AccountInput{Parent: 99999, Code: "a~", Name: "", Currency: "ZZZ"}
		}, [][2]string{{"code", "error.account_code_invalid"}, {"name", "error.account_name_required"},
			{"currency_id", "error.account_currency_unknown"}, {"parent_id", "error.account_parent_unknown"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := accountEnv(t)
			before := env.accountDump()
			a, vs, err := env.svc.CreateAccount(env.ctx, tt.in(env))
			if err != nil {
				t.Fatal(err)
			}
			if got := violationKeys(vs); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("violations = %v, want %v", got, tt.want)
			}
			if a.ID != 0 || env.accountDump() != before {
				t.Errorf("account created or changed: %+v", a)
			}
		})
	}
	env := accountEnv(t)
	_, vs, _ := env.svc.CreateAccount(env.ctx, ledger.AccountInput{Code: "EQUITY", Name: "N", Currency: "ZZZ", Kind: ledger.KindEquity})
	if vs[0].Params["id"] != "ZZZ" || vs[1].Params["full_code"] != cEquity {
		t.Errorf("params = %+v", vs)
	}
}

func TestUpdateAccountNotFound(t *testing.T) {
	env := accountEnv(t)
	for _, id := range []ledger.AccountID{99999, 0, -1} {
		if _, _, err := env.svc.UpdateAccount(env.ctx, id, env.input(cAssets)); !errors.Is(err, ErrAccountNotFound) {
			t.Errorf("update %d: err = %v", id, err)
		}
	}
}

func TestUpdateAccountRenameRewritesSubtree(t *testing.T) {
	env := accountEnv(t)
	in := env.input(cAssets)
	in.Code = "ASSETS_2" // код нового корня содержит старый: замена подстроки в полных кодах испортила бы их
	a := env.updateOK(env.accountID(cAssets), in)
	if a.Code != "ASSETS_2" || a.FullCode != "ASSETS_2" {
		t.Errorf("updated = %+v", a)
	}
	root := func(full string) string { return strings.Replace(full, cAssets, "ASSETS_2", 1) }
	want := []string{"ASSETS_2", ind(1, root(cBank)), ind(2, root(cChecking)), ind(2, root(cSavings)), ind(1, root(cCash)),
		ind(1, root(cForeign)), ind(2, root(cForeignA)), ind(2, root(cForeignB)), ind(1, root(cGoods)), ind(1, root(cMaterials)),
		ind(1, root(cReceivables))}
	if got := env.subtreeOf("ASSETS_2"); !reflect.DeepEqual(got, want) {
		t.Errorf("tree = %v, want %v", got, want)
	}
	// Дочерний счет: коды совпадающих по подстроке сегментов не затрагиваются; по новому коду счет с
	// поддеревом встает последним у родителя.
	in = env.input(root(cBank))
	in.Code, in.Name = "VAULT", "Bank vault"
	env.updateOK(env.accountID(root(cBank)), in)
	vault := "ASSETS_2~VAULT"
	want = []string{ind(1, vault), ind(2, vault+"~CHECKING"), ind(2, vault+"~SAVINGS")}
	if got := env.subtreeOf(vault); !reflect.DeepEqual(got, want) {
		t.Errorf("tree = %v, want %v", got, want)
	}
	if got := env.subtreeOf("ASSETS_2"); !reflect.DeepEqual(got[len(got)-4:], append([]string{ind(1, root(cReceivables))}, want...)) {
		t.Errorf("tree = %v, want VAULT after RECEIVABLES", got)
	}
	if got := env.queryStr(`SELECT name FROM ledger_accounts WHERE full_code = ?`, vault); got != "Bank vault" {
		t.Errorf("name = %q", got)
	}
}

func TestUpdateAccountDuplicates(t *testing.T) {
	env := accountEnv(t)
	in := env.input(cBank)
	in.Code = "CASH"
	vs := env.updateRejected(env.accountID(cBank), in)
	if got := violationKeys(vs); !reflect.DeepEqual(got, [][2]string{{"code", "error.account_code_duplicate"}}) ||
		vs[0].Params["full_code"] != cCash {
		t.Errorf("rename to a taken code: %+v", vs)
	}
	// Переименование в собственный код и в код с другим регистром допустимо; свой же полный код - не дубликат.
	in.Code = "BANK"
	env.updateOK(env.accountID(cBank), in)
	// Перенос под родителя, где полный код уже занят.
	root := env.createOK(ledger.AccountInput{Code: "9", Name: "N", Currency: "USD", Kind: ledger.KindAssets})
	dup := env.createOK(ledger.AccountInput{Parent: root.ID, Code: "CASH", Name: "N", Currency: "USD"})
	in = env.input("9~CASH")
	in.Parent = env.accountID(cAssets)
	vs = env.updateRejected(dup.ID, in)
	if got := violationKeys(vs); !reflect.DeepEqual(got, [][2]string{{"parent_id", "error.account_code_duplicate"}}) ||
		vs[0].Params["full_code"] != cCash {
		t.Errorf("move to a parent with the same child code: %+v", vs)
	}
}

func TestUpdateAccountReparent(t *testing.T) {
	env := accountEnv(t)
	move := func(code string, parent string) {
		t.Helper()
		in := env.input(code)
		in.Parent = 0
		if parent != "" {
			in.Parent = env.accountID(parent)
		}
		env.updateOK(env.accountID(code), in)
	}
	// Потомки ASSETS тестового плана по коду: BANK, CASH, FOREIGN, GOODS, MATERIALS, RECEIVABLES; следующий корень - EQUITY.
	foreign := []string{ind(1, cForeign), ind(2, cForeignA), ind(2, cForeignB), ind(1, cGoods), ind(1, cMaterials)}
	bankTree := []string{ind(1, cBank), ind(2, cChecking), ind(2, cSavings)}
	recv := cReceivables
	// Вниз: CASH (лист) под RECEIVABLES.
	move(cCash, recv)
	want := append(append([]string{cAssets}, bankTree...), foreign...)
	want = append(want, ind(1, recv), ind(2, recv+"~CASH"), cEquity)
	if got := env.tree()[:len(want)]; !reflect.DeepEqual(got, want) {
		t.Errorf("after moving CASH: %v, want %v", got, want)
	}
	// Вправо: поддерево BANK внутрь счета RECEIVABLES, лежащего правее; по коду BANK встает перед CASH.
	move(cBank, recv)
	want = append([]string{cAssets}, foreign...)
	want = append(want, ind(1, recv), ind(2, recv+"~BANK"), ind(3, recv+"~BANK~CHECKING"),
		ind(3, recv+"~BANK~SAVINGS"), ind(2, recv+"~CASH"), cEquity)
	if got := env.tree()[:len(want)]; !reflect.DeepEqual(got, want) {
		t.Errorf("after moving BANK: %v, want %v", got, want)
	}
	// Влево: поддерево RECEIVABLES~BANK на уровень выше, к корню ASSETS, - снова первым потомком по коду.
	move(recv+"~BANK", cAssets)
	want = append(append([]string{cAssets}, bankTree...), foreign...)
	want = append(want, ind(1, recv), ind(2, recv+"~CASH"), cEquity)
	if got := env.tree()[:len(want)]; !reflect.DeepEqual(got, want) {
		t.Errorf("after moving BANK up: %v, want %v", got, want)
	}
	if a := env.accounts()[recv]; a.Level != 1 || !a.HasChildren {
		t.Errorf("RECEIVABLES = %+v", a)
	}
	// На верхний уровень и с него счет не переносится: нарушение, БД не меняется.
	in := env.input(cBank)
	in.Parent = 0
	if got := violationKeys(env.updateRejected(env.accountID(cBank), in)); !reflect.DeepEqual(got,
		[][2]string{{"parent_id", ledger.KeyAccountTopLevelMove}}) {
		t.Errorf("subaccount to the top level: %v", got)
	}
	other := env.createOK(ledger.AccountInput{Code: "9", Name: "N", Currency: "USD", Kind: ledger.KindAssets})
	in = env.input(cAssets)
	in.Parent = other.ID
	if got := violationKeys(env.updateRejected(env.accountID(cAssets), in)); !reflect.DeepEqual(got,
		[][2]string{{"parent_id", ledger.KeyAccountTopLevelMove}}) {
		t.Errorf("root under another root: %v", got)
	}
	// Тот же родитель: ничего не меняется, порядок сохраняется.
	before := env.tree()
	in = env.input(cCreditCard)
	in.Name = "Renamed"
	env.updateOK(env.accountID(cCreditCard), in)
	if got := env.tree(); !reflect.DeepEqual(got, before) {
		t.Errorf("tree changed: %v, want %v", got, before)
	}
}

func TestUpdateAccountReparentViolations(t *testing.T) {
	env := accountEnv(t)
	tests := []struct {
		name   string
		code   string
		parent func() ledger.AccountID
		want   [][2]string
	}{
		{"into itself", cBank, func() ledger.AccountID { return env.accountID(cBank) }, [][2]string{{"parent_id", "error.account_parent_cycle"}}},
		{"into a descendant", cAssets, func() ledger.AccountID { return env.accountID(cChecking) }, [][2]string{{"parent_id", "error.account_parent_cycle"}}},
		{"unknown parent", cBank, func() ledger.AccountID { return 99999 }, [][2]string{{"parent_id", "error.account_parent_unknown"}}},
		{"other kind", cFood, func() ledger.AccountID { return env.accountID(cCreditCard) }, [][2]string{{"kind_id", "error.account_kind_mismatch"}}},
		{"root of another kind", cExpenses, func() ledger.AccountID { return env.accountID(cCash) },
			[][2]string{{"kind_id", "error.account_kind_mismatch"}, {"parent_id", "error.account_top_level_move"}}},
	}
	for _, tt := range tests {
		in := env.input(tt.code)
		in.Parent = tt.parent()
		vs := env.updateRejected(env.accountID(tt.code), in)
		if got := violationKeys(vs); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: violations = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestUpdateAccountKind(t *testing.T) {
	env := accountEnv(t)
	// Потомок: kind_id игнорируется.
	in := env.input(cCash)
	in.Kind = ledger.KindIncome
	env.updateOK(env.accountID(cCash), in)
	if got := env.queryStr(`SELECT account_kind_id FROM ledger_accounts WHERE full_code = ` + q(cCash)); got != "assets" {
		t.Errorf("child kind = %s", got)
	}
	// Корень: неизвестный вид.
	in = env.input(cAssets)
	in.Kind = "wealth"
	if vs := env.updateRejected(env.accountID(cAssets), in); !reflect.DeepEqual(violationKeys(vs), [][2]string{{"kind_id", "error.account_kind_unknown"}}) {
		t.Errorf("unknown kind: %+v", vs)
	}
	// Корень: вид меняется вместе с поддеревом, пока нет проводок. Все счета тестового плана уже
	// участвуют в тестовых операциях, поэтому берется новый корень с потомком.
	env.createOK(ledger.AccountInput{Code: "6", Name: "Fresh", Currency: "USD", Kind: ledger.KindAssets})
	env.createOK(ledger.AccountInput{Parent: env.accountID("6"), Code: "10", Name: "Fresh child", Currency: "USD"})
	in = env.input("6")
	in.Kind = ledger.KindLiabilities
	liabilities := env.queryInt(`SELECT count(*) FROM ledger_accounts WHERE account_kind_id = 'liabilities'`)
	env.updateOK(env.accountID("6"), in)
	if got := env.queryStr(`SELECT group_concat(DISTINCT account_kind_id) FROM ledger_accounts WHERE full_code = '6' OR full_code LIKE '6~%'`); got != "liabilities" {
		t.Errorf("subtree kinds = %s", got)
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_accounts WHERE account_kind_id = 'liabilities'`); got != liabilities+2 {
		t.Errorf("liabilities = %d, want %d", got, liabilities+2)
	}
	// Проводка в поддереве запрещает смену вида.
	env.draftOperation("6~10", cSalary)
	in.Kind = ledger.KindAssets
	if vs := env.updateRejected(env.accountID("6"), in); !reflect.DeepEqual(violationKeys(vs), [][2]string{{"kind_id", "error.account_kind_mismatch"}}) {
		t.Errorf("kind with operations: %+v", vs)
	}
	// Пустой и совпадающий виды ничего не меняют.
	in.Kind = ""
	env.updateOK(env.accountID("6"), in)
}

func TestUpdateAccountCurrencyLock(t *testing.T) {
	env := accountEnv(t)
	in := env.input(cBank)
	in.Currency = "EUR"
	// Нет проводок: валюта меняется (потомки не затрагиваются), остаток нулевой.
	a := env.updateOK(env.accountID(cBank), in)
	if a.Currency.ID != "EUR" || a.Balance != 0 {
		t.Errorf("updated = %+v", a)
	}
	if env.accounts()[cChecking].Currency.ID != "USD" {
		t.Error("child currency must not change")
	}
	// Есть проводка (в том числе в черновике): валюта заблокирована, прочие поля меняются.
	env.draftOperation(cCash, cSalary)
	in = env.input(cCash)
	in.Currency = "JPY"
	vs := env.updateRejected(env.accountID(cCash), in)
	if got := violationKeys(vs); !reflect.DeepEqual(got, [][2]string{{"currency_id", "error.account_currency_locked"}}) {
		t.Errorf("violations = %v", got)
	}
	in.Currency = env.input(cCash).Currency
	in.Name = "Cash"
	env.updateOK(env.accountID(cCash), in)
	// Проводки по потомку не блокируют валюту родителя.
	env.draftOperation(cChecking, cSalary)
	in = env.input(cBank)
	in.Currency = "JPY"
	env.updateOK(env.accountID(cBank), in)
	// Неизвестная валюта.
	in.Currency = "ZZZ"
	if vs = env.updateRejected(env.accountID(cBank), in); vs[0].Key != "error.account_currency_unknown" {
		t.Errorf("violations = %+v", vs)
	}
}

func TestUpdateTradingAccountLocked(t *testing.T) {
	env := accountEnv(t)
	trading := cTradingOf("EUR")
	in := env.input(trading)
	in.Code, in.Currency, in.Parent = "11", "USD", env.accountID(cEquity)
	in.Parent = 0
	vs := env.updateRejected(env.accountID(trading), in)
	want := [][2]string{{"code", "error.account_trading_locked"}, {"currency_id", "error.account_trading_locked"},
		{"parent_id", "error.account_trading_locked"}}
	if got := violationKeys(vs); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
	// Название меняется.
	in = env.input(trading)
	in.Name = "Trading EUR renamed"
	a := env.updateOK(env.accountID(trading), in)
	if !a.IsTrading || a.IsVirtual || a.Name != "Trading EUR renamed" {
		t.Errorf("updated = %+v", a)
	}
	// Виртуальная группа торговых счетов защищена так же, в том числе от смены вида.
	in = env.input(cTrading)
	in.Code, in.Currency, in.Kind = "GROUP", "EUR", ledger.KindEquity
	want = [][2]string{{"code", "error.account_trading_locked"}, {"currency_id", "error.account_trading_locked"},
		{"kind_id", "error.account_trading_locked"}, {"kind_id", "error.account_kind_mismatch"}}
	if got := violationKeys(env.updateRejected(env.accountID(cTrading), in)); !reflect.DeepEqual(got, want) {
		t.Errorf("group violations = %v, want %v", got, want)
	}
	in = env.input(cTrading)
	in.Name = "Renamed group"
	if g := env.updateOK(env.accountID(cTrading), in); g.IsTrading || !g.IsVirtual || g.Name != "Renamed group" {
		t.Errorf("group = %+v", g)
	}
}

func TestDeleteAccount(t *testing.T) {
	env := accountEnv(t)
	del := func(code string) []ledger.Violation {
		t.Helper()
		before := env.accountDump()
		vs, err := env.svc.DeleteAccount(env.ctx, env.accountID(code), 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(vs) > 0 && env.accountDump() != before {
			t.Errorf("%s: accounts changed after a rejected delete", code)
		}
		assertNestedSet(t, env)
		return vs
	}
	// Все счета тестового плана участвуют в тестовых операциях: проверки идут на новых счетах.
	env.createOK(ledger.AccountInput{Code: "6", Name: "Fresh", Currency: "USD", Kind: ledger.KindAssets})
	for _, c := range []string{"10", "20", "30"} {
		env.createOK(ledger.AccountInput{Parent: env.accountID("6"), Code: ledger.AccountCode(c), Name: "N" + c, Currency: "USD"})
	}
	for _, c := range []string{"01", "02"} {
		env.createOK(ledger.AccountInput{Parent: env.accountID("6~20"), Code: ledger.AccountCode(c), Name: "L" + c, Currency: "USD"})
	}
	env.createOK(ledger.AccountInput{Parent: env.accountID("6~30"), Code: "01", Name: "Only", Currency: "USD"})
	// С субсчетами или с проводками (черновик тоже) без целевого счета - нарушение.
	required := [][2]string{{"target_account_id", ledger.KeyAccountDeleteTargetRequired}}
	if got := violationKeys(del("6~20")); !reflect.DeepEqual(got, required) {
		t.Errorf("with children: %v", got)
	}
	env.draftOperation("6~10", cSalary)
	if got := violationKeys(del("6~10")); !reflect.DeepEqual(got, required) {
		t.Errorf("with operations: %v", got)
	}
	env.draftOperation("6~20~01", cInterest)
	if got := violationKeys(del("6~20")); !reflect.DeepEqual(got, required) {
		t.Errorf("with children and operations: %v", got)
	}
	// Неизвестный id.
	if _, err := env.svc.DeleteAccount(env.ctx, 99999, 0); !errors.Is(err, ErrAccountNotFound) {
		t.Errorf("unknown: err = %v", err)
	}
	// Лист в середине дерева: дыра закрывается.
	count := env.queryInt(`SELECT count(*) FROM ledger_accounts`)
	if vs := del("6~20~02"); len(vs) != 0 {
		t.Fatalf("delete leaf: %+v", vs)
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_accounts`); got != count-1 {
		t.Errorf("accounts = %d, want %d", got, count-1)
	}
	if a := env.accounts()["6~20"]; a.Rgt-a.Lft != 3 {
		t.Errorf("6~20 = %+v, want one child left", a)
	}
	// Последний корень, потом единственный потомок: родитель снова лист.
	env.createOK(ledger.AccountInput{Code: "7", Name: "Last", Currency: "USD", Kind: ledger.KindAssets})
	if vs := del("7"); len(vs) != 0 {
		t.Fatalf("delete: %+v", vs)
	}
	if vs := del("6~30~01"); len(vs) != 0 {
		t.Fatalf("delete: %+v", vs)
	}
	if a := env.accounts()["6~30"]; a.HasChildren {
		t.Errorf("6~30 = %+v, want a leaf", a)
	}
	// Торговый счет не удаляется, даже без проводок.
	if err := env.exec(`UPDATE ledger_accounts SET account_kind_id = 'trading', currency_id = 'CHF' WHERE full_code = '6~30'`); err != nil {
		t.Fatal(err)
	}
	if got := violationKeys(del("6~30")); !reflect.DeepEqual(got, [][2]string{{"id", ledger.KeyAccountDeleteTrading}}) {
		t.Fatalf("delete trading: %v", got)
	}
}

func TestListAccountsNewFields(t *testing.T) {
	env := accountEnv(t)
	// Счет верхнего уровня виртуальный: торговым делается его субсчет 6~1.
	env.postableOK(ledger.AccountInput{Code: "6", Name: "Fresh", Currency: "USD", Kind: ledger.KindAssets})
	if err := env.exec(`UPDATE ledger_accounts SET account_kind_id = 'trading', currency_id = 'CHF' WHERE full_code = '6~1'`); err != nil {
		t.Fatal(err)
	}
	env.draftOperation(cCash, cSalary)
	acc := env.accounts()
	for full, want := range map[string][2]bool{cCash: {true, false}, cSalary: {true, false}, "6~1": {false, true}, cAssets: {false, false}, cChecking: {true, false}} {
		if got := [2]bool{acc[full].HasOperations, acc[full].IsTrading}; got != want {
			t.Errorf("%s: has_operations, is_trading = %v, want %v", full, got, want)
		}
	}
	list, err := env.svc.ListAccounts(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range list {
		if a.FullCode != env.queryStr(`SELECT full_code FROM ledger_accounts WHERE id = ?`, int64(a.ID)) {
			t.Errorf("account %d: full code = %q", a.ID, a.FullCode)
		}
	}
}

// Перенос поддеревьев сверяется с моделью дерева в памяти на случайной последовательности переносов. В модели
// потомки каждого узла и корни упорядочены по коду, как после sortByCode.
func TestMoveSubtreeAgainstModel(t *testing.T) {
	env := accountEnv(t)
	type node struct {
		id       ledger.AccountID
		code     string
		parent   *node
		children []*node
	}
	var roots, all []*node
	seq := 0
	add := func(parent *node) {
		seq++
		in := ledger.AccountInput{Code: ledger.AccountCode(fmt.Sprintf("n%d", seq)), Name: "N", Currency: "USD", Kind: ledger.KindAssets}
		if parent != nil {
			in.Parent = parent.id
		}
		n := &node{id: env.createOK(in).ID, code: string(in.Code), parent: parent}
		all = append(all, n)
		if parent == nil {
			roots = append(roots, n)
		} else {
			parent.children = append(parent.children, n)
		}
	}
	rnd := rand.New(rand.NewSource(7))
	for i := 0; i < 24; i++ {
		var parent *node
		if i < 3 || rnd.Intn(5) == 0 {
			parent = nil
		} else {
			parent = all[rnd.Intn(len(all))]
		}
		// Вложенность не глубже шести уровней, чтобы полные коды оставались короткими.
		if parent != nil && strings.Count(parent.code, "~") > 0 {
			parent = parent.parent
		}
		add(parent)
	}
	// sortedByCode - копия списка узлов по возрастанию кода (коды "n<номер>" уникальны).
	sortedByCode := func(list []*node) []*node {
		return slices.SortedFunc(slices.Values(list), func(a, b *node) int { return strings.Compare(a.code, b.code) })
	}
	var dfs func(n *node, prefix string, level int, out *[]string)
	dfs = func(n *node, prefix string, level int, out *[]string) {
		full := n.code
		if prefix != "" {
			full = prefix + "~" + n.code
		}
		*out = append(*out, strings.Repeat(".", level)+full)
		for _, c := range sortedByCode(n.children) {
			dfs(c, full, level+1, out)
		}
	}
	expected := func() []string {
		var out []string
		// Счета плана (корни 1..5 и их потомки) стоят перед созданными и не меняются.
		for _, r := range sortedByCode(roots) {
			dfs(r, "", 0, &out)
		}
		return out
	}
	inSubtree := func(n, anc *node) bool {
		for p := n; p != nil; p = p.parent {
			if p == anc {
				return true
			}
		}
		return false
	}
	remove := func(list []*node, n *node) []*node {
		for i, x := range list {
			if x == n {
				return append(list[:i:i], list[i+1:]...)
			}
		}
		return list
	}
	moved := 0
	planLen := int(env.queryInt(`SELECT count(*) FROM ledger_accounts`)) - len(all)
	for step := 0; step < 150; step++ {
		n := all[rnd.Intn(len(all))]
		var target *node
		if rnd.Intn(4) != 0 {
			target = all[rnd.Intn(len(all))]
		}
		in := ledger.AccountInput{Code: ledger.AccountCode(n.code), Name: "N", Currency: "USD", Kind: ledger.KindAssets}
		if target != nil {
			in.Parent = target.id
		}
		same := (target == nil && n.parent == nil) || (target != nil && n.parent == target)
		if target != nil && inSubtree(target, n) {
			if vs := env.updateRejected(n.id, in); vs[0].Key != "error.account_parent_cycle" {
				t.Fatalf("step %d: cycle: %+v", step, vs)
			}
			continue
		}
		if (n.parent == nil) != (target == nil) { // перенос на верхний уровень или с него запрещен
			if vs := env.updateRejected(n.id, in); vs[0].Key != ledger.KeyAccountTopLevelMove {
				t.Fatalf("step %d: top level: %+v", step, vs)
			}
			continue
		}
		_, vs, err := env.svc.UpdateAccount(env.ctx, n.id, in)
		if err != nil {
			t.Fatal(err)
		}
		if len(vs) > 0 { // полный код уже занят: после переноса у родителя два потомка с одним кодом невозможны
			if vs[0].Key != "error.account_code_duplicate" {
				t.Fatalf("step %d: %+v", step, vs)
			}
			continue
		}
		if !same {
			moved++
			if n.parent == nil {
				roots = remove(roots, n)
			} else {
				n.parent.children = remove(n.parent.children, n)
			}
			n.parent = target
			if target == nil {
				roots = append(roots, n)
			} else {
				target.children = append(target.children, n)
			}
		}
		assertNestedSet(t, env)
		got := env.tree()[planLen:]
		if want := expected(); !reflect.DeepEqual(got, want) {
			t.Fatalf("step %d: tree = %v\nwant %v", step, got, want)
		}
	}
	if moved < 40 {
		t.Errorf("only %d moves were performed, the scenario is too weak", moved)
	}
}
