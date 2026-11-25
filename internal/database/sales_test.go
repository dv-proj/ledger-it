package database

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// salesEnv - БД закупок с покупателем CUST, счетом дохода INC (USD), счетом расходов EXP у группы GOODS и остатком товара
// env.item на складе MAIN (10 шт. на 1000 на счете ASSET2).
type salesEnv struct {
	*purchEnv
	cust ledger.CounterpartyID
	inc  ledger.AccountID
}

func newSalesEnv(t *testing.T) *salesEnv {
	t.Helper()
	env := &salesEnv{purchEnv: newPurchEnv(t)}
	env.cust = env.newCounterparty("CUST")
	env.inc = env.createOK(ledger.AccountInput{Code: "INC", Name: "INC", Currency: "USD", Kind: ledger.KindIncome}).ID
	if err := env.exec(`UPDATE item_group SET cost_account_id = ? WHERE full_code = 'GOODS'`, int64(env.exp)); err != nil {
		t.Fatal(err)
	}
	env.postP(env.newP(env.in(env.goodsLine(10, 1000))).ID)
	return env
}

// sin возвращает продажу: покупатель CUST, склад MAIN, счет шапки ASSET (USD), переданные строки.
func (e *salesEnv) sin(lines ...ledger.SalesLineInput) ledger.SalesInput {
	return ledger.SalesInput{DateTime: inventDT, Note: "sale", CounterpartyID: e.cust, LocationID: ledger.LocationID(e.loc),
		AccountID: e.usd, Lines: lines}
}

// goodsSale возвращает строку продажи товара env.item со счетом дохода INC и счетом остатка ASSET2.
func (e *salesEnv) goodsSale(qty ledger.Quantity, amount, cost ledger.Amount) ledger.SalesLineInput {
	return ledger.SalesLineInput{ItemID: e.item, Qty: qty, Amount: amount, Cost: cost, AccountID: e.inc, StockAccountID: e.usd2}
}

// svcSale возвращает строку продажи услуги env.service со счетом дохода INC.
func (e *salesEnv) svcSale(qty ledger.Quantity, amount ledger.Amount) ledger.SalesLineInput {
	return ledger.SalesLineInput{ItemID: e.service, Qty: qty, Amount: amount, AccountID: e.inc}
}

func (e *salesEnv) newS(in ledger.SalesInput) ledger.SalesTable {
	e.t.Helper()
	s, vs, err := e.svc.CreateSalesTable(e.ctx, in)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create sale: violations = %+v, err = %v", vs, err)
	}
	return s
}

func (e *salesEnv) postS(id ledger.SalesID) ledger.SalesTable {
	e.t.Helper()
	s, vs, err := e.svc.PostSalesTable(e.ctx, id)
	if err != nil || len(vs) > 0 || !s.Posted || s.BatchID == 0 {
		e.t.Fatalf("post sale %d: %+v, violations = %+v, err = %v", id, s, vs, err)
	}
	return s
}

func (e *salesEnv) unpostS(id ledger.SalesID) ledger.SalesTable {
	e.t.Helper()
	s, vs, err := e.svc.UnpostSalesTable(e.ctx, id)
	if err != nil || len(vs) > 0 || s.Posted || s.BatchID != 0 {
		e.t.Fatalf("unpost sale %d: %+v, violations = %+v, err = %v", id, s, vs, err)
	}
	return s
}

// salesDump дополняет purchDump продажами.
func (e *salesEnv) salesDump() string {
	return e.purchDump() + "#" + e.stocksDump() + "#" + e.queryStr(`SELECT ifnull(group_concat(x, ';'), '') FROM (SELECT d.id || '|' || ifnull(d.ledger_batch_id, 'N') || '|' ||
	  d.amount_sum || '|' || ifnull(d.account_id, '') || '|' || d.note || '|' || (SELECT count(*) FROM sales_line l WHERE l.sales_table_id = d.id) AS x
	  FROM sales_table d ORDER BY d.id)`)
}

