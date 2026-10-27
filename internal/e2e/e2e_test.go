// Пакет e2e — сквозной сценарий ТЗ §9 на сохранённой тестовой БД.
package e2e_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/demo"
	"github.com/dv-proj/ledger-it/internal/platform/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/server"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(fmt.Sprintf("unexpected error: %v", err))
	}
	return v
}

// open открывает уже созданный файл БД и возвращает клиенты.
func open(t *testing.T, path string) demo.Clients {
	t.Helper()
	h, closer, err := server.New(server.Config{DBPath: path, Version: "test", Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closer.Close() })
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return demo.NewClients(jsonrpc.NewClient(ts.URL+"/rpc", ts.Client()))
}

func TestDemoScenario(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.ledger")
	// та же функция, что вызывает cmd/ledgerd -demo; повторный вызов перезаписывает файл
	for range 2 {
		if err := demo.BuildFile(ctx, path); err != nil {
			t.Fatal(err)
		}
	}
	c := open(t, path)

	// остатки (qty/value) по полному коду
	type qv [2]int64
	want := map[string]qv{
		"ASSET|MONEY|CARD":                  {14_900_000, 14_900_000},
		"ASSET|MONEY|CASH_USD":              {10_000, 960_000},
		"ASSET|INVENTORY|Склад_HOME|COFFEE": {750, 90_000},
		"ASSET|INVENTORY|Склад_HOME|MILK":   {0, 0},
		"ASSET|RECEIVABLE|Долги_4_RUB":      {500_000, 500_000},
		"LIAB|LOANS|CAR":                    {-48_000_000, -48_000_000},
		"EQUITY|OPENING":                    {45_000_000, 45_000_000},
		"EQUITY|RETAINED":                   {-13_450_000, -13_450_000},
	}
	rows := must(c.Report.Balances(ctx, &ledgerv1.BalancesRequest{IncludeZero: true})).Rows
	got := map[string]qv{}
	for _, r := range rows {
		got[r.FullCode] = qv{r.Qty, r.Value}
		if strings.HasPrefix(r.FullCode, "INCOME|") || strings.HasPrefix(r.FullCode, "EXPENSE|") {
			if r.Qty != 0 || r.Value != 0 {
				t.Errorf("%s = %d/%d, want 0", r.FullCode, r.Qty, r.Value)
			}
		}
	}
	for code, w := range want {
		g, ok := got[code]
		if !ok {
			t.Errorf("account %s is missing", code)
		} else if g != w {
			t.Errorf("%s = %v, want %v", code, g, w)
		}
	}
	// группы автосчетов (склад) существуют
	for _, code := range []string{"ASSET|INVENTORY|Склад_HOME"} {
		if a := must(c.Account.GetByFullCode(ctx, &ledgerv1.GetAccountByFullCodeRequest{FullCode: code})); !a.IsGroup || !a.IsAuto {
			t.Errorf("%s: group=%v auto=%v", code, a.IsGroup, a.IsAuto)
		}
	}
	// остатки на дату закрытия совпадают с текущими (снимок периода)
	for _, r := range must(c.Report.Balances(ctx, &ledgerv1.BalancesRequest{AsOf: 20261031, IncludeZero: true})).Rows {
		if w, ok := want[r.FullCode]; ok && (qv{r.Qty, r.Value}) != w {
			t.Errorf("as_of %s = %d/%d, want %v", r.FullCode, r.Qty, r.Value, w)
		}
	}

	// доходы и расходы за октябрь
	ie := must(c.Report.IncomeExpense(ctx, &ledgerv1.IncomeExpenseRequest{DateFrom: 20261001, DateTo: 20261031}))
	wantIE := map[string]int64{"INCOME|SALARY": -15_000_000, "INCOME|FX_GAIN": -10_000, "EXPENSE|CONSUMPTION|FOOD": 60_000, "EXPENSE|LOAN_INTEREST": 1_500_000}
	if len(ie.Rows) != len(wantIE) {
		t.Errorf("income/expense rows: %+v", ie.Rows)
	}
	for _, r := range ie.Rows {
		if w, ok := wantIE[r.FullCode]; !ok || w != r.Value {
			t.Errorf("income/expense %s = %d, want %d", r.FullCode, r.Value, w)
		}
	}
	if ie.TotalIncome != -15_010_000 || ie.TotalExpense != 1_560_000 || ie.Result != 13_450_000 {
		t.Errorf("income/expense totals: %+v", ie)
	}

	// потребление
	cons := must(c.Report.Consumption(ctx, &ledgerv1.ConsumptionRequest{DateFrom: 20261001, DateTo: 20261031})).Rows
	gotCons := map[int64][2]int64{}
	for _, r := range cons {
		gotCons[r.CommodityId] = [2]int64{r.Qty, r.Value}
	}
	coffee := must(c.Dictionary.GetCommodity(ctx, &ledgerv1.GetCommodityRequest{Code: "COFFEE"})).Id
	milk := must(c.Dictionary.GetCommodity(ctx, &ledgerv1.GetCommodityRequest{Code: "MILK"})).Id
	if len(cons) != 2 || gotCons[coffee] != [2]int64{250, 30_000} || gotCons[milk] != [2]int64{2, 30_000} {
		t.Errorf("consumption: %+v", cons)
	}

	// ОСВ
	tb := must(c.Report.TrialBalance(ctx, &ledgerv1.TrialBalanceRequest{DateFrom: 20261001, DateTo: 20261031, RollupGroups: true}))
	var sum int64
	for _, r := range tb.Rows {
		if !r.IsGroup {
			sum += r.ClosingValue
		}
	}
	if sum != 0 || tb.TotalClosingValue != 0 {
		t.Errorf("trial balance closing: rows=%d total=%d", sum, tb.TotalClosingValue)
	}

	// целостность
	if is := must(c.System.CheckIntegrity(ctx, &ledgerv1.Empty{})).Issues; len(is) != 0 {
		t.Errorf("integrity issues: %+v", is)
	}
}
