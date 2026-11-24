package ledger

import (
	"reflect"
	"testing"
)

// transferJournal строит перемещение: источник - место 3 и счет from, получатель - место 4 и счет to.
func transferJournal(from, to InventAccount, amountSum Amount, lines ...InventLine) InventJournal {
	return InventJournal{Operation: InventOperation{ID: InventTransferOperation}, FromLocation: LocationRef{ID: 3},
		ToLocation: LocationRef{ID: 4}, FromAccount: from, ToAccount: to, AmountSum: amountSum, Lines: lines}
}

func tline(item ItemID, qty Quantity, amount Amount) InventLine {
	return InventLine{Item: LineItem{ID: item}, Qty: qty, Amount: amount}
}

func violationPairs(vs []Violation) [][2]string {
	var res [][2]string
	for _, v := range vs {
		res = append(res, [2]string{v.Field, v.Key})
	}
	return res
}

// Свойства типа перемещения: порядок, знак, поля шапки.
func TestInventTransferOperation(t *testing.T) {
	op := InventTransferOperation
	if op != "transfer" || op.SignMode() != InventSignPositive || op.LedgerOperation() != InventTransfer || op.SortOrder() != 300 ||
		op.NameKey() != "invent_operation.transfer" || InventTransfer != "invent_transfer" || !InventTransfer.IsAuto() ||
		InventTransfer.NameKey() != "operation.invent_transfer" || op.HasCounterparty() ||
		!InventIncomeOperation.HasCounterparty() || !InventWriteoffOperation.HasCounterparty() {
		t.Errorf("transfer operation: %q %v", op, op.SignMode())
	}
	if op.PairAccountField() != "to_account_id" || op.OverrideAccountField() != "from_account_id" || op.UnusedLocationField() != "" ||
		op.StockLocationField() != "from_location_id" {
		t.Errorf("fields: %s %s %q %s", op.PairAccountField(), op.OverrideAccountField(), op.UnusedLocationField(), op.StockLocationField())
	}
	from, to := invAcc(1, "USD"), invAcc(2, "EUR")
	j := transferJournal(from, to, 0, tline(1, 1, 1))
	if j.PairAccount() != to || j.OverrideAccount() != from || j.StockLocation().ID != 3 ||
		j.EffectiveLines()[0].Account != from {
		t.Errorf("journal accessors: pair %v, override %v, effective %v", j.PairAccount(), j.OverrideAccount(), j.EffectiveLines())
	}
	in := InventInput{OperationID: op, FromAccountID: 1, ToAccountID: 2, FromLocationID: 3, ToLocationID: 4}
	if in.PairAccountID() != 2 || in.OverrideAccountID() != 1 || in.StockLocationID() != 3 || in.unusedLocationID() != 0 {
		t.Error("input accessors")
	}
}

// Проверка значений перемещения при сохранении без БД.
func TestInventTransferInputViolations(t *testing.T) {
	full := InventInput{DateTime: 20260101000000, OperationID: InventTransferOperation, FromLocationID: 1, ToLocationID: 2,
		FromAccountID: 3, ToAccountID: 4, Lines: []InventLineInput{{ItemID: 1, Qty: 1, Amount: 0}}}
	for name, tc := range map[string]struct {
		mod  func(in *InventInput)
		want [][2]string
	}{
		"ok":            {func(in *InventInput) {}, nil},
		"same pairs":    {func(in *InventInput) { in.ToLocationID, in.ToAccountID = in.FromLocationID, in.FromAccountID }, nil},
		"line account":  {func(in *InventInput) { in.Lines[0].AccountID = 9 }, nil},
		"from location": {func(in *InventInput) { in.FromLocationID = 0 }, [][2]string{{"from_location_id", KeyInventLocationRequired}}},
		"to location":   {func(in *InventInput) { in.ToLocationID = 0 }, [][2]string{{"to_location_id", KeyInventLocationRequired}}},
		"from account":  {func(in *InventInput) { in.FromAccountID = 0 }, [][2]string{{"from_account_id", KeyInventPairAccountRequired}}},
		"to account":    {func(in *InventInput) { in.ToAccountID = 0 }, [][2]string{{"to_account_id", KeyInventPairAccountRequired}}},
		"counterparty":  {func(in *InventInput) { in.CounterpartyID = 5 }, [][2]string{{"counterparty_id", KeyInventFieldUnused}}},
		"zero qty":      {func(in *InventInput) { in.Lines[0].Qty = 0 }, [][2]string{{"lines[0].qty", KeyInventQtyInvalid}}},
		"negative qty":  {func(in *InventInput) { in.Lines[0].Qty = -1 }, [][2]string{{"lines[0].qty", KeyInventQtyInvalid}}},
		"negative sum":  {func(in *InventInput) { in.Lines[0].Amount = -1 }, [][2]string{{"lines[0].amount", KeyInventAmountInvalid}}},
		"negative head": {func(in *InventInput) { in.AmountSum = -1 }, [][2]string{{"amount_sum", KeyInventAmountInvalid}}},
	} {
		in := full
		in.Lines = append([]InventLineInput(nil), full.Lines...)
		tc.mod(&in)
		if got := violationPairs(InventInputViolations(in)); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: violations = %v, want %v", name, got, tc.want)
		}
	}
}

