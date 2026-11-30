package ledger

import (
	"fmt"
	"reflect"
	"testing"
)

// invAcc возвращает счет журнала с валютой.
func invAcc(id AccountID, cur CurrencyID) InventAccount {
	return InventAccount{AccountRef: AccountRef{ID: id}, Currency: Currency{ID: cur}}
}

// iline - строка журнала.
func iline(item ItemID, qty Quantity, amount Amount) InventLine {
	return InventLine{Item: LineItem{ID: item}, Qty: qty, Amount: amount}
}

// violationPairs возвращает пары "поле, ключ" нарушений.
func violationPairs(vs []Violation) [][2]string {
	var res [][2]string
	for _, v := range vs {
		res = append(res, [2]string{v.Field, v.Key})
	}
	return res
}

// pairJournal строит поступление (склад 3 со счетом stock в to_location, парный счет pair в from_account) или списание
// (склад в from_location, парный счет в to_account) в валюте cur с набором аналитик 7.
func pairJournal(op InventOperationID, cur CurrencyID, stock, pair InventAccount, amountSum Amount, lines ...InventLine) InventJournal {
	j := InventJournal{Operation: InventOperation{ID: op}, AnalyticSet: AnalyticSetRef{ID: 7}, Currency: Currency{ID: cur},
		AmountSum: amountSum, Lines: lines}
	loc := LocationRef{ID: 3, Code: "MAIN"}
	if op == InventWriteoffOperation {
		j.FromLocation, j.FromStock, j.ToAccount = loc, stock, pair
	} else {
		j.ToLocation, j.ToStock, j.FromAccount = loc, stock, pair
	}
	return j
}

// entryCodes возвращает проводки в виде "счет:сумма:кол-во:поле:строка".
func entryCodes(entries []InventEntry) []string {
	res := make([]string, len(entries))
	for i, e := range entries {
		res[i] = fmt.Sprintf("%d:%d:%d:%s:%d", e.AccountID, e.Amount, e.Qty, e.Field, e.Line)
	}
	return res
}

// Свойства типов операций: поля склада, парного счета и валюты, набор аналитик и подстановка парного счета.
func TestInventOperationTypes(t *testing.T) {
	for _, tc := range []struct {
		op                    InventOperationID
		stock, pair, currency string
		analyticSet           bool
	}{
		{InventIncomeOperation, "to_location_id", "from_account_id", "currency_id", true},
		{InventWriteoffOperation, "from_location_id", "to_account_id", "from_location_id", true},
		{InventTransferOperation, "from_location_id", "", "from_location_id", false},
		{InventCorrectionOperation, "from_location_id", "from_account_id", "from_location_id", true},
	} {
		op := tc.op
		if op.StockLocationField() != tc.stock || op.PairAccountField() != tc.pair || op.CurrencyField() != tc.currency ||
			op.HasAnalyticSet() != tc.analyticSet {
			t.Errorf("%s: fields %s %s %s, analytic set %v", op, op.StockLocationField(), op.PairAccountField(),
				op.CurrencyField(), op.HasAnalyticSet())
		}
	}
	if got := InventOperations(); !reflect.DeepEqual(got, []InventOperationID{"income", "transfer", "correction", "writeoff"}) {
		t.Errorf("operations = %v", got)
	}
	for op, want := range map[InventOperationID]InventSignMode{InventIncomeOperation: InventSignPositive,
		InventWriteoffOperation: InventSignNegative, InventTransferOperation: InventSignPositive,
		InventCorrectionOperation: InventSignSigned, "unknown": InventSignPositive} {
		if op.SignMode() != want {
			t.Errorf("%s: sign mode %s, want %s", op, op.SignMode(), want)
		}
	}
	in := InventInput{OperationID: InventWriteoffOperation, FromLocationID: 1, ToLocationID: 2, FromAccountID: 3, ToAccountID: 4}
	if in.StockLocationID() != 1 || in.PairAccountID() != 4 {
		t.Error("writeoff input accessors")
	}
	in.OperationID = InventIncomeOperation
	if in.StockLocationID() != 2 || in.PairAccountID() != 3 {
		t.Error("income input accessors")
	}
	in.OperationID = InventCorrectionOperation
	if in.StockLocationID() != 1 || in.PairAccountID() != 0 {
		t.Error("correction input accessors")
	}
}

