package queries

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/period"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Periods — запросы периодов.
type Periods struct{ uow app.UnitOfWork }

// NewPeriods создаёт запросы периодов.
func NewPeriods(uow app.UnitOfWork) *Periods { return &Periods{uow} }

// PeriodItem — период с операцией closing (0 = нет).
type PeriodItem struct {
	Period     *period.Period
	ClosingTxn shared.TransactionID
}

// List возвращает все периоды по возрастанию даты.
func (q *Periods) List(ctx context.Context) ([]PeriodItem, error) {
	var res []PeriodItem
	err := q.uow.View(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		all, err := r.Periods().List(ctx)
		for _, p := range all {
			tid, e := r.Periods().ClosingTxn(ctx, p.ID())
			if e != nil {
				return e
			}
			res = append(res, PeriodItem{p, tid})
		}
		return err
	})
	return res, err
}

// ClosingTxn возвращает операцию closing периода (0 = нет).
func (q *Periods) ClosingTxn(ctx context.Context, id shared.PeriodID) (shared.TransactionID, error) {
	var t shared.TransactionID
	err := q.uow.View(ctx, func(ctx context.Context, r app.Repositories) (err error) {
		t, err = r.Periods().ClosingTxn(ctx, id)
		return err
	})
	return t, err
}
