package commands

import (
	"context"
	"errors"
	"slices"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/operations"
	"github.com/dv-proj/ledger-it/internal/domain/pricing"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Operations — сценарии бизнес-операций: загрузка данных → построитель operations.* → PostingService.
type Operations struct {
	uow   app.UnitOfWork
	clock shared.Clock
}

// NewOperations создаёт сценарии бизнес-операций.
func NewOperations(uow app.UnitOfWork, clock shared.Clock) *Operations {
	return &Operations{uow, clock}
}

// builder строит черновик операции и дополнительные предупреждения по данным транзакции БД.
type builder func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error)

// post — общий сценарий в собственной транзакции: см. postTx.
func (o *Operations) post(ctx context.Context, b OpBase, build builder) (ledger.Result, error) {
	var res ledger.Result
	err := o.uow.Do(ctx, func(ctx context.Context, r app.Repositories) (err error) {
		res, err = o.postTx(ctx, r, b, build)
		return err
	})
	return res, err
}

// postTx — сценарий внутри уже открытой транзакции: RequireInit → повтор по ключу → построитель → Post.
// Пустой черновик → ответ без операции.
func (o *Operations) postTx(ctx context.Context, r app.Repositories, b OpBase, build builder) (res ledger.Result, err error) {
	if _, err = shared.ParseDate(int32(b.Header.Date)); err != nil {
		return res, err
	}
	st, err := app.RequireInit(ctx, r)
	if err != nil {
		return res, err
	}
	var ok bool
	if res, ok, err = replay(ctx, r, b.Header.IdempotencyKey); ok || err != nil {
		return res, err
	}
	svc, base := engine(st, o.clock.Now())
	env := operations.Env{Base: base, System: func(c shared.SystemAccountCode) (shared.AccountID, error) {
		return ledger.ResolveSystem(ctx, r.SystemAccounts(), c)
	}}
	d, warns, err := build(ctx, r, env)
	if err != nil {
		return res, err
	}
	if len(d.Lines) == 0 && !b.Save {
		return ledger.Result{Warnings: warns}, nil
	}
	if res, err = b.commit(ctx, svc, r, d); err != nil {
		return ledger.Result{}, err
	}
	res.Warnings = append(warns, res.Warnings...)
	return res, nil
}

// account загружает счёт операции; нет счёта → VALIDATION по полю.
func account(ctx context.Context, r app.Repositories, field string, id shared.AccountID) (*chart.Account, error) {
	if id == 0 {
		return nil, shared.Validation(field, field+" is required").Reason("REQUIRED")
	}
	a, err := r.Accounts().Get(ctx, id)
	if shared.IsNotFound(err) {
		return nil, shared.Validation(field, "account not found").Reason("ACCOUNT_NOT_FOUND").With("account_id", int64(id))
	}
	return a, err
}

// OpeningBalance вводит начальный остаток счёта (корреспонденция — opening_equity).
func (o *Operations) OpeningBalance(ctx context.Context, b OpBase, id shared.AccountID, qty shared.Quantity,
	value *shared.Amount) (ledger.Result, error) {
	return o.post(ctx, b, func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		a, err := account(ctx, r, "account_id", id)
		if err != nil {
			return ledger.Draft{}, nil, err
		}
		d, err := operations.OpeningBalance(env, operations.OpeningBalanceInput{Header: b.Header, Account: operations.AccountOf(a), Qty: qty,
			Value: value})
		return d, nil, err
	})
}

// revalueItem собирает данные переоценки счёта: вид commodity, остаток на дату, последняя цена (nil — нет цены).
func revalueItem(ctx context.Context, r app.Repositories, a *chart.Account, d shared.Date,
	kinds map[shared.CommodityID]shared.CommodityKind) (operations.RevalueItem, error) {
	it := operations.RevalueItem{Account: operations.AccountOf(a)}
	kind, ok := kinds[a.CommodityID()]
	if !ok {
		c, err := r.Commodities().Get(ctx, a.CommodityID())
		if err != nil {
			return it, err
		}
		kind = c.Snapshot().Kind
		kinds[a.CommodityID()] = kind
	}
	it.CommodityKind = kind
	var err error
	if it.Balance, err = r.Balances().BalanceAt(ctx, a.ID(), d); err != nil {
		return it, err
	}
	p, err := r.Prices().Latest(ctx, a.CommodityID(), d)
	switch {
	case err == nil:
		it.Price = &p
	case !errors.Is(err, shared.ErrNoPrice):
		return it, err
	}
	return it, nil
}