// Неиспользуемые операцией поля, обязательные склады, количества и суммы при сохранении.
func TestInventInputViolations(t *testing.T) {
	for name, tc := range map[string]struct {
		in   InventInput
		want [][2]string
	}{
		"income ok": {InventInput{OperationID: InventIncomeOperation, ToLocationID: 1, FromAccountID: 2, CurrencyID: "USD"}, nil},
		"income unused": {InventInput{OperationID: InventIncomeOperation, FromLocationID: 1, ToAccountID: 2},
			[][2]string{{"to_location_id", KeyInventLocationRequired}, {"from_location_id", KeyInventFieldUnused},
				{"to_account_id", KeyInventFieldUnused}}},
		"writeoff ok": {InventInput{OperationID: InventWriteoffOperation, FromLocationID: 1, ToAccountID: 2}, nil},
		"writeoff unused": {InventInput{OperationID: InventWriteoffOperation, ToLocationID: 1, FromAccountID: 2},
			[][2]string{{"from_location_id", KeyInventLocationRequired}, {"to_location_id", KeyInventFieldUnused},
				{"from_account_id", KeyInventFieldUnused}}},
		"transfer ok": {InventInput{OperationID: InventTransferOperation, FromLocationID: 1, ToLocationID: 1}, nil},
		"transfer unused": {InventInput{OperationID: InventTransferOperation, AnalyticSetID: 1, FromAccountID: 2, ToAccountID: 3},
			[][2]string{{"from_location_id", KeyInventLocationRequired}, {"to_location_id", KeyInventLocationRequired},
				{"analytic_set_id", KeyInventFieldUnused}, {"from_account_id", KeyInventFieldUnused}, {"to_account_id", KeyInventFieldUnused}}},
		"amounts": {InventInput{OperationID: InventWriteoffOperation, FromLocationID: 1, AmountSum: -1,
			Lines: []InventLineInput{{ItemID: 1, Qty: 0, Amount: -5}, {ItemID: 1, Qty: 1}}},
			[][2]string{{"amount_sum", KeyInventAmountInvalid}, {"lines[0].qty", KeyInventQtyInvalid},
				{"lines[0].amount", KeyInventAmountInvalid}}},
		"date": {InventInput{OperationID: InventIncomeOperation, ToLocationID: 1, DateTime: 1},
			[][2]string{{"date_time", KeyInventDateInvalid}}},
	} {
		if tc.in.DateTime == 0 {
			tc.in.DateTime = 20260101000000
		}
		if got := violationPairs(InventInputViolations(tc.in)); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: violations = %v, want %v", name, got, tc.want)
		}
	}
}

