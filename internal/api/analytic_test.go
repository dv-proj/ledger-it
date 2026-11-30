package api

import (
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// analyticEnv - JSON-RPC сервер сервиса аналитик с моком оболочки.
type analyticEnv struct {
	*testEnv
	shell *AnalyticShellMock
}

func newAnalyticEnv(t *testing.T) *analyticEnv {
	t.Helper()
	mock := NewAnalyticShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterAnalyticServiceServer(env.rpc, NewAnalyticService(mock))
	return &analyticEnv{testEnv: env, shell: mock}
}

// resultOf вызывает метод и возвращает текст результата; ошибка JSON-RPC завершает тест.
func (e *analyticEnv) resultOf(t *testing.T, method, params string) string {
	t.Helper()
	resp := e.call(method, params)
	if resp.Error != nil {
		t.Fatalf("%s: error = %+v", method, resp.Error)
	}
	return string(resp.Result)
}

// assertContains проверяет, что текст результата содержит все фрагменты.
func assertContains(t *testing.T, got string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(got, p) {
			t.Errorf("result %s does not contain %s", got, p)
		}
	}
}

func TestAnalyticsConvert(t *testing.T) {
	env := newAnalyticEnv(t)
	env.shell.ListAnalyticsMock.Return(nil, nil)
	assertContains(t, env.resultOf(t, ledgerpb.AnalyticServiceListAnalyticsMethod, `{}`), `"analytics":[]`)

	env.shell.CreateAnalyticMock.Expect(minimock.AnyContext, ledger.AnalyticInput{Code: "P", Name: "Project",
		CheckHierarchy: true}).Return(ledger.Analytic{ID: 3, Code: "P", Name: "Project", SortOrder: 100,
		CheckHierarchy: true}, nil, nil)
	assertContains(t, env.resultOf(t, ledgerpb.AnalyticServiceCreateAnalyticMethod,
		`{"code":"P","name":"Project","check_hierarchy":true}`),
		`"id":"3"`, `"code":"P"`, `"sort_order":"100"`, `"check_hierarchy":true`, `"violations":[]`)

	env.shell.UpdateAnalyticMock.Return(ledger.Analytic{}, []ledger.Violation{ledger.AnalyticCodeDuplicate("P")}, nil)
	assertContains(t, env.resultOf(t, ledgerpb.AnalyticServiceUpdateAnalyticMethod, `{"id":3,"analytic":{"code":"P"}}`),
		`"key":"error.analytic_code_duplicate"`, `"code":"P"`)
	if resp := env.call(ledgerpb.AnalyticServiceUpdateAnalyticMethod, `{"id":3}`); resp.Error == nil ||
		resp.Error.Code != jsonrpc.CodeInvalidParams {
		t.Errorf("without analytic: error = %+v", resp.Error)
	}

	env.shell.DeleteAnalyticMock.Expect(minimock.AnyContext, 3).Return(nil, nil)
	assertContains(t, env.resultOf(t, ledgerpb.AnalyticServiceDeleteAnalyticMethod, `{"id":3}`), `"violations":[]`)

	env.shell.MoveAnalyticMock.Expect(minimock.AnyContext, 3, true).Return([]ledger.Analytic{{ID: 3, Code: "P"}}, nil)
	assertContains(t, env.resultOf(t, ledgerpb.AnalyticServiceMoveAnalyticMethod, `{"id":3,"up":true}`), `"id":"3"`)
}

func TestAnalyticValuesConvert(t *testing.T) {
	env := newAnalyticEnv(t)
	value := ledger.AnalyticValue{AnalyticValueRow: ledger.AnalyticValueRow{ID: 7, Analytic: 3, Lft: 2, Rgt: 3, Level: 1,
		Code: "X", FullCode: "P~G~X", Name: "Ex"}, ParentID: 5}
	env.shell.ListAnalyticValuesMock.Expect(minimock.AnyContext, 3).Return([]ledger.AnalyticValue{value}, nil)
	assertContains(t, env.resultOf(t, ledgerpb.AnalyticServiceListAnalyticValuesMethod, `{"analytic_id":3}`),
		`"id":"7"`, `"analytic_id":"3"`, `"level":1`, `"parent_id":"5"`, `"full_code":"P~G~X"`)

	env.shell.CreateAnalyticValueMock.Expect(minimock.AnyContext, ledger.AnalyticValueInput{Analytic: 3, Parent: 5, Code: "X",
		Name: "Ex"}).Return(value, nil, nil)
	assertContains(t, env.resultOf(t, ledgerpb.AnalyticServiceCreateAnalyticValueMethod,
		`{"analytic_id":3,"parent_id":5,"code":"X","name":"Ex"}`), `"id":"7"`, `"violations":[]`)

	env.shell.UpdateAnalyticValueMock.Expect(minimock.AnyContext, 7, ledger.AnalyticValueInput{Analytic: 4, Code: "X"}).
		Return(ledger.AnalyticValue{}, []ledger.Violation{ledger.AnalyticValueAnalyticChange(7)}, nil)
	assertContains(t, env.resultOf(t, ledgerpb.AnalyticServiceUpdateAnalyticValueMethod,
		`{"id":7,"value":{"analytic_id":4,"code":"X"}}`), `"field":"analytic_id"`, `"key":"error.analytic_value_analytic_change"`)

	env.shell.DeleteAnalyticValueMock.Return([]ledger.Violation{ledger.AnalyticValueHasChildren(7)}, nil)
	assertContains(t, env.resultOf(t, ledgerpb.AnalyticServiceDeleteAnalyticValueMethod, `{"id":7}`),
		`"key":"error.analytic_value_has_children"`)
}

func TestAnalyticSetsConvert(t *testing.T) {
	env := newAnalyticEnv(t)
	set := ledger.AnalyticSet{ID: 11, Signature: "3:7", Items: []ledger.AnalyticSetItem{{Analytic: 3,
		Value: ledger.AnalyticValue{AnalyticValueRow: ledger.AnalyticValueRow{ID: 7, Analytic: 3, FullCode: "P~X"}}}}}
	env.shell.ListAnalyticSetsMock.Expect(minimock.AnyContext,
		ledger.AnalyticSetFilter{Conditions: []ledger.AnalyticPair{{Analytic: 3, Value: 5}}}).Return([]ledger.AnalyticSet{set}, nil)
	assertContains(t, env.resultOf(t, ledgerpb.AnalyticServiceListAnalyticSetsMethod,
		`{"conditions":[{"analytic_id":3,"value_id":5}]}`), `"id":"11"`, `"signature":"3:7"`, `"full_code":"P~X"`)

	env.shell.AddAnalyticSetMock.Expect(minimock.AnyContext, []ledger.AnalyticPair{{Analytic: 3, Value: 7}}).
		Return(set, true, nil, nil)
	assertContains(t, env.resultOf(t, ledgerpb.AnalyticServiceAddAnalyticSetMethod,
		`{"items":[{"analytic_id":3,"value_id":7}]}`), `"id":"11"`, `"created":true`, `"violations":[]`)
}

func TestAddAnalyticSetViolations(t *testing.T) {
	env := newAnalyticEnv(t)
	env.shell.AddAnalyticSetMock.Return(ledger.AnalyticSet{}, false,
		ledger.AnalyticSetPairsViolations(nil), nil)
	got := env.resultOf(t, ledgerpb.AnalyticServiceAddAnalyticSetMethod, `{}`)
	assertContains(t, got, `"field":"items"`, `"key":"error.analytic_set_empty"`)
	if !strings.Contains(got, `"set":null`) {
		t.Errorf("result with violations has a set: %s", got)
	}
}