// Создание, чтение, изменение (строки заменяются целиком), список с фильтрами и удаление продажи.
func TestSalesCreateUpdateDeleteList(t *testing.T) {
	env := newSalesEnv(t)
	now = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { now = time.Now })
	s := env.newS(env.sin(env.goodsSale(2, 1000, 200), env.svcSale(3, 500)))
	if s.ID == 0 || s.DateTime != inventDT || s.Note != "sale" || s.Counterparty.ID != env.cust || s.Location.ID != ledger.LocationID(env.loc) ||
		s.Account.ID != env.usd || s.Account.Currency.ID != "USD" || s.AmountSum != 1500 || s.Posted || s.BatchID != 0 {
		t.Errorf("sale = %+v", s)
	}
	g, svc := s.Lines[0], s.Lines[1]
	if len(s.Lines) != 2 || g.ID >= svc.ID || g.Item.ID != env.item || g.Item.Type.ID != ledger.ItemTypeItem || g.Qty != 2 || g.Amount != 1000 ||
		g.Cost != 200 || g.Account.ID != env.inc || g.StockAccount.ID != env.usd2 || g.CostAccount.ID != env.exp ||
		svc.Item.Type.ID != ledger.ItemTypeService || svc.Account.ID != env.inc || svc.Qty != 3 || svc.Cost != 0 || svc.StockAccount.ID != 0 {
		t.Errorf("lines = %+v", s.Lines)
	}
	if got := env.queryStr(`SELECT ifnull(stock_currency_id, 'NULL') FROM sales_line WHERE id = ?`, g.ID); got != "USD" {
		t.Errorf("stock_currency_id = %q", got)
	}
	if got := env.queryStr(`SELECT ifnull(stock_account_id, 'NULL') FROM sales_line WHERE id = ?`, svc.ID); got != "NULL" {
		t.Errorf("service stock_account_id = %q", got)
	}

	// Черновик без покупателя, склада, счета и строк; нулевая дата - текущий момент; нулевые значения допустимы.
	draft := env.newS(ledger.SalesInput{})
	if draft.DateTime == 0 || draft.Account.ID != 0 || draft.Counterparty.ID != 0 || len(draft.Lines) != 0 {
		t.Errorf("draft = %+v", draft)
	}
	zero := env.newS(env.sin(env.goodsSale(0, 0, 0)))
	if zero.AmountSum != 0 || len(zero.Lines) != 1 {
		t.Errorf("zero sale = %+v", zero)
	}

	upd := env.sin(env.goodsSale(7, 700, 70))
	upd.Note = "changed"
	got, vs, err := env.svc.UpdateSalesTable(env.ctx, s.ID, upd)
	if err != nil || len(vs) > 0 || got.ID != s.ID || got.Note != "changed" || len(got.Lines) != 1 || got.Lines[0].Qty != 7 || got.AmountSum != 700 {
		t.Fatalf("update: %+v, %v, %v", got, vs, err)
	}
	if n := env.queryInt(`SELECT count(*) FROM sales_line WHERE sales_table_id = ?`, int64(s.ID)); n != 1 {
		t.Errorf("lines left = %d", n)
	}
	if g, err := env.svc.GetSalesTable(env.ctx, s.ID); err != nil || g.ID != s.ID || len(g.Lines) != 1 {
		t.Errorf("get: %+v, %v", g, err)
	}
	if _, err = env.svc.GetSalesTable(env.ctx, 9999); !errors.Is(err, ErrSalesNotFound) {
		t.Errorf("get unknown: %v", err)
	}
	if _, _, err = env.svc.UpdateSalesTable(env.ctx, 9999, upd); !errors.Is(err, ErrSalesNotFound) {
		t.Errorf("update unknown: %v", err)
	}
	if _, err = env.svc.DeleteSalesTable(env.ctx, 9999); !errors.Is(err, ErrSalesNotFound) {
		t.Errorf("delete unknown: %v", err)
	}

	late := env.sin(env.goodsSale(1, 100, 50))
	late.DateTime = 20260401000000
	lateS := env.newS(late)
	env.postS(lateS.ID)
	list := func(f ledger.SalesFilter) []ledger.SalesID {
		l, err := env.svc.ListSalesTables(env.ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]ledger.SalesID, len(l))
		for i, x := range l {
			ids[i] = x.ID
		}
		return ids
	}
	if got := list(ledger.SalesFilter{}); !reflect.DeepEqual(got, []ledger.SalesID{lateS.ID, zero.ID, s.ID, draft.ID}) {
		t.Errorf("list = %v", got)
	}
	if got := list(ledger.SalesFilter{DateFrom: 20260401000000}); !reflect.DeepEqual(got, []ledger.SalesID{lateS.ID}) {
		t.Errorf("date from = %v", got)
	}
	if got := list(ledger.SalesFilter{DateTo: 20260331235959, Counterparty: env.cust}); !reflect.DeepEqual(got, []ledger.SalesID{zero.ID, s.ID}) {
		t.Errorf("date to + counterparty = %v", got)
	}
	if got := list(ledger.SalesFilter{Posted: ledger.PostedYes}); !reflect.DeepEqual(got, []ledger.SalesID{lateS.ID}) {
		t.Errorf("posted = %v", got)
	}
	if got := list(ledger.SalesFilter{Posted: ledger.PostedNo}); len(got) != 3 {
		t.Errorf("not posted = %v", got)
	}
	if got := list(ledger.SalesFilter{Location: ledger.LocationID(env.loc)}); len(got) != 3 {
		t.Errorf("location = %v", got)
	}
	if got := list(ledger.SalesFilter{Counterparty: env.cust + 100}); len(got) != 0 {
		t.Errorf("unknown counterparty = %v", got)
	}

	if vs, err := env.svc.DeleteSalesTable(env.ctx, s.ID); err != nil || len(vs) > 0 {
		t.Fatalf("delete: %v, %v", vs, err)
	}
	if n := env.queryInt(`SELECT count(*) FROM sales_line WHERE sales_table_id = ?`, int64(s.ID)); n != 0 {
		t.Errorf("lines after delete = %d", n)
	}
	if vs, err := env.svc.DeleteSalesTable(env.ctx, lateS.ID); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", "error.sales_posted"}}) {
		t.Errorf("delete posted: %v, %v", vs, err)
	}
}

// Нарушения структуры при сохранении: справочники, счета, количества, суммы, услуга с себестоимостью; ничего не сохраняется.
func TestSalesSaveViolations(t *testing.T) {
	env := newSalesEnv(t)
	virt, trad := ledger.AccountID(env.virtualAccount()), ledger.AccountID(env.tradingAccount())
	cases := []struct {
		name string
		mod  func(in *ledger.SalesInput)
		want [][2]string
	}{
		{"date", func(in *ledger.SalesInput) { in.DateTime = 5 }, [][2]string{{"date_time", "error.sales_date_invalid"}}},
		{"counterparty", func(in *ledger.SalesInput) { in.CounterpartyID = 9999 }, [][2]string{{"counterparty_id", "error.sales_counterparty_unknown"}}},
		{"location", func(in *ledger.SalesInput) { in.LocationID = 9999 }, [][2]string{{"location_id", "error.sales_location_unknown"}}},
		{"header unknown", func(in *ledger.SalesInput) { in.AccountID = 9999 }, [][2]string{{"account_id", "error.sales_account_unknown"}}},
		{"header virtual", func(in *ledger.SalesInput) { in.AccountID = virt }, [][2]string{{"account_id", "error.sales_account_invalid"}}},
		{"income trading", func(in *ledger.SalesInput) { in.Lines[0].AccountID = trad }, [][2]string{{"lines[0].account_id", "error.sales_account_invalid"}}},
		{"stock unknown", func(in *ledger.SalesInput) { in.Lines[0].StockAccountID = 9999 }, [][2]string{{"lines[0].stock_account_id", "error.sales_account_unknown"}}},
		{"stock virtual", func(in *ledger.SalesInput) { in.Lines[0].StockAccountID = virt }, [][2]string{{"lines[0].stock_account_id", "error.sales_account_invalid"}}},
		{"unknown item", func(in *ledger.SalesInput) { in.Lines[0].ItemID = 9999 }, [][2]string{{"lines[0].item_id", "error.sales_item_unknown"}}},
		{"negative qty", func(in *ledger.SalesInput) { in.Lines[0].Qty = -1 }, [][2]string{{"lines[0].qty", "error.sales_qty_invalid"}}},
		{"negative amount", func(in *ledger.SalesInput) { in.Lines[0].Amount = -1 }, [][2]string{{"lines[0].amount", "error.sales_amount_invalid"}}},
		{"negative cost", func(in *ledger.SalesInput) { in.Lines[0].Cost = -1 }, [][2]string{{"lines[0].cost", "error.sales_cost_invalid"}}},
		{"negative amount_sum", func(in *ledger.SalesInput) { in.AmountSum = -1 }, [][2]string{{"amount_sum", "error.sales_amount_invalid"}}},
		{"service cost", func(in *ledger.SalesInput) { in.Lines[0] = env.svcSale(1, 10); in.Lines[0].Cost = 5 },
			[][2]string{{"lines[0].cost", "error.sales_service_stock"}}},
		{"service stock account", func(in *ledger.SalesInput) { in.Lines[0] = env.svcSale(1, 10); in.Lines[0].StockAccountID = env.usd2 },
			[][2]string{{"lines[0].stock_account_id", "error.sales_service_stock"}}},
	}
	for _, tc := range cases {
		in := env.sin(env.goodsSale(1, 100, 50))
		tc.mod(&in)
		before := env.salesDump()
		_, vs, err := env.svc.CreateSalesTable(env.ctx, in)
		if err != nil || !reflect.DeepEqual(pairsOf(vs), tc.want) {
			t.Errorf("%s: violations = %v, err = %v, want %v", tc.name, pairsOf(vs), err, tc.want)
		}
		if env.salesDump() != before {
			t.Errorf("%s: the database changed", tc.name)
		}
	}
}

