package database

import (
	"errors"
	"reflect"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// sin возвращает продажу: покупатель SUP, склад MAIN, счет шапки BANK (USD), переданные строки.
func (e *docEnv) sin(lines ...ledger.SalesLineInput) ledger.SalesInput {
	return ledger.SalesInput{DateTime: docDT + 1, Note: "sale", AnalyticSetID: e.cp, LocationID: e.loc, AccountID: e.bank, Lines: lines}
}

// goodsSale возвращает строку продажи товара; svcSale - услуги.
func (e *docEnv) goodsSale(qty ledger.Quantity, amount ledger.Amount) ledger.SalesLineInput {
	return ledger.SalesLineInput{ItemID: e.item, Qty: qty, Amount: amount}
}

func (e *docEnv) svcSale(qty ledger.Quantity, amount ledger.Amount) ledger.SalesLineInput {
	return ledger.SalesLineInput{ItemID: e.service, Qty: qty, Amount: amount}
}

// receive разносит закупку товара на склад MAIN: qty штук на amount.
func (e *docEnv) receive(qty ledger.Quantity, amount ledger.Amount) {
	e.t.Helper()
	e.postP(e.newP(e.in(e.goodsLine(qty, amount))).ID)
}

func (e *docEnv) newS(in ledger.SalesInput) ledger.SalesTable {
	e.t.Helper()
	s, vs, err := e.svc.CreateSalesTable(e.ctx, in)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create sale: violations = %+v, err = %v", vs, err)
	}
	return s
}

func (e *docEnv) postS(id ledger.SalesID) ledger.SalesTable {
	e.t.Helper()
	s, vs, err := e.svc.PostSalesTable(e.ctx, id)
	if err != nil || len(vs) > 0 || !s.Posted || s.BatchID == 0 {
		e.t.Fatalf("post sale %d: %+v, violations = %+v, err = %v", id, s, vs, err)
	}
	return s
}

func (e *docEnv) unpostS(id ledger.SalesID) ledger.SalesTable {
	e.t.Helper()
	s, vs, err := e.svc.UnpostSalesTable(e.ctx, id)
	if err != nil || len(vs) > 0 || s.Posted || s.BatchID != 0 {
		e.t.Fatalf("unpost sale %d: %+v, violations = %+v, err = %v", id, s, vs, err)
	}
	return s
}

// postSViolations разносит продажу, ожидая нарушения, и проверяет, что БД не изменилась.
func (e *docEnv) postSViolations(id ledger.SalesID) []ledger.Violation {
	e.t.Helper()
	before := e.docDump()
	_, vs, err := e.svc.PostSalesTable(e.ctx, id)
	if err != nil {
		e.t.Fatalf("post sale %d: %v", id, err)
	}
	if e.docDump() != before {
		e.t.Errorf("post sale %d: the database changed", id)
	}
	return vs
}