// Вторая валюта журнала, валюта разноски и вычисляемые поля прочитанного журнала.
func TestInventSecondCurrency(t *testing.T) {
	usd, usd2, eur, rub := invAcc(1, "USD"), invAcc(2, "USD"), invAcc(3, "EUR"), invAcc(4, "RUB")
	for name, tc := range map[string]struct {
		j           InventJournal
		want, field string
	}{
		"income one currency":    {pairJournal(InventIncomeOperation, "USD", usd, usd2, 0), "", ""},
		"income pair in EUR":     {pairJournal(InventIncomeOperation, "USD", usd, eur, 0), "EUR", "from_account_id"},
		"income stock in EUR":    {pairJournal(InventIncomeOperation, "USD", eur, usd, 0), "EUR", "to_location_id"},
		"income both other":      {pairJournal(InventIncomeOperation, "USD", eur, InventAccount{}, 0), "EUR", "to_location_id"},
		"income three":           {pairJournal(InventIncomeOperation, "USD", eur, rub, 0), "EUR", "to_location_id"},
		"income journal in EUR":  {pairJournal(InventIncomeOperation, "EUR", usd, usd2, 0), "USD", "to_location_id"},
		"writeoff pair in EUR":   {pairJournal(InventWriteoffOperation, "USD", usd, eur, 0), "EUR", "to_account_id"},
		"writeoff same currency": {pairJournal(InventWriteoffOperation, "USD", usd, usd2, 0), "", ""},
		"transfer": {InventJournal{Operation: InventOperation{ID: InventTransferOperation}, Currency: Currency{ID: "USD"},
			FromStock: usd, ToStock: eur}, "EUR", "to_location_id"},
		"correction to only": {InventJournal{Operation: InventOperation{ID: InventCorrectionOperation}, Currency: Currency{ID: "USD"},
			FromStock: usd, ToAccount: eur}, "EUR", "to_account_id"},
	} {
		got, field := tc.j.SecondCurrency()
		if string(got.ID) != tc.want || field != tc.field {
			t.Errorf("%s: second = %q (%s), want %q (%s)", name, got.ID, field, tc.want, tc.field)
		}
	}
	// Валюта разноски: у списания - валюта склада (сохраненная могла устареть), у поступления - сохраненная.
	if got := pairJournal(InventWriteoffOperation, "RUB", usd, eur, 0).PostCurrency(); got.ID != "USD" {
		t.Errorf("writeoff post currency = %s", got.ID)
	}
	if got := pairJournal(InventIncomeOperation, "RUB", usd, eur, 0).PostCurrency(); got.ID != "RUB" {
		t.Errorf("income post currency = %s", got.ID)
	}
	if got := pairJournal(InventIncomeOperation, "", usd, eur, 0).PostCurrency(); got.ID != "USD" {
		t.Errorf("income without currency: post currency = %s", got.ID)
	}
	j := CompleteInventJournal(pairJournal(InventIncomeOperation, "USD", usd, eur, 90, iline(1, 1, 10), iline(2, 1, 20)))
	if j.LinesSum != 30 || j.AmountCurrency.ID != "EUR" || j.Lines[0].Account != usd || j.Lines[1].Account != usd {
		t.Errorf("completed journal = %+v", j)
	}
	if got, _ := InventAmountSum(pairJournal(InventIncomeOperation, "USD", usd, usd2, 0, iline(1, 1, 10)), 99); got != 10 {
		t.Errorf("amount_sum without second currency = %d", got)
	}
	if got, _ := InventAmountSum(pairJournal(InventIncomeOperation, "USD", usd, eur, 0, iline(1, 1, 10)), 99); got != 99 {
		t.Errorf("amount_sum with second currency = %d", got)
	}
}

