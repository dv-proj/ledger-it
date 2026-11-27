package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/appstate"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/ledger"
	"github.com/dv-proj/ledger-it/internal/shell"
)

// exchangeEnv - JSON-RPC сервер сервиса обменов валюты с моком оболочки.
type exchangeEnv struct {
	*testEnv
	exchanges *ExchangeShellMock
}

func newExchangeEnv(t *testing.T) *exchangeEnv {
	t.Helper()
	mock := NewExchangeShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterExchangeServiceServer(env.rpc, NewExchangeService(mock))
	return &exchangeEnv{testEnv: env, exchanges: mock}
}

type exchangeAccountJSON struct {
	ID       int64        `json:"id,string"`
	FullCode string       `json:"full_code"`
	Name     string       `json:"name"`
	Currency currencyJSON `json:"currency"`
}

type exchangeJSON struct {
	ID           int64  `json:"id,string"`
	DateTime     int64  `json:"date_time,string"`
	Note         string `json:"note"`
	LedgerBatch  int64  `json:"ledger_batch_id,string"`
	Posted       bool   `json:"posted"`
	Counterparty *struct {
		ID       int64  `json:"id,string"`
		FullCode string `json:"full_code"`
		Name     string `json:"name"`
	} `json:"counterparty"`
	FromAccount exchangeAccountJSON `json:"from_account"`
	FromAmount  int64               `json:"from_amount,string"`
	ToAccount   exchangeAccountJSON `json:"to_account"`
	ToAmount    int64               `json:"to_amount,string"`
}

type exchangeResultJSON struct {
	Exchange   *exchangeJSON `json:"exchange"`
	Violations []struct {
		Field  string            `json:"field"`
		Key    string            `json:"key"`
		Params map[string]string `json:"params"`
	} `json:"violations"`
}

func decodeExchangeResult(t *testing.T, resp rpcResponse) exchangeResultJSON {
	t.Helper()
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got exchangeResultJSON
	if err := json.Unmarshal(resp.Result, &got); err != nil {
		t.Fatalf("result = %s, err = %v", resp.Result, err)
	}
	return got
}

// storedExchange - сохраненный обмен из тестов: 110.00 USD со счета 4 на счет 5 в EUR.
func storedExchange() ledger.Exchange {
	return ledger.Exchange{ID: 9, DateTime: 20260315123045, Note: "trip", BatchID: 3, Posted: true,
		Counterparty: ledger.CounterpartyRef{ID: 2, FullCode: "P~F", Name: "Friend"},
		FromAccount:  ledger.ExchangeAccountRef{ID: 4, FullCode: "1~20", Name: "Bank", Currency: usd}, FromAmount: 11000,
		ToAccount: ledger.ExchangeAccountRef{ID: 5, FullCode: "1~10", Name: "Cash", Currency: eur}, ToAmount: 10000}
}

const exchangeInputJSON = `{"date_time":20260315123045,"counterparty_id":2,"note":"trip","from_account_id":4,"from_amount":11000,` +
	`"to_account_id":5,"to_amount":10000}`

var wantExchangeInput = ledger.ExchangeInput{DateTime: 20260315123045, CounterpartyID: 2, Note: "trip", FromAccountID: 4,
	FromAmount: 11000, ToAccountID: 5, ToAmount: 10000}

