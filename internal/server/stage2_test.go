package server_test

import (
	"database/sql"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	_ "modernc.org/sqlite"
)

// books — инициализированная БД: RUB (база), USD, счета «Карта» (RUB) и «Наличные USD».
type books struct {
	*env
	usd, card, cash, equity, food int64
}

func newBooks(t *testing.T) *books {
	e := newEnv(t)
	e.initRUB()
	b := &books{env: e}
	b.usd = must(e.dict.CreateCommodity(e.ctx, &ledgerv1.CreateCommodityRequest{Code: "USD", Name: "Доллар", Kind: "currency", Unit: "$", Scale: 2})).Id
	money := e.byCode("ASSET|MONEY").Id
	b.card = b.account(money, "CARD", "bank", 1)
	b.cash = b.account(money, "CASH_USD", "cash", b.usd)
	b.equity = e.byCode("EQUITY|OPENING").Id
	b.food = e.byCode("EXPENSE|CONSUMPTION|FOOD").Id
	return b
}

func (b *books) account(parent int64, code, role string, commodity int64) int64 {
	typ := "asset"
	if role == "loan" {
		typ = "liability"
	}
	return must(b.acc.Create(b.ctx, &ledgerv1.CreateAccountRequest{ParentId: parent, Code: code, Name: code, Type: typ, Role: role, CommodityId: commodity})).Id
}

func op(date int32) *ledgerv1.OpBase { return &ledgerv1.OpBase{Date: date} }

func v64(v int64) *int64 { return &v }

// bal возвращает текущий остаток счёта (qty, value).
func (b *books) bal(id int64) (int64, int64) {
	a := must(b.acc.Get(b.ctx, &ledgerv1.IdRequest{Id: id}))
	return a.BalanceQty, a.BalanceValue
}

func (b *books) wantBal(id, qty, value int64) {
	b.t.Helper()
	if q, v := b.bal(id); q != qty || v != value {
		b.t.Fatalf("account %d balance = %d/%d, want %d/%d", id, q, v, qty, value)
	}
}

func (b *books) opening(date int32, acc, qty int64, value *int64) *ledgerv1.TransactionResponse {
	return must(b.op.OpeningBalance(b.ctx, &ledgerv1.OpeningBalanceRequest{Op: op(date), AccountId: acc, Qty: qty, Value: value}))
}

func (b *books) manual(o *ledgerv1.OpBase, ps ...*ledgerv1.PostingInput) (*ledgerv1.TransactionResponse, error) {
	return b.txn.Create(b.ctx, &ledgerv1.CreateTransactionRequest{Op: o, Postings: ps})
}

func line(acc, qty int64) *ledgerv1.PostingInput {
	return &ledgerv1.PostingInput{AccountId: acc, Qty: qty}
}

func (b *books) total() int64 {
	return must(b.txn.List(b.ctx, &ledgerv1.ListTransactionsRequest{})).Total
}

