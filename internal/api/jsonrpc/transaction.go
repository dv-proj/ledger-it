package jsonrpc

import (
	"context"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/app/commands"
	"github.com/dv-proj/ledger-it/internal/app/queries"
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/operations"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
	"github.com/dv-proj/ledger-it/internal/platform/jsonrpc"
)

// notImplemented — метод объявлен в контракте, но реализуется на следующих этапах: -32603, data.name = NOT_IMPLEMENTED.
func notImplemented(method string) error {
	return &jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: "not implemented yet: " + method,
		Data: &jsonrpc.ErrorData{Name: "NOT_IMPLEMENTED", Details: map[string]any{"method": method}}}
}

// opBase проверяет общие поля операции; дата обязательна.
func opBase(op *ledgerv1.OpBase) (commands.OpBase, error) {
	d, err := dateOf("op.date", op.GetDate())
	if err != nil {
		return commands.OpBase{}, err
	}
	if d == 0 {
		return commands.OpBase{}, shared.Validation("op.date", "date is required")
	}
	cp, err := id[shared.CounterpartyID]("op.counterparty_id", op.GetCounterpartyId())
	if err != nil {
		return commands.OpBase{}, err
	}
	memos := make([]shared.Memo, 0, len(op.GetLineMemos()))
	for _, m := range op.GetLineMemos() {
		memos = append(memos, shared.Memo(m))
	}
	return commands.OpBase{Header: operations.Header{Date: d, CounterpartyID: cp, Description: shared.Description(op.GetDescription()),
		IdempotencyKey: shared.IdempotencyKey(op.GetIdempotencyKey()), LineMemos: memos}, DryRun: op.GetDryRun()}, nil
}

func amountPtr(p *int64) *shared.Amount {
	if p == nil {
		return nil
	}
	v := shared.Amount(*p)
	return &v
}

func postingMsg(d shared.Date) func(ledger.Posting) *ledgerv1.Posting {
	return func(p ledger.Posting) *ledgerv1.Posting {
		return &ledgerv1.Posting{Id: int64(p.ID), LineNo: int32(p.LineNo), Date: int32(d), AccountId: int64(p.AccountID),
			CommodityId: int64(p.CommodityID), Qty: int64(p.Qty), Value: int64(p.Value), CounterpartyId: int64(p.CounterpartyID), Memo: string(p.Memo)}
	}
}

func txnMsg(t *ledger.Transaction) *ledgerv1.Transaction {
	if t == nil {
		return nil
	}
	h := t.Header()
	return &ledgerv1.Transaction{Id: int64(t.ID()), Date: int32(h.Date), Kind: string(h.Kind), OperationType: string(h.OperationType),
		CounterpartyId: int64(h.CounterpartyID), Description: string(h.Description), ReversesTxnId: int64(h.ReversesID),
		PeriodId: int64(h.PeriodID), IdempotencyKey: string(h.IdempotencyKey), CreatedAt: int64(h.CreatedAt), UpdatedAt: int64(h.UpdatedAt),
		Postings: mapSlice(t.Postings(), postingMsg(h.Date))}
}

func txnResponse(r ledger.Result) *ledgerv1.TransactionResponse {
	return &ledgerv1.TransactionResponse{Transaction: txnMsg(r.Transaction), Replayed: r.Replayed,
		Warnings: mapSlice(r.Warnings, func(w shared.Warning) string { return string(w) })}
}

// Transaction реализует ledgerv1.TransactionServiceServer.
type Transaction struct {
	cmd *commands.Transactions
	qry *queries.Transactions
}

var _ ledgerv1.TransactionServiceServer = (*Transaction)(nil)

// NewTransaction создаёт адаптер TransactionService.
func NewTransaction(cmd *commands.Transactions, qry *queries.Transactions) *Transaction {
	return &Transaction{cmd, qry}
}

