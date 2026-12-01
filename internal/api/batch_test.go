package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/appstate"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/ledger"
	"github.com/dv-proj/ledger-it/internal/shell"
)

// batchEnv - JSON-RPC сервер сервиса операций с моком оболочки.
type batchEnv struct {
	*testEnv
	batches *BatchShellMock
}

func newBatchEnv(t *testing.T) *batchEnv {
	t.Helper()
	mock := NewBatchShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterBatchServiceServer(env.rpc, NewBatchService(mock))
	return &batchEnv{testEnv: env, batches: mock}
}

type batchLineJSON struct {
	ID               int64         `json:"id,string"`
	AccountID        int64         `json:"account_id,string"`
	AccountFullCode  string        `json:"account_full_code"`
	AccountName      string        `json:"account_name"`
	Currency         *currencyJSON `json:"currency"`
	Amount           int64         `json:"amount,string"`
	AccountIsTrading bool          `json:"account_is_trading"`
	Note             string        `json:"note"`
	AnalyticSet      *struct {
		ID   int64  `json:"id,string"`
		Code string `json:"code"`
		Name string `json:"name"`
	} `json:"analytic_set"`
}

type batchJSON struct {
	ID        int64  `json:"id,string"`
	DateTime  int64  `json:"date_time,string"`
	Notes     string `json:"notes"`
	Operation struct {
		ID    string `json:"id"`
		Label string `json:"label"`
	} `json:"operation"`
	Posted bool            `json:"posted"`
	Lines  []batchLineJSON `json:"lines"`
}

type batchResultJSON struct {
	Batch      *batchJSON `json:"batch"`
	Violations []struct {
		Field  string            `json:"field"`
		Key    string            `json:"key"`
		Params map[string]string `json:"params"`
	} `json:"violations"`
}

// storedBatch - сохраненная операция из тестов: проводка со счетом и черновая строка.
func storedBatch() ledger.Batch {
	return ledger.Batch{ID: 3, DateTime: 20260315123045, Notes: "salary", Posted: true,
		Operation: ledger.Operation{ID: ledger.General, Label: "General operation"},
		Lines: []ledger.BatchLine{
			{ID: 10, AccountID: 4, AccountFullCode: "1~20", AccountName: "Bank", Currency: usd, Amount: -1500, Note: "memo",
				Lot: 8},
			{ID: 12, AccountID: 5, AccountFullCode: "3~TRADING~USD", Currency: usd, Amount: 1500, AccountIsTrading: true},
			{ID: 11, Amount: 700},
		}}
}

func decodeBatchResult(t *testing.T, resp rpcResponse) batchResultJSON {
	t.Helper()
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got batchResultJSON
	if err := json.Unmarshal(resp.Result, &got); err != nil {
		t.Fatalf("result = %s, err = %v", resp.Result, err)
	}
	return got
}

