package server_test

import (
	"strconv"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

// stock — стенд этапа 5: склад HOME, товар COFFEE (goods, scale 0).
type stock struct {
	*books
	home, coffee int64
}

func newStock(t *testing.T) *stock {
	b := newBooks(t)
	s := &stock{books: b}
	s.home = s.warehouse("HOME", "Дом")
	s.coffee = s.commodity("COFFEE", "Кофе в зёрнах")
	return s
}

func (b *books) warehouse(code, name string) int64 {
	return must(b.dict.CreateWarehouse(b.ctx, &ledgerv1.CreateWarehouseRequest{Code: code, Name: name})).Id
}

func (b *books) commodity(code, name string) int64 {
	return must(b.dict.CreateCommodity(b.ctx, &ledgerv1.CreateCommodityRequest{Code: code, Name: name, Kind: "goods", Unit: "г"})).Id
}

func (b *books) buy(date int32, wh, c, qty, amount int64) *ledgerv1.Transaction {
	return must(b.op.Purchase(b.ctx, &ledgerv1.PurchaseRequest{Op: op(date), PayAccountId: b.card, PayAmount: amount,
		Lines: []*ledgerv1.PurchaseLine{{CommodityId: c, Qty: qty, WarehouseId: wh, Amount: amount}}})).Transaction
}

// inv возвращает автосчёт запасов (склад, товар).
func (b *books) inv(wh, c int64) int64 {
	b.t.Helper()
	l := must(b.acc.List(b.ctx, &ledgerv1.ListAccountsRequest{Role: "inventory", WarehouseId: wh, CommodityId: c, IncludeClosed: true})).Items
	if len(l) != 1 {
		b.t.Fatalf("inventory accounts for %d/%d: %d", wh, c, len(l))
	}
	return l[0].Id
}

func (b *books) get(id int64) *ledgerv1.Account {
	return must(b.acc.Get(b.ctx, &ledgerv1.IdRequest{Id: id}))
}

func TestStage5AverageCostAndConsume(t *testing.T) {
	s := newStock(t)
	b := s.books
	b.opening(20261001, b.card, 100_000, nil)
	t1 := b.buy(20261002, s.home, s.coffee, 10, 1_000)
	t2 := b.buy(20261003, s.home, s.coffee, 30, 4_200)
	inv := b.inv(s.home, s.coffee)
	wantPosting(t, t1, inv, 10, 1_000)
	wantPosting(t, t2, inv, 30, 4_200)
	wantPosting(t, t2, b.card, -4_200, -4_200)
	b.wantBal(inv, 40, 5_200)
	if t1.OperationType != "purchase" || len(t1.Postings) != 2 {
		t.Fatalf("purchase %+v", t1)
	}

	// 10 из 40 по средней: round(5200 × 10 / 40) = 1300; расход — счёт по умолчанию consumption_default_expense
	r := must(b.op.Consume(b.ctx, &ledgerv1.ConsumeRequest{Op: op(20261004), Lines: []*ledgerv1.ConsumeLine{{WarehouseId: s.home, CommodityId: s.coffee, Qty: 10}}}))
	wantPosting(t, r.Transaction, inv, -10, -1_300)
	wantPosting(t, r.Transaction, b.food, 1_300, 1_300)
	b.wantBal(inv, 30, 3_900)

	// перерасход
	_, err := b.op.Consume(b.ctx, &ledgerv1.ConsumeRequest{Op: op(20261005), Lines: []*ledgerv1.ConsumeLine{{AccountId: inv, Qty: 31}}})
	wantErr(t, err, "INSUFFICIENT_QTY")
	b.wantBal(inv, 30, 3_900)

	// товар с собственным счётом расхода по умолчанию; явный счёт строки важнее
	taxes := b.byCode("EXPENSE|TAXES").Id
	must(b.dict.UpdateCommodity(b.ctx, &ledgerv1.UpdateCommodityRequest{Id: s.coffee, DefaultExpenseAccountId: ptr(taxes)}))
	r = must(b.op.Consume(b.ctx, &ledgerv1.ConsumeRequest{Op: op(20261005), Lines: []*ledgerv1.ConsumeLine{{AccountId: inv, Qty: 1}}}))
	wantPosting(t, r.Transaction, taxes, 130, 130)
	r = must(b.op.Consume(b.ctx, &ledgerv1.ConsumeRequest{Op: op(20261005), Lines: []*ledgerv1.ConsumeLine{{AccountId: inv, Qty: 1, ExpenseAccountId: b.food}}}))
	wantPosting(t, r.Transaction, b.food, 130, 130)
	b.wantBal(inv, 28, 3_640)

	// всё: обнуляет value без остатка от округления
	r = must(b.op.Consume(b.ctx, &ledgerv1.ConsumeRequest{Op: op(20261006), Lines: []*ledgerv1.ConsumeLine{{AccountId: inv, All: true}}}))
	wantPosting(t, r.Transaction, inv, -28, -3_640)
	b.wantBal(inv, 0, 0)
	_, err = b.op.Consume(b.ctx, &ledgerv1.ConsumeRequest{Op: op(20261007), Lines: []*ledgerv1.ConsumeLine{{AccountId: inv, All: true}}})
	wantErr(t, err, "INSUFFICIENT_QTY")

	// отчёт о потреблении: consumption (10+1+1+28) ; покупки не списывали
	c := must(b.rep.Consumption(b.ctx, &ledgerv1.ConsumptionRequest{DateFrom: 20261001, DateTo: 20261031}))
	if len(c.Rows) != 1 || c.Rows[0].Qty != 40 || c.Rows[0].Value != 5_200 || c.Rows[0].WarehouseId != s.home || c.Rows[0].CommodityId != s.coffee {
		t.Fatalf("consumption %+v", c.Rows)
	}
	if c := must(b.rep.Consumption(b.ctx, &ledgerv1.ConsumptionRequest{DateFrom: 20261005, DateTo: 20261005})); c.Rows[0].Qty != 2 {
		t.Fatalf("consumption by day %+v", c.Rows)
	}
}

func TestStage5PurchaseForms(t *testing.T) {
	s := newStock(t)
	b := s.books
	taxes := b.byCode("EXPENSE|TAXES").Id
	milk := b.commodity("MILK", "Молоко")

	// проверки
	pl := func(l ...*ledgerv1.PurchaseLine) *ledgerv1.PurchaseRequest {
		return &ledgerv1.PurchaseRequest{Op: op(20261002), PayAccountId: b.card, PayAmount: 100, Lines: l}
	}
	for _, bad := range []*ledgerv1.PurchaseRequest{
		pl(&ledgerv1.PurchaseLine{CommodityId: s.coffee, Qty: 1, WarehouseId: s.home, Amount: 90}), // сумма не сходится
		pl(&ledgerv1.PurchaseLine{CommodityId: s.coffee, Qty: 0, WarehouseId: s.home, Amount: 100}),
		pl(&ledgerv1.PurchaseLine{CommodityId: s.coffee, Qty: 1, Amount: 100}),                  // нет склада
		pl(&ledgerv1.PurchaseLine{Amount: 100}),                                                 // услуга без расхода
		pl(&ledgerv1.PurchaseLine{CommodityId: s.coffee, Qty: 1, WarehouseId: 99, Amount: 100}), // склада нет
		{Op: op(20261002), PayAccountId: b.card, PayAmount: 100},
	} {
		_, err := b.op.Purchase(b.ctx, bad)
		if n := errName(err); n != "VALIDATION" && n != "NOT_FOUND" {
			t.Fatalf("bad purchase: %v", err)
		}
	}
	if n := len(b.listAll()); n != len(defaultChart)+2 { // + карточка и валютный счёт из стенда
		t.Fatalf("failed purchases created accounts: %d", n)
	}

	// несколько строк: товар, потребляемый сразу, услуга; контрагент — магазин
	shop := b.cp("SHOP", "Магазин")
	r := must(b.op.Purchase(b.ctx, &ledgerv1.PurchaseRequest{Op: opcp(20261002, shop), PayAccountId: b.card, PayAmount: 1_000,
		Lines: []*ledgerv1.PurchaseLine{
			{CommodityId: s.coffee, Qty: 5, WarehouseId: s.home, Amount: 400},
			{CommodityId: milk, Qty: 2, WarehouseId: s.home, Amount: 300, ConsumeImmediately: true},
			{Amount: 300, ExpenseAccountId: taxes, Memo: "доставка"},
		}}))
	tx := r.Transaction
	if tx.CounterpartyId != shop || len(tx.Postings) != 6 {
		t.Fatalf("purchase %+v", tx)
	}
	coffeeInv, milkInv := b.inv(s.home, s.coffee), b.inv(s.home, milk)
	wantPosting(t, tx, coffeeInv, 5, 400)
	wantPosting(t, tx, taxes, 300, 300)
	wantPosting(t, tx, b.card, -1_000, -1_000)
	b.wantBal(milkInv, 0, 0)
	b.wantBal(b.food, 300, 300)
	if c := must(b.rep.Consumption(b.ctx, &ledgerv1.ConsumptionRequest{CommodityId: milk})); len(c.Rows) != 1 || c.Rows[0].Qty != 2 || c.Rows[0].Value != 300 {
		t.Fatalf("immediate consumption %+v", c.Rows)
	}

	// явный счёт актива вместо склада
	r = must(b.op.Purchase(b.ctx, &ledgerv1.PurchaseRequest{Op: op(20261003), PayAccountId: b.card, PayAmount: 50,
		Lines: []*ledgerv1.PurchaseLine{{TargetAccountId: coffeeInv, Qty: 1, Amount: 50}}}))
	wantPosting(t, r.Transaction, coffeeInv, 1, 50)

	// оплата кредитной картой (роль loan, база): обязательство растёт
	credit := b.account(b.byCode("LIAB|LOANS").Id, "VISA", "loan", 1)
	r = must(b.op.Purchase(b.ctx, &ledgerv1.PurchaseRequest{Op: op(20261004), PayAccountId: credit, PayAmount: 700,
		Lines: []*ledgerv1.PurchaseLine{{CommodityId: s.coffee, Qty: 7, WarehouseId: s.home, Amount: 700}}}))
	wantPosting(t, r.Transaction, credit, -700, -700)
	b.wantBal(credit, -700, -700)

	// идемпотентность и dry_run
	req := &ledgerv1.PurchaseRequest{Op: &ledgerv1.OpBase{Date: 20261005, IdempotencyKey: "p1"}, PayAccountId: b.card, PayAmount: 10,
		Lines: []*ledgerv1.PurchaseLine{{CommodityId: s.coffee, Qty: 1, WarehouseId: s.home, Amount: 10}}}
	a1, a2 := must(b.op.Purchase(b.ctx, req)), must(b.op.Purchase(b.ctx, req))
	if a1.Replayed || !a2.Replayed || a1.Transaction.Id != a2.Transaction.Id {
		t.Fatalf("replay %v %v", a1.Replayed, a2.Replayed)
	}
}

func TestStage5ForeignCurrencyAllocation(t *testing.T) {
	s := newStock(t)
	b := s.books
	b.setPrice(b.usd, 20261001, 100, 9_000)
	// 300.00 USD по себестоимости 27 500.00 RUB
	b.opening(20261001, b.cash, 30_000, v64(2_750_000))
	milk := b.commodity("MILK", "Молоко")
	taxes := b.byCode("EXPENSE|TAXES").Id
	// списание 100.00 USD: round(2 750 000 × 10000 / 30000) = 916 667 (916 666,67)
	r := must(b.op.Purchase(b.ctx, &ledgerv1.PurchaseRequest{Op: op(20261002), PayAccountId: b.cash, PayAmount: 10_000,
		Lines: []*ledgerv1.PurchaseLine{
			{CommodityId: s.coffee, Qty: 1, WarehouseId: s.home, Amount: 3_333},
			{CommodityId: milk, Qty: 1, WarehouseId: s.home, Amount: 3_333},
			{Amount: 3_334, ExpenseAccountId: taxes},
		}}))
	tx := r.Transaction
	wantPosting(t, tx, b.cash, -10_000, -916_667)
	var sum int64
	for _, p := range tx.Postings {
		sum += p.Value
	}
	if sum != 0 || len(tx.Postings) != 4 { // без балансирующей строки и потери копейки
		t.Fatalf("allocation: sum %d, %+v", sum, tx.Postings)
	}
	a, c, e := posting(tx, b.inv(s.home, s.coffee)), posting(tx, b.inv(s.home, milk)), posting(tx, taxes)
	// доли усечены (305 525, 305 525), остаток к самой крупной строке (услуга 3 334): 305 617
	if a.Value != 305_525 || c.Value != 305_525 || e.Value != 305_617 {
		t.Fatalf("allocated values %d %d %d", a.Value, c.Value, e.Value)
	}
	b.wantBal(b.cash, 20_000, 1_833_333)
}

func TestStage5Sale(t *testing.T) {
	s := newStock(t)
	b := s.books
	b.opening(20261001, b.card, 1, nil)
	tv := b.commodity("TV", "Телевизор")
	sofa := b.commodity("SOFA", "Диван")
	b.buy(20261002, s.home, tv, 2, 20_000)
	b.buy(20261002, s.home, sofa, 1, 50_000)
	sofaInv := b.inv(s.home, sofa)
	gain, loss := b.byCode("INCOME|SALE_GAIN").Id, b.byCode("EXPENSE|SALE_LOSS").Id

	// выше балансовой: 1 шт. стоит 10 000, продана за 12 000, комиссия 500 → на счёт 11 500
	r := must(b.op.Sale(b.ctx, &ledgerv1.SaleRequest{Op: op(20261010), WarehouseId: s.home, CommodityId: tv, Qty: 1, ToAccountId: b.card,
		Amount: 12_000, FeeAmount: 500}))
	tx := r.Transaction
	wantPosting(t, tx, b.card, 11_500, 11_500)
	wantPosting(t, tx, b.byCode("EXPENSE|FEES").Id, 500, 500)
	wantPosting(t, tx, b.inv(s.home, tv), -1, -10_000)
	wantPosting(t, tx, gain, -2_000, -2_000)
	if tx.OperationType != "sale" {
		t.Fatalf("op %s", tx.OperationType)
	}
	// ниже балансовой
	r = must(b.op.Sale(b.ctx, &ledgerv1.SaleRequest{Op: op(20261011), SourceAccountId: sofaInv, Qty: 1, ToAccountId: b.card, Amount: 30_000}))
	wantPosting(t, r.Transaction, loss, 20_000, 20_000)
	wantPosting(t, r.Transaction, b.card, 30_000, 30_000)
	b.wantBal(sofaInv, 0, 0)

	_, err := b.op.Sale(b.ctx, &ledgerv1.SaleRequest{Op: op(20261012), WarehouseId: s.home, CommodityId: tv, Qty: 5, ToAccountId: b.card, Amount: 1})
	wantErr(t, err, "INSUFFICIENT_QTY")
	_, err = b.op.Sale(b.ctx, &ledgerv1.SaleRequest{Op: op(20261012), WarehouseId: s.home, CommodityId: tv, Qty: 1, ToAccountId: b.card, Amount: 100, FeeAmount: 100})
	wantErr(t, err, "VALIDATION")

	// выручка в валюте: оценка явная
	r = must(b.op.Sale(b.ctx, &ledgerv1.SaleRequest{Op: op(20261013), WarehouseId: s.home, CommodityId: tv, Qty: 1, ToAccountId: b.cash,
		Amount: 100, ReceivedValue: v64(9_000)}))
	wantPosting(t, r.Transaction, b.cash, 100, 9_000)
	wantPosting(t, r.Transaction, loss, 1_000, 1_000)
}

func TestStage5StockTransferAndAdjust(t *testing.T) {
	s := newStock(t)
	b := s.books
	b.opening(20261001, b.card, 1, nil)
	dacha := b.warehouse("DACHA", "Дача")
	b.buy(20261002, s.home, s.coffee, 3, 100)
	home := b.inv(s.home, s.coffee)

	r := must(b.op.StockTransfer(b.ctx, &ledgerv1.StockTransferRequest{Op: op(20261003), FromWarehouseId: s.home, ToWarehouseId: dacha,
		Lines: []*ledgerv1.StockTransferLine{{CommodityId: s.coffee, Qty: 1}}}))
	tx := r.Transaction
	if tx.OperationType != "stock_transfer" || len(tx.Postings) != 2 {
		t.Fatalf("transfer %+v", tx)
	}
	wantPosting(t, tx, home, -1, -33) // round(100/3)
	dc := b.inv(dacha, s.coffee)
	wantPosting(t, tx, dc, 1, 33)
	must(b.op.StockTransfer(b.ctx, &ledgerv1.StockTransferRequest{Op: op(20261004), FromWarehouseId: s.home, ToWarehouseId: dacha,
		Lines: []*ledgerv1.StockTransferLine{{CommodityId: s.coffee, All: true}}}))
	b.wantBal(home, 0, 0)
	b.wantBal(dc, 3, 100)
	_, err := b.op.StockTransfer(b.ctx, &ledgerv1.StockTransferRequest{Op: op(20261005), FromWarehouseId: s.home, ToWarehouseId: dacha,
		Lines: []*ledgerv1.StockTransferLine{{CommodityId: s.coffee, Qty: 1}}})
	wantErr(t, err, "INSUFFICIENT_QTY")
	_, err = b.op.StockTransfer(b.ctx, &ledgerv1.StockTransferRequest{Op: op(20261005), FromWarehouseId: dacha, ToWarehouseId: dacha,
		Lines: []*ledgerv1.StockTransferLine{{CommodityId: s.coffee, Qty: 1}}})
	wantErr(t, err, "VALIDATION")

	// отчёт Stock: средняя стоимость
	st := must(b.rep.Stock(b.ctx, &ledgerv1.StockRequest{WarehouseId: dacha}))
	if len(st.Rows) != 1 || st.Rows[0].Qty != 3 || st.Rows[0].Value != 100 || st.Rows[0].AvgCost != 33 {
		t.Fatalf("stock %+v", st.Rows)
	}
	if st := must(b.rep.Stock(b.ctx, &ledgerv1.StockRequest{AsOf: 20261003})); len(st.Rows) != 2 {
		t.Fatalf("stock as of: %+v", st.Rows)
	}
	if st := must(b.rep.Stock(b.ctx, &ledgerv1.StockRequest{CommodityKind: "currency"})); len(st.Rows) != 0 {
		t.Fatalf("stock by kind: %+v", st.Rows)
	}

	// инвентаризация: недостача по средней
	adj := func(date int32, actual int64, v *int64) (*ledgerv1.TransactionResponse, error) {
		return b.op.InventoryAdjust(b.ctx, &ledgerv1.InventoryAdjustRequest{Op: op(date), AccountId: dc, ActualQty: actual, SurplusValue: v})
	}
	r = must(adj(20261006, 1, nil))
	wantPosting(t, r.Transaction, dc, -2, -67)
	wantPosting(t, r.Transaction, b.byCode("EXPENSE|SHORTAGE").Id, 67, 67)
	// излишек без цены: по средней (1/33 → 4 шт. = 3 × 33)
	r = must(adj(20261007, 4, nil))
	wantPosting(t, r.Transaction, dc, 3, 99)
	wantPosting(t, r.Transaction, b.byCode("INCOME|SURPLUS").Id, -99, -99)
	// с ценой — рыночная; явное значение важнее
	b.setPrice(s.coffee, 20261008, 1, 50)
	r = must(adj(20261008, 5, nil))
	wantPosting(t, r.Transaction, dc, 1, 50)
	r = must(adj(20261009, 6, v64(7)))
	wantPosting(t, r.Transaction, dc, 1, 7)
	// ничего не изменилось
	r = must(adj(20261010, 6, nil))
	if r.Transaction != nil && r.Transaction.Id != 0 || len(r.Warnings) == 0 {
		t.Fatalf("no-op adjust %+v", r)
	}
	_, err = adj(20261010, -1, nil)
	wantErr(t, err, "VALIDATION")
}

// TestStage5AutoAccounts — приёмка автосчетов запасов (ТЗ §1.10, этап 5).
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