// Создание, чтение (счета строк вычисляются, себестоимость до разноски 0), изменение, список и удаление продажи.
func TestSalesCreateUpdateDeleteList(t *testing.T) {
	env := newDocEnv(t)
	in := env.sin(env.goodsSale(2, 1000), env.svcSale(3, 500))
	in.LocationAmount = 99999 // при одной валюте не учитывается
	s := env.newS(in)
	if s.ID == 0 || s.Note != "sale" || s.AnalyticSet.ID != env.cp || s.Location.ID != env.loc || s.Account.ID != env.bank ||
		s.AmountSum != 1500 || s.LocationAmount != 1500 || s.LocationAccount.ID != env.stock || s.Posted {
		t.Errorf("sale = %+v", s)
	}
	g, v := s.Lines[0], s.Lines[1]
	if len(s.Lines) != 2 || g.Account.ID != env.inc || g.IncomeBase.ID != env.inc || g.StockAccount.ID != env.stock ||
		g.CostAccount.ID != env.cogs || g.Cost != 0 || v.Account.ID != env.inc || v.StockAccount.ID != 0 || v.CostAccount.ID != 0 {
		t.Errorf("lines = %+v", s.Lines)
	}
	// Шапка в EUR, склад в USD: location_amount берется из ввода.
	eurIn := env.sin(env.goodsSale(1, 300))
	eurIn.AccountID, eurIn.LocationAmount = env.bankEUR, 330
	if eur := env.newS(eurIn); eur.AmountSum != 300 || eur.LocationAmount != 330 {
		t.Errorf("two-currency sale = %+v", eur)
	}
	// Изменение заменяет строки целиком.
	upd := env.sin(env.goodsSale(7, 700))
	upd.Note = "changed"
	got, vs, err := env.svc.UpdateSalesTable(env.ctx, s.ID, upd)
	if err != nil || len(vs) > 0 || got.Note != "changed" || len(got.Lines) != 1 || got.AmountSum != 700 || got.LocationAmount != 700 {
		t.Fatalf("update: %+v, %v, %v", got, vs, err)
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
	list, err := env.svc.ListSalesTables(env.ctx, ledger.SalesFilter{Location: env.loc, Posted: ledger.PostedNo})
	if err != nil || len(list) != 2 {
		t.Errorf("list = %+v, %v", list, err)
	}
	if vs, err := env.svc.DeleteSalesTable(env.ctx, s.ID); err != nil || len(vs) > 0 {
		t.Fatalf("delete: %v, %v", vs, err)
	}
	if n := env.queryInt(`SELECT count(*) FROM sales_line WHERE sales_table_id = ?`, int64(s.ID)); n != 0 {
		t.Errorf("lines after delete = %d", n)
	}
}

// Нарушения структуры при сохранении; ничего не сохраняется.
func TestSalesSaveViolations(t *testing.T) {
	env := newDocEnv(t)
	virt := ledger.AccountID(env.queryInt(`SELECT id FROM ledger_accounts WHERE is_virtual = 1 LIMIT 1`))
	for _, tc := range []struct {
		name string
		mod  func(in *ledger.SalesInput)
		want [][2]string
	}{
		{"date", func(in *ledger.SalesInput) { in.DateTime = 5 }, [][2]string{{"date_time", "error.sales_date_invalid"}}},
		{"analytic set", func(in *ledger.SalesInput) { in.AnalyticSetID = 9999 }, [][2]string{{"analytic_set_id", "error.sales_analytic_set_unknown"}}},
		{"location", func(in *ledger.SalesInput) { in.LocationID = 9999 }, [][2]string{{"location_id", "error.sales_location_unknown"}}},
		{"header unknown", func(in *ledger.SalesInput) { in.AccountID = 9999 }, [][2]string{{"account_id", "error.sales_account_unknown"}}},
		{"header virtual", func(in *ledger.SalesInput) { in.AccountID = virt }, [][2]string{{"account_id", "error.sales_account_invalid"}}},
		{"unknown item", func(in *ledger.SalesInput) { in.Lines[0].ItemID = 9999 }, [][2]string{{"lines[0].item_id", "error.sales_item_unknown"}}},
		{"negative qty", func(in *ledger.SalesInput) { in.Lines[0].Qty = -1 }, [][2]string{{"lines[0].qty", "error.sales_qty_invalid"}}},
		{"negative amount", func(in *ledger.SalesInput) { in.Lines[0].Amount = -1 }, [][2]string{{"lines[0].amount", "error.sales_amount_invalid"}}},
		{"negative location_amount", func(in *ledger.SalesInput) { in.LocationAmount = -1 },
			[][2]string{{"location_amount", "error.sales_amount_invalid"}}},
	} {
		in := env.sin(env.goodsSale(1, 100))
		tc.mod(&in)
		before := env.docDump()
		_, vs, err := env.svc.CreateSalesTable(env.ctx, in)
		if err != nil || !reflect.DeepEqual(violationPairs(vs), tc.want) {
			t.Errorf("%s: violations = %v, err = %v, want %v", tc.name, violationPairs(vs), err, tc.want)
		}
		if env.docDump() != before {
			t.Errorf("%s: the database changed", tc.name)
		}
	}
}

// Разноска продажи товара: себестоимость - средняя по остатку склада (сохраняется в строке), проводки дохода,
// себестоимости и списания со склада; отмена возвращает остаток и обнуляет себестоимость.
func TestPostSalesGoods(t *testing.T) {
	env := newDocEnv(t)
	env.receive(3, 100)
	b0 := env.snapshot()
	s := env.newS(env.sin(env.goodsSale(1, 60), env.goodsSale(1, 60)))
	s = env.postS(s.ID)
	// 100 * 1 / 3 = 33.3 -> 33; затем 67 * 1 / 2 = 33.5 -> 34 (от нуля).
	if s.Lines[0].Cost != 33 || s.Lines[1].Cost != 34 {
		t.Errorf("costs = %d, %d", s.Lines[0].Cost, s.Lines[1].Cost)
	}
	if got := env.queryStr(`SELECT group_concat(cost) FROM (SELECT cost FROM sales_line WHERE sales_table_id = ? ORDER BY id)`, int64(s.ID)); got != "33,34" {
		t.Errorf("stored costs = %s", got)
	}
	b := env.batchOf(s.BatchID)
	want := []string{"BANK~1: 120", "INC~1: -60", "INC~1: -60", "COGS~1: 33", "STOCK~1: -33", "COGS~1: 34", "STOCK~1: -34"}
	if !reflect.DeepEqual(lineCodes(b), want) || b.Operation.ID != ledger.Sales || b.Lines[0].AnalyticSet.ID != env.cp {
		t.Errorf("lines = %v, want %v", lineCodes(b), want)
	}
	if l := b.Lines[4]; l.Item.ID != env.item || l.Location.ID != env.loc || l.Qty != -1 {
		t.Errorf("stock-out line = %+v", l)
	}
	if got := env.stockOf(env.item, env.loc); got != "1/33" {
		t.Errorf("stock = %s", got)
	}
	for code, w := range map[string]int64{"BANK~1": 120, "INC~1": -120, "COGS~1": 67, "STOCK~1": -67} {
		if got := env.moved(b0, code); got != w {
			t.Errorf("balance change of %s = %d, want %d", code, got, w)
		}
	}
	// Списание всего остатка - вся его сумма.
	last := env.postS(env.newS(env.sin(env.goodsSale(1, 10))).ID)
	if st := env.stockOf(env.item, env.loc); last.Lines[0].Cost != 33 || (st != "0/0" && st != "none") {
		t.Errorf("last cost = %d, stock = %s", last.Lines[0].Cost, env.stockOf(env.item, env.loc))
	}
	env.unpostS(last.ID)
	u := env.unpostS(s.ID)
	if u.Lines[0].Cost != 0 || u.Lines[1].Cost != 0 || env.queryInt(`SELECT count(*) FROM sales_line WHERE cost <> 0`) != 0 {
		t.Errorf("costs after unpost: %+v", u.Lines)
	}
	if got := env.stockOf(env.item, env.loc); got != "3/100" {
		t.Errorf("stock after unpost = %s", got)
	}
	for _, code := range []string{"BANK~1", "INC~1", "COGS~1", "STOCK~1"} {
		if got := env.moved(b0, code); got != 0 {
			t.Errorf("balance change of %s after unpost = %d", code, got)
		}
	}
	// Повторная разноска разнесенной, разноска неизвестной.
	env.postS(s.ID)
	if _, vs, err := env.svc.PostSalesTable(env.ctx, s.ID); err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"id", "error.sales_already_posted"}}) {
		t.Errorf("repeat post: %v, %v", vs, err)
	}
	if _, _, err := env.svc.PostSalesTable(env.ctx, 9999); !errors.Is(err, ErrSalesNotFound) {
		t.Errorf("post unknown: %v", err)
	}
	free := env.newS(env.sin(env.svcSale(1, 1)))
	if _, vs, err := env.svc.UnpostSalesTable(env.ctx, free.ID); err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"id", "error.sales_not_posted"}}) {
		t.Errorf("unpost draft: %v, %v", vs, err)
	}
}

