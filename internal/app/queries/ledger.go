package queries

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Transactions — запросы журнала.
type Transactions struct{ uow app.UnitOfWork }

// NewTransactions создаёт запросы журнала.
func NewTransactions(uow app.UnitOfWork) *Transactions { return &Transactions{uow} }

// Get возвращает операцию с проводками.
func (q *Transactions) Get(ctx context.Context, id shared.TransactionID) (*ledger.Transaction, error) {
	return view(ctx, q.uow, func(ctx context.Context, r app.Repositories) (*ledger.Transaction, error) {
		return r.Transactions().Get(ctx, id)
	})
}

// List возвращает страницу журнала и общее число операций.
func (q *Transactions) List(ctx context.Context, f app.TxnFilter) ([]*ledger.Transaction, int64, error) {
	var total int64
	res, err := view(ctx, q.uow, func(ctx context.Context, r app.Repositories) (res []*ledger.Transaction, err error) {
		res, total, err = r.Journal().List(ctx, f)
		return res, err
	})
	return res, total, err
}

// Reports — запросы отчётов.
type Reports struct{ uow app.UnitOfWork }

// NewReports создаёт запросы отчётов.
func NewReports(uow app.UnitOfWork) *Reports { return &Reports{uow} }

// Balances — текущие остатки листьев.
func (q *Reports) Balances(ctx context.Context, f app.BalanceFilter) ([]app.BalanceRow, error) {
	var res []app.BalanceRow
	err := q.uow.View(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := app.RequireInit(ctx, r)
		if err != nil {
			return err
		}
		res, err = r.Reports().Balances(ctx, f, st.Separator())
		return err
	})
	return res, err
}

// AccountLedger — карточка счёта.
func (q *Reports) AccountLedger(ctx context.Context, f app.LedgerFilter) (app.AccountLedger, error) {
	return view(ctx, q.uow, func(ctx context.Context, r app.Repositories) (app.AccountLedger, error) {
		return r.Reports().AccountLedger(ctx, f)
	})
}
