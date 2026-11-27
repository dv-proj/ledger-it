package api

import (
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// accountMovementEnv - JSON-RPC сервер сервиса документа «Движение по счету» с моком оболочки.
type accountMovementEnv struct {
	*testEnv
	am *AccountMovementShellMock
}

func newAccountMovementEnv(t *testing.T) *accountMovementEnv {
	t.Helper()
	mock := NewAccountMovementShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterAccountMovementServiceServer(env.rpc, NewAccountMovementService(mock))
	return &accountMovementEnv{testEnv: env, am: mock}
}

type accountMovementJSON struct {
	ID            int64          `json:"id,string"`
	DateTime      int64          `json:"date_time,string"`
	Note          string         `json:"note"`
	Account       accountRefJSON `json:"account"`
	Currency      *currencyJSON  `json:"currency"`
	IncomeSum     int64          `json:"income_sum,string"`
	ExpenseSum    int64          `json:"expense_sum,string"`
	Saldo         int64          `json:"saldo,string"`
	LedgerBatchID int64          `json:"ledger_batch_id,string"`
	Posted        bool           `json:"posted"`
	Lines         []struct {
		ID           int64          `json:"id,string"`
		Account      accountRefJSON `json:"account"`
		Amount       int64          `json:"amount,string"`
		Counterparty *struct {
			ID       int64  `json:"id,string"`
			FullCode string `json:"full_code"`
		} `json:"counterparty"`
		Note string `json:"note"`
	} `json:"lines"`
}

type accountMovementResultJSON struct {
	AccountMovement *accountMovementJSON `json:"account_movement"`
	Violations      []struct {
		Field  string            `json:"field"`
		Key    string            `json:"key"`
		Params map[string]string `json:"params"`
	} `json:"violations"`
}

// storedAccountMovement - разнесенный документ по счету 4 (USD): приход 300 с корр. счета 8 с контрагентом, расход 120
// на счет 9 без контрагента.
func storedAccountMovement() ledger.AccountMovementTable {
	return ledger.AccountMovementTable{ID: 7, DateTime: 20260315123045, Note: "statement",
		Account: ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 4, FullCode: "1~20", Name: "Card"}, Currency: usd},
		BatchID: 5, Posted: true,
		Lines: []ledger.AccountMovementLine{
			{ID: 11, Account: ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 8, FullCode: "1~30", Name: "Bank"}, Currency: usd},
				Amount: 300, Counterparty: ledger.CounterpartyRef{ID: 2, FullCode: "P~F", Name: "Friend"}, Note: "in"},
			{ID: 12, Account: ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 9, FullCode: "5~1", Name: "Food"}, Currency: usd},
				Amount: -120}}}
}

const accountMovementInputJSON = `{"date_time":20260315123045,"note":"statement","account_id":4,` +
	`"lines":[{"account_id":8,"amount":300,"counterparty_id":2,"note":"in"},{"amount":-120}]}`

var wantAccountMovementInput = ledger.AccountMovementInput{DateTime: 20260315123045, Note: "statement", AccountID: 4,
	Lines: []ledger.AccountMovementLineInput{{AccountID: 8, Amount: 300, CounterpartyID: 2, Note: "in"}, {Amount: -120}}}

func decodeAccountMovementResult(t *testing.T, resp rpcResponse) accountMovementResultJSON {
	t.Helper()
	var got accountMovementResultJSON
	decodeResult(t, resp, &got)
	return got
}

func TestListAndGetAccountMovements(t *testing.T) {
	env := newAccountMovementEnv(t)
	env.am.ListAccountMovementsMock.Expect(minimock.AnyContext, ledger.AccountMovementFilter{DateFrom: 20260101000000, DateTo: 20261231235959,
		Account: 4, Posted: ledger.PostedNo, Number: "12"}).Return([]ledger.AccountMovementTable{storedAccountMovement()}, nil)
	var raw struct {
		AccountMovements []accountMovementJSON `json:"account_movements"`
	}
	decodeResult(t, env.call(ledgerpb.AccountMovementServiceListAccountMovementsMethod,
		`{"date_from":20260101000000,"date_to":20261231235959,"account_id":4,"posted":"POSTED_FILTER_NO","number":"12"}`), &raw)
	if len(raw.AccountMovements) != 1 {
		t.Fatalf("list = %+v", raw)
	}
	d := raw.AccountMovements[0]
	if d.ID != 7 || d.DateTime != 20260315123045 || d.Note != "statement" || d.Account != (accountRefJSON{4, "1~20", "Card"}) ||
		d.Currency == nil || d.Currency.ID != "USD" || d.IncomeSum != 300 || d.ExpenseSum != 120 || d.Saldo != 180 ||
		d.LedgerBatchID != 5 || !d.Posted || len(d.Lines) != 2 {
		t.Errorf("document = %+v", d)
	}
	l0, l1 := d.Lines[0], d.Lines[1]
	if l0.ID != 11 || l0.Account.ID != 8 || l0.Amount != 300 || l0.Counterparty == nil || l0.Counterparty.ID != 2 || l0.Note != "in" ||
		l1.Amount != -120 || (l1.Counterparty != nil && l1.Counterparty.ID != 0) {
		t.Errorf("lines = %+v", d.Lines)
	}

	env.am.GetAccountMovementMock.Expect(minimock.AnyContext, 7).Return(storedAccountMovement(), nil)
	var got accountMovementJSON
	decodeResult(t, env.call(ledgerpb.AccountMovementServiceGetAccountMovementMethod, `{"id":7}`), &got)
	if got.ID != 7 || len(got.Lines) != 2 || got.Saldo != 180 {
		t.Errorf("get = %+v", got)
	}
}