// Недостаточный остаток: нарушение error.stock_insufficient, ничего не меняется (себестоимость не сохраняется).
func TestPostSalesStockInsufficient(t *testing.T) {
	env := newDocEnv(t)
	env.receive(2, 100)
	s := env.newS(env.sin(env.goodsSale(3, 10)))
	vs := env.postSViolations(s.ID)
	if len(vs) != 1 || vs[0].Key != "error.stock_insufficient" {
		t.Errorf("violations = %+v", vs)
	}
}

// Продажа услуги: доход с номенклатурой и количеством -qty без склада; набор аналитик продажи - во всех проводках.
func TestPostSalesService(t *testing.T) {
	env := newDocEnv(t)
	in := env.sin(env.svcSale(3, 500))
	in.LocationID = 0
	s := env.postS(env.newS(in).ID)
	b := env.batchOf(s.BatchID)
	if want := []string{"BANK~1: 500", "INC~1: -500"}; !reflect.DeepEqual(lineCodes(b), want) {
		t.Fatalf("lines = %v, want %v", lineCodes(b), want)
	}
	// Набор аналитик продажи - во всех проводках.
	for _, l := range b.Lines {
		if l.AnalyticSet.ID != env.cp {
			t.Errorf("line without the sale analytic set: %+v", l)
		}
	}
	if l := b.Lines[1]; l.Item.ID != env.service || l.Qty != -3 || l.Location.ID != 0 {
		t.Errorf("service line = %+v", l)
	}
}

