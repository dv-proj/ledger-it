package queries

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/app"
)

// Stock — остатки запасов по складам и товарам.
func (q *Reports) Stock(ctx context.Context, f app.StockFilter) ([]app.StockRow, error) {
	return view(ctx, q.uow, func(ctx context.Context, r app.Repositories) ([]app.StockRow, error) {
		return r.Reports().Stock(ctx, f)
	})
}

// Consumption — потребление за период.
func (q *Reports) Consumption(ctx context.Context, f app.ConsumptionFilter) ([]app.ConsumptionRow, error) {
	return view(ctx, q.uow, func(ctx context.Context, r app.Repositories) ([]app.ConsumptionRow, error) {
		return r.Reports().Consumption(ctx, f)
	})
}
