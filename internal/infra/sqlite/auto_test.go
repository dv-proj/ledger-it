package sqlite

import (
	"context"
	"fmt"
	"testing"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/app/commands"
	"github.com/dv-proj/ledger-it/internal/app/queries"
	"github.com/dv-proj/ledger-it/internal/domain/catalog"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

type fixture struct {
	t     *testing.T
	ctx   context.Context
	uow   *UnitOfWork
	clock shared.Clock
	cat   *commands.Catalog
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db, _ := openTemp(t)
	f := &fixture{t: t, ctx: context.Background(), uow: NewUnitOfWork(db), clock: shared.FixedClock(20261027143005)}
	f.cat = commands.NewCatalog(f.uow, f.clock)
	_, err := commands.NewSystem(f.uow, f.clock).Init(f.ctx, commands.InitCmd{BaseCode: "RUB", BaseName: "Рубль", BaseScale: 2, CreateDefaultChart: true})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// auto выполняет fn над AutoAccounts в транзакции.
func (f *fixture) auto(fn func(a *chart.AutoAccounts, r app.Repositories) error) {
	f.t.Helper()
	err := f.uow.Do(f.ctx, func(ctx context.Context, r app.Repositories) error {
		return fn(chart.NewAutoAccounts(app.Deps(r), ":", f.clock.Now()), r)
	})
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) get(full shared.FullCode) chart.Snapshot {
	f.t.Helper()
	var s chart.Snapshot
	err := f.uow.View(f.ctx, func(ctx context.Context, r app.Repositories) error {
		a, err := r.Accounts().GetByFullCode(ctx, full)
		if err == nil {
			s = a.Snapshot()
		}
		return err
	})
	if err != nil {
		f.t.Fatalf("%s: %v", full, err)
	}
	return s
}

func TestAutoAccountsFindOrCreate(t *testing.T) {
	f := newFixture(t)
	wh := must1(f.cat.CreateWarehouse(f.ctx, "HOME", "Дом", ""))
	cof := must1(f.cat.CreateCommodity(f.ctx, catalog.NewCommodityParams{Code: "COFFEE", Name: "Кофе в зёрнах", Kind: shared.CommodityGoods, Unit: "г"}))
	tea := must1(f.cat.CreateCommodity(f.ctx, catalog.NewCommodityParams{Code: "TEA", Name: "Чай", Kind: shared.CommodityGoods, Unit: "г"}))
	ivan := must1(f.cat.CreateCounterparty(f.ctx, "IVAN", "Иван", shared.CounterpartyPerson, ""))

	var inv, inv2, invTea, debt, debt2, debtCred chart.Snapshot
	f.auto(func(a *chart.AutoAccounts, _ app.Repositories) error {
		x, err := a.InventoryAccount(f.ctx, wh.ID, cof.ID)
		if err != nil {
			return err
		}
		inv = x.Snapshot()
		y, err := a.InventoryAccount(f.ctx, wh.ID, cof.ID) // повтор находит тот же
		if err != nil {
			return err
		}
		inv2 = y.Snapshot()
		z, err := a.InventoryAccount(f.ctx, wh.ID, tea.ID) // та же группа
		if err != nil {
			return err
		}
		invTea = z.Snapshot()
		d, err := a.DebtAccount(f.ctx, shared.RoleReceivable, ivan.ID, 1)
		if err != nil {
			return err
		}
		debt = d.Snapshot()
		d2, err := a.DebtAccount(f.ctx, shared.RoleReceivable, ivan.ID, 1)
		if err != nil {
			return err
		}
		debt2 = d2.Snapshot()
		c, err := a.DebtAccount(f.ctx, shared.RolePayable, ivan.ID, 1)
		if err != nil {
			return err
		}
		debtCred = c.Snapshot()
		return nil
	})
	if inv.FullCode != "ASSET|INVENTORY|Склад_HOME|COFFEE" || inv.Name != "Кофе в зёрнах" || !inv.IsAuto || inv.Role != shared.RoleInventory ||
		inv.WarehouseID != wh.ID || inv.CommodityID != cof.ID || inv.AutoCode != "COFFEE" || inv.PurposeKind != "" {
		t.Errorf("inventory: %+v", inv)
	}
	if inv2.ID != inv.ID || invTea.ParentID != inv.ParentID || invTea.FullCode != "ASSET|INVENTORY|Склад_HOME|TEA" {
		t.Errorf("repeat/tea: %+v %+v", inv2, invTea)
	}
	grp := f.get("ASSET|INVENTORY|Склад_HOME")
	if !grp.IsGroup || !grp.IsAuto || grp.PurposeKind != shared.PurposeWarehouse || grp.PurposeID != shared.PurposeID(wh.ID) || grp.Name != "Дом" || grp.AutoCode != "Склад_HOME" {
		t.Errorf("group: %+v", grp)
	}
	wantDebt := shared.FullCode(fmt.Sprintf("ASSET|RECEIVABLE|Долги_%d_RUB", ivan.ID))
	if debt.FullCode != wantDebt || debt.Name != "Иван (RUB)" || debt2.ID != debt.ID || debt.CounterpartyID != ivan.ID || debt.Role != shared.RoleReceivable {
		t.Errorf("debt: %+v", debt)
	}
	if want := shared.FullCode(fmt.Sprintf("LIAB|PAYABLE|Долги_%d_RUB", ivan.ID)); debtCred.FullCode != want || debtCred.Type != shared.TypeLiability {
		t.Errorf("creditor debt: %+v", debtCred)
	}

	// пересчёт автокодов: смена кода склада и товара
	_, regen, err := f.cat.UpdateWarehouse(f.ctx, wh.ID, catalog.WarehousePatch{Code: ptr(shared.Code("HOUSE")), Name: ptr(shared.Name("Дом, милый дом"))})
	if err != nil {
		t.Fatal(err)
	}
	got := map[shared.AccountID]chart.Regenerated{}
	for _, r := range regen {
		got[r.AccountID] = r
	}
	if len(regen) != 3 || got[grp.ID].OldFullCode != "ASSET|INVENTORY|Склад_HOME" || got[grp.ID].NewFullCode != "ASSET|INVENTORY|Склад_HOUSE" ||
		got[inv.ID].NewFullCode != "ASSET|INVENTORY|Склад_HOUSE|COFFEE" {
		t.Errorf("regenerated: %+v", regen)
	}
	if g := f.get("ASSET|INVENTORY|Склад_HOUSE"); g.Name != "Дом, милый дом" || g.AutoCode != "Склад_HOUSE" || g.AutoName != "Дом, милый дом" {
		t.Errorf("group after update: %+v", g)
	}
	// смена кода товара меняет код листа
	_, regen, err = f.cat.UpdateCommodity(f.ctx, cof.ID, catalog.CommodityPatch{Code: ptr(shared.Code("ARABICA"))})
	if err != nil || len(regen) != 1 || regen[0].NewFullCode != "ASSET|INVENTORY|Склад_HOUSE|ARABICA" {
		t.Errorf("commodity regen: %v %+v", err, regen)
	}
	// правка кода вручную исключает счёт из пересчёта
	err = f.uow.Do(f.ctx, func(ctx context.Context, r app.Repositories) error {
		a, err := r.Accounts().GetByFullCode(ctx, "ASSET|INVENTORY|Склад_HOUSE|TEA")
		if err != nil {
			return err
		}
		return chart.NewAccountTree(r.Accounts()).ChangeCode(ctx, a, "MY_TEA")
	})
	if err != nil {
		t.Fatal(err)
	}
	_, regen, err = f.cat.UpdateCommodity(f.ctx, tea.ID, catalog.CommodityPatch{Code: ptr(shared.Code("TEA2")), Name: ptr(shared.Name("Чай чёрный"))})
	if err != nil || len(regen) != 1 { // код правили вручную, имя — нет
		t.Fatalf("manual code: %v %+v", err, regen)
	}
	if s := f.get("ASSET|INVENTORY|Склад_HOUSE|MY_TEA"); s.Name != "Чай чёрный" || s.AutoCode != "TEA" {
		t.Errorf("manual-code account: %+v", s)
	}
	// контрагент: имя меняет наименование долговых счетов, код счёта зависит от id и не меняется
	_, regen, err = f.cat.UpdateCounterparty(f.ctx, ivan.ID, catalog.CounterpartyPatch{Name: ptr(shared.Name("Иван Петров"))})
	if err != nil || len(regen) != 2 || regen[0].OldFullCode != regen[0].NewFullCode {
		t.Errorf("counterparty regen: %v %+v", err, regen)
	}
	if s := f.get(wantDebt); s.Name != "Иван Петров (RUB)" {
		t.Errorf("debt name: %+v", s)
	}

	// коллизия кода внутри группы → суффикс _2
	other := must1(f.cat.CreateCommodity(f.ctx, catalog.NewCommodityParams{Code: "TEA3", Name: "Чай зелёный", Kind: shared.CommodityGoods, Unit: "г"}))
	f.auto(func(a *chart.AutoAccounts, _ app.Repositories) error {
		_, err := a.InventoryAccount(f.ctx, wh.ID, other.ID)
		return err
	})
	if _, _, err = f.cat.UpdateCommodity(f.ctx, cof.ID, catalog.CommodityPatch{Code: ptr(shared.Code("ARA_BICA"))}); err != nil {
		t.Fatal(err)
	}
	// "ARA:BICA" после замены разделителя на "_" даёт тот же код → суффикс
	_, regen, err = f.cat.UpdateCommodity(f.ctx, other.ID, catalog.CommodityPatch{Code: ptr(shared.Code("ARA:BICA"))})
	if err != nil || len(regen) != 1 || regen[0].NewFullCode != "ASSET|INVENTORY|Склад_HOUSE|ARA_BICA_2" {
		t.Errorf("collision suffix: %v %+v", err, regen)
	}
}

func ptr[T any](v T) *T { return &v }

func must1[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// AutoAccounts без привязанных системных групп сообщает об этом, а не создаёт мусор.
func TestAutoAccountsNeedsSystemGroup(t *testing.T) {
	db, _ := openTemp(t)
	ctx := context.Background()
	uow := NewUnitOfWork(db)
	clock := shared.FixedClock(20261027143005)
	if _, err := commands.NewSystem(uow, clock).Init(ctx, commands.InitCmd{BaseCode: "RUB", BaseName: "Рубль"}); err != nil {
		t.Fatal(err)
	}
	cat := commands.NewCatalog(uow, clock)
	w := must1(cat.CreateWarehouse(ctx, "HOME", "Дом", ""))
	err := uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		_, err := chart.NewAutoAccounts(app.Deps(r), ":", 1).InventoryAccount(ctx, w.ID, 1)
		return err
	})
	if e, ok := shared.AsError(err); !ok || e.Name != shared.NameNotFound {
		t.Fatalf("err = %v", err)
	}
}

// Испорченное дерево обнаруживается CheckIntegrity и чинится RebuildTree.
func TestRebuildTreeRepairsCorruption(t *testing.T) {
	f := newFixture(t)
	db := f.uow.db
	mustExec(t, db, "UPDATE accounts SET lft = lft + 7, rgt = rgt + 7 WHERE code IN ('FOOD', 'FEES')")
	mustExec(t, db, "UPDATE accounts SET full_code = 'BROKEN' WHERE code = 'SALARY'")
	mustExec(t, db, "UPDATE accounts SET depth = 5 WHERE code = 'OTHER'")
	q := queries.NewSystem(f.uow)
	issues, err := q.CheckIntegrity(f.ctx)
	if err != nil || len(issues) < 4 {
		t.Fatalf("issues: %v %v", issues, err)
	}
	n, err := commands.NewSystem(f.uow, f.clock).RebuildTree(f.ctx)
	if err != nil || n == 0 {
		t.Fatalf("rebuild: %d %v", n, err)
	}
	if issues, _ := q.CheckIntegrity(f.ctx); len(issues) != 0 {
		t.Fatalf("after rebuild: %v", issues)
	}
	if s := f.get("INCOME|SALARY"); s.Code != "SALARY" {
		t.Errorf("salary: %+v", s)
	}
	if n, _ := commands.NewSystem(f.uow, f.clock).RebuildTree(f.ctx); n != 0 {
		t.Errorf("second rebuild changed %d", n)
	}
}
