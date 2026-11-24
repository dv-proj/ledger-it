package ledger

import (
	"reflect"
	"testing"
)

// correctionJournal строит корректировку: склад 3, парный счет излишков from и недостач to, контрагент 7.
func correctionJournal(from, to InventAccount, amountSum Amount, lines ...InventLine) InventJournal {
	return InventJournal{Operation: InventOperation{ID: InventCorrectionOperation}, FromLocation: LocationRef{ID: 3},
		FromAccount: from, ToAccount: to, AmountSum: amountSum, Counterparty: CounterpartyRef{ID: 7}, Lines: lines}
}

// cline - строка корректировки со своим счетом.
func cline(item ItemID, qty Quantity, amount Amount, acc InventAccount) InventLine {
	return InventLine{Item: LineItem{ID: item}, Qty: qty, Amount: amount, Account: acc}
}

// Свойства типа корректировки: порядок, знак, поля шапки.
func TestInventCorrectionOperation(t *testing.T) {
	op := InventCorrectionOperation
	if op != "correction" || op.SignMode() != InventSignSigned || op.LedgerOperation() != InventCorrection || op.SortOrder() != 400 ||
		op.NameKey() != "invent_operation.correction" || InventCorrection != "invent_correction" || !InventCorrection.IsAuto() ||
		InventCorrection.NameKey() != "operation.invent_correction" || !op.HasCounterparty() || op.HasPairDefault() ||
		!op.IsCorrection() || InventIncomeOperation.IsCorrection() {
		t.Errorf("correction operation: %q %v", op, op.SignMode())
	}
	if op.StockLocationField() != "from_location_id" || op.UnusedLocationField() != "" {
		t.Errorf("fields: %s %q", op.StockLocationField(), op.UnusedLocationField())
	}
	from, to := invAcc(1, "USD"), invAcc(2, "USD")
	j := correctionJournal(from, to, 0, cline(1, 1, 1, invAcc(5, "USD")))
	if j.PairAccount() != from || j.OverrideAccount().ID != 0 || j.StockLocation().ID != 3 ||
		j.EffectiveLines()[0].Account.ID != 5 {
		t.Errorf("journal accessors: pair %v, override %v, effective %v", j.PairAccount(), j.OverrideAccount(), j.EffectiveLines())
	}
	if j = correctionJournal(InventAccount{}, to, 0); j.PairAccount() != to {
		t.Errorf("pair without surplus account = %v", j.PairAccount())
	}
	in := InventInput{OperationID: op, FromAccountID: 1, ToAccountID: 2, FromLocationID: 3}
	if in.OverrideAccountID() != 0 || in.StockLocationID() != 3 || in.unusedLocationID() != 0 {
		t.Error("input accessors")
	}
	// Порядок типов и операций ГК: корректировка между перемещением и списанием.
	if got := InventOperations(); !reflect.DeepEqual(got, []InventOperationID{"income", "transfer", "correction", "writeoff"}) {
		t.Errorf("operations = %v", got)
	}
}

// Проверка значений корректировки при сохранении без БД: склад, знаки, нули.
func TestInventCorrectionInputViolations(t *testing.T) {
	full := InventInput{DateTime: 20260101000000, OperationID: InventCorrectionOperation, FromLocationID: 1,
		Lines: []InventLineInput{{ItemID: 1, Qty: 1, Amount: 10}}}
	for name, tc := range map[string]struct {
		mod  func(in *InventInput)
		want [][2]string
	}{
		"ok":                  {func(in *InventInput) {}, nil},
		"same second":         {func(in *InventInput) { in.ToLocationID = in.FromLocationID }, nil},
		"counterparty":        {func(in *InventInput) { in.CounterpartyID = 5 }, nil},
		"shortage":            {func(in *InventInput) { in.Lines[0].Qty, in.Lines[0].Amount = -2, -5 }, nil},
		"qty only":            {func(in *InventInput) { in.Lines[0].Amount = 0 }, nil},
		"amount only":         {func(in *InventInput) { in.Lines[0].Qty = 0 }, nil},
		"both zero":           {func(in *InventInput) { in.Lines[0].Qty, in.Lines[0].Amount = 0, 0 }, nil},
		"negative amount_sum": {func(in *InventInput) { in.AmountSum = -100 }, nil},
		"no location":         {func(in *InventInput) { in.FromLocationID = 0 }, [][2]string{{"from_location_id", KeyInventLocationRequired}}},
		"other second":        {func(in *InventInput) { in.ToLocationID = 9 }, [][2]string{{"to_location_id", KeyInventLocationMismatch}}},
		"second only": {func(in *InventInput) { in.FromLocationID, in.ToLocationID = 0, 9 },
			[][2]string{{"from_location_id", KeyInventLocationRequired}, {"to_location_id", KeyInventLocationMismatch}}},
		"qty up amount down": {func(in *InventInput) { in.Lines[0].Amount = -1 }, [][2]string{{"lines[0].amount", KeyInventLineSignMismatch}}},
		"qty down amount up": {func(in *InventInput) { in.Lines[0].Qty = -1 }, [][2]string{{"lines[0].amount", KeyInventLineSignMismatch}}},
	} {
		in := full
		in.Lines = append([]InventLineInput(nil), full.Lines...)
		tc.mod(&in)
		if got := violationPairs(InventInputViolations(in)); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: violations = %v, want %v", name, got, tc.want)
		}
	}
}

