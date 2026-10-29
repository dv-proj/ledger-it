package commands

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/datatext"
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/operations"
	"github.com/dv-proj/ledger-it/internal/domain/settings"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// OpBase — общие поля сценария, создающего операцию.
type OpBase struct {
	Header operations.Header
	DryRun bool
	Save   bool // записать черновик без проведения
}

// commit проводит черновик операции или, при b.Save, записывает его без проведения.
func (b OpBase) commit(ctx context.Context, svc *ledger.PostingService, r app.Repositories, d ledger.Draft) (ledger.Result, error) {
	if b.Save {
		return svc.SaveDraft(ctx, app.Ledger(r), d, b.DryRun)
	}
	return svc.Post(ctx, app.Ledger(r), d, b.DryRun)
}

// engine создаёт движок проведения по настройкам (базовая валюта) и текущему времени.
func engine(st *settings.Settings, now shared.DateTime) (*ledger.PostingService, shared.CommodityID) {
	base, _ := st.BaseCommodity()
	return ledger.NewPostingService(base, now), base
}

// replay возвращает ранее созданную операцию по ключу идемпотентности (ok = false — ключа нет).
func replay(ctx context.Context, r app.Repositories, key shared.IdempotencyKey) (ledger.Result, bool, error) {
	if key == "" {
		return ledger.Result{}, false, nil
	}
	t, err := r.Transactions().FindByIdempotencyKey(ctx, key)
	if shared.IsNotFound(err) {
		return ledger.Result{}, false, nil
	} else if err != nil {
		return ledger.Result{}, false, err
	}
	return ledger.Result{Transaction: t, Replayed: true}, true, nil
}

// Transactions — сценарии журнала: ручные операции, шапка, удаление, сторно.
type Transactions struct {
	uow   app.UnitOfWork
	clock shared.Clock
}

// NewTransactions создаёт сценарии журнала.
func NewTransactions(uow app.UnitOfWork, clock shared.Clock) *Transactions {
	return &Transactions{uow, clock}
}

// CreateTxnCmd — ручная операция.
type CreateTxnCmd struct {
	OpBase
	Kind  shared.TransactionKind // regular или adjustment ("" = regular)
	Lines []ledger.Line
}

// Create проводит ручную операцию (без автоматической балансировки).
func (s *Transactions) Create(ctx context.Context, c CreateTxnCmd) (ledger.Result, error) {
	switch c.Kind {
	case "":
		c.Kind = shared.KindRegular
	case shared.KindRegular, shared.KindAdjustment:
	default:
		return ledger.Result{}, shared.Validation("kind", "manual transactions are regular or adjustment").Reason("MANUAL_KIND_ONLY")
	}
	if len(c.Lines) < 2 && !c.Save {
		return ledger.Result{}, shared.Validation("postings", "a transaction needs at least two postings").Reason("TOO_FEW_POSTINGS")
	}
	var res ledger.Result
	err := s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := app.RequireInit(ctx, r)
		if err != nil {
			return err
		}
		d := c.Header.Draft(c.Kind, shared.OperationManual)
		d.Lines = c.Lines
		svc, _ := engine(st, s.clock.Now())
		res, err = c.commit(ctx, svc, r, d)
		return err
	})
	return res, err
}

// UpdateHeader меняет описание и/или контрагента (nil = не менять).
func (s *Transactions) UpdateHeader(ctx context.Context, id shared.TransactionID, desc *shared.Description,
	cp *shared.CounterpartyID) (*ledger.Transaction, error) {
	var res *ledger.Transaction
	err := s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		t, err := r.Transactions().Get(ctx, id)
		if err != nil {
			return err
		}
		t.SetHeader(desc, cp, s.clock.Now())
		if err = r.Transactions().SaveHeader(ctx, t); err != nil {
			return err
		}
		res = t
		return nil
	})
	return res, err
}

