package ledger

import (
	"reflect"
	"testing"
)

// purchAcc возвращает счет закупки с валютой.
func purchAcc(id AccountID, cur CurrencyID) InventAccount {
	return InventAccount{AccountRef: AccountRef{ID: id}, Currency: Currency{ID: cur}}
}

// purchGoods возвращает строку-товар; svc - строка-услуга.
func purchGoods(item ItemID, qty Quantity, amount Amount, acc InventAccount) PurchLine {
	return PurchLine{Item: LineItem{ID: item, Type: ItemType{ID: ItemTypeItem}}, Qty: qty, Amount: amount, Account: acc}
}

func purchSvc(item ItemID, qty Quantity, amount Amount, acc InventAccount) PurchLine {
	return PurchLine{Item: LineItem{ID: item, Type: ItemType{ID: ItemTypeService}}, Qty: qty, Amount: amount, Account: acc}
}

func purchKeys(vs []Violation) [][2]string {
	res := make([][2]string, len(vs))
	for i, v := range vs {
		res[i] = [2]string{v.Field, v.Key}
	}
	return res
}

func TestPurchInputViolations(t *testing.T) {
	ok := PurchInput{DateTime: 20260301101500, Lines: []PurchLineInput{{ItemID: 1, Qty: 0, Amount: 0}}}
	if vs := PurchInputViolations(ok); len(vs) != 0 {
		t.Errorf("zero values must be valid: %v", vs)
	}
	bad := PurchInput{DateTime: 1, AmountSum: -1, Lines: []PurchLineInput{{ItemID: 1, Qty: -1, Amount: -1}}}
	want := [][2]string{{"date_time", KeyPurchDateInvalid}, {"amount_sum", KeyPurchAmountInvalid},
		{"lines[0].qty", KeyPurchQtyInvalid}, {"lines[0].amount", KeyPurchAmountInvalid}}
	if got := purchKeys(PurchInputViolations(bad)); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
}

func TestPurchAmountSum(t *testing.T) {
	usd, eur := purchAcc(1, "USD"), purchAcc(2, "EUR")
	lines := []PurchLine{purchGoods(1, 1, 100, purchAcc(3, "USD")), purchSvc(2, 1, 50, purchAcc(4, "USD"))}
	if got, err := PurchAmountSum(usd, lines, 7); err != nil || got != 150 {
		t.Errorf("same currency: %d, %v, want 150", got, err)
	}
	if got, err := PurchAmountSum(eur, lines, 7); err != nil || got != 7 {
		t.Errorf("different currencies: %d, %v, want the input", got, err)
	}
	// Счет расходов группы «в расход» участвует в определении валюты строк.
	exp := purchGoods(1, 1, 100, purchAcc(3, "USD"))
	exp.ExpenseOnPurchase, exp.ExpenseAccount = true, purchAcc(5, "EUR")
	if got, _ := PurchAmountSum(usd, []PurchLine{exp}, 7); got != 7 {
		t.Errorf("mixed with the expense account: %d, want the input", got)
	}
	if got, _ := PurchAmountSum(InventAccount{}, lines, 7); got != 7 {
		t.Errorf("no header account: %d, want the input", got)
	}
}

func TestPurchPostViolations(t *testing.T) {
	usd, eur := purchAcc(1, "USD"), purchAcc(2, "EUR")
	full := func() PurchTable {
		return PurchTable{Counterparty: CounterpartyRef{ID: 1}, Location: LocationRef{ID: 1}, Account: usd, AmountSum: 100,
			Lines: []PurchLine{purchGoods(1, 2, 100, purchAcc(3, "USD"))}}
	}
	if plan, vs := PurchPostViolations(full()); len(vs) != 0 || !plan.SameCurrency || plan.AmountSum != 100 || plan.LinesSum != 100 {
		t.Errorf("valid purchase: plan %+v, violations %v", plan, vs)
	}
	svcOnly := full()
	svcOnly.Location = LocationRef{}
	svcOnly.Lines = []PurchLine{purchSvc(2, 0, 100, purchAcc(4, "USD"))}
	if _, vs := PurchPostViolations(svcOnly); len(vs) != 0 {
		t.Errorf("a service needs no location: %v", vs)
	}
	cases := map[string]struct {
		mod  func(t *PurchTable)
		want [][2]string
	}{
		"empty": {func(t *PurchTable) { *t = PurchTable{} }, [][2]string{{"lines", KeyPurchLinesRequired}, {"counterparty_id", KeyPurchCounterpartyRequired},
			{"account_id", KeyPurchAccountRequired}}},
		"no location": {func(t *PurchTable) { t.Location = LocationRef{} }, [][2]string{{"location_id", KeyPurchLocationRequired}}},
		"no line account": {func(t *PurchTable) { t.Lines[0].Account = InventAccount{} },
			[][2]string{{"lines[0].account_id", KeyPurchLineAccountRequired}}},
		"amount without qty":  {func(t *PurchTable) { t.Lines[0].Qty = 0 }, [][2]string{{"lines[0].qty", KeyPurchQtyRequired}}},
		"foreign without sum": {func(t *PurchTable) { t.Account, t.AmountSum = eur, 0 }, [][2]string{{"amount_sum", KeyPurchAmountSumRequired}}},
		"same account":        {func(t *PurchTable) { t.Lines[0].Account = usd }, [][2]string{{"lines[0].account_id", KeyPurchAccountsSame}}},
		"mixed": {func(t *PurchTable) { t.Lines = append(t.Lines, purchGoods(1, 1, 1, purchAcc(5, "EUR"))) },
			[][2]string{{"lines", KeyPurchLinesCurrencyMixed}}},
		"expense account missing": {func(t *PurchTable) { t.Lines[0].ExpenseOnPurchase = true },
			[][2]string{{"lines[0].item_id", KeyPurchExpenseAccountRequired}}},
	}
	for name, tc := range cases {
		tbl := full()
		tc.mod(&tbl)
		if _, vs := PurchPostViolations(tbl); !reflect.DeepEqual(purchKeys(vs), tc.want) {
			t.Errorf("%s: violations = %v, want %v", name, purchKeys(vs), tc.want)
		}
	}
	// Нулевые суммы при разных валютах допустимы и без суммы шапки.
	zero := full()
	zero.Account, zero.AmountSum, zero.Lines[0].Amount = eur, 0, 0
	if plan, vs := PurchPostViolations(zero); len(vs) != 0 || plan.SameCurrency {
		t.Errorf("zero amounts in different currencies: plan %+v, violations %v", plan, vs)
	}
}