// Парные счета корректировки: заданные оба - в одной валюте, по нарушению на каждое поле.
func TestInventCorrectionAccountViolations(t *testing.T) {
	usd, eur := invAcc(1, "USD"), invAcc(2, "EUR")
	if vs := InventCorrectionAccountViolations(usd, invAcc(3, "USD")); len(vs) != 0 {
		t.Errorf("same currency: %v", vs)
	}
	for _, accs := range [][2]InventAccount{{usd, InventAccount{}}, {InventAccount{}, eur}, {InventAccount{}, InventAccount{}}} {
		if vs := InventCorrectionAccountViolations(accs[0], accs[1]); len(vs) != 0 {
			t.Errorf("one account unset: %v", vs)
		}
	}
	vs := InventCorrectionAccountViolations(usd, eur)
	if got := violationPairs(vs); !reflect.DeepEqual(got, [][2]string{{"from_account_id", KeyInventPairCurrencyMismatch},
		{"to_account_id", KeyInventPairCurrencyMismatch}}) || vs[0].Params["currencies"] != "EUR, USD" {
		t.Errorf("different currencies: %+v", vs)
	}
}

// Распределение amount_sum между парными проводками: сумма излишков - floor, остаток - у недостач, нетто равно
// amount_sum точно.
func TestInventCorrectionPairSums(t *testing.T) {
	for name, tc := range map[string]struct {
		amountSum, surplus, shortage Amount
		wantS, wantH                 Amount
		ok                           bool
	}{
		"surplus only":       {500, 200, 0, 500, 0, true},
		"shortage only":      {-500, 0, 200, 0, 500, true},
		"both, net surplus":  {900, 700, 400, 2100, 1200, true}, // курс 3: net = 300
		"both, net shortage": {-900, 400, 700, 1200, 2100, true},
		"floor":              {100, 5, 2, 166, 66, true}, // 100*5/3 = 166.67 -> 166, остаток 66
		"qty-only direction": {-200, 0, 100, 0, 200, true},
		"zero net":           {0, 100, 100, 0, 0, false},
		"sign mismatch":      {-1, 100, 0, 0, 0, false},
		"zero amount":        {0, 100, 0, 0, 0, false},
		"overflow":           {1 << 62, 1 << 62, 1<<62 - 1, 0, 0, false},
	} {
		s, h, ok := InventCorrectionPairSums(tc.amountSum, tc.surplus, tc.shortage)
		if ok != tc.ok || s != tc.wantS || h != tc.wantH || (ok && s-h != tc.amountSum) {
			t.Errorf("%s: got %d/%d ok=%v, want %d/%d ok=%v", name, s, h, ok, tc.wantS, tc.wantH, tc.ok)
		}
	}
}

