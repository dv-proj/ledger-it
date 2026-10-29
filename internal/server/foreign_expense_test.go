package server_test

import (
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/testdb"
)

// Расход в иностранной валюте: счёт создаётся, проводка несёт qty в валюте и value в базе, отчёты и закрытие — в базе.
func TestForeignCurrencyExpense(t *testing.T) {
	e := newDemoEnv(t)
	card := e.byCode("ASSET|MONEY|CARD")
	var cash *ledgerv1.Account
	for _, a := range e.listAll() {
		if a.Role == "cash" && !a.IsGroup && a.CommodityId != card.CommodityId {
			cash = a
		}
	}
	if cash == nil {
		t.Fatal("no foreign currency cash account in the demo DB")
	}
	usd := cash.CommodityId
	create := func(parent, typ string) (*ledgerv1.Account, error) {
		return e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: e.byCode(parent).Id, Code: "SUBS_USD", Name: "Subscriptions",
			Type: typ, Role: typ, CommodityId: usd})
	}
	subs := must(create("EXPENSE", "expense"))

	day := testdb.NextMonth + 3
	ieBefore := must(e.rep.IncomeExpense(e.ctx, &ledgerv1.IncomeExpenseRequest{DateFrom: testdb.NextMonth, DateTo: testdb.NextMonth + 29}))
	// Purchase за валюту: услуга на расход в той же валюте получает qty = amount строки, value = себестоимость оплаты
	buy := func(amount int64) *ledgerv1.Posting {
		p := must(e.op.Purchase(e.ctx, &ledgerv1.PurchaseRequest{Op: &ledgerv1.OpBase{Date: day, Description: "subscription"},
			PayAccountId: cash.Id, PayAmount: amount, Lines: []*ledgerv1.PurchaseLine{{Amount: amount, ExpenseAccountId: subs.Id, Memo: "music"}}})).Transaction
		pay, exp := posting(p, cash.Id), posting(p, subs.Id)
		if exp.CommodityId != usd || exp.Qty != amount || exp.Value != -pay.Value || exp.Value <= 0 {
			t.Fatalf("purchase postings %+v", p.Postings)
		}
		return exp
	}
	v1, v2 := buy(1500).Value, buy(500).Value
	q, v := e.accBal(subs.Id)
	if q != 2000 || v != v1+v2 {
		t.Fatalf("expense balance %d/%d", q, v)
	}

	// отчёт доходов и расходов — в базовой валюте
	ie := must(e.rep.IncomeExpense(e.ctx, &ledgerv1.IncomeExpenseRequest{DateFrom: testdb.NextMonth, DateTo: testdb.NextMonth + 29}))
	if ie.TotalExpense-ieBefore.TotalExpense != v {
		t.Fatalf("total expense %d → %d, want +%d", ieBefore.TotalExpense, ie.TotalExpense, v)
	}

	// счёт расхода в базовой валюте нельзя оплатить из другой валюты без qty в валюте расхода
	_, err := e.txn.Create(e.ctx, &ledgerv1.CreateTransactionRequest{Op: &ledgerv1.OpBase{Date: day},
		Postings: []*ledgerv1.PostingInput{{AccountId: card.Id, Qty: -10_000}, {AccountId: subs.Id, Value: v64(10_000)}}})
	wantErr(t, err, "COMMODITY_MISMATCH")

	// закрытие периода обнуляет qty в валюте и value в базе
	nov := must(e.per.Create(e.ctx, &ledgerv1.CreatePeriodRequest{DateFrom: testdb.NextMonth, DateTo: testdb.NextMonth + 29}))
	cl := must(e.per.Close(e.ctx, &ledgerv1.ClosePeriodRequest{Id: nov.Id}))
	ct := must(e.txn.Get(e.ctx, &ledgerv1.IdRequest{Id: cl.ClosingTxnId}))
	if z := posting(ct, subs.Id); z.CommodityId != usd || z.Qty != -2000 || z.Value != -v {
		t.Fatalf("closing posting %+v", z)
	}
	if q, v = e.accBal(subs.Id); q != 0 || v != 0 {
		t.Fatalf("closed balance %d/%d", q, v)
	}
	if iss := must(e.sys.CheckIntegrity(e.ctx, &ledgerv1.Empty{})).Issues; len(iss) != 0 {
		t.Fatalf("integrity %+v", iss)
	}
}

// accBal — текущий остаток счёта (qty, value).
func (e *env) accBal(id int64) (int64, int64) {
	a := must(e.acc.Get(e.ctx, &ledgerv1.IdRequest{Id: id}))
	return a.BalanceQty, a.BalanceValue
}
