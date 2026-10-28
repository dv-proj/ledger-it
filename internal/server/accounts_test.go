package server_test

import (
	"strings"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

func TestAccountCodeRules(t *testing.T) {
	e := newEnv(t)
	e.initRUB()
	money := e.byCode("ASSET|MONEY")
	create := func(parent int64, code string) (*ledgerv1.Account, error) {
		return e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: parent, Code: code, Name: "Касса", Type: "asset", Role: "cash", CommodityId: 1})
	}
	for _, code := range []string{"", "A|B", "A:B", " A", strings.Repeat("я", 65)} {
		_, err := create(money.Id, code)
		wantErr(t, err, "INVALID_CODE")
	}
	a := must(create(money.Id, "CASH"))
	if a.FullCode != "ASSET|MONEY|CASH" || a.DisplayCode != "ASSET:MONEY:CASH" || a.ParentId != money.Id || a.Depth != 2 {
		t.Errorf("created: %+v", a)
	}
	_, err := create(money.Id, "CASH") // дубликат в группе
	wantErr(t, err, "INVALID_CODE")
	if _, err := create(e.byCode("ASSET|DEPOSITS").Id, "CASH"); err != nil { // тот же код в другой группе
		t.Fatal(err)
	}
	// смена кода: на занятый → INVALID_CODE; на разделитель → INVALID_CODE; на новый → full_code и порядок
	must(create(money.Id, "BANK"))
	_, err = e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: a.Id, Code: ptr("BANK")})
	wantErr(t, err, "INVALID_CODE")
	_, err = e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: a.Id, Code: ptr("A:B")})
	wantErr(t, err, "INVALID_CODE")
	_, err = e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: a.Id, Code: ptr("")})
	wantErr(t, err, "INVALID_CODE")
	up := must(e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: a.Id, Code: ptr("ZZ"), Name: ptr("Новая")}))
	if up.FullCode != "ASSET|MONEY|ZZ" || up.Name != "Новая" {
		t.Errorf("renamed: %+v", up)
	}
	kids := must(e.acc.List(e.ctx, &ledgerv1.ListAccountsRequest{SubtreeOf: money.Id}))
	if len(kids.Items) != 2 || kids.Items[0].Code != "BANK" || kids.Items[1].Code != "ZZ" {
		t.Errorf("sibling order after rename: %+v", kids.Items)
	}
	// income/expense/equity — только в базовой валюте
	usd := must(e.dict.CreateCommodity(e.ctx, &ledgerv1.CreateCommodityRequest{Code: "USD", Name: "Доллар", Kind: "currency", Unit: "$", Scale: 2}))
	_, err = e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: e.byCode("INCOME").Id, Code: "USD_IN", Name: "x", Type: "income", Role: "income", CommodityId: usd.Id})
	wantErr(t, err, "VALIDATION")
	must(e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: money.Id, Code: "USD", Name: "Доллары", Type: "asset", Role: "cash", CommodityId: usd.Id}))
}

func TestGetByFullCodeBothForms(t *testing.T) {
	e := newEnv(t)
	e.initRUB()
	want := must(e.acc.Get(e.ctx, &ledgerv1.IdRequest{Id: e.byCode("EXPENSE|CONSUMPTION|FOOD").Id}))
	for _, form := range []string{"EXPENSE|CONSUMPTION|FOOD", "EXPENSE:CONSUMPTION:FOOD"} {
		if g := must(e.acc.GetByFullCode(e.ctx, &ledgerv1.GetAccountByFullCodeRequest{FullCode: form})); g.Id != want.Id {
			t.Errorf("%s -> %+v", form, g)
		}
	}
	_, err := e.acc.GetByFullCode(e.ctx, &ledgerv1.GetAccountByFullCodeRequest{FullCode: "EXPENSE:NOPE"})
	wantErr(t, err, "NOT_FOUND")
	for _, bad := range []string{"", "A::B", ":A"} {
		_, err = e.acc.GetByFullCode(e.ctx, &ledgerv1.GetAccountByFullCodeRequest{FullCode: bad})
		wantErr(t, err, "INVALID_CODE")
	}
}

