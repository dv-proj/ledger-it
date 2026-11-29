package api

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

func newEnumEnv(t *testing.T) (*testEnv, *EnumShellMock) {
	t.Helper()
	mock := NewEnumShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterEnumServiceServer(env.rpc, NewEnumService(mock))
	return env, mock
}

// enumItemsResult - ответ ListEnumItems и UpdateEnumItems.
type enumItemsResult struct {
	Items []struct {
		ID        string `json:"id"`
		Label     string `json:"label"`
		SortOrder string `json:"sort_order"`
	} `json:"items"`
	Violations []struct {
		Field  string            `json:"field"`
		Key    string            `json:"key"`
		Params map[string]string `json:"params"`
	} `json:"violations"`
}

func TestEnumServiceList(t *testing.T) {
	env, sh := newEnumEnv(t)
	sh.ListEnumItemsMock.Expect(minimock.AnyContext, "item_type").
		Return([]ledger.EnumItem{{ID: "item", Label: "Item", SortOrder: 100}, {ID: "service", Label: "Service", SortOrder: 200}}, nil)
	var res enumItemsResult
	decodeResult(t, env.call(ledgerpb.EnumServiceListEnumItemsMethod, `{"enum_code":"item_type"}`), &res)
	if got := fmt.Sprint(res.Items); got != "[{item Item 100} {service Service 200}]" {
		t.Errorf("items = %s", got)
	}
}

func TestEnumServiceUpdate(t *testing.T) {
	env, sh := newEnumEnv(t)
	sh.UpdateEnumItemsMock.Expect(minimock.AnyContext, "account_kind", []ledger.EnumItem{
		{ID: "assets", Label: " A ", SortOrder: 200}, {ID: "liabilities", Label: "L", SortOrder: 100}}).
		Return([]ledger.EnumItem{{ID: "liabilities", Label: "L", SortOrder: 100}, {ID: "assets", Label: " A ", SortOrder: 200}}, nil, nil)
	var res enumItemsResult
	decodeResult(t, env.call(ledgerpb.EnumServiceUpdateEnumItemsMethod, `{"enum_code":"account_kind","items":[`+
		`{"id":"assets","label":" A ","sort_order":200},{"id":"liabilities","label":"L","sort_order":100}]}`), &res)
	if got := fmt.Sprint(res.Items); got != "[{liabilities L 100} {assets  A  200}]" || res.Violations == nil ||
		len(res.Violations) != 0 {
		t.Errorf("items = %s, violations = %+v", got, res.Violations)
	}
}

func TestEnumServiceUpdateViolations(t *testing.T) {
	env, sh := newEnumEnv(t)
	sh.UpdateEnumItemsMock.Return([]ledger.EnumItem{{ID: "x"}}, []ledger.Violation{
		ledger.EnumLabelRequired(0, "a"), ledger.EnumLabelDuplicate(1, "B"), ledger.EnumSortOrderDuplicate(1, 300)}, nil)
	var res enumItemsResult
	decodeResult(t, env.call(ledgerpb.EnumServiceUpdateEnumItemsMethod, `{"enum_code":"item_type","items":[{"id":"a"},{"id":"b"}]}`), &res)
	if len(res.Items) != 0 || len(res.Violations) != 3 {
		t.Fatalf("result = %+v", res)
	}
	got := fmt.Sprint(res.Violations)
	if want := "[{items[0].label error.enum_label_required map[]} {items[1].label error.enum_label_duplicate map[label:B]} " +
		"{items[1].sort_order error.enum_sort_order_duplicate map[sort_order:300]}]"; got != want {
		t.Errorf("violations = %s, want %s", got, want)
	}
}

func TestEnumServiceErrors(t *testing.T) {
	env, sh := newEnumEnv(t)
	sh.ListEnumItemsMock.Return(nil, fmt.Errorf("%w: %q", ledger.ErrUnknownEnum, "unit"))
	if resp := env.call(ledgerpb.EnumServiceListEnumItemsMethod, `{"enum_code":"unit"}`); resp.Error == nil ||
		resp.Error.Code != jsonrpc.CodeInvalidParams || !strings.Contains(resp.Error.Message, "unknown enum") {
		t.Errorf("unknown enum: error = %+v", resp.Error)
	}
	sh.UpdateEnumItemsMock.Return(nil, nil, fmt.Errorf("%w: item_type %q", ledger.ErrEnumItemNotFound, "nope"))
	resp := env.call(ledgerpb.EnumServiceUpdateEnumItemsMethod, `{"enum_code":"item_type","items":[{"id":"nope"}]}`)
	if resp.Error == nil || resp.Error.Code == jsonrpc.CodeInvalidParams || !strings.Contains(resp.Error.Message, "enum item not found") {
		t.Errorf("unknown item: error = %+v", resp.Error)
	}
}