// Разноска продажи товара: проводки (доход, себестоимость, списание остатка), остатки номенклатуры и счетов, связь.
func TestPostSalesGoods(t *testing.T) {
	env := newSalesEnv(t)
	b0, rates, batches := env.snapshot(), env.rates(), env.batchCount()
	in := env.sin(env.goodsSale(4, 800, 400))
	in.AmountSum = 99999 // игнорируется
	s := env.postS(env.newS(in).ID)
	if env.batchCount() != batches+1 || s.AmountSum != 800 {
		t.Errorf("batches = %d, amount_sum = %d", env.batchCount(), s.AmountSum)
	}
	b := env.batchOf(s.BatchID)
	if b.DateTime != inventDT || b.Notes != "№"+itoa(int64(s.ID))+" sale" || b.Operation.ID != ledger.Sales || !b.Operation.IsAuto || !b.Posted {
		t.Errorf("batch = %+v", b)
	}
	if want := []string{"ASSET: 800", "INC: -800", "EXP: 400", "ASSET2: -400"}; !reflect.DeepEqual(lineCodes(b), want) {
		t.Fatalf("lines = %v, want %v", lineCodes(b), want)
	}
	if h := b.Lines[0]; h.Counterparty.ID != env.cust || h.Item.ID != 0 || h.Location.ID != 0 || h.Qty != 0 {
		t.Errorf("header line = %+v", h)
	}
	if l := b.Lines[1]; l.Item.ID != 0 || l.Qty != 0 || l.Location.ID != 0 || l.Counterparty.ID != 0 {
		t.Errorf("income line of goods = %+v", l)
	}
	if l := b.Lines[2]; l.Item.ID != 0 || l.Qty != 0 || l.Counterparty.ID != 0 {
		t.Errorf("cost line = %+v", l)
	}
	if l := b.Lines[3]; l.Item.ID != env.item || l.Qty != -4 || l.Location.ID != ledger.LocationID(env.loc) || l.Counterparty.ID != 0 {
		t.Errorf("stock-out line = %+v", l)
	}
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "USD"); got != "6/600" {
		t.Errorf("stock = %s", got)
	}
	for code, want := range map[string]int64{"ASSET": 800, "INC": -800, "EXP": 400, "ASSET2": -400} {
		if got := env.moved(b0, code); got != want {
			t.Errorf("balance change of %s = %d, want %d", code, got, want)
		}
	}
	if got := env.ratesSince(rates); len(got) != 0 {
		t.Errorf("rates = %v, want none", got)
	}
	if env.queryInt(`SELECT ledger_batch_id FROM sales_table WHERE id = ?`, int64(s.ID)) != int64(s.BatchID) ||
		env.queryInt(`SELECT count(*) FROM ledger_auto_bypass`) != 0 {
		t.Error("sale is not linked or the bypass marker leaked")
	}

	// Повторная разноска, изменение и удаление разнесенной продажи - нарушения, БД не меняется.
	before := env.salesDump()
	if _, vs, err := env.svc.PostSalesTable(env.ctx, s.ID); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", "error.sales_already_posted"}}) {
		t.Errorf("repeat post: %v, %v", vs, err)
	}
	if _, vs, err := env.svc.UpdateSalesTable(env.ctx, s.ID, in); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", "error.sales_posted"}}) {
		t.Errorf("update posted: %v, %v", vs, err)
	}
	if vs, err := env.svc.DeleteSalesTable(env.ctx, s.ID); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", "error.sales_posted"}}) {
		t.Errorf("delete posted: %v, %v", vs, err)
	}
	if env.salesDump() != before {
		t.Error("database changed by rejected operations")
	}

	// Сумма шапки, измененная в обход API при одной валюте, приводится к выручке (не к себестоимости) при разноске.
	stale := env.newS(env.sin(env.goodsSale(1, 40, 90)))
	if err := env.exec(`UPDATE sales_table SET amount_sum = 1 WHERE id = ?`, int64(stale.ID)); err != nil {
		t.Fatal(err)
	}
	if got := env.postS(stale.ID); got.AmountSum != 40 {
		t.Errorf("amount_sum after posting = %d, want 40", got.AmountSum)
	}
	// Нулевые количество, выручка и себестоимость разносятся: остаток не меняется, проводок себестоимости нет.
	zero := env.postS(env.newS(env.sin(env.goodsSale(0, 0, 0))).ID)
	if got := lineCodes(env.batchOf(zero.BatchID)); !reflect.DeepEqual(got, []string{"ASSET: 0", "INC: 0"}) {
		t.Errorf("zero lines = %v", got)
	}
	// Количество без себестоимости: остаток уменьшается, сумма остатка прежняя.
	free := env.postS(env.newS(env.sin(env.goodsSale(1, 10, 0))).ID)
	if got := lineCodes(env.batchOf(free.BatchID)); !reflect.DeepEqual(got, []string{"ASSET: 10", "INC: -10", "EXP: 0", "ASSET2: 0"}) {
		t.Errorf("zero cost lines = %v", got)
	}
}

