package ledger

import (
	"reflect"
	"testing"
)

// correctionJournal строит корректировку: склад 3 со счетом USD 9, парный счет излишков from и недостач to,
// набор аналитик 7.
func correctionJournal(from, to InventAccount, amountSum Amount, lines ...InventLine) InventJournal {
	return InventJournal{Operation: InventOperation{ID: InventCorrectionOperation}, Currency: Currency{ID: "USD"},
		FromLocation: LocationRef{ID: 3, Code: "MAIN"}, FromStock: invAcc(9, "USD"), FromAccount: from, ToAccount: to,
		AmountSum: amountSum, AnalyticSet: AnalyticSetRef{ID: 7}, Lines: lines}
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
		"analytic set":        {func(in *InventInput) { in.AnalyticSetID = 5 }, nil},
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

// Разноска корректировки: направления, парные счета, валюты, проводки.
func TestInventCorrectionPost(t *testing.T) {
	usd, usd2, eur := invAcc(1, "USD"), invAcc(2, "USD"), invAcc(3, "EUR")
	stock := invAcc(9, "USD")
	for name, tc := range map[string]struct {
		j       InventJournal
		vs      [][2]string
		entries []string
	}{
		"same currency": {j: correctionJournal(usd, usd2, 0, iline(5, 2, 100), iline(6, 0, 0), iline(7, -1, -30)),
			entries: []string{"9:100:2:from_location_id:0", "9:-30:-1:from_location_id:2", "1:-100:0:from_account_id:0",
				"2:30:0:to_account_id:2"}},
		// Парные проводки - по одной на действующую строку, в валюте журнала - суммы строк.
		"per line": {j: correctionJournal(usd, usd2, 0, iline(5, 2, 100), iline(6, -1, -30), iline(7, 3, 0), iline(8, 1, 50)),
			entries: []string{"9:100:2:from_location_id:0", "9:-30:-1:from_location_id:1", "9:0:3:from_location_id:2",
				"9:50:1:from_location_id:3", "1:-100:0:from_account_id:0", "2:30:0:to_account_id:1", "1:0:0:from_account_id:2",
				"1:-50:0:from_account_id:3"}},
		"surplus only": {j: correctionJournal(usd, InventAccount{}, 0, iline(5, 2, 100)),
			entries: []string{"9:100:2:from_location_id:0", "1:-100:0:from_account_id:0"}},
		// Пара в EUR: amount_sum (нетто в EUR) делится между парными проводками, торговые проводки.
		"pair in EUR": {j: correctionJournal(eur, invAcc(4, "EUR"), 210, iline(5, 2, 300), iline(7, -1, -100)),
			entries: []string{"9:300:2:from_location_id:0", "9:-100:-1:from_location_id:1", "3:-315:0:from_account_id:0",
				"4:105:0:to_account_id:1", "92:210:0:from_account_id:-1", "91:-200:0:from_location_id:-1"}},
		// Пара в EUR, несколько строк каждого направления: итоги (2100 излишков, 1200 недостач при курсе 3) делятся по
		// строкам пропорционально суммам, остаток округления - строке с наибольшей суммой; торговые проводки - как
		// по итогам.
		"pair in EUR, per line": {j: correctionJournal(eur, invAcc(4, "EUR"), 900, iline(5, 1, 100), iline(6, 1, 600),
			iline(7, -1, -100), iline(8, -1, -300), iline(9, 1, 0)),
			entries: []string{"9:100:1:from_location_id:0", "9:600:1:from_location_id:1", "9:-100:-1:from_location_id:2",
				"9:-300:-1:from_location_id:3", "9:0:1:from_location_id:4", "3:-300:0:from_account_id:0",
				"3:-1800:0:from_account_id:1", "4:300:0:to_account_id:2", "4:900:0:to_account_id:3", "3:0:0:from_account_id:4",
				"92:900:0:from_account_id:-1", "91:-300:0:from_location_id:-1"}},
		"pair in EUR, rounding": {j: correctionJournal(eur, InventAccount{}, 100, iline(5, 1, 1), iline(6, 1, 1), iline(7, 1, 1)),
			entries: []string{"9:1:1:from_location_id:0", "9:1:1:from_location_id:1", "9:1:1:from_location_id:2",
				"3:-34:0:from_account_id:0", "3:-33:0:from_account_id:1", "3:-33:0:from_account_id:2",
				"92:100:0:from_account_id:-1", "91:-3:0:from_location_id:-1"}},
		"pair in EUR, sign": {j: correctionJournal(eur, InventAccount{}, -5, iline(5, 2, 300)),
			vs: [][2]string{{"amount_sum", KeyInventAmountSumSign}}},
		"pair in EUR, required": {j: correctionJournal(eur, InventAccount{}, 0, iline(5, 2, 300)),
			vs: [][2]string{{"amount_sum", KeyInventAmountSumRequired}}},
		"pair in EUR, zero net": {j: correctionJournal(eur, invAcc(4, "EUR"), 0, iline(5, 1, 100), iline(6, -1, -100)),
			vs: [][2]string{{"lines", KeyBatchRateSign}}},
		"accounts same": {j: correctionJournal(stock, usd, 0, iline(5, 1, 1), iline(6, -1, -1)),
			vs: [][2]string{{"from_account_id", KeyInventAccountsSame}}},
		"pairs required": {j: correctionJournal(InventAccount{}, InventAccount{}, 0, iline(5, 1, 1), iline(6, -1, -1)),
			vs: [][2]string{{"from_account_id", KeyInventPairAccountRequired}, {"to_account_id", KeyInventPairAccountRequired}}},
		"pair currencies": {j: correctionJournal(usd, eur, 0, iline(5, 1, 1)),
			vs: [][2]string{{"from_account_id", KeyInventPairCurrencyMismatch}, {"to_account_id", KeyInventPairCurrencyMismatch}}},
		"no lines": {j: correctionJournal(usd, usd2, 0, iline(5, 0, 0)), vs: [][2]string{{"lines", KeyInventLinesRequired}}},
		"sign mismatch": {j: correctionJournal(usd, usd2, 0, iline(5, 1, -1)),
			vs: [][2]string{{"lines[0].amount", KeyInventLineSignMismatch}}},
	} {
		p, vs := InventPostViolations(tc.j)
		if got := violationPairs(vs); !reflect.DeepEqual(got, tc.vs) {
			t.Errorf("%s: violations = %v, want %v", name, got, tc.vs)
			continue
		}
		if len(vs) > 0 {
			continue
		}
		if got := entryCodes(InventEntries(tc.j, p, TradingAccounts{H: 91, X: 92})); !reflect.DeepEqual(got, tc.entries) {
			t.Errorf("%s: entries = %v, want %v", name, got, tc.entries)
		}
	}
	// Склад без счета и второе место хранения, отличное от первого.
	j := correctionJournal(usd, usd2, 0, iline(5, 1, 1))
	j.FromStock, j.ToLocation = InventAccount{}, LocationRef{ID: 4}
	if _, vs := InventPostViolations(j); !reflect.DeepEqual(violationPairs(vs), [][2]string{{"from_location_id", KeyLocationAccountRequired},
		{"to_location_id", KeyInventLocationMismatch}}) {
		t.Errorf("location: %v", vs)
	}
}
