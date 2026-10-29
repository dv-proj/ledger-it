package queries

import (
	"context"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// TrialBalance — ОСВ за период.
func (q *Reports) TrialBalance(ctx context.Context, f app.TrialBalanceFilter) (app.TrialBalance, error) {
	if err := checkRange(f.From, f.To); err != nil {
		return app.TrialBalance{}, err
	}
	return withSep(ctx, q.uow, func(r app.Repositories, sep shared.Separator) (app.TrialBalance, error) {
		return r.Reports().TrialBalance(ctx, f, sep)
	})
}

// IncomeExpense — обороты доходов и расходов без closing.
func (q *Reports) IncomeExpense(ctx context.Context, f app.IncomeExpenseFilter) (app.IncomeExpense, error) {
	if err := checkRange(f.From, f.To); err != nil {
		return app.IncomeExpense{}, err
	}
	return withSep(ctx, q.uow, func(r app.Repositories, sep shared.Separator) (app.IncomeExpense, error) {
		return r.Reports().IncomeExpense(ctx, f, sep)
	})
}

// ByCounterparty — обороты по контрагентам.
func (q *Reports) ByCounterparty(ctx context.Context, f app.CounterpartyFilter) ([]app.CounterpartyRow, error) {
	if err := checkRange(f.From, f.To); err != nil {
		return nil, err
	}
	return view(ctx, q.uow, func(ctx context.Context, r app.Repositories) ([]app.CounterpartyRow, error) {
		return r.Reports().ByCounterparty(ctx, f)
	})
}

// NetWorth — чистая стоимость: по балансовой оценке или по последним ценам на дату
// (нет цены → предупреждение и балансовая стоимость).
func (q *Reports) NetWorth(ctx context.Context, asOf shared.Date, atMarket bool) (app.NetWorth, error) {
	var res app.NetWorth
	err := q.uow.View(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := app.RequireInit(ctx, r)
		if err != nil {
			return err
		}
		base, _ := st.BaseCommodity()
		leaves, err := r.Reports().NetWorthLeaves(ctx, asOf)
		if err != nil {
			return err
		}
		priceDate := asOf
		if priceDate == 0 {
			priceDate = maxDate
		}
		warned := map[shared.CommodityID]bool{}
		for _, l := range leaves {
			v := l.Value
			if atMarket && l.CommodityID != base && l.Qty != 0 {
				if v, err = marketLeafValue(ctx, r, l, priceDate, warned, &res); err != nil {
					return err
				}
			}
			if l.Type == shared.TypeAsset {
				res.Assets += v
			} else {
				res.Liabilities += v
			}
		}
		res.Net = res.Assets + res.Liabilities
		return nil
	})
	return res, err
}

// marketLeafValue оценивает остаток листа по последней цене; нет цены → балансовая стоимость и одно предупреждение
// на commodity (warned) в res.Warnings.
func marketLeafValue(ctx context.Context, r app.Repositories, l app.NetWorthLeaf, priceDate shared.Date,
	warned map[shared.CommodityID]bool, res *app.NetWorth) (shared.Amount, error) {
	p, err := r.Prices().Latest(ctx, l.CommodityID, priceDate)
	switch {
	case err == nil:
		return p.ValueOf(l.Qty)
	case errors.Is(err, shared.ErrNoPrice):
		if !warned[l.CommodityID] {
			warned[l.CommodityID] = true
			res.Warnings = append(res.Warnings, fmt.Sprintf("NO_PRICE: commodity %d valued at book cost", l.CommodityID))
		}
		return l.Value, nil
	default:
		return 0, err
	}
}

const maxDate shared.Date = 99991231

func checkRange(from, to shared.Date) error {
	if to != 0 && from > to {
		return shared.Validation("date_to", "date_to must not be before date_from").Reason("DATE_RANGE_INVERTED")
	}
	return nil
}

func withSep[T any](ctx context.Context, uow app.UnitOfWork, f func(r app.Repositories, sep shared.Separator) (T, error)) (T, error) {
	return view(ctx, uow, func(ctx context.Context, r app.Repositories) (T, error) {
		st, err := r.Settings().Load(ctx)
		if err != nil {
			var zero T
			return zero, err
		}
		return f(r, st.Separator())
	})
}
