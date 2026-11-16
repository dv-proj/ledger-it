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
	t       *testing.T
	creator *DatabaseCreatorMock
	rpc     *jsonrpc.Server
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	return newEnvWith(t, NewDatabaseService(nil), nil)
}

func newEnvWith(t *testing.T, svc *DatabaseService, creator *DatabaseCreatorMock) *testEnv {
	t.Helper()
	rpc := jsonrpc.NewServer(slog.New(slog.NewTextHandler(io.Discard, nil)))
	ledgerpb.RegisterDatabaseServiceServer(rpc, svc)
	ledgerpb.RegisterReferenceServiceServer(rpc, NewReferenceService())
	return &testEnv{t: t, creator: creator, rpc: rpc}
}

// newMockedEnv создает окружение с моком оболочки.
func newMockedEnv(t *testing.T) *testEnv {
	t.Helper()
	creator := NewDatabaseCreatorMock(minimock.NewController(t))
	return newEnvWith(t, NewDatabaseService(creator), creator)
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
	`"currency":{"id":"USD","symbol":"$","name":"US Dollar","denom":100},"separator":":","test_data":true}`

func TestCreateDatabaseConvertsRequest(t *testing.T) {
	env := newMockedEnv(t)
	wantParams := database.CreateParams{
		Title:     "Home",
		Language:  "ru_RU",
		Currency:  ledger.Currency{ID: "USD", Symbol: "$", Name: "US Dollar", Denom: 100},
		Separator: ":",
		TestData:  true,
	}
	env.creator.CreateDatabaseMock.Expect(minimock.AnyContext, "/data/home.ledgerit", wantParams).
		Return(database.Info{Path: "/data/home.ledgerit", Title: "Home"}, nil)
	resp := env.call(ledgerpb.DatabaseServiceCreateDatabaseMethod, createReq)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got struct {
		Path  string `json:"path"`
		Title string `json:"title"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || got.Path != "/data/home.ledgerit" || got.Title != "Home" {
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
		{"no currency", `{"path":"/x/a","title":"t"}`, nil, jsonrpc.CodeInvalidParams, "currency is required"},
		{"validation error", createReq, &database.ValidationError{Err: errors.New("database title is empty")},
			jsonrpc.CodeInvalidParams, "database title is empty"},
		{"wrapped validation error", createReq, wrapped(&database.ValidationError{Err: errors.New("bad separator")}),
			jsonrpc.CodeInvalidParams, "bad separator"},
		{"other error", createReq, errors.New("disk is full"), jsonrpc.CodeApplication, "disk is full"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newMockedEnv(t)
			if tt.mockErr != nil {
				env.creator.CreateDatabaseMock.Return(database.Info{}, tt.mockErr)
			}
			resp := env.call(ledgerpb.DatabaseServiceCreateDatabaseMethod, tt.params)
			if resp.Error == nil || resp.Error.Code != tt.wantCode || !strings.Contains(resp.Error.Message, tt.wantMsg) {
				t.Errorf("error = %+v, want code %d containing %q", resp.Error, tt.wantCode, tt.wantMsg)
			}
		})
	}
}

func wrapped(err error) error { return errors.Join(errors.New("create database"), err) }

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

	bad := strings.Replace(params, `"separator":":"`, `"separator":"~"`, 1)
	if resp = env.call(ledgerpb.DatabaseServiceCreateDatabaseMethod, bad); resp.Error == nil ||
		resp.Error.Code != jsonrpc.CodeInvalidParams {
		t.Errorf("invalid separator: error = %+v", resp.Error)
	}
	wantData := map[string]any{"violations": []any{map[string]any{
		"field": "separator", "key": "dialog.create_db.error.separator_invalid",
		"params": map[string]any{}, "message": "separator must not be the full code separator"}}}
	if gotData := normalizeJSON(t, resp.Error.Data); !reflect.DeepEqual(gotData, wantData) {
		t.Errorf("error data = %v, want %v", gotData, wantData)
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
		return `{"title":"` + title + `","language":"` + lang + `","currency":` + cur + `,"separator":"` + sep + `"}`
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
		{name: "separator", params: mk("T", "en_US", okCur, "a"), want: [][2]string{{"separator", "dialog.create_db.error.separator_invalid"}}},
		{name: "several at once", params: mk("", "en_US", `{"id":"x","name":"n","denom":100}`, "a"),
			want: [][2]string{{"title", "dialog.create_db.error.title_required"},
				{"currency.id", "dialog.create_db.error.code_invalid"}, {"separator", "dialog.create_db.error.separator_invalid"}}},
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
