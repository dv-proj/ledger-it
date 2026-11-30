package ledger

import (
	"reflect"
	"strconv"
	"testing"
)

// purchAcc возвращает счет документа с валютой (полный код - "A<id>").
func purchAcc(id AccountID, cur CurrencyID) InventAccount {
	return InventAccount{AccountRef: AccountRef{ID: id, FullCode: "A" + strconv.FormatInt(int64(id), 10)}, Currency: Currency{ID: cur}}
}

// purchGoods возвращает строку-товар на счете склада stock; purchSvc - строку-услугу с подобранным счетом расходов exp.
func purchGoods(item ItemID, qty Quantity, amount Amount, stock InventAccount) PurchLine {
	return PurchLine{Item: LineItem{ID: item, Type: ItemType{ID: ItemTypeItem}}, Qty: qty, Amount: amount, Account: stock}
}

// purchSvc создает строку услуги (номенклатура 2).
func purchSvc(qty Quantity, amount Amount, exp InventAccount) PurchLine {
	return PurchLine{Item: LineItem{ID: 2, Type: ItemType{ID: ItemTypeService}}, Qty: qty, Amount: amount, Account: exp,
		ExpenseAccount: exp, ExpenseBase: exp}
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
	bad := PurchInput{DateTime: 1, LocationAmount: -1, Lines: []PurchLineInput{{ItemID: 1, Qty: -1, Amount: -1}}}
	want := [][2]string{{"date_time", KeyPurchDateInvalid}, {"location_amount", KeyPurchAmountInvalid},
		{"lines[0].qty", KeyPurchQtyInvalid}, {"lines[0].amount", KeyPurchAmountInvalid}}
	if got := purchKeys(PurchInputViolations(bad)); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
	huge := PurchInput{DateTime: 20260301101500, Lines: []PurchLineInput{{ItemID: 1, Amount: 1 << 62}, {ItemID: 1, Amount: 1 << 62}}}
	if got := purchKeys(PurchInputViolations(huge)); !reflect.DeepEqual(got, [][2]string{{"lines", KeyPurchAmountInvalid}}) {
		t.Errorf("overflow: %v", got)
	}
}

func TestDocLocationAmount(t *testing.T) {
	for name, tc := range map[string]struct {
		h, w CurrencyID
		want Amount
	}{
		"same currency": {"USD", "USD", 100},
		"no location":   {"USD", "", 100},
		"two":           {"EUR", "USD", 7},
		"no header":     {"", "USD", 7},
	} {
		if got := DocLocationAmount(tc.h, tc.w, 100, 7); got != tc.want {
			t.Errorf("%s: %d, want %d", name, got, tc.want)
		}
	}
	if got := ExpensePrefer("EUR", "USD"); !reflect.DeepEqual(got, []CurrencyID{"EUR", "USD"}) {
		t.Errorf("expense prefer = %v", got)
	}
	if got := CostPrefer("EUR", "USD"); !reflect.DeepEqual(got, []CurrencyID{"USD", "EUR"}) {
		t.Errorf("cost prefer = %v", got)
	}
	if got := ExpensePrefer("USD", "USD"); !reflect.DeepEqual(got, []CurrencyID{"USD"}) {
		t.Errorf("one currency prefer = %v", got)
	}
}

