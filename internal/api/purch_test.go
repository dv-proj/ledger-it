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

// purchEnv - JSON-RPC сервер сервиса закупок с моком оболочки.
type purchEnv struct {
	*testEnv
	purch *PurchShellMock
}

func newPurchEnv(t *testing.T) *purchEnv {
	t.Helper()
	mock := NewPurchShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterPurchServiceServer(env.rpc, NewPurchService(mock))
	return &purchEnv{testEnv: env, purch: mock}
}

type purchResultJSON struct {
	PurchTable *struct {
		ID          int64  `json:"id,string"`
		DateTime    int64  `json:"date_time,string"`
		Note        string `json:"note"`
		AnalyticSet *struct {
			ID int64 `json:"id,string"`
		} `json:"analytic_set"`
		Location struct {
			ID   int64  `json:"id,string"`
			Code string `json:"code"`
		} `json:"location"`
		Account       accountRefJSON `json:"account"`
		Currency      *currencyJSON  `json:"currency"`
		AmountSum     int64          `json:"amount_sum,string"`
		LedgerBatchID int64          `json:"ledger_batch_id,string"`
		Posted        bool           `json:"posted"`
		// Счет склада, его валюта и сумма в ней.
		LocationAccount  accountRefJSON `json:"location_account"`
		LocationCurrency *currencyJSON  `json:"location_currency"`
		LocationAmount   int64          `json:"location_amount,string"`
		Lines            []struct {
			ID              int64          `json:"id,string"`
			Qty             int64          `json:"qty,string"`
			Amount          int64          `json:"amount,string"`
			Account         accountRefJSON `json:"account"`
			Currency        *currencyJSON  `json:"currency"`
			Expensed        bool           `json:"expensed"`
			ExpenseAccount  accountRefJSON `json:"expense_account"`
			ExpenseCurrency *currencyJSON  `json:"expense_currency"`
		} `json:"lines"`
	} `json:"purch_table"`
	Violations []struct {
		Field  string            `json:"field"`
		Key    string            `json:"key"`
		Params map[string]string `json:"params"`
	} `json:"violations"`
}

// storedPurch - сохраненная разнесенная закупка: шапка в EUR, склад со счетом в USD, товар группы "сразу в расход",
// счет расходов в USD.
func storedPurch() ledger.PurchTable {
	stock := ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 8, FullCode: "1~30", Name: "Stock"}, Currency: usd}
	return ledger.PurchTable{ID: 7, DateTime: 20260315123045, Note: "delivery",
		AnalyticSet: ledger.AnalyticSetRef{ID: 2, Code: "P~F", Name: "Friend"}, Location: ledger.LocationRef{ID: 3, Code: "MAIN", Name: "Main"},
		LocationAccount: stock, LocationAmount: 1100,
		Account:   ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 4, FullCode: "1~20", Name: "Bank"}, Currency: eur},
		AmountSum: 900, BatchID: 5, Posted: true,
		Lines: []ledger.PurchLine{{ID: 11, Item: ledger.LineItem{ID: 6, Name: "Goods", Unit: ledger.UnitRef{ID: 1, Code: "pcs", Denom: 1}},
			Qty: 2, Amount: 900, Account: stock,
			Expensed:       true,
			ExpenseAccount: ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 9, FullCode: "5~1", Name: "Costs"}, Currency: usd},
			AnalyticSet:    ledger.AnalyticSetRef{ID: 12, Code: "PRJ~1", Name: "Project"}}}}
}

const purchInputJSON = `{"date_time":20260315123045,"note":"delivery","analytic_set_id":2,"location_id":3,"account_id":4,` +
	`"location_amount":1100,"lines":[{"item_id":6,"qty":2,"amount":900,"expensed":true,"analytic_set_id":12},{"item_id":9,"qty":1}]}`

var wantPurchInput = ledger.PurchInput{DateTime: 20260315123045, Note: "delivery", AnalyticSetID: 2, LocationID: 3, AccountID: 4,
	LocationAmount: 1100, Lines: []ledger.PurchLineInput{{ItemID: 6, Qty: 2, Amount: 900, Expensed: true, AnalyticSetID: 12}, {ItemID: 9, Qty: 1}}}

