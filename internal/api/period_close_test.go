package api

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// periodCloseEnv - JSON-RPC сервер сервиса закрытия периода с моком оболочки.
type periodCloseEnv struct {
	*testEnv
	pc *PeriodCloseShellMock
}

func newPeriodCloseEnv(t *testing.T) *periodCloseEnv {
	t.Helper()
	mock := NewPeriodCloseShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterPeriodCloseServiceServer(env.rpc, NewPeriodCloseService(mock))
	return &periodCloseEnv{testEnv: env, pc: mock}
}

type periodCloseTotalJSON struct {
	Currency currencyJSON `json:"currency"`
	Income   int64        `json:"income,string"`
	Expense  int64        `json:"expense,string"`
	Result   int64        `json:"result,string"`
}

type periodCloseJSON struct {
	ID            int64                  `json:"id,string"`
	CloseDate     int64                  `json:"close_date,string"`
	LedgerBatchID int64                  `json:"ledger_batch_id,string"`
	CreatedAt     int64                  `json:"created_at,string"`
	Note          string                 `json:"note"`
	Totals        []periodCloseTotalJSON `json:"totals"`
}

type violationJSON struct {
	Field  string            `json:"field"`
	Key    string            `json:"key"`
	Params map[string]string `json:"params"`
}

var (
	pcUSD   = ledger.Currency{ID: "USD", Symbol: "$", Name: "US Dollar", Denom: 100}
	pcClose = ledger.PeriodClose{ID: 3, CloseDate: 20261031, BatchID: 70, CreatedAt: 20261127120000, Note: "Oct",
		Totals: []ledger.PeriodCloseTotal{{Currency: pcUSD, Income: 1530, Expense: 201, Result: 1329}}}
)

func (e *periodCloseEnv) result(method, params string, dst any) {
	e.t.Helper()
	resp := e.call(method, params)
	if resp.Error != nil {
		e.t.Fatalf("%s: error = %+v", method, resp.Error)
	}
	if err := json.Unmarshal(resp.Result, dst); err != nil {
		e.t.Fatalf("%s: %v in %s", method, err, resp.Result)
	}
}

func TestListPeriodCloses(t *testing.T) {
	env := newPeriodCloseEnv(t)
	env.pc.ListPeriodClosesMock.Expect(minimock.AnyContext).
		Return(ledger.PeriodCloseList{Closes: []ledger.PeriodClose{pcClose}, ClosedThrough: 20261031}, nil)
	var got struct {
		PeriodCloses  []periodCloseJSON `json:"period_closes"`
		ClosedThrough int64             `json:"closed_through,string"`
	}
	env.result(ledgerpb.PeriodCloseServiceListPeriodClosesMethod, `{}`, &got)
	want := periodCloseJSON{ID: 3, CloseDate: 20261031, LedgerBatchID: 70, CreatedAt: 20261127120000, Note: "Oct",
		Totals: []periodCloseTotalJSON{{Currency: currencyJSON{ID: "USD", Symbol: "$", Name: "US Dollar", Denom: 100},
			Income: 1530, Expense: 201, Result: 1329}}}
	if got.ClosedThrough != 20261031 || len(got.PeriodCloses) != 1 || !reflect.DeepEqual(got.PeriodCloses[0], want) {
		t.Errorf("list = %+v", got)
	}
}

