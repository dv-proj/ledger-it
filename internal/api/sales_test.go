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

// salesEnv - JSON-RPC сервер сервиса продаж с моком оболочки.
type salesEnv struct {
	*testEnv
	sales *SalesShellMock
}

func newSalesEnv(t *testing.T) *salesEnv {
	t.Helper()
	mock := NewSalesShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterSalesServiceServer(env.rpc, NewSalesService(mock))
	return &salesEnv{testEnv: env, sales: mock}
}

// salesTableJSON - продажа в ответах API.
type salesTableJSON struct {
	ID           int64 `json:"id,string"`
	Counterparty *struct {
		ID       int64  `json:"id,string"`
		FullCode string `json:"full_code"`
	} `json:"counterparty"`
	Location struct {
		ID   int64  `json:"id,string"`
		Code string `json:"code"`
	} `json:"location"`
	Account       accountRefJSON `json:"account"`
	Currency      *currencyJSON  `json:"currency"`
	AmountSum     int64          `json:"amount_sum,string"`
	LedgerBatchID int64          `json:"ledger_batch_id,string"`
	Posted        bool           `json:"posted"`
	Lines         []struct {
		ID              int64          `json:"id,string"`
		Qty             int64          `json:"qty,string"`
		Amount          int64          `json:"amount,string"`
		Account         accountRefJSON `json:"account"`
		Currency        *currencyJSON  `json:"currency"`
		Cost            int64          `json:"cost,string"`
		StockAccount    accountRefJSON `json:"stock_account"`
		StockCurrency   *currencyJSON  `json:"stock_currency"`
		ExpenseAccount  accountRefJSON `json:"expense_account"`
		ExpenseCurrency *currencyJSON  `json:"expense_currency"`
	} `json:"lines"`
}

type salesResultJSON struct {
	SalesTable *salesTableJSON `json:"sales_table"`
	Violations []struct {
		Field  string            `json:"field"`
		Key    string            `json:"key"`
		Params map[string]string `json:"params"`
	} `json:"violations"`
}

func decodeSalesResult(t *testing.T, resp rpcResponse) salesResultJSON {
	t.Helper()
	var got salesResultJSON
	decodeResult(t, resp, &got)
	return got
}

// storedSales - сохраненная разнесенная продажа: выручка 10.00 USD на счет дохода, себестоимость 6.00 EUR со счета остатка.
func storedSales() ledger.SalesTable {
	return ledger.SalesTable{ID: 7, DateTime: 20260315123045, Note: "shipment",
		Counterparty: ledger.CounterpartyRef{ID: 2, FullCode: "P~F", Name: "Friend"}, Location: ledger.LocationRef{ID: 3, Code: "MAIN", Name: "Main"},
		Account:   ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 4, FullCode: "1~20", Name: "Bank"}, Currency: usd},
		AmountSum: 1000, BatchID: 5, Posted: true,
		Lines: []ledger.SalesLine{{ID: 11, Item: ledger.LineItem{ID: 6, Name: "Goods", Unit: ledger.UnitRef{ID: 1, Code: "pcs", Denom: 1}},
			Qty: 2, Amount: 1000, Account: ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 8, FullCode: "4~1", Name: "Income"}, Currency: usd},
			Cost:           600,
			StockAccount:   ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 9, FullCode: "1~30", Name: "Stock"}, Currency: eur},
			ExpenseAccount: ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 10, FullCode: "5~1", Name: "Costs"}, Currency: eur}}}}
}

const salesInputJSON = `{"date_time":20260315123045,"note":"shipment","counterparty_id":2,"location_id":3,"account_id":4,"amount_sum":1000,` +
	`"lines":[{"item_id":6,"qty":2,"amount":1000,"cost":600,"account_id":8,"stock_account_id":9},{"item_id":9,"qty":1}]}`

var wantSalesInput = ledger.SalesInput{DateTime: 20260315123045, Note: "shipment", CounterpartyID: 2, LocationID: 3, AccountID: 4, AmountSum: 1000,
	Lines: []ledger.SalesLineInput{{ItemID: 6, Qty: 2, Amount: 1000, Cost: 600, AccountID: 8, StockAccountID: 9}, {ItemID: 9, Qty: 1}}}

