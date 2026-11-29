package ledger

import (
	"reflect"
	"testing"
)

// salesGoods возвращает строку-товар с подобранными счетами дохода, склада и себестоимости и себестоимостью cost.
func salesGoods(item ItemID, qty Quantity, amount, cost Amount, income, stock, costAcc InventAccount) SalesLine {
	return SalesLine{Item: LineItem{ID: item, Type: ItemType{ID: ItemTypeItem}}, Qty: qty, Amount: amount, Cost: cost,
		Account: income, IncomeBase: income, StockAccount: stock, CostAccount: costAcc, CostBase: costAcc}
}

func salesSvc(item ItemID, qty Quantity, amount Amount, income InventAccount) SalesLine {
	return SalesLine{Item: LineItem{ID: item, Type: ItemType{ID: ItemTypeService}}, Qty: qty, Amount: amount, Account: income,
		IncomeBase: income}
}

func TestSalesInputViolations(t *testing.T) {
	ok := SalesInput{DateTime: 20260301101500, Lines: []SalesLineInput{{ItemID: 1}}}
	if vs := SalesInputViolations(ok); len(vs) != 0 {
		t.Errorf("zero values must be valid: %v", vs)
	}
	bad := SalesInput{DateTime: 1, LocationAmount: -1, Lines: []SalesLineInput{{ItemID: 1, Qty: -1, Amount: -1}}}
	want := [][2]string{{"date_time", KeySalesDateInvalid}, {"location_amount", KeySalesAmountInvalid},
		{"lines[0].qty", KeySalesQtyInvalid}, {"lines[0].amount", KeySalesAmountInvalid}}
	if got := purchKeys(SalesInputViolations(bad)); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
}

// Себестоимость - средняя по остатку склада с округлением от нуля; весь остаток - вся сумма; строки одной номенклатуры
// списывают остаток по очереди.
func TestSalesCosts(t *testing.T) {
	for name, tc := range map[string]struct {
		s    StockBalance
		qty  Quantity
		want Amount
	}{
		"half up":     {StockBalance{Qty: 4, Amount: 10}, 1, 3},
		"half of odd": {StockBalance{Qty: 4, Amount: 6}, 1, 2},
		"all":         {StockBalance{Qty: 3, Amount: 100}, 3, 100},
		"more":        {StockBalance{Qty: 2, Amount: 100}, 3, 150},
		"no stock":    {StockBalance{}, 3, 0},
		"zero qty":    {StockBalance{Qty: 2, Amount: 100}, 0, 0},
		"round to 0":  {StockBalance{Qty: 1000, Amount: 1}, 1, 0},
	} {
		if got, err := AverageStockCost(tc.s, tc.qty); err != nil || got != tc.want {
			t.Errorf("%s: %d, %v, want %d", name, got, err, tc.want)
		}
	}
	goods := func(item ItemID, qty Quantity) SalesLine {
		return salesGoods(item, qty, 0, 0, InventAccount{}, InventAccount{}, InventAccount{})
	}
	lines := []SalesLine{goods(1, 1), goods(1, 1), salesSvc(2, 5, 0, InventAccount{}), goods(1, 1), goods(3, 1)}
	got, err := SalesCosts(lines, map[ItemID]StockBalance{1: {Qty: 3, Amount: 100}})
	if err != nil || !reflect.DeepEqual(got, []Amount{33, 34, 0, 33, 0}) {
		t.Errorf("costs = %v, %v", got, err)
	}
}