// Правила разноски корректировки: направления, парные счета, строки, валюты, план проводок.
func TestInventCorrectionPostViolations(t *testing.T) {
	usd, usd2, eur := invAcc(1, "USD"), invAcc(2, "USD"), invAcc(3, "EUR")
	stock, stockEUR, other := invAcc(10, "USD"), invAcc(11, "EUR"), invAcc(12, "GBP")
	empty := InventAccount{}
	for name, tc := range map[string]struct {
		j        InventJournal
		want     [][2]string
		wantPlan InventPostPlan
	}{
		"surplus only": {correctionJournal(usd, empty, 999, cline(8, 2, 100, stock)), nil,
			InventPostPlan{SameCurrency: true, PairCurrency: "USD", LinesCurrency: "USD", LinesSum: 100, AmountSum: 100,
				PairField: "from_account_id", LinesField: "lines", HasSurplus: true, PairSurplus: 100}},
		"shortage only": {correctionJournal(empty, usd2, 0, cline(8, -2, -70, stock)), nil,
			InventPostPlan{SameCurrency: true, PairCurrency: "USD", LinesCurrency: "USD", LinesSum: -70, AmountSum: -70,
				PairField: "to_account_id", LinesField: "lines", HasShortage: true, PairShortage: 70}},
		"both": {correctionJournal(usd, usd2, 0, cline(8, 2, 100, stock), cline(9, -1, -30, stock)), nil,
			InventPostPlan{SameCurrency: true, PairCurrency: "USD", LinesCurrency: "USD", LinesSum: 70, AmountSum: 70,
				PairField: "from_account_id", LinesField: "lines", HasSurplus: true, HasShortage: true, PairSurplus: 100, PairShortage: 30}},
		"qty only and amount only": {correctionJournal(usd, usd2, 0, cline(8, 5, 0, stock), cline(9, 0, -30, stock)), nil,
			InventPostPlan{SameCurrency: true, PairCurrency: "USD", LinesCurrency: "USD", LinesSum: -30, AmountSum: -30,
				PairField: "from_account_id", LinesField: "lines", HasSurplus: true, HasShortage: true, PairShortage: 30}},
		"zero line ignored": {correctionJournal(usd, empty, 0, cline(8, 2, 100, stock), cline(9, 0, 0, empty)), nil,
			InventPostPlan{SameCurrency: true, PairCurrency: "USD", LinesCurrency: "USD", LinesSum: 100, AmountSum: 100,
				PairField: "from_account_id", LinesField: "lines", HasSurplus: true, PairSurplus: 100}},
		"different currencies": {correctionJournal(eur, empty, 90, cline(8, 2, 100, stock)), nil,
			InventPostPlan{PairCurrency: "EUR", LinesCurrency: "USD", LinesSum: 100, AmountSum: 90,
				PairField: "from_account_id", LinesField: "lines", HasSurplus: true, PairSurplus: 90}},
		"different, shortage net": {correctionJournal(eur, eur, -90, cline(8, 2, 40, stock), cline(9, -1, -100, stock)), nil,
			InventPostPlan{PairCurrency: "EUR", LinesCurrency: "USD", LinesSum: -60, AmountSum: -90, PairField: "from_account_id",
				LinesField: "lines", HasSurplus: true, HasShortage: true, PairSurplus: 60, PairShortage: 150}},
		"different, no amount_sum": {correctionJournal(eur, empty, 0, cline(8, 2, 100, stock)), [][2]string{{"amount_sum", KeyInventAmountSumRequired}},
			InventPostPlan{PairCurrency: "EUR", LinesCurrency: "USD", LinesSum: 100, PairField: "from_account_id", LinesField: "lines",
				HasSurplus: true}},
		"different, wrong sign": {correctionJournal(eur, empty, -5, cline(8, 2, 100, stock)), [][2]string{{"amount_sum", KeyInventAmountSumSign}},
			InventPostPlan{PairCurrency: "EUR", LinesCurrency: "USD", LinesSum: 100, AmountSum: -5, PairField: "from_account_id",
				LinesField: "lines", HasSurplus: true}},
		"different, zero net": {correctionJournal(eur, eur, 0, cline(8, 2, 100, stock), cline(9, -1, -100, stock)),
			[][2]string{{"lines", KeyBatchRateSign}},
			InventPostPlan{PairCurrency: "EUR", LinesCurrency: "USD", PairField: "from_account_id", LinesField: "lines",
				HasSurplus: true, HasShortage: true}},
		"different, all zero amounts": {correctionJournal(eur, empty, 0, cline(8, 3, 0, stock)), nil,
			InventPostPlan{PairCurrency: "EUR", LinesCurrency: "USD", PairField: "from_account_id", LinesField: "lines", HasSurplus: true}},
		"different, all zero, amount_sum": {correctionJournal(eur, empty, 5, cline(8, 3, 0, stock)),
			[][2]string{{"amount_sum", KeyInventAmountSumSign}},
			InventPostPlan{PairCurrency: "EUR", LinesCurrency: "USD", AmountSum: 5, PairField: "from_account_id", LinesField: "lines",
				HasSurplus: true}},
		"no lines": {correctionJournal(usd, usd2, 0), [][2]string{{"lines", KeyInventLinesRequired}},
			InventPostPlan{PairCurrency: "USD", PairField: "from_account_id", LinesField: "lines"}},
		"only zero lines": {correctionJournal(usd, usd2, 0, cline(8, 0, 0, stock)), [][2]string{{"lines", KeyInventLinesRequired}},
			InventPostPlan{PairCurrency: "USD", PairField: "from_account_id", LinesField: "lines"}},
		"surplus account required": {correctionJournal(empty, usd2, 0, cline(8, 2, 100, stock)),
			[][2]string{{"from_account_id", KeyInventPairAccountRequired}},
			InventPostPlan{PairCurrency: "USD", LinesSum: 100, PairField: "to_account_id", LinesField: "lines", HasSurplus: true}},
		"shortage account required": {correctionJournal(usd, empty, 0, cline(8, 2, 100, stock), cline(9, -1, -10, stock)),
			[][2]string{{"to_account_id", KeyInventPairAccountRequired}},
			InventPostPlan{PairCurrency: "USD", LinesSum: 90, PairField: "from_account_id", LinesField: "lines", HasSurplus: true,
				HasShortage: true}},
		"pair currency mismatch": {correctionJournal(usd, eur, 0, cline(8, 2, 100, stock)),
			[][2]string{{"from_account_id", KeyInventPairCurrencyMismatch}, {"to_account_id", KeyInventPairCurrencyMismatch}},
			InventPostPlan{PairCurrency: "USD", LinesSum: 100, PairField: "from_account_id", LinesField: "lines", HasSurplus: true}},
		"line account required": {correctionJournal(usd, empty, 0, cline(8, 2, 100, empty)),
			[][2]string{{"lines[0].account_id", KeyInventLineAccountRequired}},
			InventPostPlan{PairCurrency: "USD", LinesSum: 100, PairField: "from_account_id", LinesField: "lines", HasSurplus: true}},
		"opposite signs": {correctionJournal(usd, usd2, 0, cline(8, 2, -100, stock)),
			[][2]string{{"lines[0].amount", KeyInventLineSignMismatch}},
			InventPostPlan{PairCurrency: "USD", LinesCurrency: "", PairField: "from_account_id", LinesField: "lines",
				HasSurplus: true, HasShortage: true}},
		"mixed line currencies": {correctionJournal(usd, empty, 0, cline(8, 2, 100, stock), cline(9, 1, 5, stockEUR), cline(7, 1, 1, other)),
			[][2]string{{"lines", KeyInventLinesCurrencyMixed}},
			InventPostPlan{PairCurrency: "USD", LinesSum: 106, AmountSum: 0, PairField: "from_account_id", LinesField: "lines",
				HasSurplus: true}},
		"pair equals line account": {correctionJournal(usd, usd2, 0, cline(8, 2, 100, usd), cline(9, -1, -5, usd2)),
			[][2]string{{"lines[0].account_id", KeyInventAccountsSame}, {"lines[1].account_id", KeyInventAccountsSame}},
			InventPostPlan{SameCurrency: true, PairCurrency: "USD", LinesCurrency: "USD", LinesSum: 95, AmountSum: 95,
				PairField: "from_account_id", LinesField: "lines", HasSurplus: true, HasShortage: true, PairSurplus: 100, PairShortage: 5}},
	} {
		plan, vs := InventPostViolations(tc.j)
		if got := violationPairs(vs); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: violations = %v, want %v", name, got, tc.want)
		}
		if plan != tc.wantPlan {
			t.Errorf("%s: plan = %+v, want %+v", name, plan, tc.wantPlan)
		}
	}
	// Неполная шапка: нет склада, второй склад не равен первому.
	j := correctionJournal(usd, usd2, 0, cline(8, 2, 100, stock))
	j.FromLocation, j.ToLocation = LocationRef{}, LocationRef{ID: 4}
	if _, vs := InventPostViolations(j); !reflect.DeepEqual(violationPairs(vs), [][2]string{{"from_location_id", KeyInventLocationRequired},
		{"to_location_id", KeyInventLocationMismatch}}) {
		t.Errorf("incomplete header: %v", violationPairs(vs))
	}
}