func TestListOperations(t *testing.T) {
	env := newBatchEnv(t)
	env.batches.ListOperationsMock.Return([]ledger.Operation{{ID: ledger.General, Label: "General operation"},
		{ID: ledger.CurrencyExchange, Label: "Currency exchange", IsAuto: true}}, nil)
	resp := env.call(ledgerpb.BatchServiceListOperationsMethod, `{}`)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got struct {
		Operations []struct {
			ID     string `json:"id"`
			Label  string `json:"label"`
			IsAuto bool   `json:"is_auto"`
		} `json:"operations"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || len(got.Operations) != 2 ||
		got.Operations[0].ID != "general" || got.Operations[0].Label != "General operation" || got.Operations[0].IsAuto ||
		got.Operations[1].ID != "currency_exchange" || !got.Operations[1].IsAuto {
		t.Errorf("result = %s, err = %v", resp.Result, err)
	}
}

func TestListBatchesConvertsFilterAndResult(t *testing.T) {
	env := newBatchEnv(t)
	env.batches.ListBatchesMock.Expect(minimock.AnyContext,
		ledger.BatchFilter{DateFrom: 20260101000000, DateTo: 20261231235959, Account: 4,
			Operations: []ledger.OperationID{"general", "purch"}, Number: "12"}).
		Return([]ledger.Batch{storedBatch()}, nil)
	resp := env.call(ledgerpb.BatchServiceListBatchesMethod,
		`{"date_from":20260101000000,"date_to":20261231235959,"account_id":4,"operation_ids":["general","purch"],"number":"12"}`)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got struct {
		Batches []batchJSON `json:"batches"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || len(got.Batches) != 1 {
		t.Fatalf("result = %s, err = %v", resp.Result, err)
	}
	b := got.Batches[0]
	if b.ID != 3 || b.DateTime != 20260315123045 || b.Notes != "salary" || !b.Posted ||
		b.Operation.ID != "general" || b.Operation.Label != "General operation" || len(b.Lines) != 3 {
		t.Fatalf("batch = %+v", b)
	}
	if l := b.Lines[0]; l.ID != 10 || l.AccountID != 4 || l.AccountFullCode != "1~20" || l.AccountName != "Bank" ||
		l.Amount != -1500 || l.Currency == nil || l.Currency.ID != "USD" || l.Currency.Denom != 100 {
		t.Errorf("line 0 = %+v", l)
	}
	if l := b.Lines[1]; !l.AccountIsTrading || l.Amount != 1500 || b.Lines[0].AccountIsTrading {
		t.Errorf("account_is_trading: line 1 = %+v, line 0 = %+v", l, b.Lines[0])
	}
	if l := b.Lines[2]; l.AccountID != 0 || l.Currency != nil || l.Amount != 700 || l.AccountFullCode != "" {
		t.Errorf("draft line = %+v", l)
	}
}

func TestListBatchesPostedFilter(t *testing.T) {
	tests := []struct {
		name string
		in   ledgerpb.PostedFilter
		want ledger.PostedFilter
	}{
		{"any", ledgerpb.PostedFilter_POSTED_FILTER_UNSPECIFIED, ledger.PostedAny},
		{"yes", ledgerpb.PostedFilter_POSTED_FILTER_YES, ledger.PostedYes},
		{"no", ledgerpb.PostedFilter_POSTED_FILTER_NO, ledger.PostedNo},
		{"unknown", ledgerpb.PostedFilter(99), ledger.PostedAny},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newBatchEnv(t)
			env.batches.ListBatchesMock.Expect(minimock.AnyContext, ledger.BatchFilter{Posted: tt.want}).
				Return(nil, nil)
			resp := env.call(ledgerpb.BatchServiceListBatchesMethod, fmt.Sprintf(`{"posted":%d}`, tt.in))
			if resp.Error != nil {
				t.Fatalf("error = %+v", resp.Error)
			}
		})
	}
}

func TestListBatchesEmpty(t *testing.T) {
	env := newBatchEnv(t)
	env.batches.ListBatchesMock.Expect(minimock.AnyContext, ledger.BatchFilter{}).Return(nil, nil)
	resp := env.call(ledgerpb.BatchServiceListBatchesMethod, `{}`)
	var got struct {
		Batches []any `json:"batches"`
	}
	if err := json.Unmarshal(resp.Result, &got); resp.Error != nil || err != nil || len(got.Batches) != 0 {
		t.Errorf("result = %s, error = %+v, err = %v", resp.Result, resp.Error, err)
	}
}

func TestSaveBatchConvertsInput(t *testing.T) {
	env := newBatchEnv(t)
	want := ledger.BatchInput{ID: 3, DateTime: 20260315123045, Notes: "salary", OperationID: ledger.General,
		Lines: []ledger.BatchLineInput{{AccountID: 4, Amount: -1500, Note: "memo", ItemID: 2, LocationID: 1, Qty: -3, LotID: 8},
			{AccountID: 0, Amount: 700}, {}}}
	env.batches.SaveBatchMock.Expect(minimock.AnyContext, want).Return(storedBatch(), nil, nil)
	resp := env.call(ledgerpb.BatchServiceSaveBatchMethod, `{"id":3,"date_time":20260315123045,"notes":"salary",`+
		`"operation_id":"general","lines":[{"account_id":4,"amount":-1500,"note":"memo","item_id":2,"location_id":1,"qty":-3,`+
		`"item_lot_id":8},{"amount":700},{}]}`)
	got := decodeBatchResult(t, resp)
	if got.Batch == nil || got.Batch.ID != 3 || len(got.Batch.Lines) != 3 || len(got.Violations) != 0 ||
		got.Batch.Lines[0].Note != "memo" || got.Batch.Lines[1].Note != "" {
		t.Errorf("result = %s", resp.Result)
	}
	if !strings.Contains(string(resp.Result), `"violations":[]`) {
		t.Errorf("violations must be an empty array: %s", resp.Result)
	}
	if !strings.Contains(string(resp.Result), `"item_lot_id":"8"`) ||
		!strings.Contains(string(resp.Result), `"item_lot_id":"0"`) {
		t.Errorf("line lots: %s", resp.Result)
	}
}