// Правило суммы получателя при разных валютах.
func TestInventTransferAmountSumViolations(t *testing.T) {
	usd, eur := invAcc(1, "USD"), invAcc(2, "EUR")
	for name, tc := range map[string]struct {
		from, to      InventAccount
		linesSum, sum Amount
		want          bool
	}{
		"same currency":       {usd, invAcc(3, "USD"), 100, 0, false},
		"different, no sum":   {usd, eur, 100, 0, true},
		"different, sum":      {usd, eur, 100, 90, false},
		"different, zero all": {usd, eur, 0, 0, false},
		"different, zero src": {usd, eur, 0, 50, false},
		"no source":           {InventAccount{}, eur, 100, 0, false},
		"no destination":      {usd, InventAccount{}, 100, 0, false},
	} {
		vs := InventTransferAmountSumViolations(tc.from, tc.to, tc.linesSum, tc.sum)
		if (len(vs) == 1 && vs[0].Key == KeyInventAmountSumRequired && vs[0].Field == "amount_sum") != tc.want || len(vs) > 1 {
			t.Errorf("%s: violations = %v", name, violationPairs(vs))
		}
	}
}

// Правила разноски перемещения: полнота шапки, строки, валюты, план проводок.
func TestInventTransferPostViolations(t *testing.T) {
	usd, usd2, eur := invAcc(1, "USD"), invAcc(2, "USD"), invAcc(3, "EUR")
	ok := tline(8, 2, 100)
	for name, tc := range map[string]struct {
		j        InventJournal
		want     [][2]string
		wantPlan InventPostPlan
	}{
		"same currency": {transferJournal(usd, usd2, 999, ok, tline(9, 1, 0)), nil,
			InventPostPlan{SameCurrency: true, PairCurrency: "USD", LinesCurrency: "USD", LinesSum: 100, AmountSum: 100,
				PairField: "to_account_id", LinesField: "from_account_id"}},
		"same account": {transferJournal(usd, usd, 0, ok), nil,
			InventPostPlan{SameCurrency: true, PairCurrency: "USD", LinesCurrency: "USD", LinesSum: 100, AmountSum: 100,
				PairField: "to_account_id", LinesField: "from_account_id"}},
		"different currencies": {transferJournal(usd, eur, 90, ok), nil,
			InventPostPlan{PairCurrency: "EUR", LinesCurrency: "USD", LinesSum: 100, AmountSum: 90,
				PairField: "to_account_id", LinesField: "from_account_id"}},
		"different, no amount_sum": {transferJournal(usd, eur, 0, ok), [][2]string{{"amount_sum", KeyInventAmountSumRequired}},
			InventPostPlan{PairCurrency: "EUR", LinesCurrency: "USD", LinesSum: 100, PairField: "to_account_id", LinesField: "from_account_id"}},
		"different, zero amounts": {transferJournal(usd, eur, 0, tline(8, 2, 0)), nil,
			InventPostPlan{PairCurrency: "EUR", LinesCurrency: "USD", PairField: "to_account_id", LinesField: "from_account_id"}},
		"no lines": {transferJournal(usd, usd2, 0), [][2]string{{"lines", KeyInventLinesRequired}},
			InventPostPlan{SameCurrency: true, PairCurrency: "USD", LinesCurrency: "USD", PairField: "to_account_id", LinesField: "from_account_id"}},
		"bad line": {transferJournal(usd, usd2, 0, tline(8, 0, -1)), [][2]string{{"lines[0].qty", KeyInventQtyInvalid},
			{"lines[0].amount", KeyInventAmountInvalid}},
			InventPostPlan{SameCurrency: true, PairCurrency: "USD", LinesCurrency: "USD", PairField: "to_account_id", LinesField: "from_account_id"}},
	} {
		plan, vs := InventPostViolations(tc.j)
		if got := violationPairs(vs); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: violations = %v, want %v", name, got, tc.want)
		}
		if plan != tc.wantPlan {
			t.Errorf("%s: plan = %+v, want %+v", name, plan, tc.wantPlan)
		}
	}
	// Неполная шапка.
	j := transferJournal(InventAccount{}, InventAccount{}, 0, ok)
	j.FromLocation, j.ToLocation = LocationRef{}, LocationRef{}
	_, vs := InventPostViolations(j)
	if got := violationPairs(vs); !reflect.DeepEqual(got, [][2]string{{"from_location_id", KeyInventLocationRequired},
		{"to_location_id", KeyInventLocationRequired}, {"from_account_id", KeyInventPairAccountRequired},
		{"to_account_id", KeyInventPairAccountRequired}}) {
		t.Errorf("incomplete header: %v", got)
	}
}

