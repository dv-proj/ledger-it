package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/appstate"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/ledger"
	"github.com/dv-proj/ledger-it/internal/shell"
)

// testEnv - JSON-RPC сервер с зарегистрированными сервисами и мок оболочки.
type testEnv struct {
	t     *testing.T
	shell *DatabaseShellMock
	rpc   *jsonrpc.Server
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	return newEnvWith(t, NewDatabaseService(nil), nil)
}

func newEnvWith(t *testing.T, svc *DatabaseService, mock *DatabaseShellMock) *testEnv {
	t.Helper()
	rpc := jsonrpc.NewServer(slog.New(slog.NewTextHandler(io.Discard, nil)))
	ledgerpb.RegisterDatabaseServiceServer(rpc, svc)
	ledgerpb.RegisterReferenceServiceServer(rpc, NewReferenceService())
	return &testEnv{t: t, shell: mock, rpc: rpc}
}

// newMockedEnv создает окружение с моком оболочки.
func newMockedEnv(t *testing.T) *testEnv {
	t.Helper()
	sh := NewDatabaseShellMock(minimock.NewController(t))
	return newEnvWith(t, NewDatabaseService(sh), sh)
}

type rpcResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *jsonrpc.Error  `json:"error"`
}

// call выполняет запрос JSON-RPC и разбирает ответ.
func (e *testEnv) call(method, params string) rpcResponse {
	e.t.Helper()
	req := `{"jsonrpc":"2.0","id":1,"method":"` + method + `","params":` + params + `}`
	var resp rpcResponse
	if err := json.Unmarshal(e.rpc.Handle(context.Background(), []byte(req)), &resp); err != nil {
		e.t.Fatal(err)
	}
	return resp
}

const createReq = `{"path":"/data/home","title":"Home","language":"ru_RU",` +
	`"currency":{"id":"USD","symbol":"$","name":"US Dollar","denom":100},"code_separator":":","date_format":"YYYY.MM.DD","time_format":"hh:mm:ss","decimal_separator":",","test_data":true}`