// Проводки корректировки: строки со знаком, парные проводки по направлениям с контрагентом, торговые проводки при
// разных валютах; проводки балансируются в каждой валюте, а нетто парных проводок равно amount_sum.
func TestInventCorrectionLines(t *testing.T) {
	usd, usd2, eur := invAcc(1, "USD"), invAcc(2, "USD"), invAcc(3, "EUR")
	stock := invAcc(10, "USD")
	lines := []InventLine{cline(8, 2, 100, stock), cline(9, 0, 0, stock), cline(5, -1, -30, stock), cline(6, 4, 0, stock)}
	same := correctionJournal(usd, usd2, 0, lines...)
	plan, vs := InventPostViolations(same)
	if len(vs) > 0 {
		t.Fatal(vs)
	}
	want := []BatchLineInput{
		{AccountID: 10, Amount: 100, ItemID: 8, LocationID: 3, Qty: 2},
		{AccountID: 10, Amount: -30, ItemID: 5, LocationID: 3, Qty: -1},
		{AccountID: 10, Amount: 0, ItemID: 6, LocationID: 3, Qty: 4},
		{AccountID: 1, Amount: -100, CounterpartyID: 7},
		{AccountID: 2, Amount: 30, CounterpartyID: 7}}
	if got := InventLines(same, plan, 0, 0); !reflect.DeepEqual(got, want) {
		t.Errorf("same currency lines = %+v", got)
	}
	// Разные валюты: излишки 140 и недостачи 40 USD, нетто +100 USD = 90 EUR.
	diff := correctionJournal(eur, eur, 90, cline(8, 2, 140, stock), cline(9, -1, -40, stock))
	plan, vs = InventPostViolations(diff)
	if len(vs) > 0 {
		t.Fatal(vs)
	}
	if plan.PairSurplus != 126 || plan.PairShortage != 36 || plan.PairSurplus-plan.PairShortage != 90 {
		t.Errorf("pair sums = %d / %d", plan.PairSurplus, plan.PairShortage)
	}
	got := InventLines(diff, plan, 30, 20) // 30 - торговый счет EUR, 20 - USD
	wantDiff := []BatchLineInput{
		{AccountID: 10, Amount: 140, ItemID: 8, LocationID: 3, Qty: 2},
		{AccountID: 10, Amount: -40, ItemID: 9, LocationID: 3, Qty: -1},
		{AccountID: 3, Amount: -126, CounterpartyID: 7},
		{AccountID: 3, Amount: 36, CounterpartyID: 7},
		{AccountID: 30, Amount: 90},
		{AccountID: 20, Amount: -100}}
	if !reflect.DeepEqual(got, wantDiff) {
		t.Errorf("two currencies lines = %+v", got)
	}
	var usdSum, eurSum Amount
	for i, l := range got {
		if i >= 2 && i <= 4 {
			eurSum += l.Amount
		} else {
			usdSum += l.Amount
		}
	}
	if usdSum != 0 || eurSum != 0 {
		t.Errorf("unbalanced: USD %d, EUR %d", usdSum, eurSum)
	}
	// Одно направление: парная проводка только одна.
	only := correctionJournal(usd, InventAccount{}, 0, cline(8, 2, 100, stock))
	plan, _ = InventPostViolations(only)
	if got = InventLines(only, plan, 0, 0); len(got) != 2 || got[1].AccountID != 1 || got[1].Amount != -100 {
		t.Errorf("surplus only lines = %+v", got)
	}
}