func TestPurchPostViolations(t *testing.T) {
	usd, stock := purchAcc(1, "USD"), purchAcc(3, "USD")
	full := func() PurchTable {
		return PurchTable{AnalyticSet: AnalyticSetRef{ID: 1}, Location: LocationRef{ID: 1, Code: "MAIN"}, LocationAccount: stock,
			Account: usd, AmountSum: 100, LocationAmount: 100, Lines: []PurchLine{purchGoods(1, 2, 100, stock)}}
	}
	if plan, vs := PurchPostViolations(full()); len(vs) != 0 || plan.Trading || plan.AmountSum != 100 || plan.LocationAmount != 100 {
		t.Errorf("valid purchase: plan %+v, violations %v", plan, vs)
	}
	svcOnly := full()
	svcOnly.Location, svcOnly.LocationAccount = LocationRef{}, InventAccount{}
	svcOnly.Lines = []PurchLine{purchSvc(0, 100, purchAcc(4, "USD"))}
	if _, vs := PurchPostViolations(svcOnly); len(vs) != 0 {
		t.Errorf("a service needs no location: %v", vs)
	}
	// Сумма в валюте склада при одной валюте приводится к сумме строк.
	stale := full()
	stale.AmountSum, stale.LocationAmount = 1, 0
	if plan, vs := PurchPostViolations(stale); len(vs) != 0 || plan.AmountSum != 100 || plan.LocationAmount != 100 {
		t.Errorf("stale sums: plan %+v, violations %v", plan, vs)
	}
	eurHeader := func(tb *PurchTable) { tb.Account = purchAcc(2, "EUR") }
	cases := map[string]struct {
		mod  func(t *PurchTable)
		want [][2]string
	}{
		"empty": {func(t *PurchTable) { *t = PurchTable{} }, [][2]string{{"lines", KeyPurchLinesRequired}, {"analytic_set_id", KeyPurchAnalyticSetRequired},
			{"account_id", KeyPurchAccountRequired}}},
		"no location": {func(t *PurchTable) { t.Location, t.LocationAccount = LocationRef{}, InventAccount{} },
			[][2]string{{"location_id", KeyPurchLocationRequired}}},
		"location without account": {func(t *PurchTable) { t.LocationAccount, t.Lines[0].Account = InventAccount{}, InventAccount{} },
			[][2]string{{"location_id", KeyLocationAccountRequired}}},
		"amount without qty": {func(t *PurchTable) { t.Lines[0].Qty = 0 }, [][2]string{{"lines[0].qty", KeyPurchQtyRequired}}},
		"zero location amount": {func(t *PurchTable) { eurHeader(t); t.LocationAmount = 0 },
			[][2]string{{"location_amount", KeyPurchLocationAmountInvalid}}},
		"location amount without lines amount": {func(t *PurchTable) { eurHeader(t); t.Lines[0].Amount = 0 },
			[][2]string{{"location_amount", KeyPurchLocationAmountInvalid}}},
		"same account": {func(t *PurchTable) { t.Account = stock }, [][2]string{{"location_id", KeyPurchAccountsSame}}},
		"same service account": {func(t *PurchTable) { t.Lines = []PurchLine{purchSvc(1, 100, usd)} },
			[][2]string{{"lines[0].item_id", KeyPurchAccountsSame}}},
		"expense account missing": {func(t *PurchTable) { t.Lines[0].Expensed = true },
			[][2]string{{"lines[0].item_id", KeyPurchExpenseAccountRequired}}},
		"expense subaccount missing": {func(t *PurchTable) {
			t.Lines[0].Expensed, t.Lines[0].ExpenseBase = true, purchAcc(9, "GBP")
		}, [][2]string{{"lines[0].item_id", KeyAccountCurrencySubaccountMissing}}},
		"three currencies": {func(t *PurchTable) {
			eurHeader(t)
			t.Lines = append(t.Lines, purchSvc(1, 0, purchAcc(5, "GBP")))
		}, [][2]string{{"lines", KeyPurchCurrenciesTooMany}}},
	}
	for name, tc := range cases {
		tbl := full()
		tc.mod(&tbl)
		if _, vs := PurchPostViolations(tbl); !reflect.DeepEqual(purchKeys(vs), tc.want) {
			t.Errorf("%s: violations = %v, want %v", name, purchKeys(vs), tc.want)
		}
	}
	// Нарушение подбора: полный код счета группы и валюты подбора.
	miss := full()
	miss.Account = purchAcc(2, "EUR")
	miss.Lines[0].Expensed, miss.Lines[0].ExpenseBase = true, purchAcc(9, "GBP")
	if _, vs := PurchPostViolations(miss); len(vs) != 1 || vs[0].Params["account"] != "A9" || vs[0].Params["currencies"] != "EUR, USD" {
		t.Errorf("subaccount missing: %+v", vs)
	}
	// Нулевые суммы при разных валютах допустимы.
	zero := full()
	eurHeader(&zero)
	zero.LocationAmount, zero.Lines[0].Amount = 0, 0
	if _, vs := PurchPostViolations(zero); len(vs) != 0 {
		t.Errorf("zero amounts in different currencies: %v", vs)
	}
}