func TestCreateDatabaseConvertsRequest(t *testing.T) {
	env := newMockedEnv(t)
	wantParams := database.CreateParams{
		Title:            "Home",
		Language:         "ru_RU",
		Currency:         ledger.Currency{ID: "USD", Symbol: "$", Name: "US Dollar", Denom: 100},
		CodeSeparator:    ":",
		DateFormat:       "YYYY.MM.DD",
		TimeFormat:       "hh:mm:ss",
		DecimalSeparator: ",",
		TestData:         true,
	}
	env.shell.CreateDatabaseMock.Expect(minimock.AnyContext, "/data/home.ledgerit", wantParams).
		Return(database.Info{Path: "/data/home.ledgerit", Title: "Home"}, nil, nil)
	resp := env.call(ledgerpb.DatabaseServiceCreateDatabaseMethod, createReq)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got struct {
		Info struct {
			Path  string `json:"path"`
			Title string `json:"title"`
		} `json:"info"`
		Violations violationsJSONList `json:"violations"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || got.Info.Path != "/data/home.ledgerit" ||
		got.Info.Title != "Home" || len(got.Violations) != 0 {
		t.Errorf("result = %s, err = %v", resp.Result, err)
	}
}

func TestCreateDatabaseErrors(t *testing.T) {
	tests := []struct {
		name     string
		params   string
		mockErr  error // если не nil, мок будет вызван и вернет эту ошибку
		wantCode int
		wantMsg  string
	}{
		{"empty path", `{"title":"t","currency":{"id":"USD"}}`, nil, jsonrpc.CodeInvalidParams, "empty database path"},
		{"other error", createReq, errors.New("disk is full"), jsonrpc.CodeApplication, "disk is full"},
		{"wrapped error", createReq, errors.Join(errors.New("create database"), errors.New("disk is full")),
			jsonrpc.CodeApplication, "disk is full"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newMockedEnv(t)
			if tt.mockErr != nil {
				env.shell.CreateDatabaseMock.Return(database.Info{}, nil, tt.mockErr)
			}
			resp := env.call(ledgerpb.DatabaseServiceCreateDatabaseMethod, tt.params)
			if resp.Error == nil || resp.Error.Code != tt.wantCode || !strings.Contains(resp.Error.Message, tt.wantMsg) {
				t.Errorf("error = %+v, want code %d containing %q", resp.Error, tt.wantCode, tt.wantMsg)
			}
		})
	}
}

func TestCreateDatabaseViolations(t *testing.T) {
	env := newMockedEnv(t)
	env.shell.CreateDatabaseMock.Return(database.Info{}, []ledger.Violation{
		{Field: "title", Key: "dialog.create_db.error.title_required", Message: "database title is empty"}}, nil)
	resp := env.call(ledgerpb.DatabaseServiceCreateDatabaseMethod, createReq)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got struct {
		Info       *json.RawMessage   `json:"info"`
		Violations violationsJSONList `json:"violations"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || got.Info != nil || len(got.Violations) != 1 ||
		got.Violations[0].Field != "title" || got.Violations[0].Key != "dialog.create_db.error.title_required" {
		t.Errorf("result = %s, err = %v", resp.Result, err)
	}
}

func TestCreateDatabaseWithRealShell(t *testing.T) {
	dir := t.TempDir()
	store := appstate.NewStore(filepath.Join(dir, "state.json"))
	st := appstate.Default()
	db := database.New()
	t.Cleanup(func() { _ = db.Close() })
	sh := shell.New(store, db, st, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	env := newEnvWith(t, NewDatabaseService(sh), nil)

	params := strings.Replace(createReq, "/data/home", filepath.ToSlash(filepath.Join(dir, "home")), 1)
	resp := env.call(ledgerpb.DatabaseServiceCreateDatabaseMethod, params)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	want := filepath.Join(dir, "home.ledgerit")
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("database file: %v", err)
	}
	if snap := sh.Snapshot(); string(snap.DBPath) != want || snap.DBTitle != "Home" {
		t.Errorf("snapshot = %+v", snap)
	}

	bad := strings.Replace(params, `"code_separator":":"`, `"code_separator":"~"`, 1)
	bad = strings.Replace(bad, `home"`, `bad"`, 1)
	if resp = env.call(ledgerpb.DatabaseServiceCreateDatabaseMethod, bad); resp.Error != nil {
		t.Fatalf("invalid separator: error = %+v", resp.Error)
	}
	wantRes := map[string]any{"info": nil, "violations": []any{map[string]any{
		"field": "code_separator", "key": "dialog.create_db.error.separator_invalid",
		"params": map[string]any{}, "message": "code separator must not be the full code separator \"~\""}}}
	if got := normalizeJSON(t, resp.Result); !reflect.DeepEqual(got, wantRes) {
		t.Errorf("result = %v, want %v", got, wantRes)
	}

	// Отсутствующая валюта - нарушения ее полей, а не ошибка.
	noCur := `{"path":"` + filepath.ToSlash(filepath.Join(dir, "nocur")) + `","title":"T","language":"en_US",` +
		`"code_separator":":","date_format":"YYYY.MM.DD","time_format":"hh:mm:ss","decimal_separator":"."}`
	if resp = env.call(ledgerpb.DatabaseServiceCreateDatabaseMethod, noCur); resp.Error != nil {
		t.Fatalf("no currency: error = %+v", resp.Error)
	}
	var res struct {
		Violations violationsJSONList `json:"violations"`
	}
	if err := json.Unmarshal(resp.Result, &res); err != nil || len(res.Violations) == 0 ||
		res.Violations[0].Field != "currency.id" {
		t.Errorf("no currency: result = %s", resp.Result)
	}
	for _, name := range []string{"bad.ledgerit", "nocur.ledgerit"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s must not be created: %v", name, err)
		}
	}
	if snap := sh.Snapshot(); string(snap.DBPath) != want {
		t.Errorf("failed create changed the state: %+v", snap)
	}
}