// Недостаточный остаток: нарушение error.stock_insufficient, ничего не меняется.
func TestPostSalesStockInsufficient(t *testing.T) {
	env := newSalesEnv(t)
	for name, line := range map[string]ledger.SalesLineInput{
		"quantity": env.goodsSale(11, 1100, 100),
		"cost":     env.goodsSale(1, 100, 1001),
	} {
		s := env.newS(env.sin(line))
		before := env.salesDump()
		_, vs, err := env.svc.PostSalesTable(env.ctx, s.ID)
		if err != nil || len(vs) != 1 || vs[0].Key != "error.stock_insufficient" {
			t.Errorf("%s: %v, %v", name, vs, err)
		}
		if env.salesDump() != before {
			t.Errorf("%s: the database changed", name)
		}
	}
	// Товара на другом складе нет.
	other := env.sin(env.goodsSale(1, 100, 10))
	if err := env.exec(`INSERT INTO location (code, name) VALUES ('SECOND', 'Second')`); err != nil {
		t.Fatal(err)
	}
	other.LocationID = ledger.LocationID(env.queryInt(`SELECT id FROM location WHERE code = 'SECOND'`))
	s := env.newS(other)
	if _, vs, err := env.svc.PostSalesTable(env.ctx, s.ID); err != nil || len(vs) != 1 || vs[0].Key != "error.stock_insufficient" {
		t.Errorf("other location: %v, %v", vs, err)
	}
}

// Отмена разноски: возвращает остатки и счета, снимает связь, удаляет операцию.
func TestUnpostSales(t *testing.T) {
	env := newSalesEnv(t)
	b0, stocks := env.snapshot(), env.stocksDump()
	batches := env.batchCount()
	s := env.postS(env.newS(env.sin(env.goodsSale(4, 800, 400), env.svcSale(1, 200))).ID)
	u := env.unpostS(s.ID)
	if u.Posted || len(u.Lines) != 2 || env.batchCount() != batches {
		t.Errorf("unposted = %+v, batches = %d, want %d", u, env.batchCount(), batches)
	}
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "USD"); got != "10/1000" {
		t.Errorf("stock after unpost = %s", got)
	}
	if got := env.stocksDump(); got != stocks {
		t.Errorf("stocks changed by post + unpost:\n%s\n%s", stocks, got)
	}
	for _, code := range []string{"ASSET", "ASSET2", "INC", "EXP"} {
		if got := env.moved(b0, code); got != 0 {
			t.Errorf("balance change of %s = %d, want 0", code, got)
		}
	}
	if env.queryInt(`SELECT count(*) FROM sales_table WHERE ledger_batch_id IS NOT NULL`) != 0 {
		t.Error("sale still linked")
	}
	// После отмены продажу можно изменить и снова разнести.
	if _, vs, err := env.svc.UpdateSalesTable(env.ctx, s.ID, env.sin(env.goodsSale(1, 100, 50))); err != nil || len(vs) > 0 {
		t.Fatalf("update after unpost: %v, %v", vs, err)
	}
	env.postS(s.ID)

	free := env.newS(env.sin(env.goodsSale(1, 1, 1)))
	if _, vs, err := env.svc.UnpostSalesTable(env.ctx, free.ID); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", "error.sales_not_posted"}}) {
		t.Errorf("unpost draft: %v, %v", vs, err)
	}
	if _, _, err := env.svc.PostSalesTable(env.ctx, 9999); !errors.Is(err, ErrSalesNotFound) {
		t.Errorf("post unknown: %v", err)
	}
	if _, _, err := env.svc.UnpostSalesTable(env.ctx, 9999); !errors.Is(err, ErrSalesNotFound) {
		t.Errorf("unpost unknown: %v", err)
	}
}

// Продажа услуги: доход с номенклатурой и количеством -qty без склада; остатки номенклатуры не меняются; покупатель
// ставится в проводку дохода по счету, который ведется по контрагентам.
func TestPostSalesService(t *testing.T) {
	env := newSalesEnv(t)
	b0, stocks := env.snapshot(), env.stocksDump()
	in := env.sin(env.svcSale(3, 500))
	in.LocationID = 0 // склад не нужен: только услуги
	s := env.postS(env.newS(in).ID)
	b := env.batchOf(s.BatchID)
	if want := []string{"ASSET: 500", "INC: -500"}; !reflect.DeepEqual(lineCodes(b), want) {
		t.Fatalf("lines = %v, want %v", lineCodes(b), want)
	}
	if l := b.Lines[1]; l.Item.ID != env.service || l.Qty != -3 || l.Location.ID != 0 || l.Counterparty.ID != 0 || b.Lines[0].Counterparty.ID != env.cust {
		t.Errorf("service line = %+v, header = %+v", l, b.Lines[0])
	}
	if got := env.stocksDump(); got != stocks {
		t.Errorf("the service sale changed item_stocks:\n%s\n%s", stocks, got)
	}
	if n := env.queryInt(`SELECT count(*) FROM item_stocks WHERE item_id = ?`, int64(env.service)); n != 0 {
		t.Errorf("service stock rows = %d", n)
	}
	if env.moved(b0, "INC") != -500 || env.moved(b0, "ASSET") != 500 {
		t.Error("balances not updated")
	}
	env.unpostS(s.ID)
	if got := env.stocksDump(); got != stocks {
		t.Errorf("unposting changed item_stocks:\n%s\n%s", stocks, got)
	}

	// Счет дохода ведется по контрагентам: покупатель ставится и в проводку дохода (у товара - тоже, но не в остаток).
	reqAcc := env.createOK(ledger.AccountInput{Code: "INCCP", Name: "INCCP", Currency: "USD", Kind: ledger.KindIncome,
		CounterpartyRequired: ledger.RequirementYes})
	svc, goods := env.svcSale(1, 70), env.goodsSale(1, 30, 10)
	svc.AccountID, goods.AccountID = reqAcc.ID, reqAcc.ID
	s2 := env.postS(env.newS(env.sin(svc, goods)).ID)
	b2 := env.batchOf(s2.BatchID)
	if want := []string{"ASSET: 100", "INCCP: -70", "INCCP: -30", "EXP: 10", "ASSET2: -10"}; !reflect.DeepEqual(lineCodes(b2), want) {
		t.Fatalf("lines = %v, want %v", lineCodes(b2), want)
	}
	if b2.Lines[1].Counterparty.ID != env.cust || b2.Lines[1].Location.ID != 0 || b2.Lines[2].Counterparty.ID != env.cust ||
		b2.Lines[3].Counterparty.ID != 0 || b2.Lines[4].Counterparty.ID != 0 {
		t.Errorf("counterparty placement: %+v", b2.Lines)
	}
}

