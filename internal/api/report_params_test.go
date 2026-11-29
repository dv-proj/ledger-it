package api

import (
	"reflect"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

func TestReportParamsService(t *testing.T) {
	mock := NewReportParamsShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterReportParamsServiceServer(env.rpc, NewReportParamsService(mock))

	// Параметры передаются плоским JSON-объектом с кодами: числа, флаги, строки, null.
	mock.ReportParamsMock.Expect(minimock.AnyContext, "account_activity").
		Return(ledger.ReportParams{"account_id": 7.0, "date_from": 20260101.0, "date_to": nil, "posted": "yes"}, nil)
	var got struct {
		Report string         `json:"report"`
		Params map[string]any `json:"params"`
	}
	decodeResult(t, env.call(ledgerpb.ReportParamsServiceGetReportParamsMethod, `{"report":"account_activity"}`), &got)
	want := map[string]any{"account_id": 7.0, "date_from": 20260101.0, "date_to": nil, "posted": "yes"}
	if got.Report != "account_activity" || !reflect.DeepEqual(got.Params, want) {
		t.Errorf("get = %+v", got)
	}

	mock.SaveReportParamsMock.Expect(minimock.AnyContext, "account_activity",
		ledger.ReportParams{"account_id": 7.0, "exclude_subaccounts": true}).Return(nil)
	resp := env.call(ledgerpb.ReportParamsServiceSaveReportParamsMethod,
		`{"report":"account_activity","params":{"account_id":7,"exclude_subaccounts":true}}`)
	if resp.Error != nil {
		t.Errorf("save error = %+v", resp.Error)
	}

	// Пустой идентификатор отчета и неверные параметры - "неверные параметры".
	if resp = env.call(ledgerpb.ReportParamsServiceGetReportParamsMethod, `{}`); resp.Error == nil ||
		resp.Error.Code != jsonrpc.CodeInvalidParams {
		t.Errorf("get without report: %+v", resp.Error)
	}
	mock.SaveReportParamsMock.Expect(minimock.AnyContext, "r", ledger.ReportParams{"a": []any{1.0}}).
		Return(ledger.ValidateReportParams("r", ledger.ReportParams{"a": []any{1.0}}))
	if resp = env.call(ledgerpb.ReportParamsServiceSaveReportParamsMethod, `{"report":"r","params":{"a":[1]}}`); resp.Error == nil ||
		resp.Error.Code != jsonrpc.CodeInvalidParams {
		t.Errorf("save nested: %+v", resp.Error)
	}

	// Ошибка БД - прикладная ошибка.
	mock.ReportParamsMock.Expect(minimock.AnyContext, "r").Return(nil, database.ErrNoDatabase)
	mock.SaveReportParamsMock.Expect(minimock.AnyContext, "r", ledger.ReportParams{}).Return(database.ErrNoDatabase)
	assertNoDatabase(t, env, map[string]string{
		ledgerpb.ReportParamsServiceGetReportParamsMethod:  `{"report":"r"}`,
		ledgerpb.ReportParamsServiceSaveReportParamsMethod: `{"report":"r"}`,
	})
}
