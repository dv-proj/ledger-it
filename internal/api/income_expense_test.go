package api

import (
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// incomeExpenseJSON - ответ отчета «Доходы и расходы» в JSON.
type incomeExpenseJSON struct {
	Periods []struct {
		DateFrom int64 `json:"date_from,string"`
		DateTo   int64 `json:"date_to,string"`
		Rows     []struct {
			Account struct {
				ID       int64  `json:"id,string"`
				FullCode string `json:"full_code"`
				Name     string `json:"name"`
			} `json:"account"`
			ParentID int64  `json:"parent_id,string"`
			Level    int32  `json:"level"`
			IsLeaf   bool   `json:"is_leaf"`
			Kind     string `json:"kind"`
			Currency struct {
				ID    string `json:"id"`
				Denom int    `json:"denom"`
			} `json:"currency"`
			ReportOwn   int64 `json:"report_own,string"`
			ReportTotal int64 `json:"report_total,string"`
			Own         int64 `json:"own,string"`
			Total       int64 `json:"total,string"`
		} `json:"rows"`
	} `json:"periods"`
	Violations []violationJSON `json:"violations"`
	Currency   *struct {
		ID     string `json:"id"`
		Symbol string `json:"symbol"`
		Name   string `json:"name"`
		Denom  int    `json:"denom"`
	} `json:"currency"`
}

func TestIncomeExpenseService(t *testing.T) {
	mock := NewIncomeExpenseShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterIncomeExpenseServiceServer(env.rpc, NewIncomeExpenseService(mock))
	usd := ledger.Currency{ID: "USD", Symbol: "$", Name: "Dollar", Denom: 100}
	eur := ledger.Currency{ID: "EUR", Name: "Euro", Denom: 100}
	mock.GetIncomeExpenseMock.Expect(minimock.AnyContext, ledger.IncomeExpenseFilter{DateFrom: 20260101,
		DateTo: 20260228, Split: ledger.SplitMonth}).
		Return(ledger.IncomeExpenseReport{Currency: usd, Periods: []ledger.IncomeExpensePeriod{
			{DateRange: ledger.DateRange{DateFrom: 20260101, DateTo: 20260131}, Rows: []ledger.IncomeExpenseRow{
				{Account: ledger.AccountRef{ID: 7, FullCode: "I~A", Name: "Salary"}, ParentID: 5, Level: 1, IsLeaf: true,
					Kind: ledger.KindIncome, Currency: eur, Own: 100, Total: 150, ReportOwn: 110, ReportTotal: 165}}},
			{DateRange: ledger.DateRange{DateFrom: 20260201, DateTo: 20260228}},
		}}, nil, nil)
	var got incomeExpenseJSON
	decodeResult(t, env.call(ledgerpb.IncomeExpenseServiceGetIncomeExpenseMethod,
		`{"date_from":20260101,"date_to":20260228,"split":"INCOME_EXPENSE_SPLIT_MONTH"}`), &got)
	if len(got.Periods) != 2 || len(got.Violations) != 0 || len(got.Periods[0].Rows) != 1 ||
		got.Periods[1].Rows == nil || len(got.Periods[1].Rows) != 0 || got.Periods[1].DateFrom != 20260201 ||
		got.Periods[1].DateTo != 20260228 || got.Currency == nil || got.Currency.ID != "USD" ||
		got.Currency.Symbol != "$" || got.Currency.Name != "Dollar" || got.Currency.Denom != 100 {
		t.Fatalf("report = %+v", got)
	}
	r := got.Periods[0].Rows[0]
	if r.Account.ID != 7 || r.Account.FullCode != "I~A" || r.Account.Name != "Salary" || r.ParentID != 5 || r.Level != 1 ||
		!r.IsLeaf || r.Kind != "income" || r.Currency.ID != "EUR" || r.Currency.Denom != 100 || r.Own != 100 ||
		r.Total != 150 || r.ReportOwn != 110 || r.ReportTotal != 165 {
		t.Errorf("row = %+v", r)
	}

	// Нарушения - отрезков нет.
	mock.GetIncomeExpenseMock.Expect(minimock.AnyContext, ledger.IncomeExpenseFilter{DateFrom: 2, DateTo: 1,
		Split: ledger.SplitDay}).
		Return(ledger.IncomeExpenseReport{}, []ledger.Violation{ledger.IncomeExpensePeriodInvalid()}, nil)
	got = incomeExpenseJSON{}
	resp := env.call(ledgerpb.IncomeExpenseServiceGetIncomeExpenseMethod,
		`{"date_from":2,"date_to":1,"split":"INCOME_EXPENSE_SPLIT_DAY"}`)
	decodeResult(t, resp, &got)
	if len(got.Violations) != 1 || got.Violations[0].Field != "date_to" ||
		got.Violations[0].Key != "report.income_expense.error.period_invalid" || len(got.Periods) != 0 ||
		!strings.Contains(string(resp.Result), `"periods":[]`) {
		t.Errorf("violations = %+v", got)
	}

	// Нет курса: нарушение по полю date_to с параметрами, валюта отчета заполнена.
	mock.GetIncomeExpenseMock.Expect(minimock.AnyContext, ledger.IncomeExpenseFilter{DateFrom: 20260101,
		DateTo: 20260131}).
		Return(ledger.IncomeExpenseReport{Currency: usd},
			[]ledger.Violation{ledger.IncomeExpenseRateMissing("EUR", "USD", 20260131)}, nil)
	got = incomeExpenseJSON{}
	decodeResult(t, env.call(ledgerpb.IncomeExpenseServiceGetIncomeExpenseMethod,
		`{"date_from":20260101,"date_to":20260131}`), &got)
	if len(got.Violations) != 1 || got.Violations[0].Field != "date_to" ||
		got.Violations[0].Key != "report.income_expense.error.rate_missing" || len(got.Periods) != 0 ||
		got.Violations[0].Params["from"] != "EUR" || got.Violations[0].Params["to"] != "USD" ||
		got.Violations[0].Params["date"] != "20260131" ||
		got.Currency == nil || got.Currency.ID != "USD" {
		t.Errorf("rate missing = %+v", got)
	}

	// Ошибка БД - прикладная ошибка.
	mock.GetIncomeExpenseMock.Expect(minimock.AnyContext, ledger.IncomeExpenseFilter{}).
		Return(ledger.IncomeExpenseReport{}, nil, database.ErrNoDatabase)
	assertNoDatabase(t, env, map[string]string{ledgerpb.IncomeExpenseServiceGetIncomeExpenseMethod: `{}`})
}
