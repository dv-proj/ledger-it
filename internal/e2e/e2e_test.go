// Пакет e2e — сквозной сценарий internal/demo на сохранённой тестовой БД.
package e2e_test

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/datatext"
	"github.com/dv-proj/ledger-it/internal/demo"
	"github.com/dv-proj/ledger-it/internal/infra/sqlite"
	"github.com/dv-proj/ledger-it/internal/testdb"

	_ "modernc.org/sqlite"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(fmt.Sprintf("unexpected error: %v", err))
	}
	return v
}

func TestDemoScenario(t *testing.T) {
	for _, lang := range []string{"RU_ru", "EN_us"} {
		t.Run(lang, func(t *testing.T) { checkScenario(t, lang) })
	}
}

// texts ловит пустые описания; в английской БД не должно быть кириллицы.
type texts struct {
	t    *testing.T
	lang string
}

func (x texts) check(what, text string) {
	x.t.Helper()
	if strings.TrimSpace(text) == "" {
		x.t.Errorf("%s: empty description", what)
	}
	if x.lang == "EN_us" && strings.IndexFunc(text, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }) >= 0 {
		x.t.Errorf("%s: Cyrillic text in EN database: %q", what, text)
	}
}

// checkDescriptions обходит все списки API: у каждой сущности и строки должно быть описание на языке БД.
func checkDescriptions(t *testing.T, c demo.Clients, lang string) {
	ctx := context.Background()
	x := texts{t, lang}
	for _, a := range must(c.Account.List(ctx, &ledgerv1.ListAccountsRequest{})).Items {
		x.check("account "+a.FullCode+" name", a.Name)
		x.check("account "+a.FullCode+" note", a.Note)
	}
	for _, m := range must(c.Dictionary.ListCommodities(ctx, &ledgerv1.ListCommoditiesRequest{})).Items {
		x.check("commodity "+m.Code, m.Name)
		x.check("commodity "+m.Code+" note", m.Note)
	}
	for _, w := range must(c.Dictionary.ListWarehouses(ctx, &ledgerv1.ListWarehousesRequest{})).Items {
		x.check("warehouse "+w.Code, w.Name)
		x.check("warehouse "+w.Code+" note", w.Note)
	}
	for _, cp := range must(c.Dictionary.ListCounterparties(ctx, &ledgerv1.ListCounterpartiesRequest{})).Items {
		x.check("counterparty "+cp.Code, cp.Name)
		x.check("counterparty "+cp.Code+" note", cp.Note)
	}
	for _, p := range must(c.Price.List(ctx, &ledgerv1.ListPricesRequest{})).Items {
		x.check(fmt.Sprintf("price %d/%d source", p.CommodityId, p.Date), p.Source)
	}
	for _, p := range must(c.Period.List(ctx, &ledgerv1.Empty{})).Items {
		x.check(fmt.Sprintf("period %d note", p.Id), p.Note)
	}
	txns := must(c.Transaction.List(ctx, &ledgerv1.ListTransactionsRequest{IncludePostings: true})).Items
	if len(txns) != 29 { // сценарий internal/demo (10: 2 начальных остатка, операции 2–8, закрытие) + 19 операций остальных типов и сторно
		t.Errorf("transactions: %d, want 29", len(txns))
	}
	// в тестовой БД есть операции всех типов и всех видов
	types, kinds := map[string]bool{}, map[string]bool{}
	for _, tx := range txns {
		types[tx.OperationType], kinds[tx.Kind] = true, true
	}
	for _, e := range must(c.Dictionary.ListKinds(ctx, &ledgerv1.ListKindsRequest{Table: "operation_types"})).Items {
		if !types[e.Code] {
			t.Errorf("no operation of type %s", e.Code)
		}
	}
	for _, e := range must(c.Dictionary.ListKinds(ctx, &ledgerv1.ListKindsRequest{Table: "transaction_kinds"})).Items {
		if !kinds[e.Code] {
			t.Errorf("no operation of kind %s", e.Code)
		}
	}
	for _, tx := range txns {
		x.check(fmt.Sprintf("transaction %d (%s) description", tx.Id, tx.OperationType), tx.Description)
		if len(tx.Postings) == 0 {
			t.Errorf("transaction %d has no postings", tx.Id)
		}
		for _, p := range tx.Postings {
			x.check(fmt.Sprintf("transaction %d line %d memo", tx.Id, p.LineNo), p.Memo)
		}
	}
	if v := must(c.Settings.Get(ctx, &ledgerv1.GetSettingRequest{Key: "data_language"})).Value; v != lang {
		t.Errorf("data_language = %q, want %q", v, lang)
	}
}

