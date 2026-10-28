package server_test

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

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
	"github.com/dv-proj/ledger-it/internal/infra/sqlite"
	"github.com/dv-proj/ledger-it/internal/platform/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/server"
)

func newTS(t *testing.T) *httptest.Server {
	t.Helper()
	db, err := sqlite.OpenMemory(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	h, closer, err := server.New(server.Config{DB: db, Version: "test", Clock: shared.FixedClock(20261027143005),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closer.Close() })
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return ts
}

func post(t *testing.T, ts *httptest.Server, body string) (int, string) {
	t.Helper()
	resp, err := http.Post(ts.URL+"/rpc", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, strings.TrimSpace(string(b))
}

type rpcResp struct {
	ID     json.RawMessage `json:"id"`
	Result map[string]any  `json:"result"`
	Error  *struct {
		Code int `json:"code"`
	} `json:"error"`
}

func errCode(t *testing.T, ts *httptest.Server, body string) int {
	t.Helper()
	_, out := post(t, ts, body)
	var r rpcResp
	if err := json.Unmarshal([]byte(out), &r); err != nil || r.Error == nil {
		t.Fatalf("body %s: expected error, got %s (%v)", body, out, err)
	}
	return r.Error.Code
}

func TestStandardErrors(t *testing.T) {
	ts := newTS(t)
	cases := []struct {
		name, body string
		code       int
	}{
		{"bad json", `{"jsonrpc":`, -32700},
		{"empty body", ``, -32700},
		{"no jsonrpc", `{"id":1,"method":"System.Ping"}`, -32600},
		{"wrong version", `{"jsonrpc":"1.0","id":1,"method":"System.Ping"}`, -32600},
		{"method not string", `{"jsonrpc":"2.0","id":1,"method":5}`, -32600},
		{"not an object", `42`, -32600},
		{"empty batch", `[]`, -32600},
		{"unknown method", `{"jsonrpc":"2.0","id":1,"method":"No.Such"}`, -32601},
		{"positional params", `{"jsonrpc":"2.0","id":1,"method":"System.Ping","params":[1]}`, -32602},
		{"scalar params", `{"jsonrpc":"2.0","id":1,"method":"System.Ping","params":"x"}`, -32602},
		{"unknown field", `{"jsonrpc":"2.0","id":1,"method":"System.Ping","params":{"zzz":1}}`, -32602},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := errCode(t, ts, c.body); got != c.code {
				t.Fatalf("code = %d, want %d", got, c.code)
			}
		})
	}
}

func TestPingRaw(t *testing.T) {
	ts := newTS(t)
	for _, body := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"System.Ping"}`,
		`{"jsonrpc":"2.0","id":1,"method":"System.Ping","params":{}}`,
		`{"jsonrpc":"2.0","id":1,"method":"System.Ping","params":null}`,
	} {
		_, out := post(t, ts, body)
		if want := `{"jsonrpc":"2.0","id":1,"result":{"time":"20261027143005"}}`; out != want {
			t.Fatalf("got %s, want %s", out, want)
		}
	}
}

func TestBatch(t *testing.T) {
	ts := newTS(t)
	code, out := post(t, ts, `[
	  {"jsonrpc":"2.0","id":1,"method":"System.Ping"},
	  {"jsonrpc":"2.0","id":2,"method":"No.Such"},
	  {"jsonrpc":"2.0","id":3,"method":"System.Version"},
	  {"jsonrpc":"2.0","method":"System.Ping"}]`)
	if code != 200 {
		t.Fatalf("status %d", code)
	}
	var rs []rpcResp
	if err := json.Unmarshal([]byte(out), &rs); err != nil {
		t.Fatal(err)
	}
	if len(rs) != 3 { // уведомление ответа не даёт
		t.Fatalf("want 3 responses, got %d: %s", len(rs), out)
	}
	if rs[0].Result["time"] != "20261027143005" || rs[1].Error == nil || rs[1].Error.Code != -32601 ||
		rs[2].Result["version"] != "test" || rs[2].Result["schema_version"] != float64(5) {
		t.Fatalf("unexpected batch result: %s", out)
	}
}

func TestNotifications(t *testing.T) {
	ts := newTS(t)
	code, out := post(t, ts, `{"jsonrpc":"2.0","method":"System.Ping"}`)
	if code != http.StatusNoContent || out != "" {
		t.Fatalf("single notification: %d %q", code, out)
	}
	code, out = post(t, ts, `[{"jsonrpc":"2.0","method":"System.Ping"},{"jsonrpc":"2.0","method":"System.Version"}]`)
	if code != http.StatusNoContent || out != "" {
		t.Fatalf("all-notification batch: %d %q", code, out)
	}
}

func TestHTTPEndpoints(t *testing.T) {
	ts := newTS(t)
	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || string(b) != "ok" {
		t.Fatalf("healthz: %d %q", resp.StatusCode, b)
	}
	resp, err = http.Get(ts.URL + "/rpc")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /rpc: %d", resp.StatusCode)
	}
}

func TestGeneratedClient(t *testing.T) {
	ts := newTS(t)
	cl := ledgerv1.NewSystemServiceClient(jsonrpc.NewClient(ts.URL+"/rpc", ts.Client()))
	ctx := context.Background()
	p, err := cl.Ping(ctx, &ledgerv1.Empty{})
	if err != nil || p.Time != 20261027143005 {
		t.Fatalf("ping: %v %v", p, err)
	}
	v, err := cl.Version(ctx, &ledgerv1.Empty{})
	if err != nil || v.Version != "test" {
		t.Fatalf("version: %v %v", v, err)
	}
	// ошибка сервера приходит типизированной
	err = jsonrpc.NewClient(ts.URL+"/rpc", ts.Client()).Call(ctx, "No.Such", &ledgerv1.Empty{}, &ledgerv1.Empty{})
	var je *jsonrpc.Error
	if !errors.As(err, &je) || je.Code != jsonrpc.CodeMethodNotFound {
		t.Fatalf("err = %v", err)
	}
}