// Продажа в двух валютах: шапка в EUR, склад в USD. Доход и себестоимость подбираются по валюте из виртуальных счетов
// итога; себестоимость в EUR - по курсу документа; доход в USD - долей location_amount; торговая пара закрывает небаланс.
func TestPostSalesTwoCurrencies(t *testing.T) {
	env := newDocEnv(t)
	env.receive(10, 1000)
	incTotal, incSubs := env.currencyTotal("INCT", ledger.KindIncome, "USD", "EUR")
	costTotal, costSubs := env.currencyTotal("COGST", ledger.KindExpenses, "EUR")
	env.setGroup(ledger.ItemGroupInput{IncomeAccount: incTotal, CostAccount: costTotal})
	rates := env.rates()
	in := env.sin(env.goodsSale(2, 100))
	in.AccountID, in.LocationAmount = env.bankEUR, 110
	s := env.newS(in)
	if l := s.Lines[0]; l.Account.ID != incSubs["EUR"] || l.CostAccount.ID != costSubs["EUR"] || l.CostBase.ID != costTotal ||
		l.StockAccount.ID != env.stock {
		t.Fatalf("line accounts = %+v", l)
	}
	s = env.postS(s.ID)
	// Себестоимость 200 USD; счет себестоимости в EUR: 200 * 100 / 110 = 181.8 -> 182.
	want := []string{"BANKE~1: 100", "INCT~1~EUR: -100", "COGST~1~EUR: 182", "STOCK~1: -200", cTradingOf("EUR") + ": -182",
		cTradingOf("USD") + ": 200"}
	if got := lineCodes(env.batchOf(s.BatchID)); !reflect.DeepEqual(got, want) || s.Lines[0].Cost != 200 {
		t.Errorf("lines = %v, want %v; cost %d", got, want, s.Lines[0].Cost)
	}
	if got := env.ratesSince(rates); len(got) != 1 {
		t.Errorf("new rates = %v", got)
	}
	env.unpostS(s.ID)
	// Доход в валюте склада (обычный счет USD) - долей location_amount; себестоимость в USD - без пересчета.
	env.setGroup(ledger.ItemGroupInput{IncomeAccount: env.inc, CostAccount: env.cogs})
	s = env.postS(env.newS(in).ID)
	want = []string{"BANKE~1: 100", "INC~1: -110", "COGS~1: 200", "STOCK~1: -200", cTradingOf("EUR") + ": -100", cTradingOf("USD") + ": 110"}
	if got := lineCodes(env.batchOf(s.BatchID)); !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
}