// Флаг create_lots доходит до оболочки; без него в запрос он не попадает.
func TestSaveBatchCreateLotsFlag(t *testing.T) {
	env := newBatchEnv(t)
	env.batches.SaveBatchMock.Expect(minimock.AnyContext, ledger.BatchInput{ID: 3, Lines: []ledger.BatchLineInput{}, CreateLots: true}).
		Return(storedBatch(), nil, nil)
	if resp := env.call(ledgerpb.BatchServiceSaveBatchMethod, `{"id":3,"create_lots":true}`); resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
}

func TestSaveBatchDefaultsPassedAsZero(t *testing.T) {
	env := newBatchEnv(t)
	env.batches.SaveBatchMock.Expect(minimock.AnyContext, ledger.BatchInput{Lines: []ledger.BatchLineInput{}}).Return(storedBatch(), nil, nil)
	if resp := env.call(ledgerpb.BatchServiceSaveBatchMethod, `{}`); resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
}

func TestSaveBatchViolationsInResult(t *testing.T) {
	env := newBatchEnv(t)
	env.batches.SaveBatchMock.Return(ledger.Batch{}, []ledger.Violation{ledger.UnknownBatchAccount(2, 99)}, nil)
	got := decodeBatchResult(t, env.call(ledgerpb.BatchServiceSaveBatchMethod, `{"lines":[{},{},{"account_id":99}]}`))
	if got.Batch != nil || len(got.Violations) != 1 || got.Violations[0].Field != "lines[2].account_id" ||
		got.Violations[0].Key != "error.batch_account_unknown" || got.Violations[0].Params["id"] != "99" {
		t.Errorf("result = %+v", got)
	}
}

func TestPostAndUnpostBatch(t *testing.T) {
	t.Run("post", func(t *testing.T) {
		env := newBatchEnv(t)
		env.batches.PostBatchMock.Expect(minimock.AnyContext, 3).Return(storedBatch(), nil, nil)
		got := decodeBatchResult(t, env.call(ledgerpb.BatchServicePostBatchMethod, `{"id":3}`))
		if got.Batch == nil || got.Batch.ID != 3 || !got.Batch.Posted {
			t.Errorf("result = %+v", got)
		}
	})
	t.Run("post violations", func(t *testing.T) {
		env := newBatchEnv(t)
		env.batches.PostBatchMock.Return(ledger.Batch{}, []ledger.Violation{{Field: "lines", Key: "error.batch_lines_required"}}, nil)
		got := decodeBatchResult(t, env.call(ledgerpb.BatchServicePostBatchMethod, `{"id":3}`))
		if got.Batch != nil || len(got.Violations) != 1 || got.Violations[0].Key != "error.batch_lines_required" {
			t.Errorf("result = %+v", got)
		}
	})
	t.Run("unpost", func(t *testing.T) {
		env := newBatchEnv(t)
		b := storedBatch()
		b.Posted = false
		env.batches.UnpostBatchMock.Expect(minimock.AnyContext, 3).Return(b, nil, nil)
		got := decodeBatchResult(t, env.call(ledgerpb.BatchServiceUnpostBatchMethod, `{"id":3}`))
		if got.Batch == nil || got.Batch.Posted {
			t.Errorf("result = %+v", got)
		}
	})
}

func TestDeleteBatch(t *testing.T) {
	env := newBatchEnv(t)
	env.batches.DeleteBatchMock.Expect(minimock.AnyContext, 3).Return(nil, nil)
	if resp := env.call(ledgerpb.BatchServiceDeleteBatchMethod, `{"id":3}`); resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
}

