package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"reflect"
	"strconv"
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

// rateEnv - JSON-RPC сервер сервиса курсов с моком оболочки.
type rateEnv struct {
	*testEnv
	rates *ExchangeRateShellMock
}

func newRateEnv(t *testing.T) *rateEnv {
	t.Helper()
	mock := NewExchangeRateShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterExchangeRateServiceServer(env.rpc, NewExchangeRateService(mock))
	return &rateEnv{testEnv: env, rates: mock}
}

var (
	usd = ledger.Currency{ID: "USD", Symbol: "$", Name: "US Dollar", Denom: 100}
	eur = ledger.Currency{ID: "EUR", Symbol: "€", Name: "Euro", Denom: 100}
)

const rateInputJSON = `{"date_time":20260315123045,"from_currency_id":"USD","to_currency_id":"EUR","from_amount":80,"to_amount":100}`

var wantRateInput = ledger.ExchangeRateInput{DateTime: 20260315123045, From: "USD", To: "EUR", FromAmount: 80, ToAmount: 100}

// storedRate - сохраненный курс из тестов, как его видит клиент.
func storedRate() ledger.ExchangeRate {
	return ledger.ExchangeRate{ID: 7, DateTime: 20260315123045, From: eur, To: usd, FromAmount: 5, ToAmount: 4}
}

type currencyJSON struct {
	ID     string `json:"id"`
	Symbol string `json:"symbol"`
	Name   string `json:"name"`
	Denom  int    `json:"denom"`
}

type rateJSON struct {
	ID           int64        `json:"id,string"`
	DateTime     int64        `json:"date_time,string"`
	FromCurrency currencyJSON `json:"from_currency"`
	ToCurrency   currencyJSON `json:"to_currency"`
	FromAmount   int64        `json:"from_amount,string"`
	ToAmount     int64        `json:"to_amount,string"`
}

func TestListExchangeRatesConvertsFilterAndResult(t *testing.T) {
	env := newRateEnv(t)
	env.rates.ListExchangeRatesMock.Expect(minimock.AnyContext,
		ledger.RateFilter{DateFrom: 20260101000000, DateTo: 20261231235959, Currency: "EUR"}).
		Return([]ledger.ExchangeRate{storedRate()}, nil)
	resp := env.call(ledgerpb.ExchangeRateServiceListExchangeRatesMethod,
		`{"date_from":20260101000000,"date_to":20261231235959,"currency_id":"EUR"}`)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got struct {
		Rates []map[string]any `json:"rates"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || len(got.Rates) != 1 {
		t.Fatalf("result = %s, err = %v", resp.Result, err)
	}
	r := got.Rates[0]
	from, _ := r["from_currency"].(map[string]any)
	to, _ := r["to_currency"].(map[string]any)
	if from["id"] != "EUR" || from["symbol"] != "€" || from["name"] != "Euro" || from["denom"] != float64(100) ||
		to["id"] != "USD" || to["name"] != "US Dollar" {
		t.Errorf("currencies = %v / %v", from, to)
	}
	for k, want := range map[string]any{"id": 7, "date_time": 20260315123045, "from_amount": 5, "to_amount": 4} {
		if !jsonNumberIs(r[k], want) {
			t.Errorf("%s = %v, want %v", k, r[k], want)
		}
	}
}

// jsonNumberIs сравнивает число из JSON (int64 в protobuf JSON может быть строкой) с ожидаемым.
func jsonNumberIs(got, want any) bool {
	w, _ := json.Marshal(want)
	g, _ := json.Marshal(got)
	return strings.Trim(string(g), `"`) == string(w)
}

func TestCreateAndUpdateExchangeRate(t *testing.T) {
	t.Run("create", func(t *testing.T) {
		env := newRateEnv(t)
		env.rates.CreateExchangeRateMock.Expect(minimock.AnyContext, wantRateInput).Return(storedRate(), nil, nil)
		resp := env.call(ledgerpb.ExchangeRateServiceCreateExchangeRateMethod, rateInputJSON)
		assertRateResult(t, resp, "")
	})
	t.Run("update", func(t *testing.T) {
		env := newRateEnv(t)
		env.rates.UpdateExchangeRateMock.Expect(minimock.AnyContext, 7, wantRateInput).Return(storedRate(), nil, nil)
		resp := env.call(ledgerpb.ExchangeRateServiceUpdateExchangeRateMethod, `{"id":7,"rate":`+rateInputJSON+`}`)
		assertRateResult(t, resp, "")
	})
}

func TestDeleteExchangeRate(t *testing.T) {
	env := newRateEnv(t)
	env.rates.DeleteExchangeRateMock.Expect(minimock.AnyContext, 7).Return(nil, nil)
	if resp := env.call(ledgerpb.ExchangeRateServiceDeleteExchangeRateMethod, `{"id":7}`); resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	env = newRateEnv(t)
	env.rates.DeleteExchangeRateMock.Return([]ledger.Violation{{Field: "id", Key: "error.x", Message: "locked"}}, nil)
	if resp := env.call(ledgerpb.ExchangeRateServiceDeleteExchangeRateMethod, `{"id":7}`); resp.Error != nil ||
		!strings.Contains(string(resp.Result), `"error.x"`) {
		t.Errorf("violations: result = %s, error = %+v", resp.Result, resp.Error)
	}
	env = newRateEnv(t)
	env.rates.DeleteExchangeRateMock.Return(nil, errors.New("exchange rate not found: id 7"))
	resp := env.call(ledgerpb.ExchangeRateServiceDeleteExchangeRateMethod, `{"id":7}`)
	if resp.Error == nil || resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, "not found") {
		t.Errorf("error = %+v", resp.Error)
	}
	env = newRateEnv(t)
	env.rates.DeleteExchangeRateMock.Return(nil, database.ErrNoDatabase)
	if resp = env.call(ledgerpb.ExchangeRateServiceDeleteExchangeRateMethod, `{"id":7}`); resp.Error == nil ||
		!strings.Contains(resp.Error.Message, "no database is open") {
		t.Errorf("no database: error = %+v", resp.Error)
	}
}