func TestListPurchTables(t *testing.T) {
	env := newPurchEnv(t)
	draft := storedPurch()
	draft.ID, draft.AnalyticSet, draft.BatchID, draft.Posted, draft.Lines, draft.Account = 8, ledger.AnalyticSetRef{}, 0, false, nil, ledger.InventAccount{}
	draft.LocationAccount = ledger.InventAccount{}
	env.purch.ListPurchTablesMock.Expect(minimock.AnyContext, ledger.PurchFilter{DateFrom: 20260101000000, DateTo: 20261231235959,
		AnalyticSet: 2, Location: 3, Posted: ledger.PostedYes, Number: "12"}).Return([]ledger.PurchTable{storedPurch(), draft}, nil)
	var raw struct {
		PurchTables []struct {
			ID          int64 `json:"id,string"`
			AnalyticSet *struct {
				ID   int64  `json:"id,string"`
				Code string `json:"code"`
			} `json:"analytic_set"`
			Location struct {
				ID   int64  `json:"id,string"`
				Code string `json:"code"`
			} `json:"location"`
			Account          accountRefJSON `json:"account"`
			Currency         *currencyJSON  `json:"currency"`
			AmountSum        int64          `json:"amount_sum,string"`
			LedgerBatchID    int64          `json:"ledger_batch_id,string"`
			Posted           bool           `json:"posted"`
			LocationAccount  accountRefJSON `json:"location_account"`
			LocationCurrency *currencyJSON  `json:"location_currency"`
			LocationAmount   int64          `json:"location_amount,string"`
			Lines            []struct {
				ID   int64 `json:"id,string"`
				Item struct {
					ID int64 `json:"id,string"`
				} `json:"item"`
				Qty             int64          `json:"qty,string"`
				Amount          int64          `json:"amount,string"`
				Account         accountRefJSON `json:"account"`
				Currency        *currencyJSON  `json:"currency"`
				Expensed        bool           `json:"expensed"`
				ExpenseAccount  accountRefJSON `json:"expense_account"`
				ExpenseCurrency *currencyJSON  `json:"expense_currency"`
				AnalyticSet     *struct {
					ID   int64  `json:"id,string"`
					Code string `json:"code"`
				} `json:"analytic_set"`
			} `json:"lines"`
		} `json:"purch_tables"`
	}
	decodeResult(t, env.call(ledgerpb.PurchServiceListPurchTablesMethod,
		`{"date_from":20260101000000,"date_to":20261231235959,"analytic_set_id":2,"location_id":3,"posted":"POSTED_FILTER_YES","number":"12"}`), &raw)
	if len(raw.PurchTables) != 2 {
		t.Fatalf("list = %+v", raw)
	}
	p := raw.PurchTables[0]
	if p.ID != 7 || p.AnalyticSet == nil || p.AnalyticSet.Code != "P~F" || p.Location.ID != 3 || p.Location.Code != "MAIN" ||
		p.Account != (accountRefJSON{4, "1~20", "Bank"}) || p.Currency == nil || p.Currency.ID != "EUR" || p.AmountSum != 900 ||
		p.LedgerBatchID != 5 || !p.Posted || len(p.Lines) != 1 || p.LocationAccount != (accountRefJSON{8, "1~30", "Stock"}) ||
		p.LocationCurrency == nil || p.LocationCurrency.ID != "USD" || p.LocationAmount != 1100 {
		t.Errorf("purch = %+v", p)
	}
	l := p.Lines[0]
	if l.ID != 11 || l.Qty != 2 || l.Amount != 900 || l.Account.ID != 8 || l.Currency == nil || l.Currency.ID != "USD" ||
		!l.Expensed || l.ExpenseAccount != (accountRefJSON{9, "5~1", "Costs"}) || l.ExpenseCurrency == nil || l.ExpenseCurrency.ID != "USD" ||
		l.AnalyticSet == nil || l.AnalyticSet.ID != 12 || l.AnalyticSet.Code != "PRJ~1" {
		t.Errorf("line = %+v", l)
	}
	d := raw.PurchTables[1]
	if d.Posted || d.LedgerBatchID != 0 || d.AnalyticSet != nil || d.Account.ID != 0 || d.Currency != nil || len(d.Lines) != 0 ||
		d.LocationAccount.ID != 0 || d.LocationCurrency != nil {
		t.Errorf("draft = %+v", d)
	}
}

