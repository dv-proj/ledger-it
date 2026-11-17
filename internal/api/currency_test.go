package api

import (
	"encoding/json"
	"errors"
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
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/ledger"
	"github.com/dv-proj/ledger-it/internal/shell"
)

// currencyEnv - JSON-RPC сервер справочника валют с моком оболочки.
type currencyEnv struct {
	*testEnv
	cur *CurrencyShellMock
}

func newCurrencyEnv(t *testing.T) *currencyEnv {
	t.Helper()
	mock := NewCurrencyShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterCurrencyServiceServer(env.rpc, NewCurrencyService(mock))
	return &currencyEnv{testEnv: env, cur: mock}
}

const coinJSON = `{"id":"XYZ","symbol":"X","name":"My coin","denom":100}`

var coin = ledger.Currency{ID: "XYZ", Symbol: "X", Name: "My coin", Denom: 100}

// currencyResultJSON - разобранный CurrencyResult.
type currencyResultJSON struct {
	Currency   *currencyJSON `json:"currency"`
	Violations []struct {
		Field  string            `json:"field"`
		Key    string            `json:"key"`
		Params map[string]string `json:"params"`
	} `json:"violations"`
}

func parseCurrencyResult(t *testing.T, resp rpcResponse) currencyResultJSON {
	t.Helper()
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got currencyResultJSON
	if err := json.Unmarshal(resp.Result, &got); err != nil {
		t.Fatalf("result = %s, err = %v", resp.Result, err)
	}
	return got
}