// Разноска поступления и списания: нарушения и проводки.
func TestInventPairPost(t *testing.T) {
	usd, usd2, eur, rub := invAcc(1, "USD"), invAcc(2, "USD"), invAcc(3, "EUR"), invAcc(4, "RUB")
	trading := TradingAccounts{H: 91, X: 92}
	for name, tc := range map[string]struct {
		j       InventJournal
		vs      [][2]string
		entries []string
	}{
		"income one currency": {j: pairJournal(InventIncomeOperation, "USD", usd, usd2, 0, iline(5, 2, 100), iline(6, 3, 50)),
			entries: []string{"2:-100:0:from_account_id:0", "2:-50:0:from_account_id:1", "1:100:2:to_location_id:0",
				"1:50:3:to_location_id:1"}},
		// Поступление в валюте склада, парный счет в EUR: amount_sum - в EUR, торговые проводки.
		"income pair in EUR": {j: pairJournal(InventIncomeOperation, "USD", usd, eur, 120, iline(5, 2, 100), iline(6, 3, 50)),
			entries: []string{"3:-80:0:from_account_id:0", "3:-40:0:from_account_id:1", "1:100:2:to_location_id:0",
				"1:50:3:to_location_id:1", "92:120:0:from_account_id:-1", "91:-150:0:currency_id:-1"}},
		// Поступление в валюте парного счета, склад в EUR: строки получают доли amount_sum (остаток - наибольшей строке).
		"income stock in EUR": {j: pairJournal(InventIncomeOperation, "USD", eur, usd, 100, iline(5, 1, 50), iline(6, 1, 100), iline(7, 1, 50)),
			entries: []string{"1:-50:0:from_account_id:0", "1:-100:0:from_account_id:1", "1:-50:0:from_account_id:2",
				"3:25:1:to_location_id:0", "3:50:1:to_location_id:1", "3:25:1:to_location_id:2", "92:-100:0:to_location_id:-1",
				"91:200:0:currency_id:-1"}},
		"income allocation remainder": {j: pairJournal(InventIncomeOperation, "USD", eur, usd, 10, iline(5, 1, 1), iline(6, 1, 1), iline(7, 1, 1)),
			entries: []string{"1:-1:0:from_account_id:0", "1:-1:0:from_account_id:1", "1:-1:0:from_account_id:2",
				"3:4:1:to_location_id:0", "3:3:1:to_location_id:1", "3:3:1:to_location_id:2", "92:-10:0:to_location_id:-1",
				"91:3:0:currency_id:-1"}},
		// Журнал в RUB, склад и пара в USD: все проводки в USD (доли amount_sum), торговых нет.
		"income other journal currency": {j: pairJournal(InventIncomeOperation, "RUB", usd, usd2, 30, iline(5, 1, 1000), iline(6, 1, 2000)),
			entries: []string{"2:-10:0:from_account_id:0", "2:-20:0:from_account_id:1", "1:10:1:to_location_id:0",
				"1:20:1:to_location_id:1"}},
		"income three currencies": {j: pairJournal(InventIncomeOperation, "USD", eur, rub, 10, iline(5, 1, 1)),
			vs: [][2]string{{"from_account_id", KeyInventCurrenciesTooMany}}},
		"income amount_sum required": {j: pairJournal(InventIncomeOperation, "USD", usd, eur, 0, iline(5, 1, 1)),
			vs: [][2]string{{"amount_sum", KeyInventAmountSumRequired}}},
		"income same accounts": {j: pairJournal(InventIncomeOperation, "USD", usd, usd, 0, iline(5, 1, 1)),
			vs: [][2]string{{"from_account_id", KeyInventAccountsSame}}},
		"income empty": {j: pairJournal(InventIncomeOperation, "USD", InventAccount{}, InventAccount{}, 0),
			vs: [][2]string{{"lines", KeyInventLinesRequired}, {"to_location_id", KeyLocationAccountRequired},
				{"from_account_id", KeyInventPairAccountRequired}}},
		"income bad lines": {j: pairJournal(InventIncomeOperation, "USD", usd, usd2, 0, iline(5, 0, -1)),
			vs: [][2]string{{"lines[0].qty", KeyInventQtyInvalid}, {"lines[0].amount", KeyInventAmountInvalid}}},
		"writeoff one currency": {j: pairJournal(InventWriteoffOperation, "USD", usd, usd2, 0, iline(5, 2, 100), iline(6, 3, 0)),
			entries: []string{"2:100:0:to_account_id:0", "2:0:0:to_account_id:1", "1:-100:-2:from_location_id:0",
				"1:0:-3:from_location_id:1"}},
		// Списание на парный счет в EUR: дебет пары на amount_sum, торговые проводки.
		"writeoff pair in EUR": {j: pairJournal(InventWriteoffOperation, "USD", usd, eur, 80, iline(5, 2, 100)),
			entries: []string{"3:80:0:to_account_id:0", "1:-100:-2:from_location_id:0", "92:-80:0:to_account_id:-1",
				"91:100:0:from_location_id:-1"}},
		// Списание двух строк на пару в EUR: парные проводки - доли amount_sum, в сумме - amount_sum.
		"writeoff pair in EUR, per line": {j: pairJournal(InventWriteoffOperation, "USD", usd, eur, 80, iline(5, 2, 100),
			iline(6, 1, 0), iline(7, 1, 300)),
			entries: []string{"3:20:0:to_account_id:0", "3:0:0:to_account_id:1", "3:60:0:to_account_id:2",
				"1:-100:-2:from_location_id:0", "1:0:-1:from_location_id:1", "1:-300:-1:from_location_id:2",
				"92:-80:0:to_account_id:-1", "91:400:0:from_location_id:-1"}},
		// Сохраненная валюта списания устарела: разноска берет валюту склада.
		"writeoff stale currency": {j: pairJournal(InventWriteoffOperation, "RUB", usd, usd2, 0, iline(5, 1, 7)),
			entries: []string{"2:7:0:to_account_id:0", "1:-7:-1:from_location_id:0"}},
	} {
		p, vs := InventPostViolations(tc.j)
		if got := violationPairs(vs); !reflect.DeepEqual(got, tc.vs) {
			t.Errorf("%s: violations = %v, want %v", name, got, tc.vs)
			continue
		}
		if len(vs) > 0 {
			continue
		}
		entries := InventEntries(tc.j, p, trading)
		if got := entryCodes(entries); !reflect.DeepEqual(got, tc.entries) {
			t.Errorf("%s: entries = %v, want %v", name, got, tc.entries)
		}
		var sum Amount
		for _, e := range entries {
			sum += e.Amount
		}
		if p.Second == "" && sum != 0 {
			t.Errorf("%s: unbalanced entries %v", name, entryCodes(entries))
		}
		// Набор аналитик журнала - во всех проводках, в том числе в проводках строк и торговых.
		for _, e := range entries {
			if e.AnalyticSetID != 7 {
				t.Errorf("%s: entry without the journal analytic set: %+v", name, e)
			}
		}
		if n := len(tc.j.Lines); !entries[0].Pair || entries[n-1].Line != n-1 || !entries[n-1].Pair || entries[n].Pair ||
			entries[n].LocationID != 3 {
			t.Errorf("%s: entry details %+v / %+v", name, entries[0], entries[n])
		}
	}
	// Склад не выбран (у поступления его отсутствие ловит проверка при сохранении).
	j := pairJournal(InventIncomeOperation, "USD", usd, usd2, 0, iline(5, 1, 1))
	j.ToLocation = LocationRef{}
	if _, vs := InventPostViolations(j); !reflect.DeepEqual(violationPairs(vs), [][2]string{{"to_location_id", KeyInventLocationRequired}}) {
		t.Errorf("no location: %v", vs)
	}
}