// Правила разноски продажи; БД не меняется.
func TestSalesPostRules(t *testing.T) {
	env := newDocEnv(t)
	env.receive(10, 1000)
	good := func() ledger.SalesInput { return env.sin(env.goodsSale(1, 100)) }
	noAccLoc := env.newLocation("NOACC", 0)
	for _, tc := range []struct {
		name string
		in   ledger.SalesInput
		want [][2]string
	}{
		{"no lines", env.sin(), [][2]string{{"lines", "error.sales_lines_required"}}},
		{"no analytic set", func() ledger.SalesInput { in := good(); in.AnalyticSetID = 0; return in }(),
			[][2]string{{"analytic_set_id", "error.sales_analytic_set_required"}}},
		{"no location", func() ledger.SalesInput { in := good(); in.LocationID = 0; return in }(),
			[][2]string{{"location_id", "error.sales_location_required"}}},
		{"location without account", func() ledger.SalesInput { in := good(); in.LocationID = noAccLoc; return in }(),
			[][2]string{{"location_id", "error.location_account_required"}}},
		{"no header account", func() ledger.SalesInput { in := good(); in.AccountID = 0; return in }(),
			[][2]string{{"account_id", "error.sales_account_required"}}},
		{"amount without qty", env.sin(env.goodsSale(0, 5)), [][2]string{{"lines[0].qty", "error.sales_qty_required"}}},
		{"location amount", func() ledger.SalesInput { in := good(); in.AccountID = env.bankEUR; return in }(),
			[][2]string{{"location_amount", "error.sales_location_amount_invalid"}}},
		{"same account", func() ledger.SalesInput { in := good(); in.AccountID = env.inc; return in }(),
			[][2]string{{"lines[0].item_id", "error.sales_accounts_same"}}},
	} {
		s := env.newS(tc.in)
		if vs := env.postSViolations(s.ID); !reflect.DeepEqual(violationPairs(vs), tc.want) {
			t.Errorf("%s: violations = %v, want %v", tc.name, violationPairs(vs), tc.want)
		}
	}
	// Счет себестоимости в валюте шапки при нулевых суммах: пересчитать себестоимость нельзя.
	costTotal, _ := env.currencyTotal("COGST", ledger.KindExpenses, "EUR")
	env.setGroup(ledger.ItemGroupInput{IncomeAccount: env.inc, CostAccount: costTotal})
	zero := env.sin(env.goodsSale(1, 0))
	zero.AccountID = env.bankEUR
	if vs := env.postSViolations(env.newS(zero).ID); !reflect.DeepEqual(violationPairs(vs),
		[][2]string{{"location_amount", "error.sales_location_amount_invalid"}}) {
		t.Errorf("cost conversion: %v", violationPairs(vs))
	}
	// Нет субсчета себестоимости в валютах склада и шапки (USD).
	if vs := env.postSViolations(env.newS(good()).ID); !reflect.DeepEqual(violationPairs(vs),
		[][2]string{{"lines[0].item_id", "error.account_currency_subaccount_missing"}}) || vs[0].Params["account"] != "COGST~1" ||
		vs[0].Params["currencies"] != "USD" {
		t.Errorf("cost subaccount: %+v", vs)
	}
	// У группы нет счетов дохода и себестоимости.
	env.setGroup(ledger.ItemGroupInput{})
	if vs := env.postSViolations(env.newS(good()).ID); !reflect.DeepEqual(violationPairs(vs), [][2]string{
		{"lines[0].item_id", "error.sales_line_account_required"}, {"lines[0].item_id", "error.sales_cost_account_required"}}) {
		t.Errorf("no group accounts: %v", violationPairs(vs))
	}
}