func TestStage2JournalAndReversal(t *testing.T) {
	b := newBooks(t)
	r := b.opening(20261001, b.card, 5_000_000, nil)
	if ps := r.Transaction.Postings; len(ps) != 2 || ps[1].AccountId != b.equity || ps[1].Value != -5_000_000 || r.Transaction.Kind != "opening" {
		t.Fatalf("opening %+v", r.Transaction)
	}
	b.wantBal(b.card, 5_000_000, 5_000_000)
	b.wantBal(b.equity, -5_000_000, -5_000_000)

	_, err := b.manual(op(20261002), line(b.card, -100_000), line(b.food, 90_000))
	wantErr(t, err, "UNBALANCED")
	_, err = b.manual(op(20261002), line(b.card, -100_000))
	wantErr(t, err, "VALIDATION")

	// dry_run ничего не пишет
	dry := must(b.manual(&ledgerv1.OpBase{Date: 20261002, DryRun: true}, line(b.card, -100_000), line(b.food, 100_000)))
	if dry.Transaction.Id != 0 || len(dry.Transaction.Postings) != 2 || b.total() != 1 {
		t.Fatalf("dry run: %+v, total %d", dry.Transaction, b.total())
	}
	b.wantBal(b.card, 5_000_000, 5_000_000)

	// идемпотентность
	o := &ledgerv1.OpBase{Date: 20261002, IdempotencyKey: "buy-1", Description: "Продукты"}
	first := must(b.manual(o, line(b.card, -100_000), line(b.food, 100_000)))
	again := must(b.manual(o, line(b.card, -100_000), line(b.food, 100_000)))
	if first.Replayed || !again.Replayed || again.Transaction.Id != first.Transaction.Id || b.total() != 2 {
		t.Fatalf("replay: %v %v total %d", first.Replayed, again.Replayed, b.total())
	}
	b.wantBal(b.card, 4_900_000, 4_900_000)
	b.wantBal(b.food, 100_000, 100_000)

	// шапка
	h := must(b.txn.UpdateHeader(b.ctx, &ledgerv1.UpdateTransactionHeaderRequest{Id: first.Transaction.Id, Description: strp("Магазин")}))
	if h.Description != "Магазин" || len(h.Postings) != 2 {
		t.Fatalf("header %+v", h)
	}

	// сторно: нулевой суммарный эффект, второй раз нельзя, сторнированную нельзя удалить
	rev := must(b.txn.Reverse(b.ctx, &ledgerv1.ReverseTransactionRequest{Id: first.Transaction.Id, Date: 20261003}))
	if rt := rev.Transaction; rt.Kind != "reversal" || rt.OperationType != "reversal" || rt.ReversesTxnId != first.Transaction.Id ||
		rt.Postings[0].Qty != 100_000 || rt.Postings[0].Value != 100_000 {
		t.Fatalf("reversal %+v", rt)
	}
	b.wantBal(b.card, 5_000_000, 5_000_000)
	b.wantBal(b.food, 0, 0)
	_, err = b.txn.Reverse(b.ctx, &ledgerv1.ReverseTransactionRequest{Id: first.Transaction.Id})
	wantErr(t, err, "CONFLICT")
	_, err = b.txn.Delete(b.ctx, &ledgerv1.IdRequest{Id: first.Transaction.Id})
	wantErr(t, err, "CONFLICT")

	// удаление откатывает остатки
	must(b.txn.Delete(b.ctx, &ledgerv1.IdRequest{Id: rev.Transaction.Id}))
	b.wantBal(b.card, 4_900_000, 4_900_000)
	must(b.txn.Delete(b.ctx, &ledgerv1.IdRequest{Id: first.Transaction.Id}))
	must(b.txn.Delete(b.ctx, &ledgerv1.IdRequest{Id: r.Transaction.Id}))
	b.wantBal(b.card, 0, 0)
	b.wantBal(b.equity, 0, 0)
	_, err = b.txn.Get(b.ctx, &ledgerv1.IdRequest{Id: r.Transaction.Id})
	wantErr(t, err, "NOT_FOUND")
	if b.total() != 0 {
		t.Fatalf("total %d", b.total())
	}
}

func strp(s string) *string { return &s }