// Поле журнала для нарушений проводок корректировки: строки 0-1 (действующие; строка с нулями пропущена), парные
// проводки излишков и недостач, торговые проводки.
func TestInventCorrectionFieldOf(t *testing.T) {
	stock := invAcc(10, "USD")
	j := correctionJournal(invAcc(1, "EUR"), invAcc(2, "EUR"), 5, cline(1, 1, 1, stock), cline(2, 0, 0, stock), cline(3, -1, -1, stock))
	for field, want := range map[string]string{
		"lines[0].account_id": "lines[0].account_id", "lines[0].item_id": "lines[0].item_id", "lines[0].qty": "lines[0].qty",
		"lines[0].location_id": "from_location_id", "lines[0].counterparty_id": "lines[0].account_id",
		"lines[1].account_id": "lines[2].account_id", "lines[1].item_id": "lines[2].item_id", "lines[1].qty": "lines[2].qty",
		"lines[2].account_id": "from_account_id", "lines[2].counterparty_id": "counterparty_id",
		"lines[3].account_id": "to_account_id", "lines[3].counterparty_id": "counterparty_id",
		"lines[4].account_id": "from_account_id", "lines[5].account_id": "lines",
		"lines[6].account_id": "", "lines[-1].account_id": "", "other": "",
	} {
		if got := InventFieldOf(Violation{Field: field}, j); got != want {
			t.Errorf("%s -> %q, want %q", field, got, want)
		}
	}
	// Одно направление и счет недостач: торговая проводка пары - по счету своего направления.
	j = correctionJournal(InventAccount{}, invAcc(2, "EUR"), 5, cline(1, -1, -1, stock))
	for field, want := range map[string]string{"lines[1].account_id": "to_account_id", "lines[2].account_id": "to_account_id",
		"lines[3].account_id": "lines"} {
		if got := InventFieldOf(Violation{Field: field}, j); got != want {
			t.Errorf("shortage only %s -> %q, want %q", field, got, want)
		}
	}
}
