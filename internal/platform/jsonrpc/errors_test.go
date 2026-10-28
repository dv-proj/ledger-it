package jsonrpc_test

import (
	"encoding/json"
	"testing"

	"github.com/dv-proj/ledger-it/internal/platform/jsonrpc"
)

func TestAppErrorJSON(t *testing.T) {
	e := jsonrpc.NewAppError(jsonrpc.CodeNoPrice, "нет курса", map[string]any{"commodity_id": 3})
	b, _ := json.Marshal(e)
	want := `{"code":-32006,"message":"нет курса","data":{"name":"NO_PRICE","details":{"commodity_id":3}}}`
	if string(b) != want || e.Name() != "NO_PRICE" {
		t.Fatalf("got %s", b)
	}
}