// assertRateResult проверяет, что ответ содержит курс (wantKey пусто) либо одно нарушение с ключом wantKey.
func assertRateResult(t *testing.T, resp rpcResponse, wantKey string) {
	t.Helper()
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got struct {
		Rate       *rateJSON `json:"rate"`
		Violations []struct {
			Field string `json:"field"`
			Key   string `json:"key"`
		} `json:"violations"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil {
		t.Fatalf("result = %s, err = %v", resp.Result, err)
	}
	if wantKey == "" {
		if got.Rate == nil || got.Rate.ID != 7 || got.Rate.FromCurrency.ID != "EUR" || got.Rate.ToCurrency.ID != "USD" ||
			got.Rate.FromAmount != 5 || got.Rate.ToAmount != 4 || len(got.Violations) != 0 {
			t.Errorf("result = %s", resp.Result)
		}
		return
	}
	if got.Rate != nil || len(got.Violations) != 1 || got.Violations[0].Key != wantKey {
		t.Errorf("result = %s, want violation %s", resp.Result, wantKey)
	}
}

func TestExchangeRateViolationsInResult(t *testing.T) {
	vs := []ledger.Violation{ledger.UnknownRateCurrency("from_currency_id", "QQQ")}
	for _, method := range []string{ledgerpb.ExchangeRateServiceCreateExchangeRateMethod, ledgerpb.ExchangeRateServiceUpdateExchangeRateMethod} {
		t.Run(method, func(t *testing.T) {
			env := newRateEnv(t)
			params := rateInputJSON
			if method == ledgerpb.ExchangeRateServiceCreateExchangeRateMethod {
				env.rates.CreateExchangeRateMock.Return(ledger.ExchangeRate{}, vs, nil)
			} else {
				env.rates.UpdateExchangeRateMock.Return(ledger.ExchangeRate{}, vs, nil)
				params = `{"id":7,"rate":` + rateInputJSON + `}`
			}
			resp := env.call(method, params)
			assertRateResult(t, resp, "error.rate_currency_unknown")
			var got struct {
				Violations []struct {
					Field   string            `json:"field"`
					Params  map[string]string `json:"params"`
					Message string            `json:"message"`
				} `json:"violations"`
			}
			if err := json.Unmarshal(resp.Result, &got); err != nil || got.Violations[0].Field != "from_currency_id" ||
				!reflect.DeepEqual(got.Violations[0].Params, map[string]string{"id": "QQQ"}) || got.Violations[0].Message == "" {
				t.Errorf("violation = %s, err = %v", resp.Result, err)
			}
		})
	}
}

func TestExchangeRateErrors(t *testing.T) {
	boom := database.ErrNoDatabase
	env := newRateEnv(t)
	env.rates.ListExchangeRatesMock.Return(nil, boom)
	env.rates.CreateExchangeRateMock.Return(ledger.ExchangeRate{}, nil, boom)
	env.rates.UpdateExchangeRateMock.Return(ledger.ExchangeRate{}, nil, errors.New("exchange rate not found: id 7"))
	for method, params := range map[string]string{
		ledgerpb.ExchangeRateServiceListExchangeRatesMethod:  `{}`,
		ledgerpb.ExchangeRateServiceCreateExchangeRateMethod: rateInputJSON,
		ledgerpb.ExchangeRateServiceUpdateExchangeRateMethod: `{"id":7,"rate":` + rateInputJSON + `}`,
	} {
		resp := env.call(method, params)
		if resp.Error == nil || resp.Error.Code != jsonrpc.CodeApplication ||
			(!strings.Contains(resp.Error.Message, "no database is open") && !strings.Contains(resp.Error.Message, "not found")) {
			t.Errorf("%s: error = %+v", method, resp.Error)
		}
	}
	// Update без значений курса - неверные параметры.
	resp := newRateEnv(t).call(ledgerpb.ExchangeRateServiceUpdateExchangeRateMethod, `{"id":7}`)
	if resp.Error == nil || resp.Error.Code != jsonrpc.CodeInvalidParams {
		t.Errorf("missing rate: error = %+v", resp.Error)
	}
}

func TestListDatabaseCurrencies(t *testing.T) {
	env := newMockedEnv(t)
	env.shell.ListCurrenciesMock.Return([]ledger.Currency{eur, {ID: "XYZ", Name: "My coin", Denom: 1000}, usd}, nil)
	resp := env.call(ledgerpb.DatabaseServiceListDatabaseCurrenciesMethod, `{}`)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got struct {
		Currencies []currencyJSON `json:"currencies"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || len(got.Currencies) != 3 ||
		got.Currencies[0].ID != "EUR" || got.Currencies[0].Symbol != "€" || got.Currencies[1].Denom != 1000 ||
		got.Currencies[1].Symbol != "" || got.Currencies[2].ID != "USD" {
		t.Errorf("result = %s, err = %v", resp.Result, err)
	}

	env = newMockedEnv(t)
	env.shell.ListCurrenciesMock.Return(nil, database.ErrNoDatabase)
	if resp = env.call(ledgerpb.DatabaseServiceListDatabaseCurrenciesMethod, `{}`); resp.Error == nil ||
		!strings.Contains(resp.Error.Message, "no database is open") {
		t.Errorf("no database: error = %+v", resp.Error)
	}
}

func TestExchangeRatesWithRealShell(t *testing.T) {
	dir := t.TempDir()
	db := database.New()
	t.Cleanup(func() { _ = db.Close() })
	sh := shell.New(appstate.NewStore(filepath.Join(dir, "state.json")), db, appstate.Default(), "test",
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	env := newEnvWith(t, NewDatabaseService(sh), nil)
	ledgerpb.RegisterExchangeRateServiceServer(env.rpc, NewExchangeRateService(sh))

	// Без открытой БД - понятная ошибка.
	for _, m := range []string{ledgerpb.ExchangeRateServiceListExchangeRatesMethod, ledgerpb.DatabaseServiceListDatabaseCurrenciesMethod} {
		if resp := env.call(m, `{}`); resp.Error == nil || !strings.Contains(resp.Error.Message, "no database is open") {
			t.Fatalf("%s without database: error = %+v", m, resp.Error)
		}
	}
	params := strings.Replace(createReq, "/data/home", filepath.ToSlash(filepath.Join(dir, "home")), 1)
	if resp := env.call(ledgerpb.DatabaseServiceCreateDatabaseMethod, params); resp.Error != nil {
		t.Fatalf("create: %+v", resp.Error)
	}

	resp := env.call(ledgerpb.ExchangeRateServiceCreateExchangeRateMethod, rateInputJSON)
	assertRateResultFor(t, resp, "EUR", "USD", 5, 4)
	// Тестовые данные уже содержат курсы: id созданного курса берется из ответа.
	var created struct {
		Rate rateJSON `json:"rate"`
	}
	if err := json.Unmarshal(resp.Result, &created); err != nil || created.Rate.ID == 0 {
		t.Fatalf("created = %s, err = %v", resp.Result, err)
	}
	// Дубликат (в обратном порядке) - нарушение в ответе.
	dup := `{"date_time":20260315123045,"from_currency_id":"EUR","to_currency_id":"USD","from_amount":1,"to_amount":1}`
	assertRateResult(t, env.call(ledgerpb.ExchangeRateServiceCreateExchangeRateMethod, dup), "error.rate_duplicate")

	resp = env.call(ledgerpb.ExchangeRateServiceUpdateExchangeRateMethod,
		`{"id":`+strconv.FormatInt(created.Rate.ID, 10)+`,"rate":{"date_time":20260316000000,"from_currency_id":"EUR","to_currency_id":"USD","from_amount":100,"to_amount":110}}`)
	assertRateResultFor(t, resp, "EUR", "USD", 10, 11)
	if resp = env.call(ledgerpb.ExchangeRateServiceUpdateExchangeRateMethod, `{"id":99,"rate":`+rateInputJSON+`}`); resp.Error == nil ||
		resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, "not found") {
		t.Errorf("unknown id: error = %+v", resp.Error)
	}

	resp = env.call(ledgerpb.ExchangeRateServiceListExchangeRatesMethod, `{"currency_id":"USD","date_from":20260316000000,"date_to":20260316000000}`)
	var list struct {
		Rates []rateJSON `json:"rates"`
	}
	if err := json.Unmarshal(resp.Result, &list); err != nil || len(list.Rates) != 1 || list.Rates[0].DateTime != 20260316000000 ||
		list.Rates[0].FromCurrency.Name == "" {
		t.Errorf("list = %s, err = %v", resp.Result, err)
	}
	resp = env.call(ledgerpb.DatabaseServiceListDatabaseCurrenciesMethod, `{}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"id":"USD"`) {
		t.Errorf("currencies: result = %.100s, error = %+v", resp.Result, resp.Error)
	}
}

// assertRateResultFor проверяет курс в ответе без нарушений.
func assertRateResultFor(t *testing.T, resp rpcResponse, from, to string, fromAmount, toAmount int64) {
	t.Helper()
	var got struct {
		Rate *rateJSON `json:"rate"`
	}
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || got.Rate == nil || got.Rate.FromCurrency.ID != from ||
		got.Rate.ToCurrency.ID != to || got.Rate.FromAmount != fromAmount || got.Rate.ToAmount != toAmount ||
		strings.Contains(string(resp.Result), `"field"`) {
		t.Errorf("result = %s, err = %v", resp.Result, err)
	}
}

// ResolveRate переводит запрос в доменные типы и возвращает суммы курса и признак "найден"; ошибка оболочки - ошибка
// приложения.
func TestExchangeRateResolveRate(t *testing.T) {
	env := newRateEnv(t)
	type resolved struct {
		Found      bool  `json:"found"`
		FromAmount int64 `json:"from_amount,string"`
		ToAmount   int64 `json:"to_amount,string"`
	}
	env.rates.ResolveRateMock.When(minimock.AnyContext, "CHF", "EUR", 20260315123045).Then(22, 25, true, nil)
	env.rates.ResolveRateMock.When(minimock.AnyContext, "GBP", "JPY", 0).Then(0, 0, false, nil)
	var got resolved
	decodeResult(t, env.call(ledgerpb.ExchangeRateServiceResolveRateMethod,
		`{"date_time":20260315123045,"from_currency_id":"CHF","to_currency_id":"EUR"}`), &got)
	if got != (resolved{Found: true, FromAmount: 22, ToAmount: 25}) {
		t.Errorf("found rate = %+v", got)
	}
	resp := env.call(ledgerpb.ExchangeRateServiceResolveRateMethod, `{"from_currency_id":"GBP","to_currency_id":"JPY"}`)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	got = resolved{}
	if err := json.Unmarshal(resp.Result, &got); err != nil || got != (resolved{}) {
		t.Errorf("missing rate = %s, %v", resp.Result, err)
	}

	failing := newRateEnv(t)
	failing.rates.ResolveRateMock.Return(0, 0, false, database.ErrNoDatabase)
	if resp = failing.call(ledgerpb.ExchangeRateServiceResolveRateMethod, `{}`); resp.Error == nil ||
		resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, "no database is open") {
		t.Errorf("error = %+v", resp.Error)
	}
}