// Счета шапки по умолчанию нет: пустой счет шапки сохраняется пустым.
func TestSalesNoDefaultHeaderAccount(t *testing.T) {
	env := newDocEnv(t)
	in := env.sin(env.svcSale(1, 50))
	in.AccountID = 0
	if s := env.newS(in); s.Account.ID != 0 || s.AnalyticSet.ID != env.cp {
		t.Errorf("saved header = %+v / %+v", s.Account, s.AnalyticSet)
	}
}

// Счета дохода и себестоимости группы наследуются от ближайшего предка и подбираются для строк продажи; виртуальный
// счет допустим, торговый - нет.
func TestItemGroupIncomeAndCostAccounts(t *testing.T) {
	env := newDocEnv(t)
	root, vs, err := env.svc.CreateItemGroup(env.ctx, ledger.ItemGroupInput{Code: "IR", Name: "IR", IncomeAccount: env.inc, CostAccount: env.cogs})
	if err != nil || len(vs) > 0 {
		t.Fatalf("create root: %v, %v", vs, err)
	}
	child, vs, err := env.svc.CreateItemGroup(env.ctx, ledger.ItemGroupInput{Parent: root.ID, Code: "IC", Name: "IC"})
	if err != nil || len(vs) > 0 {
		t.Fatalf("create child: %v, %v", vs, err)
	}
	groups, err := env.svc.ListItemGroups(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		if g.FullCode == "IR~IC" && (g.IncomeAccount.ID != 0 || g.IncomeAccountEffective.ID != env.inc || g.CostAccountEffective.ID != env.cogs) {
			t.Errorf("IR~IC = %+v", g)
		}
	}
	item := env.goods(child.ID, "Inherited").ID
	s := env.newS(env.sin(ledger.SalesLineInput{ItemID: item, Qty: 1, Amount: 10}))
	if s.Lines[0].Account.ID != env.inc || s.Lines[0].CostAccount.ID != env.cogs {
		t.Errorf("inherited accounts = %+v", s.Lines[0])
	}
	virt, _ := env.currencyTotal("VT", ledger.KindExpenses, "USD")
	trad := ledger.AccountID(env.queryInt(`SELECT id FROM ledger_accounts WHERE account_kind_id = 'trading' AND is_virtual = 0 LIMIT 1`))
	for name, tc := range map[string]struct {
		in   ledger.ItemGroupInput
		want [][2]string
	}{
		"income unknown": {ledger.ItemGroupInput{IncomeAccount: 9999}, [][2]string{{"income_account_id", "error.item_group_income_account_unknown"}}},
		"income virtual": {ledger.ItemGroupInput{IncomeAccount: virt}, [][2]string{}},
		"income trading": {ledger.ItemGroupInput{IncomeAccount: trad}, [][2]string{{"income_account_id", "error.item_group_income_account_invalid"}}},
		"cost unknown":   {ledger.ItemGroupInput{CostAccount: 9999}, [][2]string{{"cost_account_id", "error.item_group_cost_account_unknown"}}},
		"cost virtual":   {ledger.ItemGroupInput{CostAccount: virt}, [][2]string{}},
		"cost trading":   {ledger.ItemGroupInput{CostAccount: trad}, [][2]string{{"cost_account_id", "error.item_group_cost_account_invalid"}}},
	} {
		tc.in.Code, tc.in.Name = ledger.ItemGroupCode("B"+name[:1]+name[len(name)-3:]), "B"
		if _, vs, err := env.svc.CreateItemGroup(env.ctx, tc.in); err != nil || !reflect.DeepEqual(violationPairs(vs), tc.want) {
			t.Errorf("%s: %v, %v, want %v", name, violationPairs(vs), err, tc.want)
		}
	}
}

// Счета, склады, номенклатура и набор аналитик, использованные в продаже, помечаются как используемые.
func TestSalesMarksReferencesAsUsed(t *testing.T) {
	env := newDocEnv(t)
	env.newS(env.sin(env.svcSale(1, 10)))
	if accs := env.accounts(); !accs["BANK~1"].HasOperations {
		t.Error("header account is not marked as used")
	}
	env.assertAnalyticSetInUse(env.cp)
	if vs, err := env.svc.DeleteItem(env.ctx, env.service); err == nil && len(vs) == 0 {
		t.Error("an item used in a sale was deleted")
	}
}

