package ledger

import (
	"errors"
	"math"
	"reflect"
	"testing"
)

func TestAccountActivityFilterViolations(t *testing.T) {
	if vs := (AccountActivityFilter{}).Violations(); len(vs) != 1 || vs[0].Field != FieldAccountActivityAccount ||
		vs[0].Key != KeyAccountActivityAccountRequired {
		t.Errorf("violations = %+v", vs)
	}
	if vs := (AccountActivityFilter{Account: 1}).Violations(); len(vs) != 0 {
		t.Errorf("violations = %+v, want none", vs)
	}
}

func TestAccountActivityTotals(t *testing.T) {
	usd, eur, rub := Currency{ID: "USD", Denom: 100}, Currency{ID: "EUR", Denom: 100}, Currency{ID: "RUB", Denom: 100}
	line := func(c Currency, a Amount) AccountActivityLine { return AccountActivityLine{Currency: c, Amount: a} }
	lines := []AccountActivityLine{line(usd, 50), line(eur, -30), line(usd, -20), line(eur, 10), line(usd, 0)}
	got, err := AccountActivityTotals(
		[]AccountActivityBalance{{usd, 100}, {rub, 0}, {Currency{ID: "GBP"}, 7}}, lines)
	if err != nil {
		t.Fatal(err)
	}
	// Остатки строк идут нарастающим итогом по валюте от входящего остатка.
	wantBal := [][2]Amount{{100, 150}, {0, -30}, {150, 130}, {-30, -20}, {130, 130}}
	for i, l := range lines {
		if [2]Amount{l.BalanceBefore, l.BalanceAfter} != wantBal[i] {
			t.Errorf("line %d balance = %d/%d, want %v", i, l.BalanceBefore, l.BalanceAfter, wantBal[i])
		}
	}
	want := []AccountActivityTotal{
		{Currency: eur, Debit: 10, Credit: 30, Closing: -20, LineCount: 2},
		{Currency: Currency{ID: "GBP"}, Opening: 7, Closing: 7},
		{Currency: usd, Opening: 100, Debit: 50, Credit: 20, Closing: 130, LineCount: 3},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("totals = %+v, want %+v", got, want)
	}
	if got, err = AccountActivityTotals(nil, nil); err != nil || len(got) != 0 {
		t.Errorf("empty: totals = %+v, err = %v", got, err)
	}
}

func TestAccountActivityTotalsOverflow(t *testing.T) {
	usd := Currency{ID: "USD"}
	line := func(a Amount) AccountActivityLine { return AccountActivityLine{Currency: usd, Amount: a} }
	for name, tc := range map[string]struct {
		opening []AccountActivityBalance
		lines   []AccountActivityLine
	}{
		"debit":   {nil, []AccountActivityLine{line(math.MaxInt64), line(1)}},
		"credit":  {nil, []AccountActivityLine{line(math.MinInt64)}},
		"closing": {[]AccountActivityBalance{{usd, math.MaxInt64}}, []AccountActivityLine{line(1)}},
	} {
		if _, err := AccountActivityTotals(tc.opening, tc.lines); !errors.Is(err, ErrAmountOverflow) {
			t.Errorf("%s: err = %v, want overflow", name, err)
		}
	}
}
