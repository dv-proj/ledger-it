package ledger

import (
	"reflect"
	"strconv"
	"testing"
)

func TestIncomeExpensePeriods(t *testing.T) {
	tests := []struct {
		name     string
		from, to int64
		split    IncomeExpenseSplit
		want     []DateRange
	}{
		{"whole", 20260115, 20260320, SplitNone, []DateRange{{20260115, 20260320}}},
		{"one day", 20260115, 20260115, SplitDay, []DateRange{{20260115, 20260115}}},
		{"one day by week", 20260115, 20260115, SplitWeek, []DateRange{{20260115, 20260115}}},
		{"one day by month", 20260115, 20260115, SplitMonth, []DateRange{{20260115, 20260115}}},
		{"days over year end", 20251230, 20260102, SplitDay,
			[]DateRange{{20251230, 20251230}, {20251231, 20251231}, {20260101, 20260101}, {20260102, 20260102}}},
		// 2026-01-01 - четверг: первая неделя обрезана началом периода, последняя - концом.
		{"weeks mid-week", 20260101, 20260114, SplitWeek,
			[]DateRange{{20260101, 20260104}, {20260105, 20260111}, {20260112, 20260114}}},
		// 2025-12-29 - понедельник: неделя через границу года.
		{"week over year end", 20251229, 20260104, SplitWeek, []DateRange{{20251229, 20260104}}},
		{"months mid-month", 20251215, 20260310, SplitMonth,
			[]DateRange{{20251215, 20251231}, {20260101, 20260131}, {20260201, 20260228}, {20260301, 20260310}}},
		{"leap february", 20240201, 20240331, SplitMonth, []DateRange{{20240201, 20240229}, {20240301, 20240331}}},
		{"leap day", 20240228, 20240301, SplitDay,
			[]DateRange{{20240228, 20240228}, {20240229, 20240229}, {20240301, 20240301}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := IncomeExpenseFilter{DateFrom: tt.from, DateTo: tt.to, Split: tt.split}
			if vs := f.Violations(); len(vs) != 0 {
				t.Fatalf("violations = %+v", vs)
			}
			if got := f.Periods(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("periods = %v, want %v", got, tt.want)
			}
			if got := f.periodCount(); got != len(tt.want) {
				t.Errorf("count = %d, want %d", got, len(tt.want))
			}
		})
	}
}