// Тексты нарушений продажи есть в обоих языках.
func TestSalesTexts(t *testing.T) {
	keys := []string{ledger.KeySalesDateInvalid, ledger.KeySalesAnalyticSetUnknown, ledger.KeySalesAnalyticSetRequired,
		ledger.KeySalesLocationUnknown, ledger.KeySalesLocationRequired, ledger.KeySalesAccountUnknown, ledger.KeySalesAccountInvalid,
		ledger.KeySalesAccountRequired, ledger.KeySalesLineAccountRequired, ledger.KeySalesItemUnknown, ledger.KeySalesPosted,
		ledger.KeySalesAlreadyPosted, ledger.KeySalesNotPosted, ledger.KeySalesLinesRequired, ledger.KeySalesQtyInvalid,
		ledger.KeySalesQtyRequired, ledger.KeySalesAmountInvalid, ledger.KeySalesLocationAmountInvalid,
		ledger.KeySalesCurrenciesTooMany, ledger.KeySalesAccountsSame, ledger.KeySalesCostAccountRequired}
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		for _, key := range keys {
			if got := i18n.T(lang, key); got == key || got == "" {
				t.Errorf("%s %s is not translated", lang, key)
			}
		}
	}
}

// Фильтр закупок и продаж по набору аналитик: подходят наборы со значением фильтра или его потомком, другие аналитики
// набора не мешают.
func TestPurchSalesAnalyticSetFilter(t *testing.T) {
	env := newDocEnv(t)
	wider, child := env.coveredSets(env.cp, "DF")
	var purch []ledger.PurchID
	var sales []ledger.SalesID
	for _, set := range []ledger.AnalyticSetID{env.cp, wider, child} {
		p := env.in(env.svcLine(1, 10))
		p.AnalyticSetID = set
		purch = append(purch, env.newP(p).ID)
		s := env.sin(env.svcSale(1, 10))
		s.AnalyticSetID = set
		sales = append(sales, env.newS(s).ID)
	}
	listP := func(set ledger.AnalyticSetID) []ledger.PurchID {
		l, err := env.svc.ListPurchTables(env.ctx, ledger.PurchFilter{AnalyticSet: set})
		if err != nil {
			t.Fatal(err)
		}
		var ids []ledger.PurchID
		for _, x := range l {
			ids = append(ids, x.ID)
		}
		return ids
	}
	listS := func(set ledger.AnalyticSetID) []ledger.SalesID {
		l, err := env.svc.ListSalesTables(env.ctx, ledger.SalesFilter{AnalyticSet: set})
		if err != nil {
			t.Fatal(err)
		}
		var ids []ledger.SalesID
		for _, x := range l {
			ids = append(ids, x.ID)
		}
		return ids
	}
	// Даты документов равны: порядок - по убыванию id.
	for _, tc := range []struct {
		name      string
		set       ledger.AnalyticSetID
		wantP     []ledger.PurchID
		wantSales []ledger.SalesID
	}{
		{"base set covers wider and child sets", env.cp, []ledger.PurchID{purch[2], purch[1], purch[0]},
			[]ledger.SalesID{sales[2], sales[1], sales[0]}},
		{"wider set", wider, []ledger.PurchID{purch[1]}, []ledger.SalesID{sales[1]}},
		{"child set", child, []ledger.PurchID{purch[2]}, []ledger.SalesID{sales[2]}},
		{"unknown set", 999999, nil, nil},
	} {
		if got := listP(tc.set); !reflect.DeepEqual(got, tc.wantP) {
			t.Errorf("%s: purchases = %v, want %v", tc.name, got, tc.wantP)
		}
		if got := listS(tc.set); !reflect.DeepEqual(got, tc.wantSales) {
			t.Errorf("%s: sales = %v, want %v", tc.name, got, tc.wantSales)
		}
	}
}
