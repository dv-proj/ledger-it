package api

import (
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// accountActivityJSON - ответ отчета «Движение по счету» в JSON.
type accountActivityJSON struct {
	Account struct {
		ID       int64  `json:"id,string"`
		FullCode string `json:"full_code"`
		Name     string `json:"name"`
	} `json:"account"`
	Lines []struct {
		TransID   int64 `json:"trans_id,string"`
		BatchID   int64 `json:"batch_id,string"`
		DateTime  int64 `json:"date_time,string"`
		Operation struct {
			ID string `json:"id"`
		} `json:"operation"`
		Posted     bool   `json:"posted"`
		BatchNotes string `json:"batch_notes"`
		Account    struct {
			ID       int64  `json:"id,string"`
			FullCode string `json:"full_code"`
		} `json:"account"`
		Currency struct {
			ID    string `json:"id"`
			Denom int    `json:"denom"`
		} `json:"currency"`
		Amount       int64 `json:"amount,string"`
		Counterparty *struct {
			ID   int64  `json:"id,string"`
			Name string `json:"name"`
		} `json:"counterparty"`
		Note     string `json:"note"`
		Location *struct {
			Code string `json:"code"`
		} `json:"location"`
		Item *struct {
			Name string `json:"name"`
		} `json:"item"`
		Qty int64 `json:"qty,string"`
	} `json:"lines"`
	Totals []struct {
		Currency struct {
			ID string `json:"id"`
		} `json:"currency"`
		Opening   int64 `json:"opening,string"`
		Debit     int64 `json:"debit,string"`
		Credit    int64 `json:"credit,string"`
		Closing   int64 `json:"closing,string"`
		LineCount int32 `json:"line_count"`
	} `json:"totals"`
	Violations []violationJSON `json:"violations"`
}

func TestAccountActivityService(t *testing.T) {
	mock := NewAccountActivityShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterAccountActivityServiceServer(env.rpc, NewAccountActivityService(mock))
	usd := ledger.Currency{ID: "USD", Symbol: "$", Name: "Dollar", Denom: 100}
	mock.GetAccountActivityMock.Expect(minimock.AnyContext, ledger.AccountActivityFilter{Account: 7, DateFrom: 20260101000000,
		DateTo: 20261231235959, ExcludeSubaccounts: true, Posted: ledger.PostedNo}).Return(ledger.AccountActivityReport{
		Account: ledger.AccountRef{ID: 7, FullCode: "1~2", Name: "Cash"},
		Lines: []ledger.AccountActivityLine{
			{TransID: 11, BatchID: 5, DateTime: 20260102030405, Operation: ledger.Operation{ID: ledger.General}, Posted: true,
				BatchNotes: "notes", Account: ledger.AccountRef{ID: 7, FullCode: "1~2", Name: "Cash"}, Currency: usd,
				Amount: -250, Counterparty: ledger.CounterpartyRef{ID: 3, FullCode: "C", Name: "Client"}, Note: "line",
				Location: ledger.LocationRef{ID: 2, Code: "WH"}, Item: ledger.LineItem{ID: 4, Name: "Pen"}, Qty: 1000},
			{TransID: 12, BatchID: 6, DateTime: 20260103000000, Account: ledger.AccountRef{ID: 7, FullCode: "1~2"},
				Currency: usd, Amount: 100},
		},
		Totals: []ledger.AccountActivityTotal{{Currency: usd, Opening: 1000, Debit: 100, Credit: 250, Closing: 850, LineCount: 2}},
	}, nil, nil)
	var got accountActivityJSON
	decodeResult(t, env.call(ledgerpb.AccountActivityServiceGetAccountActivityMethod,
		`{"account_id":7,"date_from":20260101000000,"date_to":20261231235959,"exclude_subaccounts":true,"posted":"POSTED_FILTER_NO"}`),
		&got)
	if got.Account.ID != 7 || got.Account.FullCode != "1~2" || got.Account.Name != "Cash" || len(got.Lines) != 2 ||
		len(got.Totals) != 1 || len(got.Violations) != 0 {
		t.Fatalf("report = %+v", got)
	}
	l := got.Lines[0]
	if l.TransID != 11 || l.BatchID != 5 || l.DateTime != 20260102030405 || l.Operation.ID != string(ledger.General) ||
		!l.Posted || l.BatchNotes != "notes" || l.Account.ID != 7 || l.Account.FullCode != "1~2" || l.Currency.ID != "USD" ||
		l.Currency.Denom != 100 || l.Amount != -250 || l.Counterparty == nil || l.Counterparty.ID != 3 || l.Note != "line" ||
		l.Location == nil || l.Location.Code != "WH" || l.Item == nil || l.Item.Name != "Pen" || l.Qty != 1000 {
		t.Errorf("line = %+v", l)
	}
	if l = got.Lines[1]; l.Location != nil || l.Item != nil || (l.Counterparty != nil && l.Counterparty.ID != 0) {
		t.Errorf("line without refs = %+v", l)
	}
	if tot := got.Totals[0]; tot.Currency.ID != "USD" || tot.Opening != 1000 || tot.Debit != 100 || tot.Credit != 250 ||
		tot.Closing != 850 || tot.LineCount != 2 {
		t.Errorf("total = %+v", tot)
	}

	// Счет не задан - нарушение поля account_id, строк и итогов нет.
	mock.GetAccountActivityMock.Expect(minimock.AnyContext, ledger.AccountActivityFilter{}).
		Return(ledger.AccountActivityReport{}, []ledger.Violation{ledger.AccountActivityAccountRequired()}, nil)
	got = accountActivityJSON{}
	decodeResult(t, env.call(ledgerpb.AccountActivityServiceGetAccountActivityMethod, `{}`), &got)
	if len(got.Violations) != 1 || got.Violations[0].Field != "account_id" ||
		got.Violations[0].Key != "report.account_activity.error.account_required" || len(got.Lines) != 0 || len(got.Totals) != 0 {
		t.Errorf("violations = %+v", got)
	}

	// Ошибка БД - прикладная ошибка.
	mock.GetAccountActivityMock.Expect(minimock.AnyContext, ledger.AccountActivityFilter{}).
		Return(ledger.AccountActivityReport{}, nil, database.ErrNoDatabase)
	assertNoDatabase(t, env, map[string]string{ledgerpb.AccountActivityServiceGetAccountActivityMethod: `{}`})
}

// Пустой отчет: списки строк и итогов передаются пустыми, а не null.
func TestAccountActivityServiceEmptyLists(t *testing.T) {
	mock := NewAccountActivityShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterAccountActivityServiceServer(env.rpc, NewAccountActivityService(mock))
	mock.GetAccountActivityMock.Return(ledger.AccountActivityReport{Account: ledger.AccountRef{ID: 1}}, nil, nil)
	resp := env.call(ledgerpb.AccountActivityServiceGetAccountActivityMethod, `{"account_id":1}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"lines":[]`) || !strings.Contains(string(resp.Result), `"totals":[]`) {
		t.Errorf("result = %s, error = %+v", resp.Result, resp.Error)
	}
}