func TestBatchErrors(t *testing.T) {
	boom := errors.New("batch is posted")
	env := newBatchEnv(t)
	env.batches.ListOperationsMock.Return(nil, database.ErrNoDatabase)
	env.batches.ListBatchesMock.Return(nil, database.ErrNoDatabase)
	env.batches.SaveBatchMock.Return(ledger.Batch{}, nil, boom)
	env.batches.PostBatchMock.Return(ledger.Batch{}, nil, database.ErrBatchNotFound)
	env.batches.UnpostBatchMock.Return(ledger.Batch{}, nil, database.ErrNoDatabase)
	env.batches.DeleteBatchMock.Return(nil, errors.New("batch not found: id 5"))
	for method, want := range map[string]string{
		ledgerpb.BatchServiceListOperationsMethod: "no database is open",
		ledgerpb.BatchServiceListBatchesMethod:    "no database is open",
		ledgerpb.BatchServiceSaveBatchMethod:      "batch is posted",
		ledgerpb.BatchServicePostBatchMethod:      "batch not found",
		ledgerpb.BatchServiceUnpostBatchMethod:    "no database is open",
		ledgerpb.BatchServiceDeleteBatchMethod:    "not found",
	} {
		resp := env.call(method, `{"id":5}`)
		if resp.Error == nil || resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, want) {
			t.Errorf("%s: error = %+v, want %q", method, resp.Error, want)
		}
	}
}

