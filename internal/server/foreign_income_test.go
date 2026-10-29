package server_test

import (
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/testdb"
)

// Доход в иностранной валюте и в натуральной форме: qty в commodity счёта, value в базе; отчёты и закрытие — в базе.
func TestForeignCurrencyIncome(t *testing.T) {
	e := newDemoEnv(t)
	cash := e.byCode("ASSET|MONEY|CASH_USD")
	usd := cash.CommodityId
	var stock *ledgerv1.Account // товарный остаток (COFFEE/MILK на складе)
	for _, a := range e.listAll() {
		if a.Role == "inventory" && !a.IsGroup && stock == nil {
			stock = a
		}
	}
	if stock == nil {
		t.Fatal("no inventory account in the demo DB")
	}
	create := func(parent, code, typ, role string, cm int64) (*ledgerv1.Account, error) {
		return e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: e.byCode(parent).Id, Code: code, Name: code,
			Type: typ, Role: role, CommodityId: cm})
	}
	incUSD := must(create("INCOME", "INT_USD", "income", "income", usd))
	incGoods := must(create("INCOME", "IN_KIND", "income", "income", stock.CommodityId))
	dep := must(create("ASSET|DEPOSITS", "DEP_USD", "asset", "deposit", usd))

	day := testdb.NextMonth + 3
	period := &ledgerv1.IncomeExpenseRequest{DateFrom: testdb.NextMonth, DateTo: testdb.NextMonth + 29}
	ieBefore := must(e.rep.IncomeExpense(e.ctx, period))
	op := &ledgerv1.OpBase{Date: day, Description: "interest"}

	// проценты по вкладу в USD на счёт дохода в USD: qty −amount, value −оценка
	it := must(e.op.DepositInterest(e.ctx, &ledgerv1.DepositInterestRequest{Op: op, DepositAccountId: dep.Id, Amount: 2500, Value: v64(240_000),
		IncomeAccountId: incUSD.Id})).Transaction
	if d, inc := posting(it, dep.Id), posting(it, incUSD.Id); d.Qty != 2500 || d.Value != 240_000 ||
		inc.CommodityId != usd || inc.Qty != -2500 || inc.Value != -240_000 {
		t.Fatalf("deposit interest postings %+v", it.Postings)
	}
	// зарплата в USD на доход в USD: qty −amount, value −(value+tax)
	sal := must(e.op.Salary(e.ctx, &ledgerv1.SalaryRequest{Op: &ledgerv1.OpBase{Date: day, Description: "bonus", CounterpartyId: e.counterparty("EMPLOYER")},
		ToAccountId: cash.Id, Amount: 1000, Value: v64(96_000), TaxAmount: 14_000, IncomeAccountId: incUSD.Id})).Transaction
	if inc := posting(sal, incUSD.Id); inc.Qty != -1000 || inc.Value != -110_000 {
		t.Fatalf("salary postings %+v", sal.Postings)
	}
	// доход в натуральной форме: товар на склад, доход в том же товаре
	kind := must(e.txn.Create(e.ctx, &ledgerv1.CreateTransactionRequest{Op: &ledgerv1.OpBase{Date: day, Description: "gift"},
		Postings: []*ledgerv1.PostingInput{{AccountId: stock.Id, Qty: 3, Value: v64(900)}, {AccountId: incGoods.Id, Qty: -3, Value: v64(-900)}}})).Transaction
	if g := posting(kind, incGoods.Id); g.CommodityId != stock.CommodityId || g.Qty != -3 || g.Value != -900 {
		t.Fatalf("in kind postings %+v", kind.Postings)
	}

	// доход в другой commodity, чем зачисление, — отказ, а не неверные данные
	_, err := e.op.DepositInterest(e.ctx, &ledgerv1.DepositInterestRequest{Op: op, DepositAccountId: dep.Id, Amount: 100, Value: v64(9600),
		IncomeAccountId: incGoods.Id})
	wantErr(t, err, "COMMODITY_MISMATCH")
	_, err = e.op.Income(e.ctx, &ledgerv1.IncomeRequest{Op: op, ToAccountId: e.byCode("ASSET|MONEY|CARD").Id, IncomeAccountId: incUSD.Id, Amount: 100})
	wantErr(t, err, "COMMODITY_MISMATCH")

	q, v := e.accBal(incUSD.Id)
	if q != -3500 || v != -350_000 {
		t.Fatalf("income balance %d/%d", q, v)
	}
	// отчёт доходов и расходов — в базовой валюте
	ie := must(e.rep.IncomeExpense(e.ctx, period))
	if d := ie.TotalIncome - ieBefore.TotalIncome; d != -350_900 {
		t.Fatalf("total income %d → %d (Δ %d), want −350900", ieBefore.TotalIncome, ie.TotalIncome, d)
	}

	// закрытие периода обнуляет qty в commodity и value в базе
	nov := must(e.per.Create(e.ctx, &ledgerv1.CreatePeriodRequest{DateFrom: testdb.NextMonth, DateTo: testdb.NextMonth + 29}))
	cl := must(e.per.Close(e.ctx, &ledgerv1.ClosePeriodRequest{Id: nov.Id}))
	ct := must(e.txn.Get(e.ctx, &ledgerv1.IdRequest{Id: cl.ClosingTxnId}))
	if z := posting(ct, incUSD.Id); z.CommodityId != usd || z.Qty != 3500 || z.Value != 350_000 {
		t.Fatalf("closing posting %+v", z)
	}
	for _, id := range []int64{incUSD.Id, incGoods.Id} {
		if q, v = e.accBal(id); q != 0 || v != 0 {
			t.Fatalf("closed balance of %d: %d/%d", id, q, v)
		}
	}
	if iss := must(e.sys.CheckIntegrity(e.ctx, &ledgerv1.Empty{})).Issues; len(iss) != 0 {
		t.Fatalf("integrity %+v", iss)
	}
}