// normalizeJSON приводит значение к виду, получаемому разбором JSON.
func normalizeJSON(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var res any
	if err = json.Unmarshal(b, &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func TestValidateCreateDatabase(t *testing.T) {
	isoName := ledger.ISOCurrencies("en_US")[0]
	mk := func(title, lang, cur, sep string) string {
		return `{"title":"` + title + `","language":"` + lang + `","currency":` + cur + `,"code_separator":"` + sep + `","date_format":"YYYY-MM-DD","time_format":"hh:mm:ss","decimal_separator":"."}`
	}
	okCur := `{"id":"XYZ","symbol":"$","name":"My coin","denom":100}`
	tests := []struct {
		name       string
		params     string
		want       [][2]string // поле и ключ
		wantParams map[string]string
	}{
		{name: "valid with duplicate symbol", params: mk("T", "en_US", okCur, ":")},
		{name: "title", params: mk(" ", "en_US", okCur, ":"), want: [][2]string{{"title", "dialog.create_db.error.title_required"}}},
		{name: "language", params: mk("T", "xx_XX", okCur, ":"), want: [][2]string{{"language", "dialog.create_db.error.language_unknown"}}},
		{name: "code", params: mk("T", "en_US", `{"id":"xyz","name":"n","denom":100}`, ":"),
			want: [][2]string{{"currency.id", "dialog.create_db.error.code_invalid"}}},
		{name: "symbol", params: mk("T", "en_US", `{"id":"XYZ","symbol":"123456789","name":"n","denom":100}`, ":"),
			want: [][2]string{{"currency.symbol", "dialog.create_db.error.symbol_invalid"}}},
		{name: "name", params: mk("T", "en_US", `{"id":"XYZ","name":"","denom":100}`, ":"),
			want: [][2]string{{"currency.name", "dialog.create_db.error.name_required"}}},
		{name: "name conflict", params: mk("T", "en_US", `{"id":"XYZ","name":"`+isoName.Name+`","denom":100}`, ":"),
			want: [][2]string{{"currency.name", "dialog.create_db.error.name_conflict"}}, wantParams: map[string]string{"id": string(isoName.ID)}},
		{name: "denom", params: mk("T", "en_US", `{"id":"XYZ","name":"n","denom":7}`, ":"),
			want: [][2]string{{"currency.denom", "dialog.create_db.error.denom_invalid"}}},
		{name: "separator", params: mk("T", "en_US", okCur, "a"), want: [][2]string{{"code_separator", "dialog.create_db.error.separator_invalid"}}},
		{name: "several at once", params: mk("", "en_US", `{"id":"x","name":"n","denom":100}`, "a"),
			want: [][2]string{{"title", "dialog.create_db.error.title_required"},
				{"currency.id", "dialog.create_db.error.code_invalid"}, {"code_separator", "dialog.create_db.error.separator_invalid"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newTestEnv(t)
			resp := env.call(ledgerpb.DatabaseServiceValidateCreateDatabaseMethod, tt.params)
			if resp.Error != nil {
				t.Fatalf("unexpected rpc error: %+v", resp.Error)
			}
			var res struct {
				Violations []struct {
					Field   string            `json:"field"`
					Key     string            `json:"key"`
					Message string            `json:"message"`
					Params  map[string]string `json:"params"`
				} `json:"violations"`
			}
			if err := json.Unmarshal(resp.Result, &res); err != nil {
				t.Fatal(err)
			}
			if len(res.Violations) != len(tt.want) {
				t.Fatalf("violations = %+v, want %v", res.Violations, tt.want)
			}
			for i, w := range tt.want {
				if v := res.Violations[i]; v.Field != w[0] || v.Key != w[1] || v.Message == "" {
					t.Errorf("violation %d = %+v, want %v", i, v, w)
				}
			}
			if tt.wantParams != nil && !reflect.DeepEqual(res.Violations[0].Params, tt.wantParams) {
				t.Errorf("params = %v, want %v", res.Violations[0].Params, tt.wantParams)
			}
		})
	}
}

func TestListCurrencies(t *testing.T) {
	env := newTestEnv(t)
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		resp := env.call(ledgerpb.ReferenceServiceListCurrenciesMethod, `{"language":"`+string(lang)+`"}`)
		if resp.Error != nil {
			t.Fatalf("%s: error = %+v", lang, resp.Error)
		}
		var got struct {
			Currencies []struct {
				ID     string `json:"id"`
				Symbol string `json:"symbol"`
				Name   string `json:"name"`
				Denom  int    `json:"denom"`
			} `json:"currencies"`
		}
		if err := json.Unmarshal(resp.Result, &got); err != nil {
			t.Fatal(err)
		}
		want := ledger.ISOCurrencies(lang)
		if len(got.Currencies) != len(want) {
			t.Fatalf("%s: %d currencies, want %d", lang, len(got.Currencies), len(want))
		}
		for i, c := range got.Currencies {
			if c.ID != string(want[i].ID) || c.Name != want[i].Name || c.Symbol != want[i].Symbol || c.Denom != int(want[i].Denom) {
				t.Fatalf("%s: currency %d = %+v, want %+v", lang, i, c, want[i])
			}
		}
	}
}

func TestListCurrenciesErrors(t *testing.T) {
	env := newTestEnv(t)
	for name, params := range map[string]string{"unknown language": `{"language":"xx_XX"}`, "no language": `{}`} {
		resp := env.call(ledgerpb.ReferenceServiceListCurrenciesMethod, params)
		if resp.Error == nil || resp.Error.Code != jsonrpc.CodeInvalidParams {
			t.Errorf("%s: error = %+v", name, resp.Error)
		}
	}
}

const settingsReq = `{"title":"Work","default_currency_id":"EUR","language":"ru_RU","code_separator":"/",` +
	`"date_format":"DD.MM.YYYY","time_format":"hh:mm","decimal_separator":","}`

var wantSettingsUpdate = database.SettingsUpdate{Title: "Work", DefaultCurrency: "EUR", Language: "ru_RU",
	CodeSeparator: "/", DateFormat: "DD.MM.YYYY", TimeFormat: "hh:mm", DecimalSeparator: ","}

func TestGetSettings(t *testing.T) {
	env := newMockedEnv(t)
	created := time.Date(2026, 11, 15, 10, 20, 30, 0, time.UTC)
	env.shell.SettingsMock.Return(database.Settings{CreatedAt: created, Title: "Home", DefaultCurrency: "USD",
		Language: "en_US", CodeSeparator: ":", DateFormat: "YYYY-MM-DD", TimeFormat: "hh:mm:ss", DecimalSeparator: "."}, nil)
	resp := env.call(ledgerpb.DatabaseServiceGetSettingsMethod, `{}`)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got map[string]any
	if err := json.Unmarshal(resp.Result, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"created_at": "20261115102030", "title": "Home", "default_currency_id": "USD",
		"language": "en_US", "code_separator": ":", "date_format": "YYYY-MM-DD", "time_format": "hh:mm:ss",
		"decimal_separator": "."}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("result = %v, want %v", got, want)
	}
}

func TestSettingsConvertsRequestAndViolations(t *testing.T) {
	vs := []ledger.Violation{{Field: "date_format", Key: "error.date_format_invalid", Message: "bad"}}
	for _, method := range []string{ledgerpb.DatabaseServiceValidateSettingsMethod, ledgerpb.DatabaseServiceUpdateSettingsMethod} {
		t.Run(method, func(t *testing.T) {
			env := newMockedEnv(t)
			if method == ledgerpb.DatabaseServiceValidateSettingsMethod {
				env.shell.ValidateSettingsMock.Expect(minimock.AnyContext, wantSettingsUpdate).Return(vs, nil)
			} else {
				env.shell.UpdateSettingsMock.Expect(minimock.AnyContext, wantSettingsUpdate).Return(vs, nil)
			}
			resp := env.call(method, settingsReq)
			if resp.Error != nil {
				t.Fatalf("error = %+v", resp.Error)
			}
			var got struct {
				Violations []struct {
					Field string `json:"field"`
					Key   string `json:"key"`
				} `json:"violations"`
			}
			if err := json.Unmarshal(resp.Result, &got); err != nil || len(got.Violations) != 1 ||
				got.Violations[0].Field != "date_format" || got.Violations[0].Key != "error.date_format_invalid" {
				t.Errorf("result = %s, err = %v", resp.Result, err)
			}
		})
	}
}

func TestSettingsErrors(t *testing.T) {
	env := newMockedEnv(t)
	env.shell.SettingsMock.Return(database.Settings{}, database.ErrNoDatabase)
	env.shell.ValidateSettingsMock.Return(nil, database.ErrNoDatabase)
	env.shell.UpdateSettingsMock.Return(nil, database.ErrNoDatabase)
	for _, m := range []string{ledgerpb.DatabaseServiceGetSettingsMethod,
		ledgerpb.DatabaseServiceValidateSettingsMethod, ledgerpb.DatabaseServiceUpdateSettingsMethod} {
		resp := env.call(m, settingsReq)
		if resp.Error == nil || resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, "no database is open") {
			t.Errorf("%s: error = %+v", m, resp.Error)
		}
	}
}