// Create проводит ручную операцию.
func (s *Transaction) Create(ctx context.Context, req *ledgerv1.CreateTransactionRequest) (*ledgerv1.TransactionResponse, error) {
	b, err := opBase(req.GetOp())
	if err != nil {
		return nil, mapErr(err)
	}
	c := commands.CreateTxnCmd{OpBase: b, Kind: shared.TransactionKind(req.GetKind())}
	for _, p := range req.GetPostings() {
		acc, err := id[shared.AccountID]("postings.account_id", p.GetAccountId())
		if err != nil {
			return nil, mapErr(err)
		}
		cp, err := id[shared.CounterpartyID]("postings.counterparty_id", p.GetCounterpartyId())
		if err != nil {
			return nil, mapErr(err)
		}
		c.Lines = append(c.Lines, ledger.Line{AccountID: acc, Qty: shared.Quantity(p.GetQty()), Value: amountPtr(p.Value),
			CounterpartyID: cp, Memo: shared.Memo(p.GetMemo())})
	}
	res, err := s.cmd.Create(ctx, c)
	return call(res, err, txnResponse)
}

// Get возвращает операцию с проводками.
func (s *Transaction) Get(ctx context.Context, req *ledgerv1.IdRequest) (*ledgerv1.Transaction, error) {
	tid, err := id[shared.TransactionID]("id", req.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	t, err := s.qry.Get(ctx, tid)
	return call(t, err, txnMsg)
}

// List возвращает страницу журнала.
func (s *Transaction) List(ctx context.Context, req *ledgerv1.ListTransactionsRequest) (*ledgerv1.ListTransactionsResponse, error) {
	f := app.TxnFilter{OperationType: shared.OperationType(req.GetOperationType()), Kind: shared.TransactionKind(req.GetKind()),
		IncludePostings: req.GetIncludePostings(), Page: app.Page{Limit: req.GetPage().GetLimit(), Offset: req.GetPage().GetOffset()}}
	var err error
	if f.From, err = dateOf("date_from", req.GetDateFrom()); err != nil {
		return nil, mapErr(err)
	}
	if f.To, err = dateOf("date_to", req.GetDateTo()); err != nil {
		return nil, mapErr(err)
	}
	if f.AccountID, err = id[shared.AccountID]("account_id", req.GetAccountId()); err != nil {
		return nil, mapErr(err)
	}
	if f.CounterpartyID, err = id[shared.CounterpartyID]("counterparty_id", req.GetCounterpartyId()); err != nil {
		return nil, mapErr(err)
	}
	ts, total, err := s.qry.List(ctx, f)
	if err != nil {
		return nil, mapErr(err)
	}
	return &ledgerv1.ListTransactionsResponse{Items: mapSlice(ts, txnMsg), Total: total}, nil
}

// UpdateHeader меняет шапку операции.
func (s *Transaction) UpdateHeader(ctx context.Context, req *ledgerv1.UpdateTransactionHeaderRequest) (*ledgerv1.Transaction, error) {
	tid, err := id[shared.TransactionID]("id", req.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	cp, err := opt(req.CounterpartyId, func(v int64) (shared.CounterpartyID, error) { return id[shared.CounterpartyID]("counterparty_id", v) })
	if err != nil {
		return nil, mapErr(err)
	}
	t, err := s.cmd.UpdateHeader(ctx, tid, cast[shared.Description](req.Description), cp)
	return call(t, err, txnMsg)
}

// Delete удаляет операцию.
func (s *Transaction) Delete(ctx context.Context, req *ledgerv1.IdRequest) (*ledgerv1.Empty, error) {
	tid, err := id[shared.TransactionID]("id", req.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	return call(struct{}{}, s.cmd.Delete(ctx, tid), func(struct{}) *ledgerv1.Empty { return &ledgerv1.Empty{} })
}

// Reverse создаёт сторно операции.
func (s *Transaction) Reverse(ctx context.Context, req *ledgerv1.ReverseTransactionRequest) (*ledgerv1.TransactionResponse, error) {
	tid, err := id[shared.TransactionID]("id", req.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	d, err := dateOf("date", req.GetDate())
	if err != nil {
		return nil, mapErr(err)
	}
	res, err := s.cmd.Reverse(ctx, commands.ReverseCmd{ID: tid, Date: d, Description: shared.Description(req.GetDescription()),
		IdempotencyKey: shared.IdempotencyKey(req.GetIdempotencyKey()), DryRun: req.GetDryRun()})
	return call(res, err, txnResponse)
}
