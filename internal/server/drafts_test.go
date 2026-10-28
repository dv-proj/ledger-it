package server_test

import (
	"encoding/json"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/testdb"
)

// Черновики: отмена проведения, правка и повторное проведение, «Записать» без проведения (копия тестовой БД).

func (e *env) balance(id int64) int64 {
	return must(e.acc.Get(e.ctx, &ledgerv1.IdRequest{Id: id})).BalanceQty
}

// docParams разбирает Transaction.params.
func docParams(t *testing.T, tx *ledgerv1.Transaction) (string, json.RawMessage) {
	t.Helper()
	var p struct {
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal([]byte(tx.Params), &p); err != nil {
		t.Fatalf("params %q: %v", tx.Params, err)
	}
	return p.Method, p.Params
}

func TestDraftUnpostAndRepost(t *testing.T) {
	e := newDemoEnv(t)
	card, other := e.byCode("ASSET|MONEY|CARD").Id, e.byCode("INCOME|OTHER").Id
	before := e.balance(card)
	income := func(op *ledgerv1.OpBase, amount int64) (*ledgerv1.TransactionResponse, error) {
		return e.op.Income(e.ctx, &ledgerv1.IncomeRequest{Op: op, ToAccountId: card, IncomeAccountId: other, Amount: amount})
	}

	tx := must(income(&ledgerv1.OpBase{Date: testdb.NextMonth + 4, Description: "gift", IdempotencyKey: "k1"}, 100_000)).Transaction
	method, raw := docParams(t, tx)
	if tx.IsDraft || method != "Operation.Income" || strings.Contains(string(raw), "idempotency_key") || e.balance(card) != before+100_000 {
		t.Fatalf("posted %+v", tx)
	}

	// отмена проведения: проводки сняты, остаток откатился, параметры сохранены
	d := must(e.txn.Unpost(e.ctx, &ledgerv1.IdRequest{Id: tx.Id}))
	if !d.IsDraft || len(d.Postings) != 0 || d.Params != tx.Params || e.balance(card) != before {
		t.Fatalf("unposted %+v", d)
	}
	if g := must(e.txn.Get(e.ctx, &ledgerv1.IdRequest{Id: tx.Id})); !g.IsDraft || len(g.Postings) != 0 {
		t.Fatalf("get draft %+v", g)
	}
	_, err := e.txn.Unpost(e.ctx, &ledgerv1.IdRequest{Id: tx.Id})
	wantErr(t, err, "CONFLICT")
	_, err = e.txn.Reverse(e.ctx, &ledgerv1.ReverseTransactionRequest{Id: tx.Id})
	wantErr(t, err, "CONFLICT")
	if iss := must(e.sys.CheckIntegrity(e.ctx, &ledgerv1.Empty{})).Issues; len(iss) != 0 {
		t.Fatalf("integrity %+v", iss)
	}

	// исправленный черновик проводится с тем же id: новая дата и сумма
	op := &ledgerv1.OpBase{Date: testdb.NextMonth + 5, Description: "gift, fixed", DraftId: tx.Id}
	dry := must(income(&ledgerv1.OpBase{Date: op.Date, DraftId: tx.Id, DryRun: true}, 50_000)).Transaction
	if dry.Id != tx.Id || e.balance(card) != before {
		t.Fatalf("dry run %+v", dry)
	}
	p := must(income(op, 50_000)).Transaction
	if p.Id != tx.Id || p.IsDraft || p.Date != testdb.NextMonth+5 || p.IdempotencyKey != "k1" || p.CreatedAt != tx.CreatedAt ||
		len(p.Postings) != 2 || e.balance(card) != before+50_000 {
		t.Fatalf("reposted %+v", p)
	}
	if _, raw := docParams(t, p); !strings.Contains(string(raw), "fixed") || strings.Contains(string(raw), "draft_id") {
		t.Fatalf("params %s", raw)
	}
	// проведённую операцию повторно «провести как черновик» нельзя
	_, err = income(op, 1)
	wantErr(t, err, "CONFLICT")
}

func TestDraftSave(t *testing.T) {
	e := newDemoEnv(t)
	card, other := e.byCode("ASSET|MONEY|CARD").Id, e.byCode("INCOME|OTHER").Id
	before := e.balance(card)
	income := func(op *ledgerv1.OpBase, amount int64) *ledgerv1.Transaction {
		return must(e.op.Income(e.ctx, &ledgerv1.IncomeRequest{Op: op, ToAccountId: card, IncomeAccountId: other, Amount: amount})).Transaction
	}

	// «Записать»: черновик без проводок, входные данные проверены
	d := income(&ledgerv1.OpBase{Date: testdb.NextMonth + 2, SaveDraft: true}, 70_000)
	if !d.IsDraft || d.Id == 0 || len(d.Postings) != 0 || d.OperationType != "income" || e.balance(card) != before {
		t.Fatalf("saved %+v", d)
	}
	_, err := e.op.Income(e.ctx, &ledgerv1.IncomeRequest{Op: &ledgerv1.OpBase{Date: testdb.NextMonth, SaveDraft: true}, ToAccountId: card, Amount: 1})
	wantErr(t, err, "VALIDATION")
	// перезапись черновика и проведение
	d2 := income(&ledgerv1.OpBase{Date: testdb.NextMonth + 3, SaveDraft: true, DraftId: d.Id}, 80_000)
	if d2.Id != d.Id || !d2.IsDraft || d2.Date != testdb.NextMonth+3 {
		t.Fatalf("resaved %+v", d2)
	}
	if p := income(&ledgerv1.OpBase{Date: testdb.NextMonth + 3, DraftId: d.Id}, 80_000); p.IsDraft || e.balance(card) != before+80_000 {
		t.Fatalf("posted %+v", p)
	}

	// ручная операция: «Записать» допускает неполные строки
	m := must(e.txn.Create(e.ctx, &ledgerv1.CreateTransactionRequest{Op: &ledgerv1.OpBase{Date: testdb.NextMonth, SaveDraft: true},
		Postings: []*ledgerv1.PostingInput{{AccountId: card, Qty: 5}}})).Transaction
	if !m.IsDraft || m.OperationType != "manual" {
		t.Fatalf("manual draft %+v", m)
	}

	// период с черновиком не закрывается
	nov := must(e.per.Create(e.ctx, &ledgerv1.CreatePeriodRequest{DateFrom: testdb.NextMonth, DateTo: testdb.NextMonth + 29}))
	_, err = e.per.Close(e.ctx, &ledgerv1.ClosePeriodRequest{Id: nov.Id})
	wantErr(t, err, "CONFLICT")
}

func TestDraftUnpostRules(t *testing.T) {
	e := newDemoEnv(t)
	card, other := e.byCode("ASSET|MONEY|CARD").Id, e.byCode("INCOME|OTHER").Id
	cardBefore, otherBefore := e.balance(card), e.balance(other)

	// операция без сохранённых параметров отменяется как ручная (Transaction.Create по проводкам)
	tx := must(e.op.Income(e.ctx, &ledgerv1.IncomeRequest{Op: &ledgerv1.OpBase{Date: testdb.NextMonth + 1, Description: "bonus"},
		ToAccountId: card, IncomeAccountId: other, Amount: 30_000})).Transaction
	if _, err := e.db.ExecContext(e.ctx, "UPDATE transactions SET params = NULL WHERE id = ?", tx.Id); err != nil {
		t.Fatal(err)
	}
	d := must(e.txn.Unpost(e.ctx, &ledgerv1.IdRequest{Id: tx.Id}))
	method, raw := docParams(t, d)
	if method != "Transaction.Create" || e.balance(card) != cardBefore || e.balance(other) != otherBefore {
		t.Fatalf("manual params %s %s", method, raw)
	}
	var req ledgerv1.CreateTransactionRequest
	if err := protojson.Unmarshal(raw, &req); err != nil {
		t.Fatal(err)
	}
	req.Op.DraftId = tx.Id
	p := must(e.txn.Create(e.ctx, &req)).Transaction
	if p.Id != tx.Id || p.OperationType != "manual" || e.balance(card) != cardBefore+30_000 || e.balance(other) != otherBefore-30_000 {
		t.Fatalf("manual repost %+v", p)
	}

	// сторнированную нельзя (CONFLICT), сторно нельзя (IMMUTABLE)
	rev := must(e.txn.Reverse(e.ctx, &ledgerv1.ReverseTransactionRequest{Id: tx.Id, Date: testdb.NextMonth + 2})).Transaction
	_, err := e.txn.Unpost(e.ctx, &ledgerv1.IdRequest{Id: tx.Id})
	wantErr(t, err, "CONFLICT")
	_, err = e.txn.Unpost(e.ctx, &ledgerv1.IdRequest{Id: rev.Id})
	wantErr(t, err, "IMMUTABLE")

	// закрытый период
	old := must(e.txn.List(e.ctx, &ledgerv1.ListTransactionsRequest{DateFrom: testdb.DateFrom, DateTo: testdb.DateTo, OperationType: "salary",
		Page: &ledgerv1.PageRequest{Limit: 1}})).Items[0]
	_, err = e.txn.Unpost(e.ctx, &ledgerv1.IdRequest{Id: old.Id})
	wantErr(t, err, "PERIOD_CLOSED")
}