func checkScenario(t *testing.T, lang string) {
	ctx := context.Background()
	c, db := testdb.Server(t, lang) // копия тестовой БД в памяти; «сегодня» testdb.Today → месяц сценария = октябрь 2026
	checkDescriptions(t, c, lang)
	checkDBTexts(t, db, lang)

	// остатки (qty/value) по полному коду
	type qv [2]int64
	wh, debt := "Склад_", "Долги_" // шаблоны кодов автосчетов зависят от языка данных
	if lang == "EN_us" {
		wh, debt = "Warehouse_", "Debts_"
	}
	want := map[string]qv{
		"ASSET|MONEY|CARD":                      {15_662_000, 15_662_000},
		"ASSET|MONEY|CASH_USD":                  {9_500, 912_000},
		"ASSET|INVENTORY|" + wh + "HOME|COFFEE": {590, 70_800},
		"ASSET|INVENTORY|" + wh + "HOME|MILK":   {0, 0},
		"ASSET|RECEIVABLE|" + debt + "4_RUB":    {350_000, 350_000},
		"LIAB|LOANS|CAR":                        {-48_100_000, -48_100_000},
		"ASSET|DEPOSITS|DEPOSIT_USD":            {250, 24_000},
		"EQUITY|OPENING":                        {45_000_000, 45_000_000},
		"EQUITY|RETAINED":                       {-13_280_800, -13_280_800},
	}
	rows := must(c.Report.Balances(ctx, &ledgerv1.BalancesRequest{IncludeZero: true})).Rows
	got := map[string]qv{}
	for _, r := range rows {
		got[r.FullCode] = qv{r.Qty, r.Value}
		if strings.HasPrefix(r.FullCode, datatext.For(lang).ChartCode("INCOME")+"|") || strings.HasPrefix(r.FullCode, datatext.For(lang).ChartCode("EXPENSE")+"|") {
			if r.Qty != 0 || r.Value != 0 {
				t.Errorf("%s = %d/%d, want 0", r.FullCode, r.Qty, r.Value)
			}
		}
	}
	tx := datatext.For(lang)
	tr := func(m map[string]qv) map[string]qv {
		o := map[string]qv{}
		for k, v := range m {
			o[tx.ChartPath(k)] = v
		}
		return o
	}
	want = tr(want)
	for code, w := range want {
		g, ok := got[code]
		if !ok {
			t.Errorf("account %s is missing", code)
		} else if g != w {
			t.Errorf("%s = %v, want %v", code, g, w)
		}
	}
	// группы автосчетов (склад) существуют
	for _, code := range []string{tx.ChartPath("ASSET|INVENTORY|" + wh + "HOME")} {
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
	wantIE := map[string]int64{"INCOME|SALARY": -15_000_000, "INCOME|FX_GAIN": -9_500, "INCOME|DEPOSIT_INTEREST_USD": -24_000, "EXPENSE|SUBSCRIPTIONS_USD": 47_500, "EXPENSE|CONSUMPTION|FOOD": 60_000, "EXPENSE|LOAN_INTEREST": 1_600_000,
		"INCOME|OTHER": -30_000, "INCOME|INTEREST": -15_000, "INCOME|SALE_GAIN": -6_000, "EXPENSE|FEES": 45_000, "EXPENSE|BAD_DEBT": 50_000, "EXPENSE|SHORTAGE": 1_200}
	for k, v := range wantIE {
		delete(wantIE, k)
		wantIE[tx.ChartPath(k)] = v
	}
	if len(ie.Rows) != len(wantIE) {
		t.Errorf("income/expense rows: %+v", ie.Rows)
	}
	for _, r := range ie.Rows {
		if w, ok := wantIE[r.FullCode]; !ok || w != r.Value {
			t.Errorf("income/expense %s = %d, want %d", r.FullCode, r.Value, w)
		}
	}
	if ie.TotalIncome != -15_084_500 || ie.TotalExpense != 1_803_700 || ie.Result != 13_280_800 {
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

// checkDBTexts читает все текстовые колонки всех таблиц БД: справочники заполнены (Init), в EN нет кириллицы.
func checkDBTexts(t *testing.T, db *sql.DB, lang string) {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM operation_types").Scan(&n); err != nil || n != 25 {
		t.Fatalf("operation_types rows = %d, err %v", n, err)
	}
	tables, err := db.Query("SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for tables.Next() {
		var nm string
		_ = tables.Scan(&nm)
		names = append(names, nm)
	}
	tables.Close()
	for _, tbl := range names {
		cols, err := db.Query("SELECT name FROM pragma_table_info(?) WHERE type LIKE '%TEXT%' OR type LIKE '%CHAR%'", tbl)
		if err != nil {
			t.Fatal(err)
		}
		var cs []string
		for cols.Next() {
			var c string
			_ = cols.Scan(&c)
			cs = append(cs, c)
		}
		cols.Close()
		for _, c := range cs {
			rows, err := db.Query(fmt.Sprintf("SELECT %q FROM %q WHERE %q IS NOT NULL", c, tbl, c))
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var v string
				_ = rows.Scan(&v)
				if lang == "EN_us" && strings.IndexFunc(v, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }) >= 0 {
					t.Errorf("%s.%s: Cyrillic in EN database: %q", tbl, c, v)
				}
			}
			rows.Close()
		}
	}
}

// BuildFileAt (cmd/ledgerd -demo и пункт меню) создаёт файл БД, повторный вызов его перезаписывает.
func TestBuildFileOverwrites(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.ledger")
	for range 2 {
		if err := demo.BuildFileAt(ctx, path, "RU_ru", testdb.Today); err != nil {
			t.Fatal(err)
		}
	}
	db, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM transactions").Scan(&n); err != nil || n != 29 {
		t.Fatalf("transactions = %d, err %v", n, err)
	}
}