func TestListSalesTables(t *testing.T) {
	env := newSalesEnv(t)
	draft := storedSales()
	draft.ID, draft.Counterparty, draft.BatchID, draft.Posted, draft.Lines, draft.Account = 8, ledger.CounterpartyRef{}, 0, false, nil, ledger.InventAccount{}
	env.sales.ListSalesTablesMock.Expect(minimock.AnyContext, ledger.SalesFilter{DateFrom: 20260101000000, DateTo: 20261231235959,
		Counterparty: 2, Location: 3, Posted: ledger.PostedNo, Number: "12"}).Return([]ledger.SalesTable{storedSales(), draft}, nil)
	var list struct {
		SalesTables []salesTableJSON `json:"sales_tables"`
	}
	decodeResult(t, env.call(ledgerpb.SalesServiceListSalesTablesMethod,
		`{"date_from":20260101000000,"date_to":20261231235959,"counterparty_id":2,"location_id":3,"posted":"POSTED_FILTER_NO","number":"12"}`), &list)
	if len(list.SalesTables) != 2 {
		t.Fatalf("list = %+v", list)
	}
	s := list.SalesTables[0]
	if s.ID != 7 || s.Counterparty == nil || s.Counterparty.FullCode != "P~F" || s.Location.Code != "MAIN" ||
		s.Account != (accountRefJSON{4, "1~20", "Bank"}) || s.Currency == nil || s.Currency.ID != "USD" || s.AmountSum != 1000 ||
		s.LedgerBatchID != 5 || !s.Posted || len(s.Lines) != 1 {
		t.Errorf("sales = %+v", s)
	}
	l := s.Lines[0]
	if l.ID != 11 || l.Qty != 2 || l.Amount != 1000 || l.Account.ID != 8 || l.Currency == nil || l.Currency.ID != "USD" || l.Cost != 600 ||
		l.StockAccount != (accountRefJSON{9, "1~30", "Stock"}) || l.StockCurrency == nil || l.StockCurrency.ID != "EUR" ||
		l.ExpenseAccount.ID != 10 || l.ExpenseCurrency == nil || l.ExpenseCurrency.ID != "EUR" {
		t.Errorf("line = %+v", l)
	}
	d := list.SalesTables[1]
	if d.Posted || d.LedgerBatchID != 0 || d.Counterparty != nil || d.Account.ID != 0 || d.Currency != nil || len(d.Lines) != 0 {
		t.Errorf("draft = %+v", d)
	}
}

func TestResolveSalesDefaults(t *testing.T) {
	env := newSalesEnv(t)
	env.sales.ResolveSalesDefaultsMock.Expect(minimock.AnyContext, 2, 3, []ledger.SalesDefaultsItem{{Item: 6, Qty: 2}, {Item: 9, Qty: 1}}).
		Return(ledger.SalesDefaults{
			Account: ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 4, FullCode: "1~20", Name: "Bank"}, Currency: usd},
			Items: []ledger.SalesItemDefault{{Item: 6, Cost: 600,
				IncomeAccount: ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 11, FullCode: "4~1", Name: "Sales"}, Currency: usd},
				StockAccount:  ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 9, FullCode: "1~30", Name: "Stock"}, Currency: eur}},
				{Item: 9}}}, nil)
	var got struct {
		Account  accountRefJSON `json:"account"`
		Currency *currencyJSON  `json:"currency"`
		Items    []struct {
			ItemID         int64          `json:"item_id,string"`
			StockAccount   accountRefJSON `json:"stock_account"`
			StockCurrency  *currencyJSON  `json:"stock_currency"`
			Cost           int64          `json:"cost,string"`
			IncomeAccount  accountRefJSON `json:"income_account"`
			IncomeCurrency *currencyJSON  `json:"income_currency"`
		} `json:"items"`
	}
	decodeResult(t, env.call(ledgerpb.SalesServiceResolveSalesDefaultsMethod,
		`{"counterparty_id":2,"location_id":3,"items":[{"item_id":6,"qty":2},{"item_id":9,"qty":1}]}`), &got)
	if got.Account.ID != 4 || got.Currency == nil || got.Currency.ID != "USD" || len(got.Items) != 2 ||
		got.Items[0].ItemID != 6 || got.Items[0].StockAccount.ID != 9 || got.Items[0].StockCurrency == nil ||
		got.Items[0].StockCurrency.ID != "EUR" || got.Items[0].Cost != 600 ||
		got.Items[0].IncomeAccount != (accountRefJSON{11, "4~1", "Sales"}) || got.Items[0].IncomeCurrency == nil || got.Items[0].IncomeCurrency.ID != "USD" ||
		got.Items[1].IncomeAccount.ID != 0 || got.Items[1].IncomeCurrency != nil ||
		got.Items[1].ItemID != 9 || got.Items[1].StockAccount.ID != 0 || got.Items[1].StockCurrency != nil || got.Items[1].Cost != 0 {
		t.Errorf("defaults = %+v", got)
	}
}