func TestListCurrencyRows(t *testing.T) {
	env := newCurrencyEnv(t)
	env.cur.ListCurrencyRowsMock.Return([]ledger.CurrencyRow{{Currency: eur, Used: true}, {Currency: coin}}, nil)
	resp := env.call(ledgerpb.CurrencyServiceListCurrencyRowsMethod, `{}`)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got struct {
		Currencies []struct {
			Currency currencyJSON `json:"currency"`
			Used     bool         `json:"used"`
		} `json:"currencies"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || len(got.Currencies) != 2 ||
		got.Currencies[0].Currency.ID != "EUR" || !got.Currencies[0].Used ||
		got.Currencies[1].Currency.ID != "XYZ" || got.Currencies[1].Used || got.Currencies[1].Currency.Denom != 100 {
		t.Errorf("result = %s, err = %v", resp.Result, err)
	}
}

func TestListStandardCurrencies(t *testing.T) {
	env := newCurrencyEnv(t)
	env.cur.ListStandardCurrenciesMock.Return([]ledger.Currency{eur, coin}, nil)
	resp := env.call(ledgerpb.CurrencyServiceListStandardCurrenciesMethod, `{}`)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got struct {
		Currencies []currencyJSON `json:"currencies"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || len(got.Currencies) != 2 ||
		got.Currencies[0].ID != "EUR" || got.Currencies[1].Name != "My coin" || got.Currencies[1].Denom != 100 {
		t.Errorf("result = %s, err = %v", resp.Result, err)
	}
}

func TestCreateAndUpdateCurrency(t *testing.T) {
	t.Run("create", func(t *testing.T) {
		env := newCurrencyEnv(t)
		env.cur.CreateCurrencyMock.Expect(minimock.AnyContext, coin).Return(coin, nil, nil)
		got := parseCurrencyResult(t, env.call(ledgerpb.CurrencyServiceCreateCurrencyMethod, coinJSON))
		if got.Currency == nil || got.Currency.ID != "XYZ" || got.Currency.Symbol != "X" || len(got.Violations) != 0 {
			t.Errorf("result = %+v", got)
		}
	})
	t.Run("update", func(t *testing.T) {
		env := newCurrencyEnv(t)
		env.cur.UpdateCurrencyMock.Expect(minimock.AnyContext, "OLD", coin).Return(coin, nil, nil)
		got := parseCurrencyResult(t, env.call(ledgerpb.CurrencyServiceUpdateCurrencyMethod, `{"id":"OLD","currency":`+coinJSON+`}`))
		if got.Currency == nil || got.Currency.Name != "My coin" || len(got.Violations) != 0 {
			t.Errorf("result = %+v", got)
		}
	})
}

func TestCurrencyViolationsInResult(t *testing.T) {
	vs := []ledger.Violation{ledger.CurrencyUsed("id", "XYZ", []string{"ledger_accounts", "settings"})}
	for _, method := range []string{ledgerpb.CurrencyServiceCreateCurrencyMethod, ledgerpb.CurrencyServiceUpdateCurrencyMethod} {
		t.Run(method, func(t *testing.T) {
			env := newCurrencyEnv(t)
			params := coinJSON
			if method == ledgerpb.CurrencyServiceCreateCurrencyMethod {
				env.cur.CreateCurrencyMock.Return(ledger.Currency{}, vs, nil)
			} else {
				env.cur.UpdateCurrencyMock.Return(ledger.Currency{}, vs, nil)
				params = `{"id":"XYZ","currency":` + coinJSON + `}`
			}
			got := parseCurrencyResult(t, env.call(method, params))
			if got.Currency != nil || len(got.Violations) != 1 || got.Violations[0].Field != "id" ||
				got.Violations[0].Key != "error.currency_used" ||
				!reflect.DeepEqual(got.Violations[0].Params, map[string]string{"tables": "ledger_accounts, settings"}) {
				t.Errorf("result = %+v", got)
			}
		})
	}
}

func TestDeleteCurrency(t *testing.T) {
	env := newCurrencyEnv(t)
	env.cur.DeleteCurrencyMock.Expect(minimock.AnyContext, "XYZ").Return(nil, nil)
	resp := env.call(ledgerpb.CurrencyServiceDeleteCurrencyMethod, `{"id":"XYZ"}`)
	if resp.Error != nil || strings.Contains(string(resp.Result), "key") {
		t.Fatalf("result = %s, error = %+v", resp.Result, resp.Error)
	}

	env = newCurrencyEnv(t)
	env.cur.DeleteCurrencyMock.Return([]ledger.Violation{ledger.CurrencyUsed("id", "USD", []string{"settings"})}, nil)
	resp = env.call(ledgerpb.CurrencyServiceDeleteCurrencyMethod, `{"id":"USD"}`)
	var got struct {
		Violations []struct {
			Field  string            `json:"field"`
			Key    string            `json:"key"`
			Params map[string]string `json:"params"`
		} `json:"violations"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || len(got.Violations) != 1 || got.Violations[0].Key != "error.currency_used" ||
		got.Violations[0].Params["tables"] != "settings" {
		t.Errorf("result = %s, err = %v", resp.Result, err)
	}
}

func TestCurrencyErrors(t *testing.T) {
	env := newCurrencyEnv(t)
	env.cur.ListCurrencyRowsMock.Return(nil, database.ErrNoDatabase)
	env.cur.CreateCurrencyMock.Return(ledger.Currency{}, nil, database.ErrNoDatabase)
	env.cur.UpdateCurrencyMock.Return(ledger.Currency{}, nil, errors.New("currency not found: id \"XYZ\""))
	env.cur.DeleteCurrencyMock.Return(nil, errors.New("currency not found: id \"XYZ\""))
	for method, params := range map[string]string{
		ledgerpb.CurrencyServiceListCurrencyRowsMethod: `{}`,
		ledgerpb.CurrencyServiceCreateCurrencyMethod:   coinJSON,
		ledgerpb.CurrencyServiceUpdateCurrencyMethod:   `{"id":"XYZ","currency":` + coinJSON + `}`,
		ledgerpb.CurrencyServiceDeleteCurrencyMethod:   `{"id":"XYZ"}`,
	} {
		resp := env.call(method, params)
		if resp.Error == nil || resp.Error.Code != jsonrpc.CodeApplication ||
			(!strings.Contains(resp.Error.Message, "no database is open") && !strings.Contains(resp.Error.Message, "not found")) {
			t.Errorf("%s: error = %+v", method, resp.Error)
		}
	}
	// Update без значений валюты - неверные параметры.
	resp := newCurrencyEnv(t).call(ledgerpb.CurrencyServiceUpdateCurrencyMethod, `{"id":"XYZ"}`)
	if resp.Error == nil || resp.Error.Code != jsonrpc.CodeInvalidParams {
		t.Errorf("missing currency: error = %+v", resp.Error)
	}
}

func TestCurrenciesWithRealShell(t *testing.T) {
	dir := t.TempDir()
	db := database.New()
	t.Cleanup(func() { _ = db.Close() })
	sh := shell.New(appstate.NewStore(filepath.Join(dir, "state.json")), db, appstate.Default(), "test",
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	env := newEnvWith(t, NewDatabaseService(sh), nil)
	ledgerpb.RegisterCurrencyServiceServer(env.rpc, NewCurrencyService(sh))

	if resp := env.call(ledgerpb.CurrencyServiceListCurrencyRowsMethod, `{}`); resp.Error == nil ||
		!strings.Contains(resp.Error.Message, "no database is open") {
		t.Fatalf("without database: error = %+v", resp.Error)
	}
	params := strings.Replace(createReq, "/data/home", filepath.ToSlash(filepath.Join(dir, "home")), 1)
	if resp := env.call(ledgerpb.DatabaseServiceCreateDatabaseMethod, params); resp.Error != nil {
		t.Fatalf("create: %+v", resp.Error)
	}

	got := parseCurrencyResult(t, env.call(ledgerpb.CurrencyServiceCreateCurrencyMethod, coinJSON))
	if got.Currency == nil || got.Currency.ID != "XYZ" {
		t.Fatalf("create: %+v", got)
	}
	got = parseCurrencyResult(t, env.call(ledgerpb.CurrencyServiceCreateCurrencyMethod, coinJSON))
	if got.Currency != nil || len(got.Violations) != 1 || got.Violations[0].Field != "id" {
		t.Errorf("duplicate: %+v", got)
	}
	got = parseCurrencyResult(t, env.call(ledgerpb.CurrencyServiceUpdateCurrencyMethod,
		`{"id":"USD","currency":{"id":"USX","symbol":"$","name":"US Dollar","denom":100}}`))
	if got.Currency != nil || len(got.Violations) != 1 || got.Violations[0].Key != "error.currency_used" ||
		!strings.Contains(got.Violations[0].Params["tables"], "settings") {
		t.Errorf("update used: %+v", got)
	}
	got = parseCurrencyResult(t, env.call(ledgerpb.CurrencyServiceUpdateCurrencyMethod,
		`{"id":"XYZ","currency":{"id":"ABC","name":"My coin","denom":10}}`))
	if got.Currency == nil || got.Currency.ID != "ABC" || got.Currency.Denom != 10 || got.Currency.Symbol != "" {
		t.Errorf("update unused: %+v", got)
	}
	if resp := env.call(ledgerpb.CurrencyServiceUpdateCurrencyMethod, `{"id":"NOP","currency":`+coinJSON+`}`); resp.Error == nil ||
		resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, "not found") {
		t.Errorf("unknown id: error = %+v", resp.Error)
	}

	resp := env.call(ledgerpb.CurrencyServiceDeleteCurrencyMethod, `{"id":"USD"}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), "error.currency_used") {
		t.Errorf("delete used: result = %s, error = %+v", resp.Result, resp.Error)
	}
	if resp = env.call(ledgerpb.CurrencyServiceDeleteCurrencyMethod, `{"id":"ABC"}`); resp.Error != nil ||
		strings.Contains(string(resp.Result), "error.") {
		t.Errorf("delete unused: result = %s, error = %+v", resp.Result, resp.Error)
	}
	if resp = env.call(ledgerpb.CurrencyServiceDeleteCurrencyMethod, `{"id":"ABC"}`); resp.Error == nil ||
		!strings.Contains(resp.Error.Message, "not found") {
		t.Errorf("delete unknown: error = %+v", resp.Error)
	}

	resp = env.call(ledgerpb.CurrencyServiceListCurrencyRowsMethod, `{}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"used":true`) {
		t.Errorf("list: result = %.100s, error = %+v", resp.Result, resp.Error)
	}
}