// Delete удаляет операцию; closing — только через Period.Reopen, сторнированную — после удаления сторно.
func (s *Transactions) Delete(ctx context.Context, id shared.TransactionID) error {
	return s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		t, err := r.Transactions().Get(ctx, id)
		if err != nil {
			return err
		}
		if err = t.CheckDeletable(); err != nil {
			return err
		}
		rev, err := r.Transactions().ReversedBy(ctx, id)
		if err != nil {
			return err
		}
		if rev != 0 {
			return shared.Conflict("transaction %d is reversed by %d: delete the reversal first", id, rev).Reason("REVERSED_DELETE_FIRST").With("reversal_id", int64(rev))
		}
		return r.Transactions().Delete(ctx, id)
	})
}

// Unpost отменяет проведение: проводки снимаются (остатки откатываются), операция остаётся черновиком с
// параметрами документа; manual строит параметры для операции, у которой они не сохранены. Сторнированную
// операцию отменить нельзя (CONFLICT), сначала удаляется сторно.
func (s *Transactions) Unpost(ctx context.Context, id shared.TransactionID, manual func(*ledger.Transaction) (shared.OperationParams,
	error)) (*ledger.Transaction, error) {
	var res *ledger.Transaction
	err := s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		t, err := r.Transactions().Get(ctx, id)
		if err != nil {
			return err
		}
		rev, err := r.Transactions().ReversedBy(ctx, id)
		if err != nil {
			return err
		}
		if rev != 0 {
			return shared.Conflict("transaction %d is reversed by %d: delete the reversal first", id, rev).Reason("REVERSED_DELETE_FIRST").With("reversal_id", int64(rev))
		}
		var fallback shared.OperationParams
		if t.Header().Params == "" && !t.IsDraft() {
			if fallback, err = manual(t); err != nil {
				return err
			}
		}
		if err = t.Unpost(fallback, s.clock.Now()); err != nil {
			return err
		}
		if err = r.Transactions().Update(ctx, t); err != nil {
			return err
		}
		res = t
		return nil
	})
	return res, err
}

// ReverseCmd — сторно операции.
type ReverseCmd struct {
	ID             shared.TransactionID
	Date           shared.Date // 0 = текущая дата
	Description    shared.Description
	IdempotencyKey shared.IdempotencyKey
	DryRun         bool
}

// Reverse создаёт сторно операции (один раз).
func (s *Transactions) Reverse(ctx context.Context, c ReverseCmd) (ledger.Result, error) {
	var res ledger.Result
	err := s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := app.RequireInit(ctx, r)
		if err != nil {
			return err
		}
		var ok bool
		if res, ok, err = replay(ctx, r, c.IdempotencyKey); ok || err != nil {
			return err
		}
		t, err := r.Transactions().Get(ctx, c.ID)
		if err != nil {
			return err
		}
		if err = ensureNotReversed(ctx, r, c.ID); err != nil {
			return err
		}
		now := s.clock.Now()
		if c.Date == 0 {
			c.Date = now.Date()
		}
		if c.Description == "" {
			c.Description = shared.Description(datatext.For(string(st.Language())).ReversalText(int64(c.ID)))
		}
		_, base := engine(st, now)
		rt, err := t.Reversal(ledger.ReversalParams{Date: c.Date, Description: c.Description, IdempotencyKey: c.IdempotencyKey, Now: now}, base)
		if err != nil {
			return err
		}
		if !c.DryRun {
			if err = r.Transactions().Insert(ctx, rt); err != nil {
				return err
			}
		}
		res = ledger.Result{Transaction: rt}
		return nil
	})
	return res, err
}

// ensureNotReversed: сторно операции создаётся один раз.
func ensureNotReversed(ctx context.Context, r app.Repositories, id shared.TransactionID) error {
	rev, err := r.Transactions().ReversedBy(ctx, id)
	if err != nil {
		return err
	}
	if rev != 0 {
		return shared.Conflict("transaction %d is already reversed by %d", id, rev).Reason("ALREADY_REVERSED").With("reversal_id", int64(rev))
	}
	return nil
}
