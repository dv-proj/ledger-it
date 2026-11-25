package ledger

import (
	"reflect"
	"testing"
)

// salesGoods возвращает строку-товар: счет дохода income, счет остатка stock, счет себестоимости группы costAcc.
func salesGoods(item ItemID, qty Quantity, amount, cost Amount, income, stock, costAcc InventAccount) SalesLine {
	return SalesLine{Item: LineItem{ID: item, Type: ItemType{ID: ItemTypeItem}}, Qty: qty, Amount: amount, Cost: cost,
		Account: income, StockAccount: stock, CostAccount: costAcc}
}

// salesSvc возвращает строку-услугу (номенклатура 2) со счетом дохода income.
func salesSvc(qty Quantity, amount Amount, income InventAccount) SalesLine {
	return SalesLine{Item: LineItem{ID: 2, Type: ItemType{ID: ItemTypeService}}, Qty: qty, Amount: amount, Account: income}
}

func TestSalesInputViolations(t *testing.T) {
	ok := SalesInput{DateTime: 20260301101500, Lines: []SalesLineInput{{ItemID: 1}}}
	if vs := SalesInputViolations(ok); len(vs) != 0 {
		t.Errorf("zero values must be valid: %v", vs)
	}
	bad := SalesInput{DateTime: 1, AmountSum: -1, Lines: []SalesLineInput{{ItemID: 1, Qty: -1, Amount: -1, Cost: -1}}}
	want := [][2]string{{"date_time", KeySalesDateInvalid}, {"amount_sum", KeySalesAmountInvalid},
		{"lines[0].qty", KeySalesQtyInvalid}, {"lines[0].amount", KeySalesAmountInvalid}, {"lines[0].cost", KeySalesCostInvalid}}
	if got := purchKeys(SalesInputViolations(bad)); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
}

func TestSalesAmountSum(t *testing.T) {
	usd, eur := purchAcc(1, "USD"), purchAcc(2, "EUR")
	lines := []SalesLine{salesGoods(1, 1, 100, 60, purchAcc(3, "USD"), purchAcc(4, "USD"), purchAcc(5, "USD")),
		salesSvc(1, 50, purchAcc(6, "USD"))}
	if got, err := SalesAmountSum(usd, lines, 7); err != nil || got != 150 {
		t.Errorf("same currency: %d, %v, want 150 (revenue, not cost)", got, err)
	}
	if got, err := SalesAmountSum(eur, lines, 7); err != nil || got != 7 {
		t.Errorf("different currencies: %d, %v, want the input", got, err)
	}
	// Счет остатка или расходов в другой валюте участвует в определении валюты строк.
	other := salesGoods(1, 1, 100, 60, purchAcc(3, "USD"), purchAcc(4, "EUR"), purchAcc(5, "USD"))
	if got, _ := SalesAmountSum(usd, []SalesLine{other}, 7); got != 7 {
		t.Errorf("mixed with the stock account: %d, want the input", got)
	}
	if got, _ := SalesAmountSum(InventAccount{}, lines, 7); got != 7 {
		t.Errorf("no header account: %d, want the input", got)
	}
}