func TestBatchesWithRealShell(t *testing.T) {
	dir := t.TempDir()
	db := database.New()
	t.Cleanup(func() { _ = db.Close() })
	sh := shell.New(appstate.NewStore(filepath.Join(dir, "state.json")), db, appstate.Default(), "test",
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	env := newEnvWith(t, NewDatabaseService(sh), nil)
	ledgerpb.RegisterBatchServiceServer(env.rpc, NewBatchService(sh))
	ledgerpb.RegisterAccountServiceServer(env.rpc, NewAccountService(sh))

	if resp := env.call(ledgerpb.BatchServiceListBatchesMethod, `{}`); resp.Error == nil ||
		!strings.Contains(resp.Error.Message, "no database is open") {
		t.Fatalf("without database: error = %+v", resp.Error)
	}
	params := strings.Replace(createReq, "/data/home", filepath.ToSlash(filepath.Join(dir, "home")), 1)
	if resp := env.call(ledgerpb.DatabaseServiceCreateDatabaseMethod, params); resp.Error != nil {
		t.Fatalf("create: %+v", resp.Error)
	}
	reopenTestDataPeriod(t, db)

	ops := env.call(ledgerpb.BatchServiceListOperationsMethod, `{}`)
	if ops.Error != nil || !strings.Contains(string(ops.Result), `"id":"general"`) {
		t.Fatalf("operations: result = %s, error = %+v", ops.Result, ops.Error)
	}
	var accs struct {
		Accounts []struct {
			ID        int64 `json:"id,string"`
			IsVirtual bool  `json:"is_virtual"`
		} `json:"accounts"`
	}
	resp := env.call(ledgerpb.AccountServiceListAccountsMethod, `{}`)
	if err := json.Unmarshal(resp.Result, &accs); err != nil {
		t.Fatalf("accounts: %s, err = %v", resp.Result, err)
	}
	// Счета верхнего уровня виртуальные: для строк берутся первые два невиртуальных счета.
	var postable []int64
	for _, a := range accs.Accounts {
		if !a.IsVirtual {
			postable = append(postable, a.ID)
		}
	}
	if len(postable) < 2 {
		t.Fatalf("postable accounts: %s", resp.Result)
	}
	a1, a2 := postable[0], postable[1]

	save := func(body string) batchResultJSON {
		t.Helper()
		return decodeBatchResult(t, env.call(ledgerpb.BatchServiceSaveBatchMethod, body))
	}
	line := func(acc int64, amount string) string {
		return `{"account_id":` + itoa64(acc) + `,"amount":` + amount + `}`
	}
	created := save(`{"date_time":20260315123045,"notes":"n","lines":[` + line(a1, "100") + `,` + line(a2, "-100") + `,{},` + line(0, "5") + `]}`)
	if created.Batch == nil || created.Batch.ID == 0 || created.Batch.Operation.ID != "general" ||
		len(created.Batch.Lines) != 3 || created.Batch.Lines[0].Currency == nil || created.Batch.Lines[2].Currency != nil {
		t.Fatalf("created = %+v", created)
	}
	bad := save(`{"date_time":1,"lines":[` + line(99999, "1") + `]}`)
	if bad.Batch != nil || len(bad.Violations) != 2 || bad.Violations[0].Key != "error.batch_date_invalid" ||
		bad.Violations[1].Field != "lines[0].account_id" {
		t.Errorf("violations = %+v", bad)
	}
	id := itoa64(created.Batch.ID)
	listed := env.call(ledgerpb.BatchServiceListBatchesMethod, `{"account_id":`+itoa64(a2)+`}`)
	var list struct {
		Batches []batchJSON `json:"batches"`
	}
	if err := json.Unmarshal(listed.Result, &list); err != nil || !hasBatchWithLines(list.Batches, created.Batch.ID, 3) {
		t.Errorf("list = %s, err = %v", listed.Result, err)
	}
	// Проведение проверяет сохраненные строки: строка без счета (номера - по порядку строк); счет с субсчетами допустим.
	posted := decodeBatchResult(t, env.call(ledgerpb.BatchServicePostBatchMethod, `{"id":`+id+`}`))
	if posted.Batch != nil || len(posted.Violations) != 1 ||
		posted.Violations[0].Field != "lines[2].account_id" || posted.Violations[0].Key != "error.batch_account_required" {
		t.Errorf("post violations = %+v", posted)
	}
	// Группа и ее субсчет проводятся вместе: счет с субсчетами допустим в проводках.
	group := save(`{"date_time":20260315123045,"lines":[` + line(a1, "100") + `,` + line(a2, "-100") + `]}`)
	if group.Batch == nil {
		t.Fatalf("group batch = %+v", group)
	}
	if res := decodeBatchResult(t, env.call(ledgerpb.BatchServicePostBatchMethod, `{"id":`+itoa64(group.Batch.ID)+`}`)); len(res.Violations) != 0 ||
		res.Batch == nil || !res.Batch.Posted {
		t.Errorf("post on a group account = %+v", res)
	}
	unposted := decodeBatchResult(t, env.call(ledgerpb.BatchServiceUnpostBatchMethod, `{"id":`+id+`}`))
	if len(unposted.Violations) != 1 || unposted.Violations[0].Key != "error.batch_not_posted" {
		t.Errorf("unpost violations = %+v", unposted)
	}
	if r := env.call(ledgerpb.BatchServiceDeleteBatchMethod, `{"id":`+id+`}`); r.Error != nil {
		t.Errorf("delete: error = %+v", r.Error)
	}
	if r := env.call(ledgerpb.BatchServiceDeleteBatchMethod, `{"id":`+id+`}`); r.Error == nil ||
		!strings.Contains(r.Error.Message, "not found") {
		t.Errorf("repeated delete: error = %+v", r.Error)
	}
}

func TestPostBatchViolationParamsInResult(t *testing.T) {
	env := newBatchEnv(t)
	maxCur := ledger.BatchMaxCurrencies([]ledger.CurrencyID{"EUR", "JPY", "USD"})
	env.batches.PostBatchMock.Expect(minimock.AnyContext, 7).Return(ledger.Batch{},
		[]ledger.Violation{ledger.BatchUnbalanced("JPY", -7, 1), maxCur}, nil)
	got := decodeBatchResult(t, env.call(ledgerpb.BatchServicePostBatchMethod, `{"id":7}`))
	if got.Batch != nil || len(got.Violations) != 2 {
		t.Fatalf("result = %+v", got)
	}
	if v := got.Violations[0]; v.Field != "lines" || v.Key != "error.batch_unbalanced" ||
		!reflect.DeepEqual(v.Params, map[string]string{"currency_id": "JPY", "sum": "-7", "denom": "1"}) {
		t.Errorf("unbalanced = %+v", v)
	}
	if v := got.Violations[1]; v.Key != "error.batch_max_currencies" || !reflect.DeepEqual(v.Params, maxCur.Params) {
		t.Errorf("max currencies = %+v", v)
	}
}

// postingEnv - сервисы операций и счетов поверх настоящей оболочки с созданной тестовой БД (ru_RU).
type postingEnv struct {
	*testEnv
	db       *database.Service
	accounts map[string]int64 // id по полному коду
}

func newPostingEnv(t *testing.T) *postingEnv {
	t.Helper()
	dir := t.TempDir()
	db := database.New()
	t.Cleanup(func() { _ = db.Close() })
	sh := shell.New(appstate.NewStore(filepath.Join(dir, "state.json")), db, appstate.Default(), "test",
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	env := newEnvWith(t, NewDatabaseService(sh), nil)
	ledgerpb.RegisterBatchServiceServer(env.rpc, NewBatchService(sh))
	params := strings.Replace(createReq, "/data/home", filepath.ToSlash(filepath.Join(dir, "home")), 1)
	if resp := env.call(ledgerpb.DatabaseServiceCreateDatabaseMethod, params); resp.Error != nil {
		t.Fatalf("create: %+v", resp.Error)
	}
	reopenTestDataPeriod(t, db)
	rows, err := db.DB().Query(`SELECT full_code, id FROM ledger_accounts`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	accounts := map[string]int64{}
	for rows.Next() {
		var code string
		var id int64
		if err = rows.Scan(&code, &id); err != nil {
			t.Fatal(err)
		}
		accounts[code] = id
	}
	return &postingEnv{testEnv: env, db: db, accounts: accounts}
}

// save сохраняет операцию из пар "полный код счета, сумма" и возвращает ее id.
func (e *postingEnv) save(dateTime string, lines ...any) string {
	e.t.Helper()
	return e.saveOp("general", dateTime, lines...)
}

// saveOp сохраняет операцию типа op из пар "полный код счета, сумма" и возвращает ее id.
func (e *postingEnv) saveOp(op, dateTime string, lines ...any) string {
	e.t.Helper()
	parts := make([]string, 0, len(lines)/2)
	for i := 0; i < len(lines); i += 2 {
		parts = append(parts, `{"account_id":`+itoa64(e.accounts[lines[i].(string)])+`,"amount":`+itoa64(int64(lines[i+1].(int)))+`}`)
	}
	got := decodeBatchResult(e.t, e.call(ledgerpb.BatchServiceSaveBatchMethod,
		`{"operation_id":"`+op+`","date_time":`+dateTime+`,"lines":[`+strings.Join(parts, ",")+`]}`))
	if got.Batch == nil {
		e.t.Fatalf("save: %+v", got)
	}
	return itoa64(got.Batch.ID)
}

// Полные коды счетов тестового плана на языке БД из createReq (ru_RU).
var (
	postChecking = ledger.ChartFullCode("ru_RU", "assets", "bank", "checking")
	postForeign  = ledger.ChartFullCode("ru_RU", "assets", "foreign", "foreign_first") // счет в EUR
	postFood     = ledger.ChartFullCode("ru_RU", "expenses", "food")
	postTrading  = ledger.ChartFullCode("ru_RU", "trading")
)

func TestPostingWithRealShell(t *testing.T) {
	env := newPostingEnv(t)
	// Обмен 110.00 USD на 100.00 EUR: проводки по торговым счетам вводит пользователь, курс сохраняется.
	id := env.save("20260301101500", postChecking, -11000, postTrading+"~USD", 11000, postForeign, 10000, postTrading+"~EUR", -10000)
	got := decodeBatchResult(t, env.call(ledgerpb.BatchServicePostBatchMethod, `{"id":`+id+`}`))
	if got.Batch == nil || !got.Batch.Posted || len(got.Batch.Lines) != 4 {
		t.Fatalf("post = %+v", got)
	}
	if l := got.Batch.Lines[3]; l.AccountFullCode != postTrading+"~EUR" || l.Amount != -10000 || l.Currency == nil ||
		l.Currency.ID != "EUR" || l.AccountName != i18n.T("ru_RU", "account.trading_currency")+" EUR" {
		t.Errorf("trading line = %+v", l)
	}
	again := decodeBatchResult(t, env.call(ledgerpb.BatchServicePostBatchMethod, `{"id":`+id+`}`))
	if len(again.Violations) != 1 || again.Violations[0].Key != "error.batch_already_posted" {
		t.Errorf("repost = %+v", again)
	}
	// Изменение и удаление проведенной операции - нарушение error.batch_posted, а не ошибка.
	if r := decodeBatchResult(t, env.call(ledgerpb.BatchServiceSaveBatchMethod, `{"id":`+id+`,"notes":"x"}`)); r.Batch != nil ||
		len(r.Violations) != 1 || r.Violations[0].Key != ledger.KeyBatchPosted || r.Violations[0].Field != "id" ||
		r.Violations[0].Params["id"] != id {
		t.Errorf("save posted = %+v", r)
	}
	if r := decodeBatchResult(t, env.call(ledgerpb.BatchServiceDeleteBatchMethod, `{"id":`+id+`}`)); len(r.Violations) != 1 ||
		r.Violations[0].Key != ledger.KeyBatchPosted || r.Violations[0].Params["id"] != id {
		t.Errorf("delete posted = %+v", r)
	}
	rates := func() string {
		var s string
		if err := env.db.DB().QueryRow(`SELECT group_concat(from_amount || '/' || to_amount) FROM exchange_rates
		  WHERE date_time = 20260301101500 AND from_currency_id = 'EUR' AND to_currency_id = 'USD'`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if got := rates(); got != "10/11" {
		t.Errorf("rate = %q, want 10/11", got)
	}
	// Тот же момент, другой курс: курс пары не позже даты операции уже есть - он не перезаписывается.
	other := env.save("20260301101500", postChecking, -12000, postTrading+"~USD", 12000, postForeign, 10000, postTrading+"~EUR", -10000)
	if ok := decodeBatchResult(t, env.call(ledgerpb.BatchServicePostBatchMethod, `{"id":`+other+`}`)); ok.Batch == nil || !ok.Batch.Posted {
		t.Fatalf("second post = %+v", ok)
	}
	if got := rates(); got != "10/11" {
		t.Errorf("kept rate = %q, want 10/11", got)
	}
	// Одинаковые знаки обычных строк и несбалансированная операция в одной валюте.
	sign := decodeBatchResult(t, env.call(ledgerpb.BatchServicePostBatchMethod,
		`{"id":`+env.save("20260302000000", postChecking, -100, postTrading+"~USD", 100, postForeign, -100, postTrading+"~EUR", 100)+`}`))
	if len(sign.Violations) != 1 || sign.Violations[0].Key != "error.batch_rate_sign" ||
		sign.Violations[0].Params["from"] != "EUR" || sign.Violations[0].Params["to"] != "USD" {
		t.Errorf("rate sign = %+v", sign)
	}
	unbalanced := decodeBatchResult(t, env.call(ledgerpb.BatchServicePostBatchMethod,
		`{"id":`+env.save("20260302000000", postChecking, -100, postFood, 90)+`}`))
	if len(unbalanced.Violations) != 1 || unbalanced.Violations[0].Key != "error.batch_unbalanced" ||
		unbalanced.Violations[0].Params["sum"] != "-10" || unbalanced.Violations[0].Params["currency_id"] != "USD" {
		t.Errorf("unbalanced = %+v", unbalanced)
	}
	// Виртуальный счет (группа торговых счетов) в строке отклоняется при сохранении нарушением по полю счета.
	virtual := decodeBatchResult(t, env.call(ledgerpb.BatchServiceSaveBatchMethod,
		`{"date_time":20260302000000,"lines":[{"account_id":`+itoa64(env.accounts[postChecking])+`,"amount":-5},{"account_id":`+
			itoa64(env.accounts[postTrading])+`,"amount":5}]}`))
	if len(virtual.Violations) != 1 || virtual.Violations[0].Key != "error.batch_virtual_account" ||
		virtual.Violations[0].Field != "lines[1].account_id" {
		t.Errorf("virtual = %+v", virtual)
	}
	// Снятие проведения оставляет строки.
	un := decodeBatchResult(t, env.call(ledgerpb.BatchServiceUnpostBatchMethod, `{"id":`+id+`}`))
	if un.Batch == nil || un.Batch.Posted || len(un.Batch.Lines) != 4 {
		t.Errorf("unpost = %+v", un)
	}
}

func itoa64(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// hasBatchWithLines сообщает, есть ли в списке операция id с n проводками (в БД есть и тестовые операции).
func hasBatchWithLines(list []batchJSON, id int64, n int) bool {
	for _, b := range list {
		if b.ID == id {
			return len(b.Lines) == n
		}
	}
	return false
}