func TestCreateAndUpdateSalesTableConvertRequest(t *testing.T) {
	env := newSalesEnv(t)
	env.sales.CreateSalesTableMock.Expect(minimock.AnyContext, wantSalesInput).Return(storedSales(), nil, nil)
	got := decodeSalesResult(t, env.call(ledgerpb.SalesServiceCreateSalesTableMethod, salesInputJSON))
	if got.SalesTable == nil || got.SalesTable.ID != 7 || len(got.Violations) != 0 {
		t.Errorf("create = %+v", got)
	}
	env.sales.UpdateSalesTableMock.Expect(minimock.AnyContext, 7, wantSalesInput).Return(storedSales(), nil, nil)
	got = decodeSalesResult(t, env.call(ledgerpb.SalesServiceUpdateSalesTableMethod, `{"id":7,"sales_table":`+salesInputJSON+`}`))
	if got.SalesTable == nil || got.SalesTable.ID != 7 {
		t.Errorf("update = %+v", got)
	}
	// Изменение без продажи - ошибка параметров.
	resp := env.call(ledgerpb.SalesServiceUpdateSalesTableMethod, `{"id":7}`)
	if resp.Error == nil || resp.Error.Code != jsonrpc.CodeInvalidParams {
		t.Errorf("update without sales_table: %+v", resp.Error)
	}
}

func TestSalesViolationsAreReturnedInResult(t *testing.T) {
	env := newSalesEnv(t)
	post := ledger.SalesAccountsSame(0, 4)
	post.Params[ledger.ParamSalesField] = "lines[0].account_id"
	env.sales.CreateSalesTableMock.Return(ledger.SalesTable{}, []ledger.Violation{ledger.SalesServiceStock(ledger.LineCostField(1), 1),
		ledger.SalesStockAccountRequired(0)}, nil)
	env.sales.PostSalesTableMock.Expect(minimock.AnyContext, 7).Return(ledger.SalesTable{}, []ledger.Violation{post}, nil)
	env.sales.UnpostSalesTableMock.Expect(minimock.AnyContext, 7).Return(ledger.SalesTable{}, []ledger.Violation{ledger.SalesNotPosted(7)}, nil)
	got := decodeSalesResult(t, env.call(ledgerpb.SalesServiceCreateSalesTableMethod, salesInputJSON))
	if got.SalesTable != nil || len(got.Violations) != 2 || got.Violations[0].Field != "lines[1].cost" ||
		got.Violations[0].Key != "error.sales_service_stock" || got.Violations[1].Field != "lines[0].stock_account_id" ||
		got.Violations[1].Key != "error.sales_stock_account_required" {
		t.Errorf("create violations = %+v", got)
	}
	got = decodeSalesResult(t, env.call(ledgerpb.SalesServicePostSalesTableMethod, `{"id":7}`))
	if got.SalesTable != nil || len(got.Violations) != 1 || got.Violations[0].Key != "error.sales_accounts_same" ||
		got.Violations[0].Params["sales_field"] != "lines[0].account_id" {
		t.Errorf("post violations = %+v", got)
	}
	got = decodeSalesResult(t, env.call(ledgerpb.SalesServiceUnpostSalesTableMethod, `{"id":7}`))
	if got.SalesTable != nil || len(got.Violations) != 1 || got.Violations[0].Field != "id" || got.Violations[0].Key != "error.sales_not_posted" {
		t.Errorf("unpost violations = %+v", got)
	}
}