func TestListExchangesConvertsFilterAndResult(t *testing.T) {
	env := newExchangeEnv(t)
	plain := storedExchange()
	plain.ID, plain.Counterparty, plain.BatchID, plain.Posted = 10, ledger.CounterpartyRef{}, 0, false
	env.exchanges.ListExchangesMock.Expect(minimock.AnyContext, ledger.ExchangeFilter{DateFrom: 20260101000000, DateTo: 20261231235959, Number: "12"}).
		Return([]ledger.Exchange{storedExchange(), plain}, nil)
	resp := env.call(ledgerpb.ExchangeServiceListExchangesMethod, `{"date_from":20260101000000,"date_to":20261231235959,"number":"12"}`)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got struct {
		Exchanges []exchangeJSON `json:"exchanges"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || len(got.Exchanges) != 2 {
		t.Fatalf("result = %s, err = %v", resp.Result, err)
	}
	x := got.Exchanges[0]
	if x.ID != 9 || x.DateTime != 20260315123045 || x.Note != "trip" || x.LedgerBatch != 3 || !x.Posted ||
		x.Counterparty == nil || x.Counterparty.ID != 2 || x.Counterparty.FullCode != "P~F" || x.Counterparty.Name != "Friend" ||
		x.FromAccount.ID != 4 || x.FromAccount.FullCode != "1~20" || x.FromAccount.Name != "Bank" || x.FromAccount.Currency.ID != "USD" ||
		x.FromAccount.Currency.Symbol != "$" || x.FromAccount.Currency.Denom != 100 || x.FromAmount != 11000 ||
		x.ToAccount.ID != 5 || x.ToAccount.Currency.ID != "EUR" || x.ToAmount != 10000 {
		t.Errorf("exchange = %+v", x)
	}
	if p := got.Exchanges[1]; p.Posted || p.LedgerBatch != 0 || p.Counterparty != nil {
		t.Errorf("not posted exchange = %+v", p)
	}
}

func TestCreateAndUpdateExchangeConvertRequest(t *testing.T) {
	env := newExchangeEnv(t)
	env.exchanges.CreateExchangeMock.Expect(minimock.AnyContext, wantExchangeInput).Return(storedExchange(), nil, nil)
	got := decodeExchangeResult(t, env.call(ledgerpb.ExchangeServiceCreateExchangeMethod, exchangeInputJSON))
	if got.Exchange == nil || got.Exchange.ID != 9 || len(got.Violations) != 0 {
		t.Errorf("create = %+v", got)
	}
	env.exchanges.UpdateExchangeMock.Expect(minimock.AnyContext, 9, wantExchangeInput).Return(storedExchange(), nil, nil)
	got = decodeExchangeResult(t, env.call(ledgerpb.ExchangeServiceUpdateExchangeMethod, `{"id":9,"exchange":`+exchangeInputJSON+`}`))
	if got.Exchange == nil || got.Exchange.ID != 9 {
		t.Errorf("update = %+v", got)
	}
	// Нулевые значения передаются как есть: даже пустой запрос доходит до проверок слоя БД.
	env.exchanges.CreateExchangeMock.Expect(minimock.AnyContext, ledger.ExchangeInput{}).Return(ledger.Exchange{}, nil, nil)
	if resp := env.call(ledgerpb.ExchangeServiceCreateExchangeMethod, `{}`); resp.Error != nil {
		t.Errorf("empty request: %+v", resp.Error)
	}
	if resp := env.call(ledgerpb.ExchangeServiceUpdateExchangeMethod, `{"id":9}`); resp.Error == nil ||
		resp.Error.Code != jsonrpc.CodeInvalidParams {
		t.Errorf("update without exchange: error = %+v", resp.Error)
	}
}

func TestExchangeViolationsAreReturnedInResult(t *testing.T) {
	env := newExchangeEnv(t)
	vs := []ledger.Violation{ledger.ExchangeAccountsSame(4), ledger.ExchangeTradingAccountMissing("to_account_id", "EUR")}
	env.exchanges.CreateExchangeMock.Return(ledger.Exchange{}, vs, nil)
	env.exchanges.PostExchangeMock.Expect(minimock.AnyContext, 9).Return(ledger.Exchange{}, vs[1:], nil)
	env.exchanges.UnpostExchangeMock.Expect(minimock.AnyContext, 9).Return(ledger.Exchange{}, []ledger.Violation{ledger.ExchangeNotPosted(9)}, nil)
	got := decodeExchangeResult(t, env.call(ledgerpb.ExchangeServiceCreateExchangeMethod, exchangeInputJSON))
	if got.Exchange != nil || len(got.Violations) != 2 || got.Violations[0].Field != "to_account_id" ||
		got.Violations[0].Key != "error.exchange_accounts_same" || got.Violations[0].Params["id"] != "4" ||
		got.Violations[1].Key != "error.exchange_trading_account_missing" || got.Violations[1].Params["currency_id"] != "EUR" {
		t.Errorf("create violations = %+v", got)
	}
	got = decodeExchangeResult(t, env.call(ledgerpb.ExchangeServicePostExchangeMethod, `{"id":9}`))
	if got.Exchange != nil || len(got.Violations) != 1 || got.Violations[0].Key != "error.exchange_trading_account_missing" {
		t.Errorf("post violations = %+v", got)
	}
	got = decodeExchangeResult(t, env.call(ledgerpb.ExchangeServiceUnpostExchangeMethod, `{"id":9}`))
	if got.Exchange != nil || len(got.Violations) != 1 || got.Violations[0].Key != "error.exchange_not_posted" {
		t.Errorf("unpost violations = %+v", got)
	}
}

func TestPostUnpostDeleteExchange(t *testing.T) {
	env := newExchangeEnv(t)
	posted := storedExchange()
	env.exchanges.PostExchangeMock.Expect(minimock.AnyContext, 9).Return(posted, nil, nil)
	got := decodeExchangeResult(t, env.call(ledgerpb.ExchangeServicePostExchangeMethod, `{"id":9}`))
	if got.Exchange == nil || !got.Exchange.Posted || got.Exchange.LedgerBatch != 3 || len(got.Violations) != 0 {
		t.Errorf("post = %+v", got)
	}
	posted.Posted, posted.BatchID = false, 0
	env.exchanges.UnpostExchangeMock.Expect(minimock.AnyContext, 9).Return(posted, nil, nil)
	got = decodeExchangeResult(t, env.call(ledgerpb.ExchangeServiceUnpostExchangeMethod, `{"id":9}`))
	if got.Exchange == nil || got.Exchange.Posted || got.Exchange.LedgerBatch != 0 {
		t.Errorf("unpost = %+v", got)
	}
	env.exchanges.DeleteExchangeMock.Expect(minimock.AnyContext, 9).Return(nil, nil)
	resp := env.call(ledgerpb.ExchangeServiceDeleteExchangeMethod, `{"id":9}`)
	if resp.Error != nil || strings.Contains(string(resp.Result), "key") {
		t.Errorf("delete: %s, %+v", resp.Result, resp.Error)
	}
	env.exchanges.DeleteExchangeMock.Expect(minimock.AnyContext, 10).Return([]ledger.Violation{ledger.ExchangePosted(10)}, nil)
	resp = env.call(ledgerpb.ExchangeServiceDeleteExchangeMethod, `{"id":10}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), "error.exchange_posted") {
		t.Errorf("delete posted: %s, %+v", resp.Result, resp.Error)
	}
}