// Поле журнала для нарушения проводки: строка, набор аналитик любой проводки, парный счет, склад, торговые проводки.
func TestInventFieldOf(t *testing.T) {
	usd, eur := invAcc(1, "USD"), invAcc(3, "EUR")
	j := pairJournal(InventIncomeOperation, "USD", usd, eur, 50, iline(5, 1, 10), iline(6, 1, 20))
	p, _ := InventPostViolations(j)
	// Парные проводки строк 0 и 1, проводки склада строк 0 и 1, торговые X и H.
	entries := InventEntries(j, p, TradingAccounts{H: 91, X: 92})
	for field, want := range map[string]string{
		"lines[0].analytic_set_id": "analytic_set_id",
		"lines[0].account_id":      "from_account_id",
		"lines[1].amount":          "from_account_id",
		"lines[2].item_id":         "lines[0].item_id",
		"lines[3].qty":             "lines[1].qty",
		"lines[3].amount":          "lines[1].amount",
		"lines[3].location_id":     "to_location_id",
		"lines[2].account_id":      "to_location_id",
		"lines[2].analytic_set_id": "analytic_set_id",
		"lines[4].account_id":      "from_account_id",
		"lines[5].amount":          "currency_id",
		"lines[5].analytic_set_id": "analytic_set_id",
		"lines[6].account_id":      "",
		"lines[x].account_id":      "",
		"date_time":                "",
	} {
		if got := InventFieldOf(Violation{Field: field}, entries); got != want {
			t.Errorf("%s: field = %q, want %q", field, got, want)
		}
	}
	if lines := InventBatchLines(entries); len(lines) != len(entries) || lines[2].ItemID != 5 {
		t.Errorf("batch lines = %+v", lines)
	}
}