// Продажа со счетом шапки в другой валюте: пара торговых проводок и курс.
func TestPostSalesForeignHeader(t *testing.T) {
	env := newSalesEnv(t)
	env.ensureEUR()
	b0, rates := env.snapshot(), env.rates()
	in := env.sin(env.goodsSale(2, 1000, 200))
	in.AccountID, in.AmountSum = env.eur, 900 // 900 EUR за 1000 USD
	s := env.postS(env.newS(in).ID)
	if s.AmountSum != 900 || s.Account.Currency.ID != "EUR" {
		t.Errorf("sale = %+v", s)
	}
	b := env.batchOf(s.BatchID)
	want := []string{"EUROS: 900", "INC: -1000", "EXP: 200", "ASSET2: -200", cTradingOf("EUR") + ": -900", cTradingOf("USD") + ": 1000"}
	if !reflect.DeepEqual(lineCodes(b), want) {
		t.Errorf("lines = %v, want %v", lineCodes(b), want)
	}
	if !b.Lines[4].AccountIsTrading || !b.Lines[5].AccountIsTrading || b.Lines[4].Counterparty.ID != 0 {
		t.Errorf("trading lines = %+v / %+v", b.Lines[4], b.Lines[5])
	}
	for code, w := range map[string]int64{"EUROS": 900, "INC": -1000, "EXP": 200, "ASSET2": -200, cTradingOf("EUR"): -900, cTradingOf("USD"): 1000, "ASSET": 0} {
		if got := env.moved(b0, code); got != w {
			t.Errorf("balance change of %s = %d, want %d", code, got, w)
		}
	}
	if got := env.ratesSince(rates); !reflect.DeepEqual(got, []string{"20260301101500 EUR/USD 9/10"}) {
		t.Errorf("new rates = %v", got)
	}
	env.unpostS(s.ID)
	for _, code := range []string{"EUROS", "INC", "EXP", "ASSET2", cTradingOf("EUR"), cTradingOf("USD")} {
		if got := env.moved(b0, code); got != 0 {
			t.Errorf("balance change of %s after unpost = %d", code, got)
		}
	}
	// Без суммы шапки при разных валютах разноска невозможна.
	noSum := env.sin(env.goodsSale(2, 1000, 200))
	noSum.AccountID = env.eur
	p := env.newS(noSum)
	if _, vs, err := env.svc.PostSalesTable(env.ctx, p.ID); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"amount_sum", "error.sales_amount_sum_required"}}) {
		t.Errorf("no amount_sum: %v, %v", pairsOf(vs), err)
	}
}

