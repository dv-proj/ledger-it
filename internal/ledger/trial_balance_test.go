package ledger

import (
	"errors"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestTrialBalanceFilterViolations(t *testing.T) {
	if vs := (TrialBalanceFilter{DateFrom: 20260201000000, DateTo: 20260101000000}).Violations(); len(vs) != 1 ||
		vs[0].Field != FieldTrialBalanceDateTo || vs[0].Key != KeyTrialBalancePeriodInvalid {
		t.Errorf("violations = %+v", vs)
	}
	for _, f := range []TrialBalanceFilter{{}, {DateFrom: 20260201000000}, {DateTo: 20260101000000},
		{DateFrom: 20260101000000, DateTo: 20260101000000}} {
		if vs := f.Violations(); len(vs) != 0 {
			t.Errorf("%+v: violations = %+v, want none", f, vs)
		}
	}
	v := TrialBalanceAccountNotFound(7)
	if v.Field != FieldTrialBalanceAccount || v.Key != KeyTrialBalanceAccountNotFound || v.Params["id"] != "7" {
		t.Errorf("violation = %+v", v)
	}
}

// tbAccounts - дерево R (USD) с подчиненными A (USD) -> A1 (EUR) и B (USD), отдельный корень S (EUR).
func tbAccounts() []TrialBalanceAccount {
	usd, eur := Currency{ID: "USD", Denom: 100}, Currency{ID: "EUR", Denom: 100}
	acc := func(id AccountID, code string, level int32, lft, rgt int64, c Currency) TrialBalanceAccount {
		return TrialBalanceAccount{Ref: AccountRef{ID: id, FullCode: code}, Level: level, Lft: lft, Rgt: rgt, Currency: c}
	}
	return []TrialBalanceAccount{acc(1, "R", 0, 1, 8, usd), acc(2, "R~A", 1, 2, 5, usd), acc(3, "R~A~1", 2, 3, 4, eur),
		acc(4, "R~B", 1, 6, 7, usd), acc(5, "S", 0, 9, 10, eur)}
}

// tbRows возвращает строки отчета в виде "счет[/набор] валюта opening/debit/credit/closing".
func tbRows(r TrialBalanceReport) []string {
	res := make([]string, len(r.Rows))
	for i, row := range r.Rows {
		s := row.Account.FullCode
		if row.IsAnalytic {
			s += "/" + row.AnalyticSet.Code
		}
		res[i] = s + " " + string(row.Currency.ID) + " " + tbAmounts(row.Opening, row.Debit, row.Credit, row.Closing)
	}
	return res
}

// tbTotals возвращает итоги в виде "валюта opening_d/opening_c/debit/credit/closing_d/closing_c".
func tbTotals(r TrialBalanceReport) []string {
	res := make([]string, len(r.Totals))
	for i, t := range r.Totals {
		res[i] = string(t.Currency.ID) + " " + tbAmounts(t.OpeningDebit, t.OpeningCredit, t.Debit, t.Credit,
			t.ClosingDebit, t.ClosingCredit)
	}
	return res
}

func tbAmounts(as ...Amount) string {
	s := make([]string, len(as))
	for i, a := range as {
		s[i] = strconv.FormatInt(int64(a), 10)
	}
	return strings.Join(s, "/")
}

func TestBuildTrialBalance(t *testing.T) {
	set := func(id AnalyticSetID, code string) AnalyticSetRef { return AnalyticSetRef{ID: id, Code: code} }
	turnovers := []AccountTurnover{
		{Account: 1, AnalyticSet: set(9, "Z"), Turnover: Turnover{Opening: -40, Debit: 5}},
		{Account: 1, Turnover: Turnover{Opening: 10, Credit: 3}},
		{Account: 1, AnalyticSet: set(8, "Y"), Turnover: Turnover{}},
		{Account: 2, Turnover: Turnover{Opening: 100, Debit: 20, Credit: 50}},
		{Account: 3, Turnover: Turnover{Opening: 7, Debit: 1}},
		{Account: 5, Turnover: Turnover{Opening: -30, Credit: 10}},
		// Счет вне области пропускается.
		{Account: 99, Turnover: Turnover{Opening: 1000}},
	}
	tests := []struct {
		name       string
		f          TrialBalanceFilter
		rows, tots []string
	}{
		{"accounts only", TrialBalanceFilter{},
			[]string{"R EUR 7/1/0/8", "R USD 70/25/53/42", "R~A EUR 7/1/0/8", "R~A USD 100/20/50/70", "R~A~1 EUR 7/1/0/8",
				"S EUR -30/0/10/-40"},
			[]string{"EUR 7/30/1/10/8/40", "USD 70/0/25/53/42/0"}},
		{"with zero rows", TrialBalanceFilter{IncludeZero: true},
			[]string{"R EUR 7/1/0/8", "R USD 70/25/53/42", "R~A EUR 7/1/0/8", "R~A USD 100/20/50/70", "R~A~1 EUR 7/1/0/8",
				"R~B USD 0/0/0/0", "S EUR -30/0/10/-40"},
			[]string{"EUR 7/30/1/10/8/40", "USD 70/0/25/53/42/0"}},
		{"by analytics: no set first, then by code, zero set hidden", TrialBalanceFilter{ByAnalytics: true},
			[]string{"R EUR 7/1/0/8", "R USD 70/25/53/42", "R/ USD 10/0/3/7", "R/Z USD -40/5/0/-35", "R~A EUR 7/1/0/8",
				"R~A USD 100/20/50/70", "R~A/ USD 100/20/50/70", "R~A~1 EUR 7/1/0/8", "R~A~1/ EUR 7/1/0/8",
				"S EUR -30/0/10/-40", "S/ EUR -30/0/10/-40"},
			[]string{"EUR 7/30/1/10/8/40", "USD 70/0/25/53/42/0"}},
		{"by analytics with zero rows", TrialBalanceFilter{ByAnalytics: true, IncludeZero: true},
			[]string{"R EUR 7/1/0/8", "R USD 70/25/53/42", "R/ USD 10/0/3/7", "R/Y USD 0/0/0/0", "R/Z USD -40/5/0/-35",
				"R~A EUR 7/1/0/8", "R~A USD 100/20/50/70", "R~A/ USD 100/20/50/70", "R~A~1 EUR 7/1/0/8",
				"R~A~1/ EUR 7/1/0/8", "R~B USD 0/0/0/0", "S EUR -30/0/10/-40", "S/ EUR -30/0/10/-40"},
			[]string{"EUR 7/30/1/10/8/40", "USD 70/0/25/53/42/0"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := BuildTrialBalance(tt.f, tbAccounts(), turnovers)
			if err != nil {
				t.Fatal(err)
			}
			if got := tbRows(r); !reflect.DeepEqual(got, tt.rows) {
				t.Errorf("rows = %v, want %v", got, tt.rows)
			}
			if got := tbTotals(r); !reflect.DeepEqual(got, tt.tots) {
				t.Errorf("totals = %v, want %v", got, tt.tots)
			}
		})
	}
}

func TestBuildTrialBalanceRowFields(t *testing.T) {
	r, err := BuildTrialBalance(TrialBalanceFilter{ByAnalytics: true}, tbAccounts(),
		[]AccountTurnover{{Account: 3, AnalyticSet: AnalyticSetRef{ID: 4, Code: "C"}, Turnover: Turnover{Debit: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Rows) != 4 {
		t.Fatalf("rows = %+v", r.Rows)
	}
	if row := r.Rows[0]; row.Account.ID != 1 || row.Level != 0 || row.IsLeaf || row.IsAnalytic || row.Currency.ID != "EUR" ||
		row.Currency.Denom != 100 {
		t.Errorf("root row = %+v", row)
	}
	if row := r.Rows[3]; row.Account.ID != 3 || row.Level != 2 || !row.IsLeaf || !row.IsAnalytic || row.AnalyticSet.ID != 4 ||
		row.Closing != 1 {
		t.Errorf("analytic row = %+v", row)
	}
}

// Счет с нулевыми суммами остается, если под ним есть ненулевые строки аналитик.
func TestBuildTrialBalanceZeroAccountWithAnalytics(t *testing.T) {
	accounts := tbAccounts()[4:]
	r, err := BuildTrialBalance(TrialBalanceFilter{ByAnalytics: true}, accounts, []AccountTurnover{
		{Account: 5, AnalyticSet: AnalyticSetRef{ID: 1, Code: "A"}, Turnover: Turnover{Opening: 5}},
		{Account: 5, AnalyticSet: AnalyticSetRef{ID: 2, Code: "B"}, Turnover: Turnover{Opening: -5}}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := tbRows(r), []string{"S EUR 0/0/0/0", "S/A EUR 5/0/0/5", "S/B EUR -5/0/0/-5"}; !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
	if got, want := tbTotals(r), []string{"EUR 0/0/0/0/0/0"}; !reflect.DeepEqual(got, want) {
		t.Errorf("totals = %v, want %v", got, want)
	}
	r, err = BuildTrialBalance(TrialBalanceFilter{}, accounts, []AccountTurnover{{Account: 5}})
	if err != nil || len(r.Rows) != 0 || len(r.Totals) != 0 {
		t.Errorf("zero report = %+v, err = %v", r, err)
	}
}

func TestBuildTrialBalanceOverflow(t *testing.T) {
	_, err := BuildTrialBalance(TrialBalanceFilter{}, tbAccounts(), []AccountTurnover{
		{Account: 2, Turnover: Turnover{Debit: math.MaxInt64}}, {Account: 4, Turnover: Turnover{Debit: 1}}})
	if !errors.Is(err, ErrAmountOverflow) {
		t.Errorf("err = %v, want ErrAmountOverflow", err)
	}
	_, err = BuildTrialBalance(TrialBalanceFilter{}, tbAccounts(), []AccountTurnover{
		{Account: 5, Turnover: Turnover{Opening: math.MinInt64}}})
	if !errors.Is(err, ErrAmountOverflow) {
		t.Errorf("negative opening: err = %v, want ErrAmountOverflow", err)
	}
}