func TestPostUnpostDeleteSalesTable(t *testing.T) {
	env := newSalesEnv(t)
	posted := storedSales()
	env.sales.PostSalesTableMock.Expect(minimock.AnyContext, 7).Return(posted, nil, nil)
	got := decodeSalesResult(t, env.call(ledgerpb.SalesServicePostSalesTableMethod, `{"id":7}`))
	if got.SalesTable == nil || !got.SalesTable.Posted || got.SalesTable.LedgerBatchID != 5 || len(got.Violations) != 0 {
		t.Errorf("post = %+v", got)
	}
	posted.Posted, posted.BatchID = false, 0
	env.sales.UnpostSalesTableMock.Expect(minimock.AnyContext, 7).Return(posted, nil, nil)
	got = decodeSalesResult(t, env.call(ledgerpb.SalesServiceUnpostSalesTableMethod, `{"id":7}`))
	if got.SalesTable == nil || got.SalesTable.Posted || got.SalesTable.LedgerBatchID != 0 {
		t.Errorf("unpost = %+v", got)
	}
	env.sales.DeleteSalesTableMock.Expect(minimock.AnyContext, 7).Return(nil, nil)
	resp := env.call(ledgerpb.SalesServiceDeleteSalesTableMethod, `{"id":7}`)
	if resp.Error != nil || strings.Contains(string(resp.Result), "key") {
		t.Errorf("delete: %s, %+v", resp.Result, resp.Error)
	}
	env.sales.DeleteSalesTableMock.Expect(minimock.AnyContext, 8).Return([]ledger.Violation{ledger.SalesPosted(8)}, nil)
	resp = env.call(ledgerpb.SalesServiceDeleteSalesTableMethod, `{"id":8}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), "error.sales_posted") {
		t.Errorf("delete posted: %s, %+v", resp.Result, resp.Error)
	}
}

func TestSalesErrors(t *testing.T) {
	env := newSalesEnv(t)
	env.sales.ListSalesTablesMock.Return(nil, database.ErrNoDatabase)
	env.sales.ResolveSalesDefaultsMock.Return(ledger.SalesDefaults{}, database.ErrNoDatabase)
	env.sales.CreateSalesTableMock.Return(ledger.SalesTable{}, nil, database.ErrNoDatabase)
	env.sales.UpdateSalesTableMock.Return(ledger.SalesTable{}, nil, database.ErrNoDatabase)
	env.sales.DeleteSalesTableMock.Return(nil, database.ErrNoDatabase)
	env.sales.PostSalesTableMock.Return(ledger.SalesTable{}, nil, database.ErrNoDatabase)
	env.sales.UnpostSalesTableMock.Return(ledger.SalesTable{}, nil, database.ErrNoDatabase)
	for _, method := range []string{ledgerpb.SalesServiceListSalesTablesMethod, ledgerpb.SalesServiceResolveSalesDefaultsMethod,
		ledgerpb.SalesServiceCreateSalesTableMethod, ledgerpb.SalesServiceUpdateSalesTableMethod, ledgerpb.SalesServiceDeleteSalesTableMethod,
		ledgerpb.SalesServicePostSalesTableMethod, ledgerpb.SalesServiceUnpostSalesTableMethod} {
		resp := env.call(method, `{"id":5,"sales_table":{}}`)
		if resp.Error == nil || resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, "no database is open") {
			t.Errorf("%s: error = %+v", method, resp.Error)
		}
	}
}
