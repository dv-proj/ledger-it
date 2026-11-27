package jsonrpc_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
)

type fakeDatabase struct {
	got *ledgerpb.CreateDatabaseRequest
	err error
}

func (f *fakeDatabase) ValidateCreateDatabase(context.Context, *ledgerpb.CreateDatabaseRequest) (*ledgerpb.ValidationResult, error) {
	return &ledgerpb.ValidationResult{}, nil
}

func (f *fakeDatabase) GetSettings(context.Context, *ledgerpb.GetSettingsRequest) (*ledgerpb.Settings, error) {
	return &ledgerpb.Settings{}, nil
}

func (f *fakeDatabase) ValidateSettings(context.Context, *ledgerpb.UpdateSettingsRequest) (*ledgerpb.ValidationResult, error) {
	return &ledgerpb.ValidationResult{}, nil
}

func (f *fakeDatabase) UpdateSettings(context.Context, *ledgerpb.UpdateSettingsRequest) (*ledgerpb.ValidationResult, error) {
	return &ledgerpb.ValidationResult{}, nil
}

func (f *fakeDatabase) ListDatabaseCurrencies(context.Context, *ledgerpb.ListDatabaseCurrenciesRequest) (*ledgerpb.ListCurrenciesResponse, error) {
	return &ledgerpb.ListCurrenciesResponse{}, nil
}

func (f *fakeDatabase) CreateDatabase(_ context.Context, req *ledgerpb.CreateDatabaseRequest) (*ledgerpb.CreateDatabaseResult, error) {
	f.got = req
	if f.err != nil {
		return nil, f.err
	}
	return &ledgerpb.CreateDatabaseResult{Info: &ledgerpb.DatabaseInfo{Path: req.GetPath(), Title: req.GetTitle()}}, nil
}

type testEnv struct {
	srv *jsonrpc.Server
	db  *fakeDatabase
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	env := &testEnv{
		srv: jsonrpc.NewServer(slog.New(slog.NewTextHandler(io.Discard, nil))),
		db:  &fakeDatabase{},
	}
	ledgerpb.RegisterDatabaseServiceServer(env.srv, env.db)
	env.srv.Register("test.Panic", func(context.Context, json.RawMessage) (any, error) { panic("boom") })
	env.srv.Register("test.Passthrough", func(context.Context, json.RawMessage) (any, error) {
		return nil, &jsonrpc.Error{Code: 42, Message: "custom", Data: "extra"}
	})
	env.srv.Register("test.Plain", func(context.Context, json.RawMessage) (any, error) {
		return map[string]int{"n": 1}, nil
	})
	return env
}

func (e *testEnv) call(t *testing.T, req string) map[string]json.RawMessage {
	t.Helper()
	out := e.srv.Handle(context.Background(), []byte(req))
	if out == nil {
		return nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatalf("response is not a JSON object: %s", out)
	}
	return m
}

func errorCode(t *testing.T, m map[string]json.RawMessage) int {
	t.Helper()
	var e jsonrpc.Error
	if err := json.Unmarshal(m["error"], &e); err != nil {
		t.Fatalf("no error in response: %v", m)
	}
	return e.Code
}

func TestServerErrors(t *testing.T) {
	tests := []struct {
		name string
		req  string
		code int
	}{
		{"parse error", `{"jsonrpc":`, jsonrpc.CodeParseError},
		{"not an object", `42`, jsonrpc.CodeInvalidRequest},
		{"batch", `[{"jsonrpc":"2.0","id":1,"method":"test.Plain"}]`, jsonrpc.CodeInvalidRequest},
		{"wrong version", `{"jsonrpc":"1.0","id":1,"method":"test.Plain"}`, jsonrpc.CodeInvalidRequest},
		{"no method", `{"jsonrpc":"2.0","id":1}`, jsonrpc.CodeInvalidRequest},
		{"unknown method", `{"jsonrpc":"2.0","id":1,"method":"nope"}`, jsonrpc.CodeMethodNotFound},
		{"array params", `{"jsonrpc":"2.0","id":1,"method":"ledger.DatabaseService.CreateDatabase","params":[1]}`, jsonrpc.CodeInvalidParams},
		{"bad field type", `{"jsonrpc":"2.0","id":1,"method":"ledger.DatabaseService.CreateDatabase","params":{"path":5}}`, jsonrpc.CodeInvalidParams},
		{"panic", `{"jsonrpc":"2.0","id":1,"method":"test.Panic"}`, jsonrpc.CodeInternalError},
		{"passthrough", `{"jsonrpc":"2.0","id":1,"method":"test.Passthrough"}`, 42},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newTestEnv(t)
			if got := errorCode(t, env.call(t, tt.req)); got != tt.code {
				t.Fatalf("error code = %d, want %d", got, tt.code)
			}
		})
	}
}

