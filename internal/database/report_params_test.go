package database

import (
	"errors"
	"reflect"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

func TestReportParams(t *testing.T) {
	env, _ := settingsEnv(t)
	got, err := env.svc.ReportParams(env.ctx, "account_activity")
	if err != nil || len(got) != 0 {
		t.Fatalf("ReportParams before save = %v, %v; want empty", got, err)
	}
	want := ledger.ReportParams{"account_id": float64(12), "date_from": float64(20260101), "date_to": nil,
		"exclude_subaccounts": true, "posted": "yes"}
	if err = env.svc.SaveReportParams(env.ctx, "account_activity", want); err != nil {
		t.Fatal(err)
	}
	// Повторное сохранение заменяет набор целиком.
	want = ledger.ReportParams{"account_id": float64(7), "posted": "any"}
	if err = env.svc.SaveReportParams(env.ctx, "account_activity", want); err != nil {
		t.Fatal(err)
	}
	if got, err = env.svc.ReportParams(env.ctx, "account_activity"); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("ReportParams = %v, %v; want %v", got, err, want)
	}
	if other, err := env.svc.ReportParams(env.ctx, "item_stocks"); err != nil || len(other) != 0 {
		t.Fatalf("other report params = %v, %v; want empty", other, err)
	}
}

func TestSaveReportParamsInvalid(t *testing.T) {
	env, _ := settingsEnv(t)
	cases := map[string]struct {
		report string
		params ledger.ReportParams
	}{
		"empty report": {"", ledger.ReportParams{"a": "b"}},
		"empty key":    {"r", ledger.ReportParams{"": "b"}},
		"nested value": {"r", ledger.ReportParams{"a": map[string]any{"b": 1.0}}},
		"list value":   {"r", ledger.ReportParams{"a": []any{1.0}}},
	}
	for name, c := range cases {
		if err := env.svc.SaveReportParams(env.ctx, c.report, c.params); !errors.Is(err, ledger.ErrInvalidReportParams) {
			t.Errorf("%s: err = %v, want ErrInvalidReportParams", name, err)
		}
	}
}

func TestReportParamsConstraints(t *testing.T) {
	env, _ := settingsEnv(t)
	for _, q := range []string{
		`INSERT INTO report_params (report, params) VALUES ('', '{}')`,
		`INSERT INTO report_params (report, params) VALUES ('r', 'not json')`,
		`INSERT INTO report_params (report, params) VALUES ('r', '[1]')`,
	} {
		if _, err := env.svc.DB().ExecContext(env.ctx, q); err == nil {
			t.Errorf("%s: want constraint error", q)
		}
	}
}