func TestCreateUpdateAccountMovementConvertRequest(t *testing.T) {
	env := newAccountMovementEnv(t)
	env.am.CreateAccountMovementMock.Expect(minimock.AnyContext, wantAccountMovementInput).Return(storedAccountMovement(), nil, nil)
	got := decodeAccountMovementResult(t, env.call(ledgerpb.AccountMovementServiceCreateAccountMovementMethod, accountMovementInputJSON))
	if got.AccountMovement == nil || got.AccountMovement.ID != 7 || len(got.Violations) != 0 {
		t.Errorf("create = %+v", got)
	}
	env.am.UpdateAccountMovementMock.Expect(minimock.AnyContext, 7, wantAccountMovementInput).Return(storedAccountMovement(), nil, nil)
	got = decodeAccountMovementResult(t, env.call(ledgerpb.AccountMovementServiceUpdateAccountMovementMethod,
		`{"id":7,"account_movement":`+accountMovementInputJSON+`}`))
	if got.AccountMovement == nil || got.AccountMovement.ID != 7 {
		t.Errorf("update = %+v", got)
	}
	resp := env.call(ledgerpb.AccountMovementServiceUpdateAccountMovementMethod, `{"id":7}`)
	if resp.Error == nil || resp.Error.Code != jsonrpc.CodeInvalidParams {
		t.Errorf("update without account_movement: %+v", resp.Error)
	}
}

func TestAccountMovementViolationsAndPosting(t *testing.T) {
	env := newAccountMovementEnv(t)
	env.am.CreateAccountMovementMock.Return(ledger.AccountMovementTable{},
		[]ledger.Violation{ledger.AccountMovementCurrencyMismatch(1, 9, "EUR", "USD")}, nil)
	got := decodeAccountMovementResult(t, env.call(ledgerpb.AccountMovementServiceCreateAccountMovementMethod, accountMovementInputJSON))
	if got.AccountMovement != nil || len(got.Violations) != 1 || got.Violations[0].Field != "lines[1].account_id" ||
		got.Violations[0].Key != ledger.KeyAccountMovementCurrencyMismatch || got.Violations[0].Params["header_currency"] != "USD" {
		t.Errorf("create violations = %+v", got)
	}
	env.am.PostAccountMovementMock.Expect(minimock.AnyContext, 7).Return(storedAccountMovement(), nil, nil)
	got = decodeAccountMovementResult(t, env.call(ledgerpb.AccountMovementServicePostAccountMovementMethod, `{"id":7}`))
	if got.AccountMovement == nil || !got.AccountMovement.Posted || got.AccountMovement.LedgerBatchID != 5 {
		t.Errorf("post = %+v", got)
	}
	env.am.UnpostAccountMovementMock.Expect(minimock.AnyContext, 7).Return(ledger.AccountMovementTable{},
		[]ledger.Violation{ledger.AccountMovementNotPosted(7)}, nil)
	got = decodeAccountMovementResult(t, env.call(ledgerpb.AccountMovementServiceUnpostAccountMovementMethod, `{"id":7}`))
	if got.AccountMovement != nil || len(got.Violations) != 1 || got.Violations[0].Field != "id" ||
		got.Violations[0].Key != ledger.KeyAccountMovementNotPosted {
		t.Errorf("unpost = %+v", got)
	}
	env.am.DeleteAccountMovementMock.Expect(minimock.AnyContext, 8).Return([]ledger.Violation{ledger.AccountMovementPosted(8)}, nil)
	resp := env.call(ledgerpb.AccountMovementServiceDeleteAccountMovementMethod, `{"id":8}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), ledger.KeyAccountMovementPosted) {
		t.Errorf("delete posted: %s, %+v", resp.Result, resp.Error)
	}
}

func TestAccountMovementErrors(t *testing.T) {
	env := newAccountMovementEnv(t)
	env.am.ListAccountMovementsMock.Return(nil, database.ErrNoDatabase)
	env.am.GetAccountMovementMock.Return(ledger.AccountMovementTable{}, database.ErrNoDatabase)
	env.am.CreateAccountMovementMock.Return(ledger.AccountMovementTable{}, nil, database.ErrNoDatabase)
	env.am.UpdateAccountMovementMock.Return(ledger.AccountMovementTable{}, nil, database.ErrNoDatabase)
	env.am.DeleteAccountMovementMock.Return(nil, database.ErrNoDatabase)
	env.am.PostAccountMovementMock.Return(ledger.AccountMovementTable{}, nil, database.ErrNoDatabase)
	env.am.UnpostAccountMovementMock.Return(ledger.AccountMovementTable{}, nil, database.ErrNoDatabase)
	for _, method := range []string{ledgerpb.AccountMovementServiceListAccountMovementsMethod,
		ledgerpb.AccountMovementServiceGetAccountMovementMethod, ledgerpb.AccountMovementServiceCreateAccountMovementMethod,
		ledgerpb.AccountMovementServiceUpdateAccountMovementMethod, ledgerpb.AccountMovementServiceDeleteAccountMovementMethod,
		ledgerpb.AccountMovementServicePostAccountMovementMethod, ledgerpb.AccountMovementServiceUnpostAccountMovementMethod} {
		resp := env.call(method, `{"id":5,"account_movement":{}}`)
		if resp.Error == nil || resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, "no database is open") {
			t.Errorf("%s: error = %+v", method, resp.Error)
		}
	}
}