func TestStage2AverageCostAndChecks(t *testing.T) {
	b := newBooks(t)
	// 300 USD с явной оценкой 2 800 000
	b.opening(20261001, b.cash, 30_000, v64(2_800_000))
	b.wantBal(b.cash, 30_000, 2_800_000)

	// списание 100 USD по средней: round(2 800 000 × 10 000 / 30 000) = 933 333
	_, err := b.manual(op(20261002), line(b.cash, -10_000), line(b.card, 933_334))
	wantErr(t, err, "UNBALANCED")
	r := must(b.manual(op(20261002), line(b.cash, -10_000), line(b.card, 933_333)))
	if r.Transaction.Postings[0].Value != -933_333 {
		t.Fatalf("avg cost %+v", r.Transaction.Postings)
	}
	// остаток целиком: value = −V без остатков округления
	must(b.manual(op(20261003), line(b.cash, -20_000), line(b.card, 1_866_667)))
	b.wantBal(b.cash, 0, 0)

	_, err = b.manual(op(20261004), line(b.cash, -1), line(b.card, 1))
	wantErr(t, err, "INSUFFICIENT_QTY")
	_, err = b.manual(op(20261004), &ledgerv1.PostingInput{AccountId: b.card, Qty: 10, Value: v64(11)}, line(b.food, -10))
	wantErr(t, err, "VALIDATION")
	// без цены рыночная оценка невозможна
	_, err = b.op.OpeningBalance(b.ctx, &ledgerv1.OpeningBalanceRequest{Op: op(20261004), AccountId: b.cash, Qty: 100})
	wantErr(t, err, "NO_PRICE")

	// закрытый счёт и группа
	old := b.account(b.byCode("ASSET|MONEY").Id, "OLD", "cash", 1)
	must(b.acc.Close(b.ctx, &ledgerv1.CloseAccountRequest{Id: old, Date: 20261001}))
	_, err = b.manual(op(20261005), line(old, 10), line(b.card, -10))
	wantErr(t, err, "ACCOUNT_CLOSED")
	_, err = b.manual(op(20261005), line(b.byCode("ASSET|MONEY").Id, 10), line(b.card, -10))
	wantErr(t, err, "VALIDATION")
	_, err = b.manual(op(20261005), line(9999, 10), line(b.card, -10))
	wantErr(t, err, "VALIDATION")
	_, err = b.manual(&ledgerv1.OpBase{Date: 20261305}, line(b.food, 10), line(b.card, -10))
	wantErr(t, err, "VALIDATION")
}

func TestStage2Warnings(t *testing.T) {
	b := newBooks(t)
	b.opening(20261001, b.card, 1000, nil)
	r := must(b.manual(op(20261002), line(b.card, -1500), line(b.food, 1500)))
	if len(r.Warnings) != 1 || r.Warnings[0] != "NEGATIVE_MONEY_BALANCE" {
		t.Fatalf("warnings %v", r.Warnings)
	}
	b.opening(20261001, b.cash, 10_000, v64(900_000))
	must(b.manual(op(20261010), line(b.cash, -5_000), line(b.card, 450_000)))
	// поступление задним числом раньше существующего списания
	r = b.opening(20261005, b.cash, 1_000, v64(95_000))
	if len(r.Warnings) != 1 || r.Warnings[0] != "BACKDATED_BEFORE_WRITE_OFFS" {
		t.Fatalf("warnings %v", r.Warnings)
	}
}

func TestStage2IntegrityAndRecalculate(t *testing.T) {
	b := newBooks(t)
	b.opening(20261001, b.card, 5_000_000, nil)
	if is := must(b.sys.CheckIntegrity(b.ctx, &ledgerv1.Empty{})).Issues; len(is) != 0 {
		t.Fatalf("issues %+v", is)
	}
	db, err := sql.Open("sqlite", "file:"+b.path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE accounts SET balance_qty = balance_qty + 7 WHERE id = ?", b.card); err != nil {
		t.Fatal(err)
	}
	db.Close()
	is := must(b.sys.CheckIntegrity(b.ctx, &ledgerv1.Empty{})).Issues
	if len(is) != 1 || is[0].Code != "BALANCE_MISMATCH" || is[0].AccountId != b.card {
		t.Fatalf("issues %+v", is)
	}
	fixed := must(b.sys.RecalculateBalances(b.ctx, &ledgerv1.RecalculateRequest{})).Fixed
	if len(fixed) != 1 || fixed[0].OldQty != 5_000_007 || fixed[0].NewQty != 5_000_000 {
		t.Fatalf("fixed %+v", fixed)
	}
	b.wantBal(b.card, 5_000_000, 5_000_000)
	if is := must(b.sys.CheckIntegrity(b.ctx, &ledgerv1.Empty{})).Issues; len(is) != 0 {
		t.Fatalf("issues after fix %+v", is)
	}
}

