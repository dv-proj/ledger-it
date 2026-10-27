package server_test

import (
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

func tbRow(rows []*ledgerv1.TrialBalanceRow, id int64) *ledgerv1.TrialBalanceRow {
	for _, r := range rows {
		if r.AccountId == id {
			return r
		}
	}
	return nil
}

func TestStage7TrialBalanceAndIncomeExpense(t *testing.T) {
	b := newBooks(t)
	salary, retained := b.byCode("INCOME|SALARY").Id, b.byCode("EQUITY|RETAINED").Id
	b.opening(20261001, b.card, 100_000, nil)
	must(b.manual(op(20261005), line(b.card, 50_000), line(salary, -50_000)))
	must(b.manual(op(20261010), line(b.food, 12_000), line(b.card, -12_000)))
	p1 := must(b.mkPeriod(20261001, 20261031))
	must(b.mkPeriod(20261101, 20261130))
	must(b.manual(op(20261105), line(b.card, 7_000), line(salary, -7_000)))
	must(b.per.Close(b.ctx, &ledgerv1.ClosePeriodRequest{Id: p1.Id}))

	// октябрь: без closing; сумма closing_value = 0
	tb := must(b.rep.TrialBalance(b.ctx, &ledgerv1.TrialBalanceRequest{DateFrom: 20261001, DateTo: 20261031}))
	if tb.TotalClosingValue != 0 || tb.TotalOpeningValue != 0 {
		t.Fatalf("totals %+v", tb)
	}
	if r := tbRow(tb.Rows, salary); r == nil || r.CreditValue != 50_000 || r.DebitValue != 0 || r.ClosingValue != 0 || r.IsGroup {
		t.Fatalf("salary %+v", r) // оборот без closing, остаток после closing = 0
	}
	if r := tbRow(tb.Rows, retained); r == nil || r.ClosingValue != -38_000 || r.DebitValue != 0 {
		t.Fatalf("retained %+v", r)
	}
	if r := tbRow(tb.Rows, b.card); r.OpeningValue != 0 || r.DebitValue != 150_000 || r.CreditValue != 12_000 || r.ClosingValue != 138_000 {
		t.Fatalf("card %+v", r)
	}
	// строки по lft, display_code с разделителем
	if r := tbRow(tb.Rows, b.card); r.FullCode != "ASSET|MONEY|CARD" || r.DisplayCode != "ASSET:MONEY:CARD" || r.Depth != 2 {
		t.Fatalf("card codes %+v", r)
	}

	// include_closing добавляет закрывающие обороты
	tbc := must(b.rep.TrialBalance(b.ctx, &ledgerv1.TrialBalanceRequest{DateFrom: 20261001, DateTo: 20261031, IncludeClosing: true}))
	if r := tbRow(tbc.Rows, salary); r.DebitValue != 50_000 || r.CreditValue != 50_000 || tbc.TotalClosingValue != 0 || tbc.TotalDebitValue != tbc.TotalCreditValue {
		t.Fatalf("with closing %+v", r)
	}

	// ноябрь: входящий остаток Карты, rollup групп
	nov := must(b.rep.TrialBalance(b.ctx, &ledgerv1.TrialBalanceRequest{DateFrom: 20261101, DateTo: 20261130, RollupGroups: true}))
	money := b.byCode("ASSET|MONEY").Id
	if r := tbRow(nov.Rows, b.card); r.OpeningValue != 138_000 || r.DebitValue != 7_000 || r.ClosingValue != 145_000 {
		t.Fatalf("nov card %+v", r)
	}
	if g := tbRow(nov.Rows, money); g == nil || !g.IsGroup || g.ClosingValue != 145_000 || g.OpeningValue != 138_000 {
		t.Fatalf("money group %+v", g)
	}
	if g := tbRow(nov.Rows, b.byCode("ASSET").Id); g == nil || g.ClosingValue != 145_000 {
		t.Fatalf("asset group %+v", g)
	}
	if nov.TotalClosingValue != 0 {
		t.Fatalf("nov total %d", nov.TotalClosingValue)
	}
	for i := 1; i < len(nov.Rows); i++ { // порядок по lft: родитель перед потомками
		if nov.Rows[i].Depth > nov.Rows[i-1].Depth+1 {
			t.Fatalf("order at %d", i)
		}
	}
	_, err := b.rep.TrialBalance(b.ctx, &ledgerv1.TrialBalanceRequest{DateFrom: 20261105, DateTo: 20261101})
	wantErr(t, err, "VALIDATION")

	// доходы и расходы: closing не входит
	ie := must(b.rep.IncomeExpense(b.ctx, &ledgerv1.IncomeExpenseRequest{DateFrom: 20261001, DateTo: 20261031}))
	if len(ie.Rows) != 2 || ie.TotalIncome != -50_000 || ie.TotalExpense != 12_000 || ie.Result != 38_000 {
		t.Fatalf("income/expense %+v", ie)
	}
	ier := must(b.rep.IncomeExpense(b.ctx, &ledgerv1.IncomeExpenseRequest{DateFrom: 20261001, DateTo: 20261231, RollupGroups: true}))
	var groups int
	for _, r := range ier.Rows {
		if r.IsGroup && r.FullCode == "INCOME" && r.Value != -57_000 {
			t.Fatalf("income group %+v", r)
		}
		if r.IsGroup {
			groups++
		}
	}
	if groups == 0 || ier.TotalIncome != -57_000 {
		t.Fatalf("rollup %+v", ier)
	}
}

func TestStage7ByCounterpartyAndNetWorth(t *testing.T) {
	b := newBooks(t)
	boss := must(b.dict.CreateCounterparty(b.ctx, &ledgerv1.CreateCounterpartyRequest{Code: "BOSS", Name: "Босс", Kind: "employer"})).Id
	shop := must(b.dict.CreateCounterparty(b.ctx, &ledgerv1.CreateCounterpartyRequest{Code: "SHOP", Name: "Магазин", Kind: "shop"})).Id
	b.opening(20261001, b.card, 100_000, nil)
	must(b.op.Salary(b.ctx, &ledgerv1.SalaryRequest{Op: opcp(20261005, boss), ToAccountId: b.card, Amount: 50_000}))
	// контрагент строки приоритетнее контрагента операции
	must(b.txn.Create(b.ctx, &ledgerv1.CreateTransactionRequest{Op: opcp(20261010, boss), Postings: []*ledgerv1.PostingInput{
		{AccountId: b.food, Qty: 12_000, CounterpartyId: shop}, {AccountId: b.card, Qty: -12_000}}}))

	all := must(b.rep.ByCounterparty(b.ctx, &ledgerv1.ByCounterpartyRequest{})).Rows
	got := map[[2]int64][2]int64{}
	for _, r := range all {
		got[[2]int64{r.CounterpartyId, r.AccountId}] = [2]int64{r.DebitValue, r.CreditValue}
	}
	if len(all) != 3 || got[[2]int64{boss, b.card}] != [2]int64{50_000, 12_000} || got[[2]int64{shop, b.food}] != [2]int64{12_000, 0} ||
		got[[2]int64{boss, b.byCode("INCOME|SALARY").Id}] != [2]int64{0, 50_000} {
		t.Fatalf("by counterparty %+v", all)
	}
	if r := must(b.rep.ByCounterparty(b.ctx, &ledgerv1.ByCounterpartyRequest{CounterpartyId: shop})).Rows; len(r) != 1 {
		t.Fatalf("filter by id %+v", r)
	}
	if r := must(b.rep.ByCounterparty(b.ctx, &ledgerv1.ByCounterpartyRequest{Kind: "employer", DateFrom: 20261006})).Rows; len(r) != 1 || r[0].CounterpartyId != boss {
		t.Fatalf("filter by kind/date %+v", r) // с 6 октября у босса только строка Карты (расход по строке магазина)
	}

	// чистая стоимость: доллары 10 000 по 96 ₽ (value 960 000), цены на дату нет → предупреждение
	must(b.op.Exchange(b.ctx, &ledgerv1.ExchangeRequest{Op: op(20261012), FromAccountId: b.card, FromAmount: 950_000 / 10, ToAccountId: b.cash, ToAmount: 1_000}))
	nw := must(b.rep.NetWorth(b.ctx, &ledgerv1.NetWorthRequest{}))
	if nw.Assets != 138_000 || nw.Liabilities != 0 || nw.Net != 138_000 {
		t.Fatalf("book net worth %+v", nw)
	}
	nm := must(b.rep.NetWorth(b.ctx, &ledgerv1.NetWorthRequest{AtMarket: true}))
	if nm.Net != 138_000 || len(nm.Warnings) != 1 {
		t.Fatalf("market without price %+v", nm)
	}
	must(b.pr.Set(b.ctx, &ledgerv1.SetPriceRequest{CommodityId: b.usd, Date: 20261020, Qty: 100, Value: 9_600}))
	nm = must(b.rep.NetWorth(b.ctx, &ledgerv1.NetWorthRequest{AtMarket: true}))
	if len(nm.Warnings) != 0 || nm.Net != 139_000 { // 1 000 центов × 96 = 96 000 вместо 95 000
		t.Fatalf("market %+v book %+v", nm, nw)
	}
	// на дату до появления цены оценка рыночная невозможна
	if early := must(b.rep.NetWorth(b.ctx, &ledgerv1.NetWorthRequest{AsOf: 20261015, AtMarket: true})); len(early.Warnings) != 1 {
		t.Fatalf("early %+v", early)
	}
}