// Правила разноски: полнота документа, счета и валюты.
func TestSalesPostRules(t *testing.T) {
	env := newSalesEnv(t)
	noExp := env.createGroup("NOEXP")
	noExpItem := env.goods(noExp.ID, "NoExpense").ID // у группы нет ни счета себестоимости, ни счета учета
	eurInc := env.createOK(ledger.AccountInput{Code: "INCEUR", Name: "INCEUR", Currency: "EUR", Kind: ledger.KindIncome}).ID
	good := func() ledger.SalesInput { return env.sin(env.goodsSale(2, 1000, 200)) }
	cases := []struct {
		name string
		in   ledger.SalesInput
		want [][2]string
	}{
		{"no lines", env.sin(), [][2]string{{"lines", "error.sales_lines_required"}}},
		{"no counterparty", func() ledger.SalesInput { in := good(); in.CounterpartyID = 0; return in }(),
			[][2]string{{"counterparty_id", "error.sales_counterparty_required"}}},
		{"no location with goods", func() ledger.SalesInput { in := good(); in.LocationID = 0; return in }(),
			[][2]string{{"location_id", "error.sales_location_required"}}},
		{"no header account", func() ledger.SalesInput { in := good(); in.AccountID = 0; return in }(),
			[][2]string{{"account_id", "error.sales_account_required"}}},
		{"no income account", func() ledger.SalesInput { in := good(); in.Lines[0].AccountID = 0; return in }(),
			[][2]string{{"lines[0].account_id", "error.sales_line_account_required"}}},
		{"no stock account", env.sin(ledger.SalesLineInput{ItemID: noExpItem, Qty: 1, Amount: 100, AccountID: env.inc}),
			[][2]string{{"lines[0].stock_account_id", "error.sales_stock_account_required"}, {"lines[0].item_id", "error.sales_cost_account_required"}}},
		{"no cost account", env.sin(ledger.SalesLineInput{ItemID: noExpItem, Qty: 1, Amount: 100, AccountID: env.inc, StockAccountID: env.usd2}),
			[][2]string{{"lines[0].item_id", "error.sales_cost_account_required"}}},
		{"cost without qty", env.sin(env.goodsSale(0, 100, 5)), [][2]string{{"lines[0].qty", "error.sales_qty_required"}}},
		{"mixed currencies", env.sin(env.goodsSale(1, 100, 10), ledger.SalesLineInput{ItemID: env.service, Qty: 1, Amount: 100, AccountID: eurInc}),
			[][2]string{{"lines", "error.sales_lines_currency_mixed"}}},
		{"amount_sum required", func() ledger.SalesInput { in := good(); in.AccountID = env.eur; return in }(),
			[][2]string{{"amount_sum", "error.sales_amount_sum_required"}}},
		{"same account", func() ledger.SalesInput { in := good(); in.Lines[0].AccountID = env.usd; return in }(),
			[][2]string{{"lines[0].account_id", "error.sales_accounts_same"}}},
		{"several at once", env.sin(ledger.SalesLineInput{ItemID: env.service, Qty: 1, Amount: 5}, ledger.SalesLineInput{ItemID: env.service, Qty: 2, Amount: 5}),
			[][2]string{{"lines[0].account_id", "error.sales_line_account_required"}, {"lines[1].account_id", "error.sales_line_account_required"}}},
	}
	for _, tc := range cases {
		s := env.newS(tc.in)
		before := env.salesDump()
		_, vs, err := env.svc.PostSalesTable(env.ctx, s.ID)
		if err != nil || !reflect.DeepEqual(pairsOf(vs), tc.want) {
			t.Errorf("%s: violations = %v, err = %v, want %v", tc.name, pairsOf(vs), err, tc.want)
		}
		if env.salesDump() != before {
			t.Errorf("%s: the database changed", tc.name)
		}
	}
	// Услуга и сохраненная в обход API строка: себестоимость или счет остатка у услуги - нарушение разноски.
	svc := env.newS(env.sin(env.svcSale(1, 10)))
	if err := env.exec(`UPDATE sales_line SET cost = 5 WHERE sales_table_id = ?`, int64(svc.ID)); err != nil {
		t.Fatal(err)
	}
	if _, vs, err := env.svc.PostSalesTable(env.ctx, svc.ID); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"lines[0].cost", "error.sales_service_stock"}}) {
		t.Errorf("service cost: %v, %v", pairsOf(vs), err)
	}
	if err := env.exec(`UPDATE sales_line SET cost = 0, stock_account_id = ?, stock_currency_id = 'USD' WHERE sales_table_id = ?`,
		int64(env.usd2), int64(svc.ID)); err != nil {
		t.Fatal(err)
	}
	if _, vs, err := env.svc.PostSalesTable(env.ctx, svc.ID); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"lines[0].stock_account_id", "error.sales_service_stock"}}) {
		t.Errorf("service stock account: %v, %v", pairsOf(vs), err)
	}
	// У EUR нет торгового счета - нарушение.
	in := good()
	in.AccountID, in.AmountSum = env.eur, 900
	s := env.newS(in)
	_, vs, err := env.svc.PostSalesTable(env.ctx, s.ID)
	if err != nil || len(vs) != 1 || vs[0].Key != "error.invent_trading_account_missing" || vs[0].Field != "account_id" {
		t.Errorf("no trading account: %v, %v", vs, err)
	}
}

// Нарушения проводок получают поле продажи, которое нужно исправить (Params["sales_field"]).
func TestSalesPostViolationFields(t *testing.T) {
	env := newSalesEnv(t)
	// Счет остатка ведется по контрагентам, а контрагент у проводок остатка не ставится: нарушение указывает на счет остатка.
	acc := env.createOK(ledger.AccountInput{Code: "STCP", Name: "STCP", Currency: "USD", Kind: ledger.KindAssets,
		CounterpartyRequired: ledger.RequirementYes})
	line := env.goodsSale(1, 10, 5)
	line.StockAccountID = acc.ID
	s := env.newS(env.sin(line))
	_, vs, err := env.svc.PostSalesTable(env.ctx, s.ID)
	if err != nil || len(vs) != 1 || vs[0].Key != "error.batch_counterparty_required" || vs[0].Params[ledger.ParamSalesField] != "lines[0].stock_account_id" {
		t.Errorf("violations = %+v, err = %v", vs, err)
	}
}

// Значения по умолчанию: счет шапки - счет списания покупателя; счет остатка - единственный счет остатка на складе, иначе
// счет учета группы; подсказка себестоимости - средняя себестоимость остатка; у услуги ничего нет.
func TestSalesDefaults(t *testing.T) {
	env := newSalesEnv(t)
	if err := env.exec(`UPDATE counterparty SET writeoff_account_id = ? WHERE id = ?`, int64(env.usd), int64(env.cust)); err != nil {
		t.Fatal(err)
	}
	loc := ledger.LocationID(env.loc)
	d, err := env.svc.ResolveSalesDefaults(env.ctx, env.cust, loc, []ledger.SalesDefaultsItem{
		{Item: env.item, Qty: 4}, {Item: env.item, Qty: 10}, {Item: env.item, Qty: 99}, {Item: env.item, Qty: 0},
		{Item: env.service, Qty: 2}, {Item: 9999, Qty: 1}})
	if err != nil || d.Account.ID != env.usd || len(d.Items) != 6 {
		t.Fatalf("defaults = %+v, err = %v", d, err)
	}
	for i, want := range []struct {
		acc  ledger.AccountID
		cost ledger.Amount
	}{{env.usd2, 400}, {env.usd2, 1000}, {env.usd2, 1000}, {env.usd2, 0}, {0, 0}, {0, 0}} {
		if got := d.Items[i]; got.StockAccount.ID != want.acc || got.Cost != want.cost {
			t.Errorf("item %d: %+v, want account %d, cost %d", i, got, want.acc, want.cost)
		}
	}
	// Без склада остатка нет: счет - от группы, себестоимости нет. Группа без счета учета - пустой счет.
	if err = env.exec(`UPDATE item_group SET default_ledger_account_id = ? WHERE full_code = 'GOODS'`, int64(env.usd)); err != nil {
		t.Fatal(err)
	}
	if d, err = env.svc.ResolveSalesDefaults(env.ctx, 0, 0, []ledger.SalesDefaultsItem{{Item: env.item, Qty: 4}}); err != nil ||
		d.Account.ID != 0 || d.Items[0].StockAccount.ID != env.usd || d.Items[0].Cost != 0 {
		t.Errorf("no location: %+v, %v", d, err)
	}
	// Несколько счетов остатка на складе: берется счет группы.
	third := env.createOK(ledger.AccountInput{Code: "ASSET3", Name: "ASSET3", Currency: "USD", Kind: ledger.KindAssets}).ID
	env.postP(env.newP(env.in(ledger.PurchLineInput{ItemID: env.item, Qty: 1, Amount: 10, AccountID: third})).ID)
	if d, err = env.svc.ResolveSalesDefaults(env.ctx, 0, loc, []ledger.SalesDefaultsItem{{Item: env.item, Qty: 1}}); err != nil ||
		d.Items[0].StockAccount.ID != env.usd {
		t.Errorf("two stock accounts: %+v, %v", d, err)
	}
	if d, err = env.svc.ResolveSalesDefaults(env.ctx, 0, 0, nil); err != nil || d.Account.ID != 0 || len(d.Items) != 0 {
		t.Errorf("empty defaults = %+v, err = %v", d, err)
	}
	// При сохранении пустые счет шапки и счет остатка заменяются значениями по умолчанию.
	s := env.newS(ledger.SalesInput{DateTime: inventDT, CounterpartyID: env.cust, LocationID: loc,
		Lines: []ledger.SalesLineInput{{ItemID: env.service, Qty: 1, Amount: 50, AccountID: env.inc}}})
	if s.Account.ID != env.usd || s.Lines[0].StockAccount.ID != 0 || s.AmountSum != 50 {
		t.Errorf("saved defaults: header %+v, lines %+v, sum %d", s.Account, s.Lines, s.AmountSum)
	}
	env.postS(s.ID)
}

