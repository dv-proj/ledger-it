package commands

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/operations"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Operations — сценарии бизнес-операций: загрузка данных → построитель operations.* → PostingService.
type Operations struct {
	uow   app.UnitOfWork
	clock shared.Clock
}

// NewOperations создаёт сценарии бизнес-операций.
func NewOperations(uow app.UnitOfWork, clock shared.Clock) *Operations { return &Operations{uow, clock} }

// builder строит черновик операции и дополнительные предупреждения по данным транзакции БД.
type builder func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error)

// post — общий сценарий: RequireInit → повтор по ключу → построитель → Post. Пустой черновик → ответ без операции.
func (o *Operations) post(ctx context.Context, b OpBase, build builder) (ledger.Result, error) {
	if _, err := shared.ParseDate(int32(b.Header.Date)); err != nil {
		return ledger.Result{}, err
	}
	var res ledger.Result
	err := o.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := app.RequireInit(ctx, r)
		if err != nil {
			return err
		}
		var ok bool
		if res, ok, err = replay(ctx, r, b.Header.IdempotencyKey); ok || err != nil {
			return err
		}
		svc, base := engine(st, o.clock.Now())
		env := operations.Env{Base: base, System: func(c shared.SystemAccountCode) (shared.AccountID, error) {
			return ledger.ResolveSystem(ctx, r.SystemAccounts(), c)
		}}
		d, warns, err := build(ctx, r, env)
		if err != nil {
			return err
		}
		if len(d.Lines) == 0 {
			res = ledger.Result{Warnings: warns}
			return nil
		}
		if res, err = svc.Post(ctx, app.Ledger(r), d, b.DryRun); err != nil {
			return err
		}
		res.Warnings = append(warns, res.Warnings...)
		return nil
	})
	return res, err
}

// account загружает счёт операции; нет счёта → VALIDATION по полю.
func account(ctx context.Context, r app.Repositories, field string, id shared.AccountID) (*chart.Account, error) {
	if id == 0 {
		return nil, shared.Validation(field, field+" is required")
	}
	a, err := r.Accounts().Get(ctx, id)
	if shared.IsNotFound(err) {
		return nil, shared.Validation(field, "account not found").With("account_id", int64(id))
	}
	return a, err
}

// OpeningBalance вводит начальный остаток счёта (корреспонденция — opening_equity).
func (o *Operations) OpeningBalance(ctx context.Context, b OpBase, id shared.AccountID, qty shared.Quantity, value *shared.Amount) (ledger.Result, error) {
	return o.post(ctx, b, func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		a, err := account(ctx, r, "account_id", id)
		if err != nil {
			return ledger.Draft{}, nil, err
		}
		d, err := operations.OpeningBalance(env, operations.OpeningBalanceInput{Header: b.Header, Account: operations.AccountOf(a), Qty: qty, Value: value})
		return d, nil, err
	})
}
