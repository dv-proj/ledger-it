package desktop

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestRPCWithoutDB(t *testing.T) {
	a := New(filepath.Join(t.TempDir(), "state.json"))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/rpc", strings.NewReader(`{"jsonrpc":"2.0","id":7,"method":"System.Ping"}`))

	a.rpcHandler().ServeHTTP(rec, req)

	var resp struct {
		ID    int `json:"id"`
		Error struct {
			Code int `json:"code"`
			Data struct {
				Name string `json:"name"`
			} `json:"data"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}

	if resp.ID != 7 || resp.Error.Code != codeNoDB || resp.Error.Data.Name != nameNoDB {
		t.Fatalf("unexpected response: %s", rec.Body.String())
	}
}

func TestOtherPathNotFound(t *testing.T) {
	a := New(filepath.Join(t.TempDir(), "state.json"))
	rec := httptest.NewRecorder()

	a.rpcHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/other", nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d", rec.Code)
	}
}