// Тексты и параметры нарушений.
func TestInventViolationParams(t *testing.T) {
	v := InventCurrenciesTooMany("from_account_id", []CurrencyID{"USD", "EUR", "RUB"})
	if v.Params["currencies"] != "USD, EUR, RUB" || v.Key != KeyInventCurrenciesTooMany {
		t.Errorf("too many = %+v", v)
	}
	if v = InventCurrencyUnknown("XXX"); v.Field != "currency_id" || v.Params["id"] != "XXX" {
		t.Errorf("currency unknown = %+v", v)
	}
	if v = InventAccountsSame("to_account_id", 5); v.Field != "to_account_id" || v.Params["id"] != "5" {
		t.Errorf("accounts same = %+v", v)
	}
}

// Наборы аналитик строк журнала: у поступления, списания и корректировки нарушения набора проводок строки (по счету
// склада и парных) с собственным набором относятся к набору строки, остальных - к набору журнала; у перемещения
// аналитика строк - неиспользуемое поле, нарушения набора проводок - на склад проводки.
func TestInventLineAnalyticSets(t *testing.T) {
	usd, eur := invAcc(1, "USD"), invAcc(3, "EUR")
	own := iline(5, 1, 10)
	own.AnalyticSet = AnalyticSetRef{ID: 8}
	for _, op := range []InventOperationID{InventIncomeOperation, InventWriteoffOperation} {
		j := pairJournal(op, "USD", usd, eur, 50, own, iline(6, 1, 20))
		if got := InventLineAnalyticSets(j); !reflect.DeepEqual(got, []AnalyticSetID{8, 0}) {
			t.Errorf("%s: line sets = %v", op, got)
		}
		p, vs := InventPostViolations(j)
		if len(vs) != 0 {
			t.Fatalf("%s: violations %v", op, vs)
		}
		// Парные проводки строк 0 и 1, проводки склада строк 0 и 1, торговые.
		entries := InventEntries(j, p, TradingAccounts{H: 91, X: 92})
		for k, want := range []string{"lines[0].analytic_set_id", "analytic_set_id", "lines[0].analytic_set_id",
			"analytic_set_id", "analytic_set_id", "analytic_set_id"} {
			field := fmt.Sprintf("lines[%d].analytic_set_id", k)
			if got := InventFieldOf(Violation{Field: field}, entries); got != want {
				t.Errorf("%s: %s: field = %q, want %q", op, field, got, want)
			}
		}
	}
	cor := correctionJournal(usd, invAcc(2, "USD"), 0, own, iline(6, -1, -20))
	if got := InventLineAnalyticSets(cor); !reflect.DeepEqual(got, []AnalyticSetID{8, 0}) {
		t.Errorf("correction line sets = %v", got)
	}
	p, _ := InventPostViolations(cor)
	// Проводки склада строк 0 и 1, парные строк 0 и 1.
	entries := InventEntries(cor, p, TradingAccounts{})
	for k, want := range []string{"lines[0].analytic_set_id", "analytic_set_id", "lines[0].analytic_set_id", "analytic_set_id"} {
		field := fmt.Sprintf("lines[%d].analytic_set_id", k)
		if got := InventFieldOf(Violation{Field: field}, entries); got != want {
			t.Errorf("correction: %s: field = %q, want %q", field, got, want)
		}
	}
	tr := transferJournal(invAcc(1, "USD"), invAcc(2, "USD"), 0, own)
	if got := InventLineAnalyticSets(tr); got != nil {
		t.Errorf("transfer line sets = %v", got)
	}
	p, _ = InventPostViolations(tr)
	entries = InventEntries(tr, p, TradingAccounts{})
	for k, want := range []string{"from_location_id", "to_location_id"} {
		field := fmt.Sprintf("lines[%d].analytic_set_id", k)
		if got := InventFieldOf(Violation{Field: field}, entries); got != want {
			t.Errorf("transfer: %s: field = %q, want %q", field, got, want)
		}
	}
	line := []InventLineInput{{ItemID: 5, Qty: 1, Amount: 1, AnalyticSetID: 8}}
	in := InventInput{DateTime: 20260101000000, OperationID: InventTransferOperation, FromLocationID: 1, ToLocationID: 2, Lines: line}
	want := [][2]string{{"lines[0].analytic_set_id", KeyInventFieldUnused}}
	if got := violationPairs(InventInputViolations(in)); !reflect.DeepEqual(got, want) {
		t.Errorf("transfer: violations = %v, want %v", got, want)
	}
	for _, op := range []InventOperationID{InventIncomeOperation, InventWriteoffOperation, InventCorrectionOperation} {
		in := InventInput{DateTime: 20260101000000, OperationID: op, FromLocationID: 1, ToLocationID: 1, Lines: line}
		if op == InventIncomeOperation {
			in.FromLocationID = 0
		} else {
			in.ToLocationID = 0
		}
		if vs := InventInputViolations(in); len(vs) != 0 {
			t.Errorf("%s: violations = %v", op, vs)
		}
	}
	if v := InventLineAnalyticSetUnknown(1, 5); v.Field != "lines[1].analytic_set_id" || v.Key != KeyInventLineAnalyticSetUnknown {
		t.Errorf("violation = %+v", v)
	}
}