func TestPreviewPeriodCloseConvertsInput(t *testing.T) {
	env := newPeriodCloseEnv(t)
	in := ledger.PeriodCloseInput{CloseDate: 20261031, IncomeAccount: 4, ExpenseAccount: 17, Note: "n"}
	env.pc.PreviewPeriodCloseMock.Expect(minimock.AnyContext, in).Return(ledger.PeriodClosePreview{CloseDate: 20261031,
		IncomeAccount: ledger.AccountRef{ID: 4, FullCode: "3~1", Name: "R"},
		Lines: []ledger.PeriodCloseLine{{Account: ledger.AccountRef{ID: 9, FullCode: "4~S"}, Currency: pcUSD, Amount: 1000,
			Counterparty: ledger.CounterpartyRef{ID: 2, FullCode: "A"}},
			{Account: ledger.AccountRef{FullCode: "3~1~USD", Name: "USD"}, Currency: pcUSD, Amount: -1000, NewAccount: true}},
		Totals:     pcClose.Totals,
		Violations: []ledger.Violation{ledger.PeriodCloseNone()},
		Warnings:   []ledger.Violation{ledger.PeriodCloseDrafts(ledger.PeriodCloseDocBatch, 2)}}, nil)
	var got struct {
		CloseDate      int64          `json:"close_date,string"`
		IncomeAccount  accountRefJSON `json:"income_account"`
		ExpenseAccount accountRefJSON `json:"expense_account"`
		Lines          []struct {
			Account      accountRefJSON `json:"account"`
			Counterparty struct {
				ID int64 `json:"id,string"`
			} `json:"counterparty"`
			Currency   currencyJSON `json:"currency"`
			Amount     int64        `json:"amount,string"`
			NewAccount bool         `json:"new_account"`
		} `json:"lines"`
		Totals     []periodCloseTotalJSON `json:"totals"`
		Violations []violationJSON        `json:"violations"`
		Warnings   []violationJSON        `json:"warnings"`
	}
	env.result(ledgerpb.PeriodCloseServicePreviewPeriodCloseMethod,
		`{"close_date":"20261031","note":"n","income_account_id":"4","expense_account_id":"17"}`, &got)
	if got.CloseDate != 20261031 || got.IncomeAccount.FullCode != "3~1" || got.ExpenseAccount.ID != 0 || len(got.Lines) != 2 ||
		got.Lines[0].Amount != 1000 || got.Lines[0].NewAccount || got.Lines[0].Counterparty.ID != 2 ||
		got.Lines[0].Currency.ID != "USD" || !got.Lines[1].NewAccount || got.Lines[1].Account.ID != 0 ||
		got.Lines[1].Account.FullCode != "3~1~USD" || len(got.Totals) != 1 ||
		len(got.Violations) != 1 || got.Violations[0].Key != ledger.KeyPeriodCloseNone || len(got.Warnings) != 1 ||
		got.Warnings[0].Key != "error.period_close_drafts_batch" || got.Warnings[0].Params["count"] != "2" {
		t.Errorf("preview = %+v", got)
	}
}

func TestClosePeriodResult(t *testing.T) {
	env := newPeriodCloseEnv(t)
	env.pc.ClosePeriodMock.When(minimock.AnyContext, ledger.PeriodCloseInput{CloseDate: 20261031}).
		Then(pcClose, nil, nil)
	env.pc.ClosePeriodMock.When(minimock.AnyContext, ledger.PeriodCloseInput{CloseDate: 20261201}).
		Then(ledger.PeriodClose{}, []ledger.Violation{{Field: "close_date", Key: ledger.KeyPeriodCloseDateInFuture}}, nil)
	var got struct {
		PeriodClose *periodCloseJSON `json:"period_close"`
		Violations  []violationJSON  `json:"violations"`
	}
	env.result(ledgerpb.PeriodCloseServiceClosePeriodMethod, `{"close_date":"20261031"}`, &got)
	if got.PeriodClose == nil || got.PeriodClose.ID != 3 || len(got.Violations) != 0 {
		t.Errorf("close = %+v", got)
	}
	got.PeriodClose = nil
	env.result(ledgerpb.PeriodCloseServiceClosePeriodMethod, `{"close_date":"20261201"}`, &got)
	if got.PeriodClose != nil || len(got.Violations) != 1 || got.Violations[0].Field != "close_date" {
		t.Errorf("close with violations = %+v", got)
	}
}

func TestReopenLastPeriodResult(t *testing.T) {
	env := newPeriodCloseEnv(t)
	env.pc.ReopenLastPeriodMock.Expect(minimock.AnyContext).Return([]ledger.Violation{ledger.PeriodCloseNone()}, nil)
	var got struct {
		Violations []violationJSON `json:"violations"`
	}
	env.result(ledgerpb.PeriodCloseServiceReopenLastPeriodMethod, `{}`, &got)
	if len(got.Violations) != 1 || got.Violations[0].Key != ledger.KeyPeriodCloseNone {
		t.Errorf("reopen = %+v", got)
	}
}

func TestPeriodCloseShellError(t *testing.T) {
	env := newPeriodCloseEnv(t)
	env.pc.ListPeriodClosesMock.Expect(minimock.AnyContext).Return(ledger.PeriodCloseList{}, errors.New("no database is open"))
	if resp := env.call(ledgerpb.PeriodCloseServiceListPeriodClosesMethod, `{}`); resp.Error == nil ||
		!strings.Contains(resp.Error.Message, "no database is open") {
		t.Errorf("error = %+v", resp.Error)
	}
}