// Значения по умолчанию: признаки строк от оболочки в порядке запроса.
func TestResolvePurchDefaults(t *testing.T) {
	env := newPurchEnv(t)
	env.purch.ResolvePurchDefaultsMock.Expect(minimock.AnyContext, []ledger.ItemID{6, 9}).Return(ledger.PurchDefaults{
		Items: []ledger.PurchItemDefault{{Item: 6, ExpenseOnPurchase: true}, {Item: 9}}}, nil)
	var got struct {
		Items []struct {
			ItemID int64 `json:"item_id,string"`
			// ExpenseOnPurchase - признак группы по умолчанию для новой строки.
			ExpenseOnPurchase bool `json:"expense_on_purchase"`
		} `json:"items"`
	}
	decodeResult(t, env.call(ledgerpb.PurchServiceResolvePurchDefaultsMethod, `{"item_ids":[6,9]}`), &got)
	if len(got.Items) != 2 ||
		got.Items[0].ItemID != 6 || !got.Items[0].ExpenseOnPurchase || got.Items[1].ExpenseOnPurchase || got.Items[1].ItemID != 9 {
		t.Errorf("defaults = %+v", got)
	}
}

func decodePurchResult(t *testing.T, resp rpcResponse) purchResultJSON {
	t.Helper()
	var got purchResultJSON
	decodeResult(t, resp, &got)
	return got
}

func TestCreateAndUpdatePurchTableConvertRequest(t *testing.T) {
	env := newPurchEnv(t)
	env.purch.CreatePurchTableMock.Expect(minimock.AnyContext, wantPurchInput).Return(storedPurch(), nil, nil)
	got := decodePurchResult(t, env.call(ledgerpb.PurchServiceCreatePurchTableMethod, purchInputJSON))
	if got.PurchTable == nil || got.PurchTable.ID != 7 || len(got.Violations) != 0 {
		t.Errorf("create = %+v", got)
	}
	env.purch.UpdatePurchTableMock.Expect(minimock.AnyContext, 7, wantPurchInput).Return(storedPurch(), nil, nil)
	got = decodePurchResult(t, env.call(ledgerpb.PurchServiceUpdatePurchTableMethod, `{"id":7,"purch_table":`+purchInputJSON+`}`))
	if got.PurchTable == nil || got.PurchTable.ID != 7 {
		t.Errorf("update = %+v", got)
	}
	// Изменение без закупки - ошибка параметров.
	resp := env.call(ledgerpb.PurchServiceUpdatePurchTableMethod, `{"id":7}`)
	if resp.Error == nil || resp.Error.Code != jsonrpc.CodeInvalidParams {
		t.Errorf("update without purch_table: %+v", resp.Error)
	}
}

func TestPurchViolationsAreReturnedInResult(t *testing.T) {
	env := newPurchEnv(t)
	post := ledger.PurchAccountsSame("location_id", 4)
	post.Params[ledger.ParamPurchField] = "location_id"
	env.purch.CreatePurchTableMock.Return(ledger.PurchTable{}, []ledger.Violation{ledger.PurchLocationUnknown(3), ledger.PurchItemUnknown(1, 9)}, nil)
	env.purch.PostPurchTableMock.Expect(minimock.AnyContext, 7).Return(ledger.PurchTable{}, []ledger.Violation{post}, nil)
	env.purch.UnpostPurchTableMock.Expect(minimock.AnyContext, 7).Return(ledger.PurchTable{}, []ledger.Violation{ledger.PurchNotPosted(7)}, nil)
	got := decodePurchResult(t, env.call(ledgerpb.PurchServiceCreatePurchTableMethod, purchInputJSON))
	if got.PurchTable != nil || len(got.Violations) != 2 || got.Violations[0].Field != "location_id" ||
		got.Violations[0].Key != "error.purch_location_unknown" || got.Violations[0].Params["id"] != "3" ||
		got.Violations[1].Field != "lines[1].item_id" || got.Violations[1].Key != "error.purch_item_unknown" {
		t.Errorf("create violations = %+v", got)
	}
	got = decodePurchResult(t, env.call(ledgerpb.PurchServicePostPurchTableMethod, `{"id":7}`))
	if got.PurchTable != nil || len(got.Violations) != 1 || got.Violations[0].Key != "error.purch_accounts_same" ||
		got.Violations[0].Params["purch_field"] != "location_id" {
		t.Errorf("post violations = %+v", got)
	}
	got = decodePurchResult(t, env.call(ledgerpb.PurchServiceUnpostPurchTableMethod, `{"id":7}`))
	if got.PurchTable != nil || len(got.Violations) != 1 || got.Violations[0].Field != "id" || got.Violations[0].Key != "error.purch_not_posted" {
		t.Errorf("unpost violations = %+v", got)
	}
}