func TestSalesPostViolations(t *testing.T) {
	usd, eur := purchAcc(1, "USD"), purchAcc(2, "EUR")
	income, stock, exp := purchAcc(3, "USD"), purchAcc(4, "USD"), purchAcc(5, "USD")
	full := func() SalesTable {
		return SalesTable{Counterparty: CounterpartyRef{ID: 1}, Location: LocationRef{ID: 1}, Account: usd, AmountSum: 100,
			Lines: []SalesLine{salesGoods(1, 2, 100, 60, income, stock, exp)}}
	}
	if plan, vs := SalesPostViolations(full()); len(vs) != 0 || !plan.SameCurrency || plan.AmountSum != 100 || plan.LinesSum != 100 {
		t.Errorf("valid sale: plan %+v, violations %v", plan, vs)
	}
	svcOnly := full()
	svcOnly.Location = LocationRef{}
	svcOnly.Lines = []SalesLine{salesSvc(0, 100, income)}
	if _, vs := SalesPostViolations(svcOnly); len(vs) != 0 {
		t.Errorf("a service needs no location: %v", vs)
	}
	cases := map[string]struct {
		mod  func(t *SalesTable)
		want [][2]string
	}{
		"empty": {func(t *SalesTable) { *t = SalesTable{} }, [][2]string{{"lines", KeySalesLinesRequired}, {"counterparty_id", KeySalesCounterpartyRequired},
			{"account_id", KeySalesAccountRequired}}},
		"no location":      {func(t *SalesTable) { t.Location = LocationRef{} }, [][2]string{{"location_id", KeySalesLocationRequired}}},
		"no income":        {func(t *SalesTable) { t.Lines[0].Account = InventAccount{} }, [][2]string{{"lines[0].account_id", KeySalesLineAccountRequired}}},
		"no stock":         {func(t *SalesTable) { t.Lines[0].StockAccount = InventAccount{} }, [][2]string{{"lines[0].stock_account_id", KeySalesStockAccountRequired}}},
		"cost without qty": {func(t *SalesTable) { t.Lines[0].Qty = 0 }, [][2]string{{"lines[0].qty", KeySalesQtyRequired}}},
		"no cost account":  {func(t *SalesTable) { t.Lines[0].CostAccount = InventAccount{} }, [][2]string{{"lines[0].item_id", KeySalesCostAccountRequired}}},
		"foreign no sum":   {func(t *SalesTable) { t.Account, t.AmountSum = eur, 0 }, [][2]string{{"amount_sum", KeySalesAmountSumRequired}}},
		"same account":     {func(t *SalesTable) { t.Lines[0].Account = usd }, [][2]string{{"lines[0].account_id", KeySalesAccountsSame}}},
		"mixed stock":      {func(t *SalesTable) { t.Lines[0].StockAccount = purchAcc(6, "EUR") }, [][2]string{{"lines", KeySalesLinesCurrencyMixed}}},
		"mixed cost":       {func(t *SalesTable) { t.Lines[0].CostAccount = purchAcc(6, "EUR") }, [][2]string{{"lines", KeySalesLinesCurrencyMixed}}},
		"service cost": {func(t *SalesTable) { t.Lines = []SalesLine{salesSvc(1, 10, income)}; t.Lines[0].Cost = 5 },
			[][2]string{{"lines[0].cost", KeySalesServiceStock}}},
		"service stock": {func(t *SalesTable) {
			t.Lines = []SalesLine{salesSvc(1, 10, income)}
			t.Lines[0].StockAccount = stock
		},
			[][2]string{{"lines[0].stock_account_id", KeySalesServiceStock}}},
	}
	for name, tc := range cases {
		tbl := full()
		tc.mod(&tbl)
		if _, vs := SalesPostViolations(tbl); !reflect.DeepEqual(purchKeys(vs), tc.want) {
			t.Errorf("%s: violations = %v, want %v", name, purchKeys(vs), tc.want)
		}
	}
	// Без количества и себестоимости проводок себестоимости нет, счет себестоимости не нужен.
	noCost := full()
	noCost.Lines[0].Qty, noCost.Lines[0].Cost, noCost.Lines[0].CostAccount = 0, 0, InventAccount{}
	if _, vs := SalesPostViolations(noCost); len(vs) != 0 {
		t.Errorf("zero qty and cost need no cost account: %v", vs)
	}
	// Нулевые суммы при разных валютах допустимы и без суммы шапки.
	zero := full()
	zero.Account, zero.AmountSum, zero.Lines[0].Amount = eur, 0, 0
	if plan, vs := SalesPostViolations(zero); len(vs) != 0 || plan.SameCurrency {
		t.Errorf("zero amounts in different currencies: plan %+v, violations %v", plan, vs)
	}
}