// Revalue переоценивает счёт: по new_value или по последней цене на дату.
func (o *Operations) Revalue(ctx context.Context, b OpBase, id shared.AccountID, newValue *shared.Amount) (ledger.Result, error) {
	return o.post(ctx, b, func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		a, err := account(ctx, r, "account_id", id)
		if err != nil {
			return ledger.Draft{}, nil, err
		}
		if a.IsGroup() {
			return ledger.Draft{}, nil, shared.Validation("account_id", "a group cannot be revalued").Reason("GROUP_NOT_REVALUED")
		}
		it, err := revalueItem(ctx, r, a, b.Header.Date, map[shared.CommodityID]shared.CommodityKind{})
		if err != nil {
			return ledger.Draft{}, nil, err
		}
		it.NewValue = newValue
		d, err := operations.Revalue(env, b.Header, it)
		if err == nil && len(d.Lines) == 0 {
			return d, []shared.Warning{operations.WarnNothingToRevalue}, nil
		}
		return d, nil, err
	})
}

// RevalueAll переоценивает все открытые счета активов и обязательств с ролями roles (пусто = все)
// и commodity видов kinds (пусто = currency) одной операцией.
func (o *Operations) RevalueAll(ctx context.Context, b OpBase, roles []shared.AccountRole, kinds []shared.CommodityKind) (ledger.Result,
	error) {
	return o.post(ctx, b, revalueAllBuilder(b, roles, kinds))
}

// revalueAllBuilder — построитель RevalueAll (общий для Operations.RevalueAll и закрытия периода).
func revalueAllBuilder(b OpBase, roles []shared.AccountRole, kinds []shared.CommodityKind) builder {
	if len(kinds) == 0 {
		kinds = []shared.CommodityKind{shared.CommodityCurrency}
	}
	return func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		var items []operations.RevalueItem
		cache := map[shared.CommodityID]shared.CommodityKind{}
		for _, t := range []shared.AccountType{shared.TypeAsset, shared.TypeLiability} {
			accs, err := r.Accounts().List(ctx, chart.Filter{Type: t})
			if err != nil {
				return ledger.Draft{}, nil, err
			}
			for _, a := range accs {
				if a.CommodityID() == env.Base || (len(roles) > 0 && !slices.Contains(roles, a.Role())) {
					continue
				}
				if items, err = appendRevalueItem(ctx, r, items, a, b.Header.Date, cache, kinds); err != nil {
					return ledger.Draft{}, nil, err
				}
			}
		}
		return operations.RevalueAll(env, b.Header, items)
	}
}

// appendRevalueItem добавляет позицию переоценки счёта, если вид его commodity входит в kinds.
func appendRevalueItem(ctx context.Context, r app.Repositories, items []operations.RevalueItem, a *chart.Account, d shared.Date,
	cache map[shared.CommodityID]shared.CommodityKind, kinds []shared.CommodityKind) ([]operations.RevalueItem, error) {
	it, err := revalueItem(ctx, r, a, d, cache)
	if err != nil {
		return items, err
	}
	if slices.Contains(kinds, it.CommodityKind) {
		items = append(items, it)
	}
	return items, nil
}

// Prices — сценарии изменения цен.
type Prices struct {
	uow   app.UnitOfWork
	clock shared.Clock
}

// NewPrices создаёт сценарии цен.
func NewPrices(uow app.UnitOfWork, clock shared.Clock) *Prices { return &Prices{uow, clock} }

// SetPriceCmd — цена на дату.
type SetPriceCmd struct {
	CommodityID shared.CommodityID
	Date        shared.Date
	Qty         shared.Quantity
	Value       shared.Amount
	Source      pricing.Source
}

// Set записывает цену (upsert по commodity и дате); для базовой валюты цена не задаётся.
func (s *Prices) Set(ctx context.Context, c SetPriceCmd) (pricing.Price, error) {
	var res pricing.Price
	err := s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := app.RequireInit(ctx, r)
		if err != nil {
			return err
		}
		if _, err = r.Commodities().Get(ctx, c.CommodityID); err != nil {
			return err
		}
		if base, _ := st.BaseCommodity(); base == c.CommodityID {
			return shared.Validation("commodity_id", "the base currency has no price").Reason("BASE_CURRENCY_NO_PRICE")
		}
		p, err := pricing.NewPrice(c.CommodityID, c.Date, c.Qty, c.Value, c.Source, s.clock.Now())
		if err != nil {
			return err
		}
		res, err = r.Prices().Upsert(ctx, p)
		return err
	})
	return res, err
}

// Delete удаляет цену на дату.
func (s *Prices) Delete(ctx context.Context, c shared.CommodityID, d shared.Date) error {
	return s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		return r.Prices().Delete(ctx, c, d)
	})
}