func TestPostUnpostDeletePurchTable(t *testing.T) {
	env := newPurchEnv(t)
	posted := storedPurch()
	env.purch.PostPurchTableMock.Expect(minimock.AnyContext, 7).Return(posted, nil, nil)
	got := decodePurchResult(t, env.call(ledgerpb.PurchServicePostPurchTableMethod, `{"id":7}`))
	if got.PurchTable == nil || !got.PurchTable.Posted || got.PurchTable.LedgerBatchID != 5 || len(got.Violations) != 0 {
		t.Errorf("post = %+v", got)
	}
	posted.Posted, posted.BatchID = false, 0
	env.purch.UnpostPurchTableMock.Expect(minimock.AnyContext, 7).Return(posted, nil, nil)
	got = decodePurchResult(t, env.call(ledgerpb.PurchServiceUnpostPurchTableMethod, `{"id":7}`))
	if got.PurchTable == nil || got.PurchTable.Posted || got.PurchTable.LedgerBatchID != 0 {
		t.Errorf("unpost = %+v", got)
	}
	env.purch.DeletePurchTableMock.Expect(minimock.AnyContext, 7).Return(nil, nil)
	resp := env.call(ledgerpb.PurchServiceDeletePurchTableMethod, `{"id":7}`)
	if resp.Error != nil || strings.Contains(string(resp.Result), "key") {
		t.Errorf("delete: %s, %+v", resp.Result, resp.Error)
	}
	env.purch.DeletePurchTableMock.Expect(minimock.AnyContext, 8).Return([]ledger.Violation{ledger.PurchPosted(8)}, nil)
	resp = env.call(ledgerpb.PurchServiceDeletePurchTableMethod, `{"id":8}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), "error.purch_posted") {
		t.Errorf("delete posted: %s, %+v", resp.Result, resp.Error)
	}
}

func TestPurchErrors(t *testing.T) {
	env := newPurchEnv(t)
	env.purch.ListPurchTablesMock.Return(nil, database.ErrNoDatabase)
	env.purch.ResolvePurchDefaultsMock.Return(ledger.PurchDefaults{}, database.ErrNoDatabase)
	env.purch.CreatePurchTableMock.Return(ledger.PurchTable{}, nil, database.ErrNoDatabase)
	env.purch.UpdatePurchTableMock.Return(ledger.PurchTable{}, nil, database.ErrNoDatabase)
	env.purch.DeletePurchTableMock.Return(nil, database.ErrNoDatabase)
	env.purch.PostPurchTableMock.Return(ledger.PurchTable{}, nil, database.ErrNoDatabase)
	env.purch.UnpostPurchTableMock.Return(ledger.PurchTable{}, nil, database.ErrNoDatabase)
	for _, method := range []string{ledgerpb.PurchServiceListPurchTablesMethod, ledgerpb.PurchServiceResolvePurchDefaultsMethod,
		ledgerpb.PurchServiceCreatePurchTableMethod, ledgerpb.PurchServiceUpdatePurchTableMethod, ledgerpb.PurchServiceDeletePurchTableMethod,
		ledgerpb.PurchServicePostPurchTableMethod, ledgerpb.PurchServiceUnpostPurchTableMethod} {
		resp := env.call(method, `{"id":5,"purch_table":{}}`)
		if resp.Error == nil || resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, "no database is open") {
			t.Errorf("%s: error = %+v", method, resp.Error)
		}
	}
}
