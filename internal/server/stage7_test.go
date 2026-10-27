package server_test

import (
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/testdb"
)

// Отчёты строятся на копии тестовой БД (internal/testdb): сентябрь/октябрь сценария закрыт, следующий месяц открыт.

func tbRow(rows []*ledgerv1.TrialBalanceRow, id int64) *ledgerv1.TrialBalanceRow {
	for _, r := range rows {
		if r.AccountId == id {
			return r
		}
	}
	return nil
}

func (e *env) counterparty(code string) int64 {
	e.t.Helper()
	for _, c := range must(e.dict.ListCounterparties(e.ctx, &ledgerv1.ListCounterpartiesRequest{})).Items {
		if c.Code == code {
			return c.Id
		}
	}
	e.t.Fatalf("counterparty %s not found", code)
	return 0
}

func TestStage7TrialBalanceDemoDB(t *testing.T) {
	e := newDemoEnv(t)
	card, salary, retained := e.byCode("ASSET|MONEY|CARD").Id, e.byCode("INCOME|SALARY").Id, e.byCode("EQUITY|RETAINED").Id
	req := &ledgerv1.TrialBalanceRequest{DateFrom: testdb.DateFrom, DateTo: testdb.DateTo}

	// месяц сценария, без closing: сумма остатков = 0; оборот дохода виден, остаток после closing = 0
	tb := must(e.rep.TrialBalance(e.ctx, req))
	if tb.TotalClosingValue != 0 || tb.TotalOpeningValue != 0 {
		t.Fatalf("totals %+v", tb)
	}
	if r := tbRow(tb.Rows, salary); r == nil || r.CreditValue != 15_000_000 || r.DebitValue != 0 || r.ClosingValue != 0 || r.IsGroup {
		t.Fatalf("salary %+v", r)
	}
	if r := tbRow(tb.Rows, retained); r == nil || r.ClosingValue != -13_304_800 || r.DebitValue != 0 {
		t.Fatalf("retained %+v", r)
	}
	if r := tbRow(tb.Rows, card); r.OpeningValue != 0 || r.ClosingValue != 15_662_000 || r.DebitValue-r.CreditValue != 15_662_000 ||
		r.FullCode != "ASSET|MONEY|CARD" || r.DisplayCode != "ASSET:MONEY:CARD" || r.Depth != 2 {
		t.Fatalf("card %+v", r)
	}

	// include_closing добавляет закрывающие обороты: дебет и кредит дохода равны
	tbc := must(e.rep.TrialBalance(e.ctx, &ledgerv1.TrialBalanceRequest{DateFrom: testdb.DateFrom, DateTo: testdb.DateTo, IncludeClosing: true}))
	if r := tbRow(tbc.Rows, salary); r.DebitValue != 15_000_000 || r.CreditValue != 15_000_000 || tbc.TotalClosingValue != 0 || tbc.TotalDebitValue != tbc.TotalCreditValue {
		t.Fatalf("with closing %+v", r)
	}

	// следующий месяц без операций: входящий остаток = исходящий месяца сценария, свёртка групп
	nov := must(e.rep.TrialBalance(e.ctx, &ledgerv1.TrialBalanceRequest{DateFrom: testdb.NextMonth, DateTo: 20261130, RollupGroups: true}))
	if r := tbRow(nov.Rows, card); r.OpeningValue != 15_662_000 || r.DebitValue != 0 || r.CreditValue != 0 || r.ClosingValue != 15_662_000 {
		t.Fatalf("next month card %+v", r)
	}
	// деньги: карта + USD (960 000) + наличные RUB (1 000 000)
	if g := tbRow(nov.Rows, e.byCode("ASSET|MONEY").Id); g == nil || !g.IsGroup || g.ClosingValue != 17_622_000 || g.OpeningValue != 17_622_000 {
		t.Fatalf("money group %+v", g)
	}
	if nov.TotalClosingValue != 0 {
		t.Fatalf("next month total %d", nov.TotalClosingValue)
	}
	for i := 1; i < len(nov.Rows); i++ { // порядок по lft: родитель перед потомками
		if nov.Rows[i].Depth > nov.Rows[i-1].Depth+1 {
			t.Fatalf("order at %d", i)
		}
	}
	_, err := e.rep.TrialBalance(e.ctx, &ledgerv1.TrialBalanceRequest{DateFrom: 20261105, DateTo: 20261101})
	wantErr(t, err, "VALIDATION")
}