// Счет дохода группы наследуется от ближайшего предка; он подсказывается в значениях по умолчанию продажи и
// подставляется при сохранении в пустой счет дохода строки; введенный счет не заменяется.
func TestItemGroupIncomeAccount(t *testing.T) {
	env := newSalesEnv(t)
	create := func(parent ledger.ItemGroupID, code string, acc ledger.AccountID) ledger.ItemGroup {
		g, vs, err := env.svc.CreateItemGroup(env.ctx, ledger.ItemGroupInput{Parent: parent, Code: ledger.ItemGroupCode(code), Name: code,
			IncomeAccount: acc})
		if err != nil || len(vs) > 0 {
			t.Fatalf("create %s: %v, %v", code, vs, err)
		}
		return g
	}
	root := create(0, "IR", env.inc)
	child := create(root.ID, "IC", 0)
	groups, err := env.svc.ListItemGroups(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		switch g.FullCode {
		case "IR":
			if g.IncomeAccount.ID != env.inc || g.IncomeAccountEffective.ID != env.inc {
				t.Errorf("IR: own %d, effective %d", g.IncomeAccount.ID, g.IncomeAccountEffective.ID)
			}
		case "IR~IC":
			if g.IncomeAccount.ID != 0 || g.IncomeAccountEffective.ID != env.inc {
				t.Errorf("IR~IC: own %d, effective %d", g.IncomeAccount.ID, g.IncomeAccountEffective.ID)
			}
		}
	}
	// Значения по умолчанию: счет дохода есть у номенклатуры потомка, у номенклатуры группы без счета и у неизвестной его нет.
	inherited := env.goods(child.ID, "Inherited").ID
	svc := env.createItem(ledger.ItemInput{Group: child.ID, Name: "Inherited service", Type: ledger.ItemTypeService, Unit: env.unitByCode("pcs")}).ID
	d, err := env.svc.ResolveSalesDefaults(env.ctx, 0, 0, []ledger.SalesDefaultsItem{
		{Item: inherited, Qty: 1}, {Item: svc, Qty: 1}, {Item: env.item, Qty: 1}, {Item: 9999, Qty: 1}})
	if err != nil || len(d.Items) != 4 {
		t.Fatalf("defaults = %+v, err = %v", d, err)
	}
	for i, want := range []struct {
		acc ledger.AccountID
		cur string
	}{{env.inc, "USD"}, {env.inc, "USD"}, {0, ""}, {0, ""}} {
		if got := d.Items[i].IncomeAccount; got.ID != want.acc || got.Currency.ID != ledger.CurrencyID(want.cur) {
			t.Errorf("item %d: income account %+v, want %d %s", i, got, want.acc, want.cur)
		}
	}
	// При сохранении пустой счет дохода заменяется счетом группы, введенный - сохраняется, без обоих - остается пустым.
	other := env.createOK(ledger.AccountInput{Code: "INC2", Name: "INC2", Currency: "USD", Kind: ledger.KindIncome}).ID
	s := env.newS(env.sin(
		ledger.SalesLineInput{ItemID: svc, Qty: 1, Amount: 10},
		ledger.SalesLineInput{ItemID: svc, Qty: 1, Amount: 20, AccountID: other},
		ledger.SalesLineInput{ItemID: env.service, Qty: 1, Amount: 30}))
	if s.Lines[0].Account.ID != env.inc || s.Lines[1].Account.ID != other || s.Lines[2].Account.ID != 0 {
		t.Errorf("saved income accounts: %d, %d, %d", s.Lines[0].Account.ID, s.Lines[1].Account.ID, s.Lines[2].Account.ID)
	}
	// Нарушения: неизвестный, виртуальный и торговый счет.
	for name, tc := range map[string]struct {
		acc  ledger.AccountID
		want string
	}{
		"unknown": {9999, "error.item_group_income_account_unknown"},
		"virtual": {ledger.AccountID(env.virtualAccount()), "error.item_group_income_account_invalid"},
		"trading": {ledger.AccountID(env.tradingAccount()), "error.item_group_income_account_invalid"},
	} {
		_, vs, err := env.svc.CreateItemGroup(env.ctx, ledger.ItemGroupInput{Code: "BAD", Name: "BAD", IncomeAccount: tc.acc})
		if err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"income_account_id", tc.want}}) {
			t.Errorf("%s: %v, %v", name, pairsOf(vs), err)
		}
	}
	// Триггеры БД: счет дохода группы не виртуальный и не торговый, и такой счет нельзя сделать виртуальным или торговым.
	if err = env.exec(`UPDATE item_group SET income_account_id = ? WHERE id = ?`, env.virtualAccount(), int64(root.ID)); err == nil {
		t.Error("a virtual account was accepted as an income account of a group")
	}
	if err = env.exec(`UPDATE ledger_accounts SET is_virtual = 1 WHERE id = ?`, int64(env.inc)); err == nil {
		t.Error("an income account of a group was made virtual")
	}
}