func TestTreeOperationsAndErrors(t *testing.T) {
	e := newEnv(t)
	e.initRUB()
	money, dep := e.byCode("ASSET|MONEY"), e.byCode("ASSET|DEPOSITS")
	grp := func(parent int64, code string) *ledgerv1.Account {
		return must(e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: parent, Code: code, Name: code, Type: "asset", Role: "group", IsGroup: true}))
	}
	leaf := func(parent int64, code string) *ledgerv1.Account {
		return must(e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: parent, Code: code, Name: code, Type: "asset", Role: "cash", CommodityId: 1}))
	}
	cards, bank := grp(money.Id, "CARDS"), leaf(money.Id, "WALLET")
	visa := leaf(cards.Id, "VISA")
	leaf(cards.Id, "MIR")

	// переименование группы пересчитывает full_code всего поддерева
	must(e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: cards.Id, Code: ptr("PLASTIC")}))
	if a := must(e.acc.Get(e.ctx, &ledgerv1.IdRequest{Id: visa.Id})); a.FullCode != "ASSET|MONEY|PLASTIC|VISA" || a.Depth != 3 {
		t.Errorf("after rename: %+v", a)
	}
	// перемещение группы: full_code, depth, parent
	moved := must(e.acc.Move(e.ctx, &ledgerv1.MoveAccountRequest{Id: cards.Id, NewParentId: dep.Id}))
	if moved.FullCode != "ASSET|DEPOSITS|PLASTIC" || moved.ParentId != dep.Id {
		t.Errorf("moved: %+v", moved)
	}
	for _, c := range []struct{ code, full string }{{"VISA", "ASSET|DEPOSITS|PLASTIC|VISA"}, {"MIR", "ASSET|DEPOSITS|PLASTIC|MIR"}} {
		if a := e.byCode(c.full); a.Code != c.code || a.Depth != 3 {
			t.Errorf("%s: %+v", c.code, a)
		}
	}
	if tr := must(e.acc.Tree(e.ctx, &ledgerv1.AccountTreeRequest{RootId: dep.Id})); len(tr.Nodes) != 4 || tr.Nodes[0].Account.Id != dep.Id ||
		tr.Nodes[1].Account.Id != cards.Id || tr.Nodes[2].Account.Code != "MIR" {
		t.Errorf("tree: %v", tr.Nodes)
	}
	if tr := must(e.acc.Tree(e.ctx, &ledgerv1.AccountTreeRequest{RootId: dep.Id, MaxDepth: 2})); len(tr.Nodes) != 2 {
		t.Errorf("tree max_depth: %d", len(tr.Nodes))
	}
	if tr := must(e.acc.Tree(e.ctx, &ledgerv1.AccountTreeRequest{MaxDepth: 1})); len(tr.Nodes) != 5 || !tr.Nodes[0].QtyDefined {
		t.Errorf("tree roots: %d", len(tr.Nodes))
	}
	// в корень
	root := must(e.acc.Move(e.ctx, &ledgerv1.MoveAccountRequest{Id: bank.Id, NewParentId: 0}))
	if root.ParentId != 0 || root.Depth != 0 || root.FullCode != "WALLET" {
		t.Errorf("to root: %+v", root)
	}

	// ошибки дерева
	_, err := e.acc.Move(e.ctx, &ledgerv1.MoveAccountRequest{Id: dep.Id, NewParentId: cards.Id}) // в своё поддерево
	wantErr(t, err, "TREE_CONFLICT")
	_, err = e.acc.Move(e.ctx, &ledgerv1.MoveAccountRequest{Id: dep.Id, NewParentId: dep.Id})
	wantErr(t, err, "TREE_CONFLICT")
	_, err = e.acc.Move(e.ctx, &ledgerv1.MoveAccountRequest{Id: cards.Id, NewParentId: e.byCode("INCOME").Id}) // родитель другого типа
	wantErr(t, err, "TREE_CONFLICT")
	_, err = e.acc.Move(e.ctx, &ledgerv1.MoveAccountRequest{Id: cards.Id, NewParentId: visa.Id}) // родитель — не группа
	wantErr(t, err, "TREE_CONFLICT")
	_, err = e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: visa.Id, Code: "X", Name: "x", Type: "asset", Role: "cash", CommodityId: 1})
	wantErr(t, err, "TREE_CONFLICT")
	_, err = e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: e.byCode("INCOME").Id, Code: "X", Name: "x", Type: "asset", Role: "cash", CommodityId: 1})
	wantErr(t, err, "TREE_CONFLICT")
	_, err = e.acc.Move(e.ctx, &ledgerv1.MoveAccountRequest{Id: 9999, NewParentId: 0})
	wantErr(t, err, "NOT_FOUND")
	_, err = e.acc.Delete(e.ctx, &ledgerv1.IdRequest{Id: cards.Id}) // есть потомки
	wantErr(t, err, "TREE_CONFLICT")
	_, err = e.acc.Delete(e.ctx, &ledgerv1.IdRequest{Id: dep.Id}) // системная группа с потомками
	wantErr(t, err, "TREE_CONFLICT")
	_, err = e.acc.Delete(e.ctx, &ledgerv1.IdRequest{Id: e.byCode("INCOME|SALARY").Id}) // привязан к system_accounts
	wantErr(t, err, "CONFLICT")
	// код, занятый в новой группе
	leaf(dep.Id, "VISA")
	_, err = e.acc.Move(e.ctx, &ledgerv1.MoveAccountRequest{Id: visa.Id, NewParentId: dep.Id})
	wantErr(t, err, "INVALID_CODE")

	// удаление листа: нумерация остаётся непрерывной
	before := len(e.listAll())
	must(e.acc.Delete(e.ctx, &ledgerv1.IdRequest{Id: bank.Id}))
	if len(e.listAll()) != before-1 {
		t.Error("delete")
	}
	_, err = e.acc.Get(e.ctx, &ledgerv1.IdRequest{Id: bank.Id})
	wantErr(t, err, "NOT_FOUND")
	if v := must(e.sys.CheckIntegrity(e.ctx, &ledgerv1.Empty{})); len(v.Issues) != 0 {
		t.Errorf("integrity: %v", v.Issues)
	}
	if r := must(e.sys.RebuildTree(e.ctx, &ledgerv1.Empty{})); r.Changed != 0 {
		t.Errorf("rebuild changed %d", r.Changed)
	}
}