func TestSalesPostViolations(t *testing.T) {
	usd, stock, income, cost := purchAcc(1, "USD"), purchAcc(3, "USD"), purchAcc(4, "USD"), purchAcc(5, "USD")
	full := func() SalesTable {
		return SalesTable{AnalyticSet: AnalyticSetRef{ID: 1}, Location: LocationRef{ID: 1, Code: "MAIN"}, LocationAccount: stock,
			Account: usd, AmountSum: 100, LocationAmount: 100, Lines: []SalesLine{salesGoods(1, 2, 100, 60, income, stock, cost)}}
	}
	if plan, vs := SalesPostViolations(full()); len(vs) != 0 || plan.Trading || plan.AmountSum != 100 {
		t.Errorf("valid sale: plan %+v, violations %v", plan, vs)
	}
	eurHeader := func(tb *SalesTable) { tb.Account = purchAcc(2, "EUR") }
	cases := map[string]struct {
		mod  func(t *SalesTable)
		want [][2]string
	}{
		"empty": {func(t *SalesTable) { *t = SalesTable{} }, [][2]string{{"lines", KeySalesLinesRequired}, {"analytic_set_id", KeySalesAnalyticSetRequired},
			{"account_id", KeySalesAccountRequired}}},
		"no location": {func(t *SalesTable) { t.Location, t.LocationAccount = LocationRef{}, InventAccount{} },
			[][2]string{{"location_id", KeySalesLocationRequired}}},
		"location without account": {func(t *SalesTable) { t.LocationAccount, t.Lines[0].StockAccount = InventAccount{}, InventAccount{} },
			[][2]string{{"location_id", KeyLocationAccountRequired}}},
		"amount without qty": {func(t *SalesTable) { t.Lines[0].Qty, t.Lines[0].Cost = 0, 0 },
			[][2]string{{"lines[0].qty", KeySalesQtyRequired}}},
		"no income account": {func(t *SalesTable) { t.Lines[0].Account, t.Lines[0].IncomeBase = InventAccount{}, InventAccount{} },
			[][2]string{{"lines[0].item_id", KeySalesLineAccountRequired}}},
		"no income subaccount": {func(t *SalesTable) { t.Lines[0].Account = InventAccount{} },
			[][2]string{{"lines[0].item_id", KeyAccountCurrencySubaccountMissing}}},
		"no cost account": {func(t *SalesTable) { t.Lines[0].CostAccount, t.Lines[0].CostBase = InventAccount{}, InventAccount{} },
			[][2]string{{"lines[0].item_id", KeySalesCostAccountRequired}}},
		"no cost subaccount": {func(t *SalesTable) { t.Lines[0].CostAccount = InventAccount{} },
			[][2]string{{"lines[0].item_id", KeyAccountCurrencySubaccountMissing}}},
		"location amount invalid": {func(t *SalesTable) { eurHeader(t); t.LocationAmount = 0 },
			[][2]string{{"location_amount", KeySalesLocationAmountInvalid}}},
		"same account": {func(t *SalesTable) { t.Account = income }, [][2]string{{"lines[0].item_id", KeySalesAccountsSame}}},
		"three currencies": {func(t *SalesTable) { eurHeader(t); t.Lines[0].CostAccount = purchAcc(6, "GBP") },
			[][2]string{{"lines", KeySalesCurrenciesTooMany}}},
		// Счет себестоимости в валюте шапки при нулевых суммах: пересчитать по курсу документа нельзя.
		"cost conversion impossible": {func(t *SalesTable) {
			eurHeader(t)
			t.LocationAmount, t.Lines[0].Amount, t.Lines[0].CostAccount = 0, 0, purchAcc(6, "EUR")
		}, [][2]string{{"location_amount", KeySalesLocationAmountInvalid}}},
	}
	for name, tc := range cases {
		tbl := full()
		tc.mod(&tbl)
		if _, vs := SalesPostViolations(tbl); !reflect.DeepEqual(purchKeys(vs), tc.want) {
			t.Errorf("%s: violations = %v, want %v", name, purchKeys(vs), tc.want)
		}
	}
	// Товар без количества и себестоимости не требует счета себестоимости.
	noCost := full()
	noCost.Lines[0].Qty, noCost.Lines[0].Cost, noCost.Lines[0].Amount = 0, 0, 0
	noCost.Lines[0].CostAccount, noCost.Lines[0].CostBase = InventAccount{}, InventAccount{}
	if _, vs := SalesPostViolations(noCost); len(vs) != 0 {
		t.Errorf("zero qty and cost need no cost account: %v", vs)
	}
}