// tD и tD2 - значения второй аналитики (без проверки иерархии).
var (
	tD  = AnalyticValue{AnalyticValueRow: AnalyticValueRow{ID: 10, Analytic: 2, Lft: 1, Rgt: 2, FullCode: "D", Name: "d"}}
	tD2 = AnalyticValue{AnalyticValueRow: AnalyticValueRow{ID: 11, Analytic: 2, Lft: 3, Rgt: 4, FullCode: "D2", Name: "d2"}}
)

// docAccounts возвращает счета с наборами по умолчанию для DocAnalytics.
func docAccounts(sets map[AccountID]AnalyticSet) map[AccountID]DocAccount {
	res := map[AccountID]DocAccount{}
	for id, s := range sets {
		res[id] = DocAccount{AccountRef: AccountRef{ID: id, FullCode: fmt.Sprintf("A%d", id)}, Set: s}
	}
	return res
}

// entryValues возвращает значения итоговой аналитики каждой проводки.
func entryValues(sets [][]AnalyticPair) [][]AnalyticValueID {
	res := make([][]AnalyticValueID, len(sets))
	for i, s := range sets {
		res[i] = tValues(s)
	}
	return res
}

// Итоговая аналитика проводок журнала: основа - набор счета проводки (у торговых нет), поверх набор журнала, у
// проводок строки (склада и парных) затем набор строки; значение вне области счета с проверкой иерархии - нарушение на
// поле, откуда оно взято; у перемещения - только наборы счетов.
func TestInventEntryAnalytics(t *testing.T) {
	usd, eur := invAcc(1, "USD"), invAcc(3, "EUR")
	accounts := docAccounts(map[AccountID]AnalyticSet{1: tSet(tRoot), 3: tSet(tD)})
	j := pairJournal(InventIncomeOperation, "USD", usd, eur, 50, iline(5, 1, 10), iline(6, 1, 20))
	p, _ := InventPostViolations(j)
	// Парные проводки строк 0 и 1 (счет 3), проводки склада строк 0 и 1 (счет 1), торговые X и H.
	entries := InventEntries(j, p, TradingAccounts{H: 91, X: 92})
	if got := InventEntryAccounts(entries); !reflect.DeepEqual(got, []AccountID{3, 3, 1, 1}) {
		t.Errorf("entry accounts = %v", got)
	}
	for name, tc := range map[string]struct {
		header AnalyticSet
		lines  []AnalyticSet
		want   [][]AnalyticValueID
		vs     []string
	}{
		"account defaults": {lines: []AnalyticSet{{}, {}},
			want: [][]AnalyticValueID{{tD.ID}, {tD.ID}, {tRoot.ID}, {tRoot.ID}, nil, nil}},
		"line overrides": {lines: []AnalyticSet{tSet(tChild), {}},
			want: [][]AnalyticValueID{{tD.ID, tChild.ID}, {tD.ID}, {tChild.ID}, {tRoot.ID}, nil, nil}},
		"header and line": {header: tSet(tD2), lines: []AnalyticSet{tSet(tChild), {}},
			want: [][]AnalyticValueID{{tD2.ID, tChild.ID}, {tD2.ID}, {tChild.ID, tD2.ID}, {tRoot.ID, tD2.ID}, {tD2.ID}, {tD2.ID}}},
		// Значение журнала вне области счета склада - на поле журнала (строка 0 перекрывает его своим значением,
		// тоже вне области - на поле строки).
		"hierarchy": {header: tSet(tOther), lines: []AnalyticSet{tSet(tOther), {}},
			vs: []string{"lines[0].analytic_set_id " + KeyAccountAnalyticConflict, "analytic_set_id " + KeyAccountAnalyticConflict}},
	} {
		sets, vs := InventEntryAnalytics(j, entries, DocAnalytics{Header: tc.header, Lines: tc.lines, Accounts: accounts,
			CheckHierarchy: tCheck})
		if got := analyticFieldKeys(vs); !reflect.DeepEqual(got, tc.vs) {
			t.Errorf("%s: violations = %v, want %v", name, got, tc.vs)
		}
		if tc.want != nil && !reflect.DeepEqual(entryValues(sets), tc.want) {
			t.Errorf("%s: values = %v, want %v", name, entryValues(sets), tc.want)
		}
	}

	// Корректировка: набор строки - в проводке склада и в парной проводке строки.
	cor := correctionJournal(invAcc(4, "USD"), invAcc(2, "USD"), 0, iline(5, 1, 10), iline(6, -1, -20))
	p, _ = InventPostViolations(cor)
	// Проводки склада 9 строк 0 и 1, парные строк 0 (счет 4) и 1 (счет 2).
	entries = InventEntries(cor, p, TradingAccounts{})
	sets, vs := InventEntryAnalytics(cor, entries, DocAnalytics{Header: tSet(tD2), Lines: []AnalyticSet{tSet(tChild), {}},
		Accounts: docAccounts(map[AccountID]AnalyticSet{9: tSet(tRoot)}), CheckHierarchy: tCheck})
	if want := [][]AnalyticValueID{{tChild.ID, tD2.ID}, {tRoot.ID, tD2.ID}, {tD2.ID, tChild.ID}, {tD2.ID}}; len(vs) != 0 ||
		!reflect.DeepEqual(entryValues(sets), want) {
		t.Errorf("correction: values = %v, want %v (violations %v)", entryValues(sets), want, vs)
	}

	// Перемещение: наборы документа не участвуют, проводки получают наборы своих счетов.
	tr := transferJournal(invAcc(1, "USD"), invAcc(3, "USD"), 0, iline(5, 1, 10))
	p, _ = InventPostViolations(tr)
	entries = InventEntries(tr, p, TradingAccounts{})
	sets, vs = InventEntryAnalytics(tr, entries, DocAnalytics{Header: tSet(tOther), Lines: []AnalyticSet{tSet(tOther)},
		Accounts: accounts, CheckHierarchy: tCheck})
	if want := [][]AnalyticValueID{{tRoot.ID}, {tD.ID}}; len(vs) != 0 || !reflect.DeepEqual(entryValues(sets), want) {
		t.Errorf("transfer: values = %v, want %v (violations %v)", entryValues(sets), want, vs)
	}
}