func TestExchangeErrors(t *testing.T) {
	env := newExchangeEnv(t)
	env.exchanges.ListExchangesMock.Return(nil, database.ErrNoDatabase)
	env.exchanges.CreateExchangeMock.Return(ledger.Exchange{}, nil, database.ErrNoDatabase)
	env.exchanges.UpdateExchangeMock.Return(ledger.Exchange{}, nil, database.ErrExchangeNotFound)
	env.exchanges.DeleteExchangeMock.Return(nil, errors.New("exchange not found: id 5"))
	env.exchanges.PostExchangeMock.Return(ledger.Exchange{}, nil, database.ErrExchangeNotFound)
	env.exchanges.UnpostExchangeMock.Return(ledger.Exchange{}, nil, database.ErrNoDatabase)
	for method, want := range map[string]string{
		ledgerpb.ExchangeServiceListExchangesMethod:  "no database is open",
		ledgerpb.ExchangeServiceCreateExchangeMethod: "no database is open",
		ledgerpb.ExchangeServiceUpdateExchangeMethod: "exchange not found",
		ledgerpb.ExchangeServiceDeleteExchangeMethod: "not found",
		ledgerpb.ExchangeServicePostExchangeMethod:   "exchange not found",
		ledgerpb.ExchangeServiceUnpostExchangeMethod: "no database is open",
	} {
		resp := env.call(method, `{"id":5,"exchange":{}}`)
		if resp.Error == nil || resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, want) {
			t.Errorf("%s: error = %+v, want %q", method, resp.Error, want)
		}
	}
}