// Проводки перемещения: кредит источника и дебет получателя по строкам, торговые проводки при разных валютах;
// проводки балансируются в каждой валюте.
func TestInventTransferLines(t *testing.T) {
	usd, usd2, eur := invAcc(1, "USD"), invAcc(2, "USD"), invAcc(3, "EUR")
	lines := []InventLine{tline(8, 2, 600), tline(9, 1, 301)}
	same := transferJournal(usd, usd2, 0, lines...)
	plan, vs := InventPostViolations(same)
	if len(vs) > 0 {
		t.Fatal(vs)
	}
	if got := InventLines(same, plan, 0, 0); !reflect.DeepEqual(got, []BatchLineInput{
		{AccountID: 1, Amount: -600, ItemID: 8, LocationID: 3, Qty: -2},
		{AccountID: 1, Amount: -301, ItemID: 9, LocationID: 3, Qty: -1},
		{AccountID: 2, Amount: 600, ItemID: 8, LocationID: 4, Qty: 2},
		{AccountID: 2, Amount: 301, ItemID: 9, LocationID: 4, Qty: 1}}) {
		t.Errorf("same currency lines = %+v", got)
	}
	diff := transferJournal(usd, eur, 1000, lines...)
	plan, vs = InventPostViolations(diff)
	if len(vs) > 0 {
		t.Fatal(vs)
	}
	got := InventLines(diff, plan, 30, 20) // 30 - торговый счет EUR (получатель), 20 - USD (источник)
	want := []BatchLineInput{
		{AccountID: 1, Amount: -600, ItemID: 8, LocationID: 3, Qty: -2},
		{AccountID: 1, Amount: -301, ItemID: 9, LocationID: 3, Qty: -1},
		{AccountID: 3, Amount: 665, ItemID: 8, LocationID: 4, Qty: 2},
		{AccountID: 3, Amount: 335, ItemID: 9, LocationID: 4, Qty: 1},
		{AccountID: 20, Amount: 901},
		{AccountID: 30, Amount: -1000}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("two currencies lines = %+v", got)
	}
	var usdSum, eurSum Amount
	for i, l := range got {
		if i == 2 || i == 3 || i == 5 {
			eurSum += l.Amount
		} else {
			usdSum += l.Amount
		}
	}
	if usdSum != 0 || eurSum != 0 {
		t.Errorf("unbalanced: USD %d, EUR %d", usdSum, eurSum)
	}
}

// Поле журнала для нарушений проводок перемещения (n = 2 строки: 0-1 источник, 2-3 получатель, 4-5 торговые).
func TestInventTransferFieldOf(t *testing.T) {
	j := transferJournal(invAcc(1, "USD"), invAcc(2, "EUR"), 1, tline(1, 1, 1), tline(2, 1, 1))
	for field, want := range map[string]string{
		"lines[0].account_id":  "from_account_id",
		"lines[1].location_id": "from_location_id",
		"lines[1].item_id":     "lines[1].item_id",
		"lines[0].qty":         "lines[0].qty",
		"lines[2].account_id":  "to_account_id",
		"lines[3].location_id": "to_location_id",
		"lines[3].item_id":     "lines[1].item_id",
		"lines[2].qty":         "lines[0].qty",
		"lines[4].account_id":  "from_account_id",
		"lines[5].account_id":  "to_account_id",
		"lines[6].account_id":  "",
		"lines":                "",
	} {
		if got := InventFieldOf(Violation{Field: field}, j); got != want {
			t.Errorf("%s: field = %q, want %q", field, got, want)
		}
	}
	if got := InventFieldOf(Violation{Field: "lines[0].account_id"}, transferJournal(InventAccount{}, InventAccount{}, 0)); got != "" {
		t.Errorf("journal without lines: field = %q", got)
	}
}

// Распределение суммы получателя: пропорция, остаток последней строке, нулевые суммы.
func TestInventTransferDestAmounts(t *testing.T) {
	line := func(a Amount) InventLine { return InventLine{Amount: a} }
	for name, tc := range map[string]struct {
		lines    []InventLine
		src, dst Amount
		want     []Amount
	}{
		"same sums":       {[]InventLine{line(600), line(250)}, 850, 850, []Amount{600, 250}},
		"remainder":       {[]InventLine{line(1), line(1), line(1)}, 3, 10, []Amount{3, 3, 4}},
		"proportional":    {[]InventLine{line(600), line(301)}, 901, 1000, []Amount{665, 335}},
		"zero in middle":  {[]InventLine{line(100), line(0), line(100)}, 200, 7, []Amount{3, 0, 4}},
		"zero source sum": {[]InventLine{line(0), line(0)}, 0, 50, []Amount{0, 50}},
		"all zero":        {[]InventLine{line(0), line(0)}, 0, 0, []Amount{0, 0}},
		"one line":        {[]InventLine{line(77)}, 77, 5, []Amount{5}},
		"no overflow":     {[]InventLine{line(1 << 62), line(1 << 62)}, 1<<63 - 1, 1 << 62, []Amount{1 << 61, 1<<62 - 1<<61}},
		"no lines":        {nil, 0, 5, []Amount{}},
	} {
		got := InventTransferDestAmounts(tc.lines, tc.src, tc.dst)
		var sum Amount
		for _, a := range got {
			sum += a
		}
		if !reflect.DeepEqual(got, tc.want) || (len(tc.lines) > 0 && sum != tc.dst) {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}