// Закупка в двух валютах: товары в валюте склада - долей location_amount (остаток округления - в наибольшую строку),
// услуга в валюте шапки - суммой строки, товар «сразу в расход» со счетом расходов в валюте склада; торговая пара
// закрывает небаланс; поле нарушения определяется по номеру проводки.
func TestPurchTwoCurrencies(t *testing.T) {
	hdr, stock, svcExp, rubExp := purchAcc(13, "EUR"), purchAcc(10, "RUB"), purchAcc(12, "EUR"), purchAcc(11, "RUB")
	expensed := purchGoods(3, 1, 30, stock)
	expensed.Expensed, expensed.ExpenseAccount, expensed.ExpenseBase = true, rubExp, rubExp
	tbl := PurchTable{AnalyticSet: AnalyticSetRef{ID: 7}, Location: LocationRef{ID: 9}, LocationAccount: stock, Account: hdr,
		LocationAmount: 1000, Lines: []PurchLine{purchGoods(1, 2, 100, stock), purchSvc(3, 50, svcExp), expensed}}
	plan, vs := PurchPostViolations(tbl)
	if len(vs) != 0 || !plan.Trading || plan.AmountSum != 180 || plan.LocationAmount != 1000 || plan.HeaderCurrency != "EUR" ||
		plan.LocationCurrency != "RUB" {
		t.Fatalf("plan %+v, violations %v", plan, vs)
	}
	lines := PurchLines(plan, DocPostAccounts{HeaderTrading: 20, LocationTrading: 21}, nil)
	// Доли 1000 по 100/50/30: 555, 277, 166, остаток 2 - в первую строку.
	want := []BatchLineInput{
		{AccountID: 13, Amount: -180, AnalyticSetID: 7},
		{AccountID: 10, Amount: 557, ItemID: 1, LocationID: 9, Qty: 2, AnalyticSetID: 7},
		{AccountID: 12, Amount: 50, ItemID: 2, Qty: 3, AnalyticSetID: 7},
		{AccountID: 10, Amount: 166, ItemID: 3, LocationID: 9, Qty: 1, AnalyticSetID: 7},
		{AccountID: 11, Amount: 166, AnalyticSetID: 7},
		{AccountID: 10, Amount: -166, ItemID: 3, LocationID: 9, Qty: -1, AnalyticSetID: 7},
		{AccountID: 20, Amount: 130, AnalyticSetID: 7},
		{AccountID: 21, Amount: -723, AnalyticSetID: 7},
	}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("lines = %+v\nwant %+v", lines, want)
	}
	for field, exp := range map[string]string{
		"lines[0].account_id":      "account_id",
		"lines[0].analytic_set_id": "analytic_set_id",
		"lines[3].analytic_set_id": "analytic_set_id",
		"lines[1].account_id":      "location_id",
		"lines[1].item_id":         "lines[0].item_id",
		"lines[1].qty":             "lines[0].qty",
		"lines[1].location_id":     "location_id",
		"lines[2].account_id":      "lines[1].item_id", // счет расходов задается в группе номенклатуры
		"lines[4].account_id":      "lines[2].item_id",
		"lines[5].account_id":      "location_id",
		"lines[5].qty":             "lines[2].qty",
		"lines[6].account_id":      "account_id",
		"lines[7].account_id":      "location_id",
		"lines[8].account_id":      "",
		"id":                       "",
		"lines[x].account_id":      "",
	} {
		if got := PurchFieldOf(Violation{Field: field}, plan); got != exp {
			t.Errorf("PurchFieldOf(%s) = %q, want %q", field, got, exp)
		}
	}
	// Одна валюта: торговых проводок нет, суммы строк как есть.
	same := tbl
	same.Account = purchAcc(14, "RUB")
	same.Lines = []PurchLine{purchGoods(1, 2, 100, stock), expensed}
	samePlan, vs := PurchPostViolations(same)
	if len(vs) != 0 || samePlan.Trading || samePlan.LocationAmount != 130 {
		t.Fatalf("same-currency plan %+v, violations %v", samePlan, vs)
	}
	if got := lineAmounts(PurchLines(samePlan, DocPostAccounts{}, nil)); !reflect.DeepEqual(got, []Amount{-130, 100, 30, 30, -30}) {
		t.Errorf("same-currency amounts = %v", got)
	}
	// Все строки в валюте шапки (услуга без склада): торговых проводок нет.
	svc := PurchTable{AnalyticSet: AnalyticSetRef{ID: 7}, Account: hdr, Lines: []PurchLine{purchSvc(1, 40, svcExp)}}
	if p, vs := PurchPostViolations(svc); len(vs) != 0 || p.Trading || p.LocationAmount != 40 {
		t.Errorf("service plan %+v, violations %v", p, vs)
	}
}