// Продажа в двух валютах: доход в валюте склада - долей location_amount, доход услуги в валюте шапки, себестоимость в
// валюте склада списывается со склада, а счет себестоимости в валюте шапки получает ее по курсу документа; торговая
// пара закрывает небаланс; поле нарушения определяется по номеру проводки.
func TestSalesTwoCurrencies(t *testing.T) {
	hdr, stock, rubIncome, eurIncome, eurCost := purchAcc(13, "EUR"), purchAcc(11, "RUB"), purchAcc(10, "RUB"), purchAcc(14, "EUR"),
		purchAcc(12, "EUR")
	tbl := SalesTable{AnalyticSet: AnalyticSetRef{ID: 7}, Location: LocationRef{ID: 9}, LocationAccount: stock, Account: hdr,
		LocationAmount: 1000, Lines: []SalesLine{salesGoods(1, 2, 60, 500, rubIncome, stock, eurCost), salesSvc(2, 3, 40, eurIncome),
			salesGoods(3, 0, 0, 0, rubIncome, stock, InventAccount{})}}
	plan, vs := SalesPostViolations(tbl)
	if len(vs) != 0 || !plan.Trading || plan.AmountSum != 100 || plan.LocationAmount != 1000 {
		t.Fatalf("plan %+v, violations %v", plan, vs)
	}
	lines := SalesLines(plan, DocPostAccounts{HeaderTrading: 20, LocationTrading: 21})
	want := []BatchLineInput{
		{AccountID: 13, Amount: 100, AnalyticSetID: 7},
		{AccountID: 10, Amount: -600, AnalyticSetID: 7},
		{AccountID: 14, Amount: -40, ItemID: 2, Qty: -3, AnalyticSetID: 7},
		{AccountID: 10, Amount: 0, AnalyticSetID: 7},
		{AccountID: 12, Amount: 50, AnalyticSetID: 7}, // 500 RUB по курсу документа 100 EUR = 1000 RUB
		{AccountID: 11, Amount: -500, ItemID: 1, LocationID: 9, Qty: -2, AnalyticSetID: 7},
		{AccountID: 20, Amount: -110, AnalyticSetID: 7},
		{AccountID: 21, Amount: 1100, AnalyticSetID: 7},
	}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("lines = %+v\nwant %+v", lines, want)
	}
	for field, exp := range map[string]string{
		"lines[0].account_id":      "account_id",
		"lines[0].analytic_set_id": "analytic_set_id",
		"lines[3].analytic_set_id": "analytic_set_id",
		"lines[1].account_id":      "lines[0].item_id", // счет дохода задается в группе номенклатуры
		"lines[2].item_id":         "lines[1].item_id",
		"lines[2].qty":             "lines[1].qty",
		"lines[4].account_id":      "lines[0].item_id",
		"lines[5].account_id":      "location_id",
		"lines[5].item_id":         "lines[0].item_id",
		"lines[5].qty":             "lines[0].qty",
		"lines[5].location_id":     "location_id",
		"lines[6].account_id":      "account_id",
		"lines[7].account_id":      "location_id",
		"lines[8].account_id":      "",
		"id":                       "",
	} {
		if got := SalesFieldOf(Violation{Field: field}, plan); got != exp {
			t.Errorf("SalesFieldOf(%s) = %q, want %q", field, got, exp)
		}
	}
	// Доход и себестоимость в валюте склада, доход услуги и шапка в валюте шапки: себестоимость не пересчитывается.
	rubCost := purchAcc(15, "RUB")
	w := tbl
	w.Lines = []SalesLine{salesGoods(1, 2, 60, 500, rubIncome, stock, rubCost), salesSvc(2, 3, 40, eurIncome)}
	wPlan, vs := SalesPostViolations(w)
	if len(vs) != 0 {
		t.Fatalf("violations %v", vs)
	}
	if got := lineAmounts(SalesLines(wPlan, DocPostAccounts{})); !reflect.DeepEqual(got, []Amount{100, -600, -40, 500, -500, -60, 600}) {
		t.Errorf("amounts = %v", got)
	}
	// Одна валюта: торговых проводок нет.
	same := tbl
	same.Account = purchAcc(16, "RUB")
	same.Lines = []SalesLine{salesGoods(1, 2, 60, 500, rubIncome, stock, rubCost)}
	samePlan, vs := SalesPostViolations(same)
	if len(vs) != 0 || samePlan.Trading || samePlan.LocationAmount != 60 {
		t.Fatalf("same-currency plan %+v, violations %v", samePlan, vs)
	}
	if got := lineAmounts(SalesLines(samePlan, DocPostAccounts{})); !reflect.DeepEqual(got, []Amount{60, -60, 500, -500}) {
		t.Errorf("same-currency amounts = %v", got)
	}
}