func TestStage2ReportsAndList(t *testing.T) {
	b := newBooks(t)
	b.opening(20261001, b.card, 5_000_000, nil)
	must(b.manual(&ledgerv1.OpBase{Date: 20261005, Description: "еда"}, line(b.card, -100_000), &ledgerv1.PostingInput{AccountId: b.food, Qty: 100_000, Memo: "хлеб"}))
	must(b.manual(op(20261010), line(b.card, -50_000), line(b.food, 50_000)))

	rows := must(b.rep.Balances(b.ctx, &ledgerv1.BalancesRequest{})).Rows
	got := map[int64]int64{}
	for _, r := range rows {
		got[r.AccountId] = r.Value
	}
	if len(rows) != 3 || got[b.card] != 4_850_000 || got[b.food] != 150_000 || got[b.equity] != -5_000_000 {
		t.Fatalf("balances %+v", rows)
	}
	if rows := must(b.rep.Balances(b.ctx, &ledgerv1.BalancesRequest{Roles: []string{"bank"}, IncludeZero: true})).Rows; len(rows) != 1 || rows[0].DisplayCode != "ASSET:MONEY:CARD" {
		t.Fatalf("bank balances %+v", rows)
	}
	if rows := must(b.rep.Balances(b.ctx, &ledgerv1.BalancesRequest{AsOf: 20261005})).Rows; len(rows) != 3 { // as_of без закрытых периодов — по проводкам
		t.Fatalf("as_of rows %+v", rows)
	}
	_, err := b.rep.Balances(b.ctx, &ledgerv1.BalancesRequest{AsOf: 20261345})
	wantErr(t, err, "VALIDATION")

	l := must(b.rep.AccountLedger(b.ctx, &ledgerv1.AccountLedgerRequest{AccountId: b.card, DateFrom: 20261002, DateTo: 20261031}))
	if l.OpeningValue != 5_000_000 || len(l.Rows) != 2 || l.Rows[0].RunningValue != 4_900_000 || l.Rows[0].Description != "еда" ||
		l.Rows[1].RunningQty != 4_850_000 || l.ClosingValue != 4_850_000 {
		t.Fatalf("ledger %+v", l)
	}
	fl := must(b.rep.AccountLedger(b.ctx, &ledgerv1.AccountLedgerRequest{AccountId: b.food}))
	if fl.OpeningValue != 0 || len(fl.Rows) != 2 || fl.Rows[0].Memo != "хлеб" || fl.ClosingValue != 150_000 {
		t.Fatalf("food ledger %+v", fl)
	}

	list := must(b.txn.List(b.ctx, &ledgerv1.ListTransactionsRequest{AccountId: b.food, IncludePostings: true}))
	if list.Total != 2 || list.Items[0].Date != 20261010 || len(list.Items[0].Postings) != 2 {
		t.Fatalf("list %+v", list)
	}
	page := must(b.txn.List(b.ctx, &ledgerv1.ListTransactionsRequest{Page: &ledgerv1.PageRequest{Limit: 1, Offset: 2}}))
	if page.Total != 3 || len(page.Items) != 1 || page.Items[0].Kind != "opening" || len(page.Items[0].Postings) != 0 {
		t.Fatalf("page %+v", page)
	}
	if l := must(b.txn.List(b.ctx, &ledgerv1.ListTransactionsRequest{DateFrom: 20261002, DateTo: 20261009, OperationType: "manual"})); l.Total != 1 {
		t.Fatalf("filtered %+v", l)
	}
	_, err = b.op.Purchase(b.ctx, &ledgerv1.PurchaseRequest{})
	if errName(err) != "NOT_IMPLEMENTED" {
		t.Fatalf("purchase: %v", err)
	}
}
