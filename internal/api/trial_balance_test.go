package api

import (
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// trialBalanceJSON - ответ отчета «Оборотно-сальдовая ведомость» в JSON.
type trialBalanceJSON struct {
	Rows []struct {
		Account struct {
			ID       int64  `json:"id,string"`
			FullCode string `json:"full_code"`
			Name     string `json:"name"`
		} `json:"account"`
		Level    int32 `json:"level"`
		IsLeaf   bool  `json:"is_leaf"`
		Currency struct {
			ID    string `json:"id"`
			Denom int    `json:"denom"`
		} `json:"currency"`
		IsAnalytic  bool `json:"is_analytic"`
		AnalyticSet *struct {
			ID   int64  `json:"id,string"`
			Code string `json:"code"`
		} `json:"analytic_set"`
		Opening int64 `json:"opening,string"`
		Debit   int64 `json:"debit,string"`
		Credit  int64 `json:"credit,string"`
		Closing int64 `json:"closing,string"`
	} `json:"rows"`
	Totals []struct {
		Currency struct {
			ID string `json:"id"`
		} `json:"currency"`
		OpeningDebit  int64 `json:"opening_debit,string"`
		OpeningCredit int64 `json:"opening_credit,string"`
		Debit         int64 `json:"debit,string"`
		Credit        int64 `json:"credit,string"`
		ClosingDebit  int64 `json:"closing_debit,string"`
		ClosingCredit int64 `json:"closing_credit,string"`
	} `json:"totals"`
	Violations []violationJSON `json:"violations"`
}

func TestTrialBalanceService(t *testing.T) {
	mock := NewTrialBalanceShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterTrialBalanceServiceServer(env.rpc, NewTrialBalanceService(mock))
	usd := ledger.Currency{ID: "USD", Symbol: "$", Name: "Dollar", Denom: 100}
	acc := ledger.AccountRef{ID: 7, FullCode: "1", Name: "Cash"}
	mock.GetTrialBalanceMock.Expect(minimock.AnyContext, ledger.TrialBalanceFilter{DateFrom: 20260101000000,
		DateTo: 20261231235959, Posted: ledger.PostedYes, Account: 7, ByAnalytics: true, IncludeZero: true}).
		Return(ledger.TrialBalanceReport{
			Rows: []ledger.TrialBalanceRow{
				{Account: acc, Level: 0, Currency: usd, Turnover: ledger.Turnover{Opening: -100, Debit: 30, Credit: 10},
					Closing: -80},
				{Account: acc, Level: 0, IsLeaf: true, Currency: usd, IsAnalytic: true,
					AnalyticSet: ledger.AnalyticSetRef{ID: 3, Code: "C"}, Turnover: ledger.Turnover{Debit: 30}, Closing: 30},
				{Account: acc, Currency: usd, IsAnalytic: true},
			},
			Totals: []ledger.TrialBalanceTotal{{Currency: usd, OpeningDebit: 1, OpeningCredit: 100, Debit: 30, Credit: 10,
				ClosingDebit: 2, ClosingCredit: 80}},
		}, nil, nil)
	var got trialBalanceJSON
	decodeResult(t, env.call(ledgerpb.TrialBalanceServiceGetTrialBalanceMethod,
		`{"date_from":20260101000000,"date_to":20261231235959,"posted":"POSTED_FILTER_YES","account_id":7,
		  "by_analytics":true,"include_zero":true}`), &got)
	if len(got.Rows) != 3 || len(got.Totals) != 1 || len(got.Violations) != 0 {
		t.Fatalf("report = %+v", got)
	}
	r := got.Rows[0]
	if r.Account.ID != 7 || r.Account.FullCode != "1" || r.Account.Name != "Cash" || r.Level != 0 || r.IsLeaf ||
		r.Currency.ID != "USD" || r.Currency.Denom != 100 || r.IsAnalytic || r.AnalyticSet != nil || r.Opening != -100 ||
		r.Debit != 30 || r.Credit != 10 || r.Closing != -80 {
		t.Errorf("account row = %+v", r)
	}
	if r = got.Rows[1]; !r.IsAnalytic || !r.IsLeaf || r.AnalyticSet == nil || r.AnalyticSet.ID != 3 ||
		r.AnalyticSet.Code != "C" || r.Debit != 30 || r.Closing != 30 {
		t.Errorf("analytic row = %+v", r)
	}
	if r = got.Rows[2]; !r.IsAnalytic || r.AnalyticSet == nil || r.AnalyticSet.ID != 0 {
		t.Errorf("analytic row without set = %+v", r)
	}
	if tot := got.Totals[0]; tot.Currency.ID != "USD" || tot.OpeningDebit != 1 || tot.OpeningCredit != 100 ||
		tot.Debit != 30 || tot.Credit != 10 || tot.ClosingDebit != 2 || tot.ClosingCredit != 80 {
		t.Errorf("total = %+v", tot)
	}

	// Нарушения - строк и итогов нет.
	mock.GetTrialBalanceMock.Expect(minimock.AnyContext, ledger.TrialBalanceFilter{DateFrom: 2, DateTo: 1}).
		Return(ledger.TrialBalanceReport{}, []ledger.Violation{ledger.TrialBalancePeriodInvalid()}, nil)
	got = trialBalanceJSON{}
	decodeResult(t, env.call(ledgerpb.TrialBalanceServiceGetTrialBalanceMethod, `{"date_from":2,"date_to":1}`), &got)
	if len(got.Violations) != 1 || got.Violations[0].Field != "date_to" ||
		got.Violations[0].Key != "report.trial_balance.error.period_invalid" || len(got.Rows) != 0 || len(got.Totals) != 0 {
		t.Errorf("violations = %+v", got)
	}

	// Ошибка БД - прикладная ошибка.
	mock.GetTrialBalanceMock.Expect(minimock.AnyContext, ledger.TrialBalanceFilter{}).
		Return(ledger.TrialBalanceReport{}, nil, database.ErrNoDatabase)
	assertNoDatabase(t, env, map[string]string{ledgerpb.TrialBalanceServiceGetTrialBalanceMethod: `{}`})
}

// Пустой отчет: списки строк и итогов передаются пустыми, а не null.
func TestTrialBalanceServiceEmptyLists(t *testing.T) {
	mock := NewTrialBalanceShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterTrialBalanceServiceServer(env.rpc, NewTrialBalanceService(mock))
	mock.GetTrialBalanceMock.Return(ledger.TrialBalanceReport{}, nil, nil)
	resp := env.call(ledgerpb.TrialBalanceServiceGetTrialBalanceMethod, `{}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"rows":[]`) || !strings.Contains(string(resp.Result), `"totals":[]`) {
		t.Errorf("result = %s, error = %+v", resp.Result, resp.Error)
	}
}