// Действующий счет себестоимости группы наследуется от ближайшего предка; нарушения и триггеры БД, как у счета дохода.
func TestItemGroupCostAccount(t *testing.T) {
	env := newSalesEnv(t)
	create := func(parent ledger.ItemGroupID, code string, acc ledger.AccountID) ledger.ItemGroup {
		g, vs, err := env.svc.CreateItemGroup(env.ctx, ledger.ItemGroupInput{Parent: parent, Code: ledger.ItemGroupCode(code), Name: code, CostAccount: acc})
		if err != nil || len(vs) > 0 {
			t.Fatalf("create %s: %v, %v", code, vs, err)
		}
		return g
	}
	root := create(0, "CR", env.exp)
	child := create(root.ID, "CC", 0)
	groups, err := env.svc.ListItemGroups(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, g := range groups {
		switch g.FullCode {
		case "CR":
			seen++
			if g.CostAccount.ID != env.exp || g.CostAccountEffective.ID != env.exp {
				t.Errorf("CR: own %d, effective %d", g.CostAccount.ID, g.CostAccountEffective.ID)
			}
		case "CR~CC":
			seen++
			if g.CostAccount.ID != 0 || g.CostAccountEffective.ID != env.exp {
				t.Errorf("CR~CC: own %d, effective %d", g.CostAccount.ID, g.CostAccountEffective.ID)
			}
		}
	}
	if seen != 2 {
		t.Errorf("groups found: %d", seen)
	}
	// Проводка себестоимости строки использует счет, унаследованный номенклатурой потомка.
	inherited := env.goods(child.ID, "Cost inherited").ID
	s := env.newS(env.sin(ledger.SalesLineInput{ItemID: inherited, Qty: 1, Amount: 100, AccountID: env.inc, StockAccountID: env.usd2}))
	if s.Lines[0].CostAccount.ID != env.exp {
		t.Errorf("inherited cost account = %+v", s.Lines[0].CostAccount)
	}
	// Нарушения: неизвестный, виртуальный и торговый счет.
	for name, tc := range map[string]struct {
		acc  ledger.AccountID
		want string
	}{
		"unknown": {9999, "error.item_group_cost_account_unknown"},
		"virtual": {ledger.AccountID(env.virtualAccount()), "error.item_group_cost_account_invalid"},
		"trading": {ledger.AccountID(env.tradingAccount()), "error.item_group_cost_account_invalid"},
	} {
		_, vs, err := env.svc.CreateItemGroup(env.ctx, ledger.ItemGroupInput{Code: "BAD", Name: "BAD", CostAccount: tc.acc})
		if err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"cost_account_id", tc.want}}) {
			t.Errorf("%s: %v, %v", name, pairsOf(vs), err)
		}
	}
	if err = env.exec(`UPDATE ledger_accounts SET is_virtual = 1 WHERE id = ?`, int64(env.exp)); err == nil {
		t.Error("a cost account of a group was made virtual")
	}
}

func TestProportionalAmount(t *testing.T) {
	for _, tc := range []struct{ total, part, whole, want int64 }{
		{1000, 4, 10, 400}, {100, 1, 3, 33}, {100, 2, 3, 67}, {1, 1, 2, 1}, {0, 5, 10, 0}, {1 << 62, 1, 2, 1 << 61}, {1000, 10, 10, 1000},
	} {
		if got := proportionalAmount(tc.total, tc.part, tc.whole); got != tc.want {
			t.Errorf("proportionalAmount(%d, %d, %d) = %d, want %d", tc.total, tc.part, tc.whole, got, tc.want)
		}
	}
}

// Счета, склады, номенклатура и контрагент, использованные в продаже, помечаются как используемые.
func TestSalesMarksReferencesAsUsed(t *testing.T) {
	env := newSalesEnv(t)
	env.newS(env.sin(env.goodsSale(1, 10, 5)))
	accs := env.accounts()
	if !accs["INC"].HasOperations || !accs["ASSET"].HasOperations {
		t.Errorf("account usage: INC %v, ASSET %v", accs["INC"].HasOperations, accs["ASSET"].HasOperations)
	}
	if vs, err := env.svc.DeleteCounterparty(env.ctx, env.cust); err != nil || len(vs) == 0 {
		t.Errorf("delete used counterparty: %v, %v", vs, err)
	}
	env.newS(env.sin(ledger.SalesLineInput{ItemID: env.service, Qty: 1, AccountID: env.inc}))
	if vs, err := env.svc.DeleteItem(env.ctx, env.service); err == nil && len(vs) == 0 {
		t.Error("an item used in a sale was deleted")
	}
}

// Тексты нарушений продажи есть в обоих языках.
func TestSalesTexts(t *testing.T) {
	keys := []string{ledger.KeySalesDateInvalid, ledger.KeySalesCounterpartyUnknown, ledger.KeySalesCounterpartyRequired,
		ledger.KeySalesLocationUnknown, ledger.KeySalesLocationRequired, ledger.KeySalesAccountUnknown, ledger.KeySalesAccountInvalid,
		ledger.KeySalesAccountRequired, ledger.KeySalesLineAccountRequired, ledger.KeySalesItemUnknown, ledger.KeySalesPosted,
		ledger.KeySalesAlreadyPosted, ledger.KeySalesNotPosted, ledger.KeySalesLinesRequired, ledger.KeySalesQtyInvalid,
		ledger.KeySalesQtyRequired, ledger.KeySalesAmountInvalid, ledger.KeySalesCostInvalid, ledger.KeySalesLinesCurrencyMixed,
		ledger.KeySalesAmountSumRequired, ledger.KeySalesAccountsSame, ledger.KeySalesCostAccountRequired,
		ledger.KeySalesServiceStock, ledger.KeySalesStockAccountRequired}
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		for _, key := range keys {
			if got := i18n.T(lang, key); got == key || got == "" {
				t.Errorf("%s %s is not translated", lang, key)
			}
		}
	}
}
