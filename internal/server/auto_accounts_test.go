package server_test

import (
	"strconv"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

// TestStage5AutoAccounts — приёмка автосчетов запасов (domain/chart/README.md).
func TestStage5AutoAccounts(t *testing.T) {
	s := newStock(t)
	b := s.books
	b.opening(20261001, b.card, 1_000_000, nil)
	b.buy(20261002, s.home, s.coffee, 1, 100)

	// первое поступление: группа Warehouse_HOME с назначением и лист COFFEE, оба is_auto
	g := b.byCode("ASSET|INVENTORY|Warehouse_HOME")
	leaf := b.byCode("ASSET|INVENTORY|Warehouse_HOME|COFFEE")
	if !g.IsGroup || !g.IsAuto || g.PurposeKind != "warehouse" || g.PurposeId != s.home || g.Name != "Дом" {
		t.Fatalf("group %+v", g)
	}
	if leaf.IsGroup || !leaf.IsAuto || leaf.Role != "inventory" || leaf.WarehouseId != s.home || leaf.CommodityId != s.coffee ||
		leaf.ParentId != g.Id || leaf.Name != "Кофе в зёрнах" || leaf.PurposeKind != "" {
		t.Fatalf("leaf %+v", leaf)
	}

	// переименование и перемещение автосчёта и группы: следующая покупка находит тот же счёт
	store := must(b.acc.Create(b.ctx, &ledgerv1.CreateAccountRequest{ParentId: b.byCode("ASSET").Id, Code: "STORE", Name: "Кладовка", Type: "asset", Role: "group", IsGroup: true}))
	must(b.acc.Update(b.ctx, &ledgerv1.UpdateAccountRequest{Id: g.Id, Code: ptr("MYHOME"), Name: ptr("Моя квартира")}))
	must(b.acc.Update(b.ctx, &ledgerv1.UpdateAccountRequest{Id: leaf.Id, Code: ptr("BEANS"), Name: ptr("Зёрна")}))
	must(b.acc.Move(b.ctx, &ledgerv1.MoveAccountRequest{Id: g.Id, NewParentId: store.Id}))
	before := len(b.listAll())
	tx := b.buy(20261003, s.home, s.coffee, 2, 300)
	wantPosting(t, tx, leaf.Id, 2, 300)
	if after := len(b.listAll()); after != before {
		t.Fatalf("accounts %d -> %d", before, after)
	}
	if got := b.get(leaf.Id).FullCode; got != "ASSET|STORE|MYHOME|BEANS" {
		t.Fatalf("full code %s", got)
	}

	// пользовательская группа с назначением получает новые счета склада
	dacha := b.warehouse("DACHA", "Дача")
	ug := must(b.acc.Create(b.ctx, &ledgerv1.CreateAccountRequest{ParentId: b.byCode("ASSET").Id, Code: "DACHA", Name: "Дача", Type: "asset", Role: "group",
		IsGroup: true, PurposeKind: "warehouse", PurposeId: dacha}))
	b.buy(20261004, dacha, s.coffee, 1, 10)
	dl := b.get(b.inv(dacha, s.coffee))
	if dl.ParentId != ug.Id || dl.FullCode != "ASSET|DACHA|COFFEE" || !dl.IsAuto || ug.IsAuto {
		t.Fatalf("dacha leaf %+v", dl)
	}

	// смена шаблона: существующие коды прежние, новые — по новому шаблону
	must(b.set.SetAccountTemplates(b.ctx, &ledgerv1.SetAccountTemplatesRequest{PurposeKind: "warehouse", ItemCodeTemplate: ptr("{commodity_code}_X")}))
	tea := b.commodity("TEA", "Чай")
	b.buy(20261005, s.home, tea, 1, 10)
	if got := b.get(leaf.Id).Code; got != "BEANS" {
		t.Fatalf("existing code changed: %s", got)
	}
	if got := b.get(dl.Id).Code; got != "COFFEE" {
		t.Fatalf("existing code changed: %s", got)
	}
	if got := b.get(b.inv(s.home, tea)).Code; got != "TEA_X" {
		t.Fatalf("new template: %s", got)
	}
	must(b.set.SetAccountTemplates(b.ctx, &ledgerv1.SetAccountTemplatesRequest{PurposeKind: "warehouse", ItemCodeTemplate: ptr("{commodity_code}")}))
}

func TestStage5AutoAccountsRegeneration(t *testing.T) {
	s := newStock(t)
	b := s.books
	b.opening(20261001, b.card, 1_000_000, nil)
	dacha := b.warehouse("DACHA", "Дача")
	garage := b.warehouse("GARAGE", "Гараж")
	b.buy(20261002, s.home, s.coffee, 1, 100)
	b.buy(20261002, dacha, s.coffee, 1, 100)
	b.buy(20261002, garage, s.coffee, 1, 100)
	// группу гаража правят вручную
	gg := b.byCode("ASSET|INVENTORY|Warehouse_GARAGE")
	must(b.acc.Update(b.ctx, &ledgerv1.UpdateAccountRequest{Id: gg.Id, Code: ptr("GAR")}))

	// HOME → HOUSE: группа переименована, full_code листа пересчитан
	up := must(b.dict.UpdateWarehouse(b.ctx, &ledgerv1.UpdateWarehouseRequest{Id: s.home, Code: ptr("HOUSE")}))
	if len(up.RegeneratedAccounts) != 2 {
		t.Fatalf("regenerated %+v", up.RegeneratedAccounts)
	}
	if got := b.get(b.inv(s.home, s.coffee)).FullCode; got != "ASSET|INVENTORY|Warehouse_HOUSE|COFFEE" {
		t.Fatalf("leaf %s", got)
	}
	b.byCode("ASSET|INVENTORY|Warehouse_HOUSE")
	// ручная правка не затрагивается
	must(b.dict.UpdateWarehouse(b.ctx, &ledgerv1.UpdateWarehouseRequest{Id: garage, Code: ptr("GARAGE2")}))
	if got := b.get(gg.Id).Code; got != "GAR" {
		t.Fatalf("manual group changed: %s", got)
	}

	// код товара: автосчета на всех складах и в долгах
	b.setPrice(b.usd, 20261001, 100, 9_000)
	b.opening(20261001, b.cash, 10_000, nil)
	ivan := b.cp("IVAN", "Иван")
	must(b.op.DebtGive(b.ctx, &ledgerv1.DebtRequest{Op: opcp(20261003, ivan), MoneyAccountId: b.cash, Amount: 1_000}))
	debts := must(b.acc.List(b.ctx, &ledgerv1.ListAccountsRequest{Role: "receivable"})).Items
	if len(debts) != 1 || debts[0].Code != "Debts_"+itoa(ivan)+"_USD" {
		t.Fatalf("debt %+v", debts)
	}
	must(b.dict.UpdateCommodity(b.ctx, &ledgerv1.UpdateCommodityRequest{Id: b.usd, Code: ptr("DOLLAR")}))
	if got := b.get(debts[0].Id).Code; got != "Debts_"+itoa(ivan)+"_DOLLAR" {
		t.Fatalf("debt code %s", got)
	}
	cu := must(b.dict.UpdateCommodity(b.ctx, &ledgerv1.UpdateCommodityRequest{Id: s.coffee, Code: ptr("ARABICA")}))
	if len(cu.RegeneratedAccounts) != 3 {
		t.Fatalf("regenerated %+v", cu.RegeneratedAccounts)
	}
	for _, w := range []int64{s.home, dacha, garage} {
		if got := b.get(b.inv(w, s.coffee)).Code; got != "ARABICA" {
			t.Fatalf("warehouse %d leaf %s", w, got)
		}
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// TestStage5CodeCollision — коллизия кода внутри группы даёт суффикс _2.
func TestStage5CodeCollision(t *testing.T) {
	s := newStock(t)
	b := s.books
	b.opening(20261001, b.card, 1_000_000, nil)
	must(b.set.SetAccountTemplates(b.ctx, &ledgerv1.SetAccountTemplatesRequest{PurposeKind: "warehouse", ItemCodeTemplate: ptr("ITEM")}))
	tea := b.commodity("TEA", "Чай")
	b.buy(20261002, s.home, s.coffee, 1, 100)
	b.buy(20261002, s.home, tea, 1, 100)
	if got := b.get(b.inv(s.home, s.coffee)).Code; got != "ITEM" {
		t.Fatalf("first %s", got)
	}
	if got := b.get(b.inv(s.home, tea)).FullCode; got != "ASSET|INVENTORY|Warehouse_HOME|ITEM_2" {
		t.Fatalf("second %s", got)
	}
}