// lineAmounts возвращает суммы проводок.
func lineAmounts(lines []BatchLineInput) []Amount {
	res := make([]Amount, len(lines))
	for i, l := range lines {
		res[i] = l.Amount
	}
	return res
}

// Наборы аналитик строк закупки: проводки строки (в том числе расходы и списание товара «сразу в расход») получают
// объединенный набор строки, проводка шапки и торговые - набор закупки; нарушение набора проводки строки с
// собственным набором относится к набору строки.
func TestPurchLineAnalyticSets(t *testing.T) {
	hdr, stock, rubExp := purchAcc(13, "EUR"), purchAcc(10, "RUB"), purchAcc(11, "RUB")
	own := purchGoods(1, 2, 100, stock)
	own.AnalyticSet = AnalyticSetRef{ID: 8}
	expensed := purchGoods(3, 1, 30, stock)
	expensed.Expensed, expensed.ExpenseAccount, expensed.ExpenseBase = true, rubExp, rubExp
	expensed.AnalyticSet = AnalyticSetRef{ID: 9}
	tbl := PurchTable{AnalyticSet: AnalyticSetRef{ID: 7}, Location: LocationRef{ID: 9}, LocationAccount: stock, Account: hdr,
		LocationAmount: 1000, Lines: []PurchLine{own, purchGoods(2, 1, 50, stock), expensed}}
	if got := PurchLineAnalyticSets(tbl); !reflect.DeepEqual(got, []AnalyticSetID{8, 0, 9}) {
		t.Errorf("line sets = %v", got)
	}
	plan, vs := PurchPostViolations(tbl)
	if len(vs) != 0 || !plan.Trading {
		t.Fatalf("plan %+v, violations %v", plan, vs)
	}
	// Объединенные наборы строк (их находит БД): 80, 7 (строка без набора), 90.
	lines := PurchLines(plan, DocPostAccounts{HeaderTrading: 20, LocationTrading: 21}, []AnalyticSetID{80, 7, 90})
	got := make([]AnalyticSetID, len(lines))
	for i, l := range lines {
		got[i] = l.AnalyticSetID
	}
	// Шапка, три строки, расходы и списание строки 2, две торговые.
	if want := []AnalyticSetID{7, 80, 7, 90, 90, 90, 7, 7}; !reflect.DeepEqual(got, want) {
		t.Errorf("analytic sets = %v, want %v", got, want)
	}
	for field, exp := range map[string]string{
		"lines[0].analytic_set_id": "analytic_set_id",
		"lines[1].analytic_set_id": "lines[0].analytic_set_id",
		"lines[2].analytic_set_id": "analytic_set_id",
		"lines[4].analytic_set_id": "lines[2].analytic_set_id",
		"lines[5].analytic_set_id": "lines[2].analytic_set_id",
		"lines[6].analytic_set_id": "analytic_set_id",
	} {
		if got := PurchFieldOf(Violation{Field: field}, plan); got != exp {
			t.Errorf("PurchFieldOf(%s) = %q, want %q", field, got, exp)
		}
	}
	if v := PurchLineAnalyticSetUnknown(2, 5); v.Field != "lines[2].analytic_set_id" || v.Key != KeyPurchLineAnalyticSetUnknown ||
		v.Params["id"] != "5" {
		t.Errorf("violation = %+v", v)
	}
}