func TestSettingsWithRealShell(t *testing.T) {
	dir := t.TempDir()
	db := database.New()
	t.Cleanup(func() { _ = db.Close() })
	sh := shell.New(appstate.NewStore(filepath.Join(dir, "state.json")), db, appstate.Default(), "test",
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	env := newEnvWith(t, NewDatabaseService(sh), nil)

	// Без открытой БД - понятная ошибка.
	if resp := env.call(ledgerpb.DatabaseServiceGetSettingsMethod, `{}`); resp.Error == nil ||
		!strings.Contains(resp.Error.Message, "no database is open") {
		t.Fatalf("no database: error = %+v", resp.Error)
	}

	params := strings.Replace(createReq, "/data/home", filepath.ToSlash(filepath.Join(dir, "home")), 1)
	if resp := env.call(ledgerpb.DatabaseServiceCreateDatabaseMethod, params); resp.Error != nil {
		t.Fatalf("create: %+v", resp.Error)
	}
	if resp := env.call(ledgerpb.DatabaseServiceUpdateSettingsMethod, settingsReq); resp.Error != nil ||
		strings.Contains(string(resp.Result), "field") {
		t.Fatalf("update: result = %s, error = %+v", resp.Result, resp.Error)
	}
	if got := sh.Snapshot().DBTitle; got != "Work" {
		t.Errorf("title in the snapshot = %q", got)
	}
	resp := env.call(ledgerpb.DatabaseServiceGetSettingsMethod, `{}`)
	var got struct {
		Title            string `json:"title"`
		CodeSeparator    string `json:"code_separator"`
		DateFormat       string `json:"date_format"`
		DecimalSeparator string `json:"decimal_separator"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || got.Title != "Work" || got.CodeSeparator != "/" ||
		got.DateFormat != "DD.MM.YYYY" || got.DecimalSeparator != "," {
		t.Errorf("settings = %s, err = %v", resp.Result, err)
	}

	bad := strings.Replace(settingsReq, `"EUR"`, `"QQQ"`, 1)
	resp = env.call(ledgerpb.DatabaseServiceUpdateSettingsMethod, bad)
	if resp.Error != nil || !strings.Contains(string(resp.Result), "error.default_currency_unknown") {
		t.Errorf("unknown currency: result = %s, error = %+v", resp.Result, resp.Error)
	}
}

// reopenTestDataPeriod отменяет закрытие периода из тестовых данных созданной БД: тесты проводят операции на
// фиксированные даты, которые оно закрыло бы.
func reopenTestDataPeriod(t *testing.T, db *database.Service) {
	t.Helper()
	if vs, err := db.ReopenLastPeriod(context.Background()); err != nil || len(vs) > 0 {
		t.Fatalf("reopen the test data period: err = %v, violations = %+v", err, vs)
	}
}