// Раскладка проводок: шапка, строки, пары «сразу в расход», торговые проводки; поле нарушения определяется по номеру проводки.
func TestPurchLinesAndFieldOf(t *testing.T) {
	stock, exp, svcAcc, hdr := purchAcc(10, "USD"), purchAcc(11, "USD"), purchAcc(12, "USD"), purchAcc(13, "EUR")
	goods := purchGoods(1, 2, 100, stock)
	goods.ExpenseOnPurchase, goods.ExpenseAccount = true, exp
	tbl := PurchTable{Counterparty: CounterpartyRef{ID: 7}, Location: LocationRef{ID: 9}, Account: hdr, AmountSum: 90,
		Lines: []PurchLine{goods, purchSvc(2, 3, 50, svcAcc), purchGoods(3, 1, 20, stock)}}
	plan, vs := PurchPostViolations(tbl)
	if len(vs) != 0 || plan.SameCurrency || plan.LinesSum != 170 || plan.AmountSum != 90 {
		t.Fatalf("plan %+v, violations %v", plan, vs)
	}
	lines := PurchLines(tbl, plan, PurchPostAccounts{HeaderTrading: 20, LinesTrading: 21, CounterpartyRequired: map[AccountID]bool{12: true, 10: true}})
	want := []BatchLineInput{
		{AccountID: 13, Amount: -90, CounterpartyID: 7},
		{AccountID: 10, Amount: 100, ItemID: 1, LocationID: 9, Qty: 2},
		{AccountID: 12, Amount: 50, ItemID: 2, Qty: 3, CounterpartyID: 7},
		{AccountID: 10, Amount: 20, ItemID: 3, LocationID: 9, Qty: 1},
		{AccountID: 11, Amount: 100},
		{AccountID: 10, Amount: -100, ItemID: 1, LocationID: 9, Qty: -2},
		{AccountID: 20, Amount: 90},
		{AccountID: 21, Amount: -170},
	}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("lines = %+v\nwant %+v", lines, want)
	}
	var sum Amount
	for _, l := range lines[:6] {
		sum += l.Amount
	}
	if sum != -90+170 {
		t.Errorf("sum of the entries before trading = %d", sum)
	}
	for field, exp := range map[string]string{
		"lines[0].account_id":      "account_id",
		"lines[0].counterparty_id": "counterparty_id",
		"lines[1].account_id":      "lines[0].account_id",
		"lines[1].item_id":         "lines[0].item_id",
		"lines[1].qty":             "lines[0].qty",
		"lines[1].location_id":     "location_id",
		"lines[2].account_id":      "lines[1].account_id",
		"lines[3].account_id":      "lines[2].account_id",
		"lines[4].account_id":      "lines[0].item_id", // счет расходов задается в группе номенклатуры
		"lines[5].account_id":      "lines[0].account_id",
		"lines[6].account_id":      "account_id",
		"lines[7].account_id":      "lines",
		"lines[8].account_id":      "",
		"id":                       "",
		"lines[x].account_id":      "",
	} {
		if got := PurchFieldOf(Violation{Field: field}, tbl); got != exp {
			t.Errorf("PurchFieldOf(%s) = %q, want %q", field, got, exp)
		}
	}
}
