package ledger

import (
	"reflect"
	"testing"
)

// transferJournal строит перемещение со склада 1 (счет from) на склад 2 (счет to); валюта журнала - валюта источника.
func transferJournal(from, to InventAccount, amountSum Amount, lines ...InventLine) InventJournal {
	return InventJournal{Operation: InventOperation{ID: InventTransferOperation}, Currency: from.Currency,
		FromLocation: LocationRef{ID: 1, Code: "A"}, ToLocation: LocationRef{ID: 2, Code: "B"}, FromStock: from, ToStock: to,
		AmountSum: amountSum, Lines: lines}
}

// Разноска перемещения: склады без счетов, сумма получателя, проводки и распределение с остатком в наибольшую строку.
func TestInventTransferPost(t *testing.T) {
	usd, usd2, eur := invAcc(1, "USD"), invAcc(2, "USD"), invAcc(3, "EUR")
	for name, tc := range map[string]struct {
		j       InventJournal
		vs      [][2]string
		entries []string
	}{
		"same currency": {j: transferJournal(usd, usd2, 0, iline(5, 2, 100), iline(6, 1, 0)),
			entries: []string{"1:-100:-2:from_location_id:0", "1:0:-1:from_location_id:1", "2:100:2:to_location_id:0",
				"2:0:1:to_location_id:1"}},
		"same account": {j: transferJournal(usd, usd, 0, iline(5, 2, 100)),
			entries: []string{"1:-100:-2:from_location_id:0", "1:100:2:to_location_id:0"}},
		// Остаток округления - в строку с наибольшей суммой (вторую), а не в последнюю.
		"other currency": {j: transferJournal(usd, eur, 100, iline(5, 1, 10), iline(6, 1, 20), iline(7, 1, 0)),
			entries: []string{"1:-10:-1:from_location_id:0", "1:-20:-1:from_location_id:1", "1:0:-1:from_location_id:2",
				"3:33:1:to_location_id:0", "3:67:1:to_location_id:1", "3:0:1:to_location_id:2",
				"92:-100:0:to_location_id:-1", "91:30:0:from_location_id:-1"}},
		"zero lines, zero sum": {j: transferJournal(usd, eur, 0, iline(5, 1, 0)),
			entries: []string{"1:0:-1:from_location_id:0", "3:0:1:to_location_id:0", "92:0:0:to_location_id:-1",
				"91:0:0:from_location_id:-1"}},
		"amount_sum required": {j: transferJournal(usd, eur, 0, iline(5, 1, 10)),
			vs: [][2]string{{"amount_sum", KeyInventAmountSumRequired}}},
		"no accounts": {j: transferJournal(InventAccount{}, InventAccount{}, 0),
			vs: [][2]string{{"lines", KeyInventLinesRequired}, {"from_location_id", KeyLocationAccountRequired},
				{"to_location_id", KeyLocationAccountRequired}}},
		"bad line": {j: transferJournal(usd, usd2, 0, iline(5, 0, -1)),
			vs: [][2]string{{"lines[0].qty", KeyInventQtyInvalid}, {"lines[0].amount", KeyInventAmountInvalid}}},
	} {
		p, vs := InventPostViolations(tc.j)
		if got := violationPairs(vs); !reflect.DeepEqual(got, tc.vs) {
			t.Errorf("%s: violations = %v, want %v", name, got, tc.vs)
			continue
		}
		if len(vs) > 0 {
			continue
		}
		entries := InventEntries(tc.j, p, TradingAccounts{H: 91, X: 92}, nil)
		if got := entryCodes(entries); !reflect.DeepEqual(got, tc.entries) {
			t.Errorf("%s: entries = %v, want %v", name, got, tc.entries)
		}
		if entries[0].LocationID != 1 || entries[len(tc.j.Lines)].LocationID != 2 {
			t.Errorf("%s: locations %+v", name, entries)
		}
	}
	vs := InventTransferAmountSumViolations(transferJournal(usd, eur, 0), 10, 0)
	if !reflect.DeepEqual(violationPairs(vs), [][2]string{{"amount_sum", KeyInventAmountSumRequired}}) {
		t.Errorf("save amount_sum: %v", vs)
	}
	for _, j := range []InventJournal{transferJournal(usd, usd2, 0), transferJournal(InventAccount{}, eur, 0)} {
		if vs = InventTransferAmountSumViolations(j, 10, 0); len(vs) != 0 {
			t.Errorf("save amount_sum without second currency: %v", vs)
		}
	}
	if vs = InventTransferAmountSumViolations(transferJournal(usd, eur, 0), 0, 0); len(vs) != 0 {
		t.Errorf("save amount_sum with zero lines: %v", vs)
	}
}