func TestServerPassthroughData(t *testing.T) {
	m := newTestEnv(t).call(t, `{"jsonrpc":"2.0","id":1,"method":"test.Passthrough"}`)
	var e jsonrpc.Error
	if err := json.Unmarshal(m["error"], &e); err != nil || e.Message != "custom" || e.Data != "extra" {
		t.Fatalf("unexpected error: %+v (%v)", e, err)
	}
}

func TestServerApplicationError(t *testing.T) {
	env := newTestEnv(t)
	env.db.err = errors.New("disk full")
	m := env.call(t, `{"jsonrpc":"2.0","id":"a","method":"ledger.DatabaseService.CreateDatabase","params":{}}`)
	var e jsonrpc.Error
	if err := json.Unmarshal(m["error"], &e); err != nil {
		t.Fatal(err)
	}
	if e.Code != jsonrpc.CodeApplication || e.Message != "disk full" {
		t.Fatalf("unexpected error: %+v", e)
	}
	if string(m["id"]) != `"a"` {
		t.Fatalf("id = %s, want \"a\"", m["id"])
	}
}

func TestServerSuccess(t *testing.T) {
	tests := []struct {
		name   string
		req    string
		result string
	}{
		{
			"proto result with proto names",
			`{"jsonrpc":"2.0","id":7,"method":"ledger.DatabaseService.CreateDatabase","params":{"path":"/p","title":"T","test_data":true,"unknown":1}}`,
			`{"info":{"path":"/p","title":"T"},"violations":[]}`,
		},
		{
			"absent params",
			`{"jsonrpc":"2.0","id":7,"method":"ledger.DatabaseService.CreateDatabase"}`,
			`{"info":{"path":"","title":""},"violations":[]}`,
		},
		{
			"null params",
			`{"jsonrpc":"2.0","id":7,"method":"ledger.DatabaseService.CreateDatabase","params":null}`,
			`{"info":{"path":"","title":""},"violations":[]}`,
		},
		{"plain result", `{"jsonrpc":"2.0","id":7,"method":"test.Plain"}`, `{"n":1}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestEnv(t).call(t, tt.req)
			if string(m["id"]) != "7" {
				t.Fatalf("id = %s", m["id"])
			}
			var got, want any
			if err := json.Unmarshal(m["result"], &got); err != nil {
				t.Fatalf("no result: %v", m)
			}
			_ = json.Unmarshal([]byte(tt.result), &want)
			gb, _ := json.Marshal(got)
			wb, _ := json.Marshal(want)
			if string(gb) != string(wb) {
				t.Fatalf("result = %s, want %s", gb, wb)
			}
		})
	}
}

func TestServerDecodesRequestFields(t *testing.T) {
	env := newTestEnv(t)
	env.call(t, `{"jsonrpc":"2.0","id":1,"method":"ledger.DatabaseService.CreateDatabase",`+
		`"params":{"path":"/p","test_data":true,"currency":{"id":"USD","denom":100}}}`)
	got := env.db.got
	if got == nil || got.GetPath() != "/p" || !got.GetTestData() || got.GetCurrency().GetId() != "USD" || got.GetCurrency().GetDenom() != 100 {
		t.Fatalf("unexpected request: %v", got)
	}
}

func TestServerNotification(t *testing.T) {
	env := newTestEnv(t)
	if m := env.call(t, `{"jsonrpc":"2.0","method":"ledger.DatabaseService.CreateDatabase","params":{"path":"/n"}}`); m != nil {
		t.Fatalf("notification got a response: %v", m)
	}
	if env.db.got.GetPath() != "/n" {
		t.Fatal("notification was not dispatched")
	}
}

func TestMiddleware(t *testing.T) {
	tests := []struct {
		name     string
		method   string
		path     string
		body     string
		status   int
		fallback bool
	}{
		{"rpc call", http.MethodPost, "/rpc", `{"jsonrpc":"2.0","id":1,"method":"test.Plain"}`, http.StatusOK, false},
		{"notification", http.MethodPost, "/rpc", `{"jsonrpc":"2.0","method":"test.Plain"}`, http.StatusNoContent, false},
		{"other path", http.MethodPost, "/other", `{}`, http.StatusTeapot, true},
		{"other method", http.MethodGet, "/rpc", ``, http.StatusTeapot, true},
		{"body too large", http.MethodPost, "/rpc", strings.Repeat("x", jsonrpc.MaxBodySize+1), http.StatusRequestEntityTooLarge, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newTestEnv(t)
			called := false
			h := env.srv.Middleware("/rpc")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				called = true
				w.WriteHeader(http.StatusTeapot)
			}))
			req := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, strings.NewReader(tt.body))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.status || called != tt.fallback {
				t.Fatalf("status = %d (next called: %v), want %d (%v)", rec.Code, called, tt.status, tt.fallback)
			}
			if tt.status == http.StatusOK && rec.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("content type = %q", rec.Header().Get("Content-Type"))
			}
		})
	}
}