func TestIncomeExpenseViolations(t *testing.T) {
	type v struct {
		field, key string
		params     map[string]string
	}
	tests := []struct {
		name string
		f    IncomeExpenseFilter
		want []v
	}{
		{"no dates", IncomeExpenseFilter{}, []v{{"date_from", KeyIncomeExpenseDateRequired, nil},
			{"date_to", KeyIncomeExpenseDateRequired, nil}}},
		{"no date to", IncomeExpenseFilter{DateFrom: 20260101}, []v{{"date_to", KeyIncomeExpenseDateRequired, nil}}},
		{"invalid date from", IncomeExpenseFilter{DateFrom: 20260230, DateTo: 20260301},
			[]v{{"date_from", KeyIncomeExpenseDateRequired, nil}}},
		{"start after end", IncomeExpenseFilter{DateFrom: 20260102, DateTo: 20260101},
			[]v{{"date_to", KeyIncomeExpensePeriodInvalid, nil}}},
		{"60 days", IncomeExpenseFilter{DateFrom: 20260101, DateTo: 20260301, Split: SplitDay}, nil},
		{"61 days", IncomeExpenseFilter{DateFrom: 20260101, DateTo: 20260302, Split: SplitDay},
			[]v{{"split", KeyIncomeExpenseTooManyPeriods, map[string]string{"count": "61", "max": "60"}}}},
		{"60 months", IncomeExpenseFilter{DateFrom: 20220115, DateTo: 20261231, Split: SplitMonth}, nil},
		{"61 months", IncomeExpenseFilter{DateFrom: 20211231, DateTo: 20261201, Split: SplitMonth},
			[]v{{"split", KeyIncomeExpenseTooManyPeriods, map[string]string{"count": "61", "max": "60"}}}},
		{"many weeks", IncomeExpenseFilter{DateFrom: 20250101, DateTo: 20261231, Split: SplitWeek},
			[]v{{"split", KeyIncomeExpenseTooManyPeriods, map[string]string{"count": "105", "max": "60"}}}},
		{"long whole", IncomeExpenseFilter{DateFrom: 19000101, DateTo: 20991231}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vs := tt.f.Violations()
			var got []v
			for _, x := range vs {
				got = append(got, v{x.Field, x.Key, x.Params})
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("violations = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// ieRowStrings возвращает строки отрезка в виде "счет валюта вид own/total report_own/report_total родитель лист".
func ieRowStrings(rows []IncomeExpenseRow) []string {
	var res []string
	for _, row := range rows {
		res = append(res, row.Account.FullCode+" "+string(row.Currency.ID)+" "+string(row.Kind)+" "+
			strconv.FormatInt(int64(row.Own), 10)+"/"+strconv.FormatInt(int64(row.Total), 10)+" "+
			strconv.FormatInt(int64(row.ReportOwn), 10)+"/"+strconv.FormatInt(int64(row.ReportTotal), 10)+" "+
			strconv.FormatInt(int64(row.ParentID), 10)+" "+strconv.FormatBool(row.IsLeaf))
	}
	return res
}

func TestBuildIncomeExpense(t *testing.T) {
	usd, eur := Currency{ID: "USD", Denom: 100}, Currency{ID: "EUR", Denom: 100}
	// Дерево: I (income, USD) > I~A (USD), I~B (EUR); E (expenses, USD) > E~A (USD). Курс EUR/USD 10:11.
	accounts := []IncomeExpenseAccount{
		{Ref: AccountRef{ID: 1, FullCode: "I"}, Lft: 1, Rgt: 6, Kind: KindIncome, Currency: usd},
		{Ref: AccountRef{ID: 2, FullCode: "I~A"}, ParentID: 1, Level: 1, Lft: 2, Rgt: 3, Kind: KindIncome, Currency: usd},
		{Ref: AccountRef{ID: 3, FullCode: "I~B"}, ParentID: 1, Level: 1, Lft: 4, Rgt: 5, Kind: KindIncome, Currency: eur},
		{Ref: AccountRef{ID: 4, FullCode: "E"}, Lft: 7, Rgt: 10, Kind: KindExpenses, Currency: usd},
		{Ref: AccountRef{ID: 5, FullCode: "E~A"}, ParentID: 4, Level: 1, Lft: 8, Rgt: 9, Kind: KindExpenses, Currency: usd},
	}
	rates := NewRateBook([]ExchangeRate{{From: eur, To: usd, FromAmount: 10, ToAmount: 11}}, "USD")
	periods := []DateRange{{20260101, 20260131}, {20260201, 20260228}}
	sums := []IncomeExpenseSum{
		{Period: 0, Account: 2, Amount: -100},
		{Period: 0, Account: 1, Amount: 30},
		{Period: 0, Account: 3, Amount: -5},
		{Period: 0, Account: 5, Amount: 70},
		{Period: 0, Account: 99, Amount: 1},
	}
	t.Run("report in USD", func(t *testing.T) {
		r, vs, err := BuildIncomeExpense(periods, accounts, sums, usd, rates, 20260228)
		if err != nil || len(vs) > 0 {
			t.Fatalf("violations = %+v, err = %v", vs, err)
		}
		if r.Currency != usd || len(r.Periods) != 2 || r.Periods[1].DateRange != periods[1] || len(r.Periods[1].Rows) != 0 {
			t.Fatalf("report = %+v", r)
		}
		// I~B: 5 EUR -> 5.5 -> 6 USD.
		want := []string{
			"I USD income -30/76 -30/76 0 false",
			"I~A USD income 100/100 100/100 1 true",
			"I~B EUR income 5/5 6/6 1 true",
			"E USD expenses 0/70 0/70 0 false",
			"E~A USD expenses 70/70 70/70 4 true",
		}
		if got := ieRowStrings(r.Periods[0].Rows); !reflect.DeepEqual(got, want) {
			t.Errorf("rows = %q, want %q", got, want)
		}
	})
	t.Run("report in EUR", func(t *testing.T) {
		r, vs, err := BuildIncomeExpense(periods, accounts, sums, eur, rates, 20260228)
		if err != nil || len(vs) > 0 {
			t.Fatalf("violations = %+v, err = %v", vs, err)
		}
		// Каждый свод пересчитывается отдельно: 100 -> 90.9 -> 91, -30 -> -27.3 -> -27, 70 -> 63.6 -> 64.
		want := []string{
			"I USD income -30/76 -27/69 0 false",
			"I~A USD income 100/100 91/91 1 true",
			"I~B EUR income 5/5 5/5 1 true",
			"E USD expenses 0/70 0/64 0 false",
			"E~A USD expenses 70/70 64/64 4 true",
		}
		if got := ieRowStrings(r.Periods[0].Rows); !reflect.DeepEqual(got, want) {
			t.Errorf("rows = %q, want %q", got, want)
		}
	})
	t.Run("rate missing", func(t *testing.T) {
		gbp := Currency{ID: "GBP", Denom: 100}
		// Нужны пары EUR -> GBP, USD -> GBP; первая в порядке кодов - EUR -> GBP.
		r, vs, err := BuildIncomeExpense(periods, accounts, sums, gbp, NewRateBook(nil, "USD"), 20260228)
		want := []Violation{IncomeExpenseRateMissing("EUR", "GBP", 20260228)}
		if err != nil || !reflect.DeepEqual(vs, want) || len(r.Periods) != 0 || r.Currency != gbp {
			t.Errorf("report = %+v, violations = %+v, err = %v", r, vs, err)
		}
		if vs[0].Field != "date_to" || vs[0].Params["from"] != "EUR" || vs[0].Params["to"] != "GBP" ||
			vs[0].Params["date"] != "20260228" {
			t.Errorf("violation = %+v", vs[0])
		}
	})
	t.Run("zero sum needs no rate", func(t *testing.T) {
		zero := []IncomeExpenseSum{{Period: 0, Account: 3, Amount: 0}}
		r, vs, err := BuildIncomeExpense(periods[:1], accounts, zero, usd, NewRateBook(nil, ""), 20260131)
		if err != nil || len(vs) > 0 || len(r.Periods[0].Rows) != 2 {
			t.Errorf("report = %+v, violations = %+v, err = %v", r, vs, err)
		}
	})
}