func TestCloseReopenSetSystem(t *testing.T) {
	e := newEnv(t)
	e.initRUB()
	a := must(e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: e.byCode("ASSET|MONEY").Id, Code: "C", Name: "C", Type: "asset", Role: "cash", CommodityId: 1}))
	c := must(e.acc.Close(e.ctx, &ledgerv1.CloseAccountRequest{Id: a.Id, Date: 20261001}))
	if c.ClosedOn != 20261001 {
		t.Errorf("closed_on %d", c.ClosedOn)
	}
	if l := must(e.acc.List(e.ctx, &ledgerv1.ListAccountsRequest{Role: "cash"})); len(l.Items) != 0 {
		t.Error("closed account must be hidden by default")
	}
	if l := must(e.acc.List(e.ctx, &ledgerv1.ListAccountsRequest{Role: "cash", IncludeClosed: true})); len(l.Items) != 1 {
		t.Error("include_closed")
	}
	if r := must(e.acc.Reopen(e.ctx, &ledgerv1.IdRequest{Id: a.Id})); r.ClosedOn != 0 {
		t.Error("reopen")
	}
	_, err := e.acc.Close(e.ctx, &ledgerv1.CloseAccountRequest{Id: a.Id, Date: 20261301})
	wantErr(t, err, "VALIDATION")
	_, err = e.acc.Close(e.ctx, &ledgerv1.CloseAccountRequest{Id: e.byCode("ASSET").Id, Date: 20261001})
	wantErr(t, err, "VALIDATION")

	// SetSystem: роль и тип должны совпасть
	_, err = e.acc.SetSystem(e.ctx, &ledgerv1.SetSystemRequest{Code: "opening_equity", AccountId: a.Id})
	wantErr(t, err, "VALIDATION")
	_, err = e.acc.SetSystem(e.ctx, &ledgerv1.SetSystemRequest{Code: "nope", AccountId: a.Id})
	wantErr(t, err, "NOT_FOUND")
	other := must(e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: e.byCode("EQUITY").Id, Code: "OPEN2", Name: "x", Type: "equity", Role: "equity", CommodityId: 1}))
	if s := must(e.acc.SetSystem(e.ctx, &ledgerv1.SetSystemRequest{Code: "opening_equity", AccountId: other.Id})); s.AccountId != other.Id {
		t.Errorf("set system: %+v", s)
	}
	must(e.acc.Delete(e.ctx, &ledgerv1.IdRequest{Id: a.Id}))
}