func TestStage7IncomeExpenseDemoDB(t *testing.T) {
	e := newDemoEnv(t)
	// closing не входит в доходы и расходы
	ie := must(e.rep.IncomeExpense(e.ctx, &ledgerv1.IncomeExpenseRequest{DateFrom: testdb.DateFrom, DateTo: testdb.DateTo}))
	if len(ie.Rows) != 10 || ie.TotalIncome != -15_061_000 || ie.TotalExpense != 1_756_200 || ie.Result != 13_304_800 {
		t.Fatalf("income/expense %+v", ie)
	}
	ier := must(e.rep.IncomeExpense(e.ctx, &ledgerv1.IncomeExpenseRequest{DateFrom: testdb.DateFrom, DateTo: 20261231, RollupGroups: true}))
	var groups int
	for _, r := range ier.Rows {
		if r.IsGroup && r.FullCode == "INCOME" && r.Value != -15_061_000 {
			t.Fatalf("income group %+v", r)
		}
		if r.IsGroup {
			groups++
		}
	}
	if groups == 0 || ier.TotalIncome != -15_061_000 {
		t.Fatalf("rollup %+v", ier)
	}
	// в следующем месяце операций нет
	if next := must(e.rep.IncomeExpense(e.ctx, &ledgerv1.IncomeExpenseRequest{DateFrom: testdb.NextMonth, DateTo: 20261130})); len(next.Rows) != 0 {
		t.Fatalf("next month %+v", next.Rows)
	}
}

func TestStage7ByCounterpartyAndNetWorthDemoDB(t *testing.T) {
	e := newDemoEnv(t)
	employer, ivan := e.counterparty("EMPLOYER"), e.counterparty("IVAN")
	card, salary := e.byCode("ASSET|MONEY|CARD").Id, e.byCode("INCOME|SALARY").Id

	got := map[[2]int64][2]int64{}
	for _, r := range must(e.rep.ByCounterparty(e.ctx, &ledgerv1.ByCounterpartyRequest{})).Rows {
		got[[2]int64{r.CounterpartyId, r.AccountId}] = [2]int64{r.DebitValue, r.CreditValue}
	}
	if got[[2]int64{employer, card}] != [2]int64{15_000_000, 0} || got[[2]int64{employer, salary}] != [2]int64{0, 15_000_000} {
		t.Fatalf("employer rows %+v", got)
	}
	// у работодателя ровно две строки; фильтр по виду контрагента и дате
	if r := must(e.rep.ByCounterparty(e.ctx, &ledgerv1.ByCounterpartyRequest{CounterpartyId: employer})).Rows; len(r) != 2 {
		t.Fatalf("filter by id %+v", r)
	}
	if r := must(e.rep.ByCounterparty(e.ctx, &ledgerv1.ByCounterpartyRequest{Kind: "Employer"})).Rows; len(r) != 2 {
		t.Fatalf("filter by kind %+v", r)
	}
	if r := must(e.rep.ByCounterparty(e.ctx, &ledgerv1.ByCounterpartyRequest{CounterpartyId: employer, DateFrom: 20261002})).Rows; len(r) != 0 {
		t.Fatalf("filter by date %+v", r) // зарплата — 1 октября
	}
	if r := must(e.rep.ByCounterparty(e.ctx, &ledgerv1.ByCounterpartyRequest{CounterpartyId: ivan})).Rows; len(r) == 0 {
		t.Fatal("no rows for Ivan")
	}

	// чистая стоимость: активы 19 554 800, обязательства −51 250 000
	nw := must(e.rep.NetWorth(e.ctx, &ledgerv1.NetWorthRequest{}))
	if nw.Assets != 19_554_800 || nw.Liabilities != -51_250_000 || nw.Net != -31_695_200 {
		t.Fatalf("book net worth %+v", nw)
	}
	// курс доллара задан (переоценка = рыночная оценка), у кофе цены нет: книжная и рыночная совпадают, одно предупреждение
	nm := must(e.rep.NetWorth(e.ctx, &ledgerv1.NetWorthRequest{AtMarket: true}))
	if nm.Net != nw.Net || len(nm.Warnings) != 1 {
		t.Fatalf("market %+v book %+v", nm, nw)
	}
	// на дату до появления цены доллара без оценки остаются и доллары, и кофе
	if early := must(e.rep.NetWorth(e.ctx, &ledgerv1.NetWorthRequest{AsOf: 20261015, AtMarket: true})); len(early.Warnings) != 2 {
		t.Fatalf("early %+v", early)
	}
}