// Раскладка проводок: шапка (дебет), доход по строкам (кредит), пары себестоимости, торговые проводки; поле нарушения
// определяется по номеру проводки.
func TestSalesLinesAndFieldOf(t *testing.T) {
	stock, exp, income, svcIncome, hdr := purchAcc(11, "USD"), purchAcc(12, "USD"), purchAcc(10, "USD"), purchAcc(14, "USD"), purchAcc(13, "EUR")
	tbl := SalesTable{Counterparty: CounterpartyRef{ID: 7}, Location: LocationRef{ID: 9}, Account: hdr, AmountSum: 90,
		Lines: []SalesLine{salesGoods(1, 2, 100, 60, income, stock, exp), salesSvc(3, 50, svcIncome),
			salesGoods(3, 0, 20, 0, income, stock, InventAccount{})}}
	plan, vs := SalesPostViolations(tbl)
	if len(vs) != 0 || plan.SameCurrency || plan.LinesSum != 170 || plan.AmountSum != 90 {
		t.Fatalf("plan %+v, violations %v", plan, vs)
	}
	lines := SalesLines(tbl, plan, SalesPostAccounts{HeaderTrading: 20, LinesTrading: 21, CounterpartyRequired: map[AccountID]bool{14: true, 11: true}})
	want := []BatchLineInput{
		{AccountID: 13, Amount: 90, CounterpartyID: 7},
		{AccountID: 10, Amount: -100},
		{AccountID: 14, Amount: -50, ItemID: 2, Qty: -3, CounterpartyID: 7},
		{AccountID: 10, Amount: -20},
		{AccountID: 12, Amount: 60},
		{AccountID: 11, Amount: -60, ItemID: 1, LocationID: 9, Qty: -2},
		{AccountID: 20, Amount: -90},
		{AccountID: 21, Amount: 170},
	}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("lines = %+v\nwant %+v", lines, want)
	}
	var sum Amount
	for _, l := range lines[1:6] {
		sum += l.Amount
	}
	if sum != -170+60-60 {
		t.Errorf("sum of the line entries before trading = %d", sum)
	}
	// При одной валюте торговых проводок нет, сумма шапки - выручка.
	same := tbl
	same.Account = purchAcc(15, "USD")
	same.Lines = same.Lines[:2]
	samePlan, vs := SalesPostViolations(same)
	if len(vs) != 0 || !samePlan.SameCurrency || samePlan.AmountSum != 150 {
		t.Fatalf("same-currency plan %+v, violations %v", samePlan, vs)
	}
	if got := SalesLines(same, samePlan, SalesPostAccounts{}); len(got) != 5 || got[0].Amount != 150 {
		t.Errorf("same-currency lines = %+v", got)
	}
	for field, exp := range map[string]string{
		"lines[0].account_id":      "account_id",
		"lines[0].counterparty_id": "counterparty_id",
		"lines[1].account_id":      "lines[0].account_id",
		"lines[2].item_id":         "lines[1].item_id",
		"lines[2].qty":             "lines[1].qty",
		"lines[3].account_id":      "lines[2].account_id",
		"lines[4].account_id":      "lines[0].item_id", // счет расходов задается в группе номенклатуры
		"lines[5].account_id":      "lines[0].stock_account_id",
		"lines[5].item_id":         "lines[0].item_id",
		"lines[5].qty":             "lines[0].qty",
		"lines[5].location_id":     "location_id",
		"lines[6].account_id":      "account_id",
		"lines[7].account_id":      "lines",
		"lines[8].account_id":      "",
		"id":                       "",
		"lines[x].account_id":      "",
	} {
		if got := SalesFieldOf(Violation{Field: field}, tbl); got != exp {
			t.Errorf("SalesFieldOf(%s) = %q, want %q", field, got, exp)
		}
	}
}