func TestPurposeRules(t *testing.T) {
	e := newEnv(t)
	e.initRUB()
	h1 := must(e.dict.CreateWarehouse(e.ctx, &ledgerv1.CreateWarehouseRequest{Code: "HOME", Name: "Дом"}))
	h2 := must(e.dict.CreateWarehouse(e.ctx, &ledgerv1.CreateWarehouseRequest{Code: "DACHA", Name: "Дача"}))
	inv := e.byCode("ASSET|INVENTORY")
	mk := func(code string, id int64, typ string) (*ledgerv1.Account, error) {
		return e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: inv.Id, Code: code, Name: code, Type: typ, Role: "group", IsGroup: true, PurposeKind: "warehouse", PurposeId: id})
	}
	g1 := must(mk("G1", h1.Id, "asset"))
	if g1.PurposeKind != "warehouse" || g1.PurposeId != h1.Id || g1.IsAuto {
		t.Errorf("g1: %+v", g1)
	}
	if f := must(e.acc.FindByPurpose(e.ctx, &ledgerv1.FindByPurposeRequest{PurposeKind: "warehouse", PurposeId: h1.Id})); f.Id != g1.Id {
		t.Errorf("find: %+v", f)
	}
	_, err := e.acc.FindByPurpose(e.ctx, &ledgerv1.FindByPurposeRequest{PurposeKind: "warehouse", PurposeId: h2.Id})
	wantErr(t, err, "NOT_FOUND")

	// занятое назначение → CONFLICT (создание и Update)
	_, err = mk("G1B", h1.Id, "asset")
	wantErr(t, err, "CONFLICT")
	g2 := must(mk("G2", h2.Id, "asset"))
	_, err = e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: g2.Id, PurposeKind: ptr("warehouse"), PurposeId: ptr(h1.Id)})
	wantErr(t, err, "CONFLICT")
	// назначение листу → VALIDATION
	leaf := must(e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: g1.Id, Code: "L", Name: "L", Type: "asset", Role: "cash", CommodityId: 1}))
	_, err = e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: leaf.Id, PurposeKind: ptr("warehouse"), PurposeId: ptr(h2.Id)})
	wantErr(t, err, "VALIDATION")
	_, err = e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: g1.Id, Code: "L2", Name: "L", Type: "asset", Role: "cash", CommodityId: 1, PurposeKind: "warehouse", PurposeId: 5})
	wantErr(t, err, "VALIDATION")
	// несуществующий объект, неизвестный вид, неполная пара, чужой тип
	_, err = mk("G3", 999, "asset")
	wantErr(t, err, "VALIDATION")
	_, err = e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: inv.Id, Code: "G4", Name: "x", Type: "asset", Role: "group", IsGroup: true, PurposeKind: "nope", PurposeId: 1})
	wantErr(t, err, "VALIDATION")
	_, err = e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: inv.Id, Code: "G5", Name: "x", Type: "asset", Role: "group", IsGroup: true, PurposeKind: "warehouse"})
	wantErr(t, err, "VALIDATION")
	_, err = e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{Code: "LG", Name: "x", Type: "liability", Role: "group", IsGroup: true, PurposeKind: "warehouse", PurposeId: h2.Id})
	wantErr(t, err, "VALIDATION") // warehouse → группы типа asset
	_, err = e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: g2.Id, PurposeKind: ptr("warehouse")})
	wantErr(t, err, "VALIDATION")
	// снять и переназначить
	cleared := must(e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: g1.Id, PurposeKind: ptr(""), PurposeId: ptr(int64(0))}))
	if cleared.PurposeKind != "" || cleared.PurposeId != 0 {
		t.Errorf("clear: %+v", cleared)
	}
	if u := must(e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: g2.Id, PurposeKind: ptr("warehouse"), PurposeId: ptr(h1.Id)})); u.PurposeId != h1.Id {
		t.Errorf("reassign: %+v", u)
	}
}