// Обмен через настоящие оболочку и БД: создание, разноска (операция автоматического типа в списках), запреты
// обычного API, отмена разноски.
func TestExchangeWithRealShell(t *testing.T) {
	dir := t.TempDir()
	db := database.New()
	t.Cleanup(func() { _ = db.Close() })
	sh := shell.New(appstate.NewStore(filepath.Join(dir, "state.json")), db, appstate.Default(), "test",
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	env := newEnvWith(t, NewDatabaseService(sh), nil)
	ledgerpb.RegisterBatchServiceServer(env.rpc, NewBatchService(sh))
	ledgerpb.RegisterAccountServiceServer(env.rpc, NewAccountService(sh))
	ledgerpb.RegisterExchangeServiceServer(env.rpc, NewExchangeService(sh))

	if resp := env.call(ledgerpb.ExchangeServiceListExchangesMethod, `{}`); resp.Error == nil ||
		!strings.Contains(resp.Error.Message, "no database is open") {
		t.Fatalf("without database: error = %+v", resp.Error)
	}
	params := strings.Replace(createReq, "/data/home", filepath.ToSlash(filepath.Join(dir, "home")), 1)
	if resp := env.call(ledgerpb.DatabaseServiceCreateDatabaseMethod, params); resp.Error != nil {
		t.Fatalf("create: %+v", resp.Error)
	}
	reopenTestDataPeriod(t, db)
	// Типы операций: признак автоматической операции.
	ops := env.call(ledgerpb.BatchServiceListOperationsMethod, `{}`)
	var opList struct {
		Operations []struct {
			ID     string `json:"id"`
			IsAuto bool   `json:"is_auto"`
		} `json:"operations"`
	}
	if err := json.Unmarshal(ops.Result, &opList); err != nil || len(opList.Operations) != 17 || opList.Operations[0].IsAuto ||
		opList.Operations[1].ID != "currency_exchange" || !opList.Operations[1].IsAuto {
		t.Fatalf("operations = %s, err = %v", ops.Result, err)
	}
	// Счета обмена: два счета в разных валютах, без обязательного контрагента.
	var accs struct {
		Accounts []struct {
			ID          int64        `json:"id,string"`
			Currency    currencyJSON `json:"currency"`
			IsVirtual   bool         `json:"is_virtual"`
			IsTrading   bool         `json:"is_trading"`
			CounterReq  bool         `json:"counterparty_required_effective"`
			HasChildren bool         `json:"has_children"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(env.call(ledgerpb.AccountServiceListAccountsMethod, `{}`).Result, &accs); err != nil {
		t.Fatal(err)
	}
	var from, to int64
	for _, a := range accs.Accounts {
		if a.IsVirtual || a.IsTrading || a.CounterReq || a.HasChildren {
			continue
		}
		switch {
		case from == 0 && a.Currency.ID == "USD":
			from = a.ID
		case to == 0 && a.Currency.ID != "USD":
			to = a.ID
		}
	}
	if from == 0 || to == 0 {
		t.Fatalf("no accounts for an exchange: %+v", accs.Accounts)
	}
	body := `{"date_time":20260315123045,"note":"trip","from_account_id":` + itoa64(from) + `,"from_amount":11000,"to_account_id":` +
		itoa64(to) + `,"to_amount":10000}`
	created := decodeExchangeResult(t, env.call(ledgerpb.ExchangeServiceCreateExchangeMethod, body))
	if created.Exchange == nil || created.Exchange.Posted || created.Exchange.FromAccount.Currency.ID != "USD" {
		t.Fatalf("created = %+v", created)
	}
	bad := decodeExchangeResult(t, env.call(ledgerpb.ExchangeServiceCreateExchangeMethod, `{"from_account_id":`+itoa64(from)+`,"to_account_id":`+itoa64(from)+`}`))
	if bad.Exchange != nil || len(bad.Violations) == 0 {
		t.Errorf("bad = %+v", bad)
	}
	id := itoa64(created.Exchange.ID)
	posted := decodeExchangeResult(t, env.call(ledgerpb.ExchangeServicePostExchangeMethod, `{"id":`+id+`}`))
	if posted.Exchange == nil || !posted.Exchange.Posted || posted.Exchange.LedgerBatch == 0 {
		t.Fatalf("posted = %+v", posted)
	}
	batchID := itoa64(posted.Exchange.LedgerBatch)
	// В списке операций - автоматическая, с четырьмя проводками.
	var list struct {
		Batches []struct {
			batchJSON
			IsAuto bool `json:"is_auto"`
		} `json:"batches"`
	}
	if err := json.Unmarshal(env.call(ledgerpb.BatchServiceListBatchesMethod, `{"account_id":`+itoa64(from)+`}`).Result, &list); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, b := range list.Batches {
		if itoa64(b.ID) == batchID {
			found = true
			if !b.IsAuto || !b.Posted || b.Operation.ID != "currency_exchange" || len(b.Lines) != 4 || b.Notes != "№5 trip" {
				t.Errorf("batch = %+v", b)
			}
		}
	}
	if !found {
		t.Fatalf("batch %s is not in the list", batchID)
	}
	// Обычное API не меняет, не снимает с проведения и не удаляет операцию автоматического типа.
	for method, body := range map[string]string{
		ledgerpb.BatchServiceSaveBatchMethod:   `{"id":` + batchID + `,"notes":"x"}`,
		ledgerpb.BatchServiceUnpostBatchMethod: `{"id":` + batchID + `}`,
	} {
		res := decodeBatchResult(t, env.call(method, body))
		if res.Batch != nil || len(res.Violations) != 1 || res.Violations[0].Key != "error.batch_auto_readonly" ||
			res.Violations[0].Field != "id" {
			t.Errorf("%s: %+v", method, res)
		}
	}
	del := env.call(ledgerpb.BatchServiceDeleteBatchMethod, `{"id":`+batchID+`}`)
	if del.Error != nil || !strings.Contains(string(del.Result), "error.batch_auto_readonly") {
		t.Errorf("delete batch: %s, %+v", del.Result, del.Error)
	}
	saveAuto := decodeBatchResult(t, env.call(ledgerpb.BatchServiceSaveBatchMethod, `{"operation_id":"currency_exchange","lines":[]}`))
	if len(saveAuto.Violations) != 1 || saveAuto.Violations[0].Key != "error.batch_operation_auto" {
		t.Errorf("save automatic type: %+v", saveAuto)
	}
	// Обмен разнесен: изменить и удалить нельзя.
	upd := decodeExchangeResult(t, env.call(ledgerpb.ExchangeServiceUpdateExchangeMethod, `{"id":`+id+`,"exchange":`+body+`}`))
	if upd.Exchange != nil || len(upd.Violations) != 1 || upd.Violations[0].Key != "error.exchange_posted" {
		t.Errorf("update posted = %+v", upd)
	}
	if del = env.call(ledgerpb.ExchangeServiceDeleteExchangeMethod, `{"id":`+id+`}`); del.Error != nil ||
		!strings.Contains(string(del.Result), "error.exchange_posted") {
		t.Errorf("delete posted: %s, %+v", del.Result, del.Error)
	}
	unposted := decodeExchangeResult(t, env.call(ledgerpb.ExchangeServiceUnpostExchangeMethod, `{"id":`+id+`}`))
	if unposted.Exchange == nil || unposted.Exchange.Posted || unposted.Exchange.LedgerBatch != 0 {
		t.Fatalf("unposted = %+v", unposted)
	}
	if err := json.Unmarshal(env.call(ledgerpb.BatchServiceListBatchesMethod, `{}`).Result, &list); err != nil {
		t.Fatal(err)
	}
	for _, b := range list.Batches {
		if itoa64(b.ID) == batchID {
			t.Error("the batch of the exchange must be deleted by the unposting")
		}
	}
	if del = env.call(ledgerpb.ExchangeServiceDeleteExchangeMethod, `{"id":`+id+`}`); del.Error != nil ||
		strings.Contains(string(del.Result), "key") {
		t.Errorf("delete: %s, %+v", del.Result, del.Error)
	}
}
