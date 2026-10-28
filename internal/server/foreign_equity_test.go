package server_test

import (
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/testdb"
)

// Капитал в иностранной валюте: qty в валюте счёта, value в базе; итог периода закрывается только на счёт в базовой валюте.
func TestForeignCurrencyEquity(t *testing.T) {
	e := newDemoEnv(t)
	usd := e.byCode("ASSET|MONEY|CASH_USD").CommodityId
	card := e.byCode("ASSET|MONEY|CARD")
	eq := must(e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: e.byCode("EQUITY").Id, Code: "CAP_USD", Name: "Capital USD",
		Type: "equity", Role: "equity", CommodityId: usd}))
	wallet := must(e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: e.byCode("ASSET|MONEY").Id, Code: "WALLET_USD", Name: "Wallet",
		Type: "asset", Role: "cash", CommodityId: usd}))
	day := testdb.NextMonth + 4
	op := &ledgerv1.OpBase{Date: day, Description: "capital"}
	mk := func(ps ...*ledgerv1.PostingInput) (*ledgerv1.Transaction, error) {
		r, err := e.txn.Create(e.ctx, &ledgerv1.CreateTransactionRequest{Op: op, Postings: ps})
		if err != nil {
			return nil, err
		}
		return r.Transaction, nil
	}
	// вклад капитала: явные qty и value
	tx := must(mk(&ledgerv1.PostingInput{AccountId: wallet.Id, Qty: 5000, Value: v64(480_000)}, &ledgerv1.PostingInput{AccountId: eq.Id, Qty: -5000, Value: v64(-480_000)}))
	if p := posting(tx, eq.Id); p.CommodityId != usd || p.Qty != -5000 || p.Value != -480_000 {
		t.Fatalf("contribution %+v", tx.Postings)
	}
	// изъятие капитала: уменьшение по средней себестоимости
	tx = must(mk(&ledgerv1.PostingInput{AccountId: eq.Id, Qty: 1000}, &ledgerv1.PostingInput{AccountId: wallet.Id, Qty: -1000}))
	if p := posting(tx, eq.Id); p.Qty != 1000 || p.Value != 96_000 {
		t.Fatalf("withdrawal %+v", tx.Postings)
	}
	// qty в валюте капитала неизвестна → отказ
	_, err := mk(&ledgerv1.PostingInput{AccountId: card.Id, Qty: 10_000}, &ledgerv1.PostingInput{AccountId: eq.Id, Value: v64(-10_000)})
	wantErr(t, err, "COMMODITY_MISMATCH")

	// начальный остаток через opening_equity в USD: qty переносится со счёта той же валюты
	sys := map[string]int64{}
	for _, s := range must(e.acc.ListSystem(e.ctx, &ledgerv1.Empty{})).Items {
		sys[s.Code] = s.AccountId
	}
	must(e.acc.SetSystem(e.ctx, &ledgerv1.SetSystemRequest{Code: "opening_equity", AccountId: eq.Id}))
	ob := must(e.op.OpeningBalance(e.ctx, &ledgerv1.OpeningBalanceRequest{Op: op, AccountId: wallet.Id, Qty: 2000, Value: v64(192_000)})).Transaction
	if p := posting(ob, eq.Id); p.Qty != -2000 || p.Value != -192_000 {
		t.Fatalf("opening balance %+v", ob.Postings)
	}
	_, err = e.op.OpeningBalance(e.ctx, &ledgerv1.OpeningBalanceRequest{Op: op, AccountId: card.Id, Qty: 100})
	wantErr(t, err, "COMMODITY_MISMATCH")
	must(e.acc.SetSystem(e.ctx, &ledgerv1.SetSystemRequest{Code: "opening_equity", AccountId: sys["opening_equity"]}))

	// итог периода — в базовой валюте: retained_earnings в USD → отказ, в базе — закрытие проходит
	must(e.op.Income(e.ctx, &ledgerv1.IncomeRequest{Op: op, ToAccountId: card.Id, IncomeAccountId: e.byCode("INCOME|OTHER").Id, Amount: 5000}))
	nov := must(e.per.Create(e.ctx, &ledgerv1.CreatePeriodRequest{DateFrom: testdb.NextMonth, DateTo: testdb.NextMonth + 29}))
	must(e.acc.SetSystem(e.ctx, &ledgerv1.SetSystemRequest{Code: "retained_earnings", AccountId: eq.Id}))
	_, err = e.per.Close(e.ctx, &ledgerv1.ClosePeriodRequest{Id: nov.Id})
	wantErr(t, err, "COMMODITY_MISMATCH")
	must(e.acc.SetSystem(e.ctx, &ledgerv1.SetSystemRequest{Code: "retained_earnings", AccountId: sys["retained_earnings"]}))
	must(e.per.Close(e.ctx, &ledgerv1.ClosePeriodRequest{Id: nov.Id}))

	// капитал не закрывается: остаток в валюте и в базе сохраняется
	if q, v := e.accBal(eq.Id); q != -6000 || v != -576_000 {
		t.Fatalf("equity balance %d/%d", q, v)
	}
	tb := must(e.rep.TrialBalance(e.ctx, &ledgerv1.TrialBalanceRequest{DateFrom: testdb.NextMonth, DateTo: testdb.NextMonth + 29, IncludeClosing: true}))
	if tb.TotalClosingValue != 0 {
		t.Fatalf("trial balance closing value %d", tb.TotalClosingValue)
	}
	if iss := must(e.sys.CheckIntegrity(e.ctx, &ledgerv1.Empty{})).Issues; len(iss) != 0 {
		t.Fatalf("integrity %+v", iss)
	}
}
