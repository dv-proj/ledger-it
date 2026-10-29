package commands

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/datatext"
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/operations"
	"github.com/dv-proj/ledger-it/internal/domain/period"
	"github.com/dv-proj/ledger-it/internal/domain/settings"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Periods — сценарии периодов учёта и закрытия.
type Periods struct {
	uow   app.UnitOfWork
	clock shared.Clock
	ops   *Operations
}

// NewPeriods создаёт сценарии периодов.
func NewPeriods(uow app.UnitOfWork, clock shared.Clock) *Periods {
	return &Periods{uow, clock, NewOperations(uow, clock)}
}

// last возвращает последний период (nil — периодов нет).
func last(ctx context.Context, r app.Repositories) (*period.Period, error) {
	all, err := r.Periods().List(ctx)
	if err != nil || len(all) == 0 {
		return nil, err
	}
	return all[len(all)-1], nil
}

// Create создаёт период; следующий период должен начинаться на следующий день после последнего.
func (s *Periods) Create(ctx context.Context, from, to shared.Date, note shared.Note) (*period.Period, error) {
	res, err := s.generate(ctx, [][2]shared.Date{{from, to}}, note)
	if err != nil {
		return nil, err
	}
	return res[0], nil
}

// Generate создаёт серию подряд идущих периодов одной транзакцией.
func (s *Periods) Generate(ctx context.Context, start shared.Date, unit period.Unit, step, count int32) ([]*period.Period, error) {
	ranges, err := period.Series(start, unit, step, count)
	if err != nil {
		return nil, err
	}
	return s.generate(ctx, ranges, "")
}

func (s *Periods) generate(ctx context.Context, ranges [][2]shared.Date, note shared.Note) ([]*period.Period, error) {
	var res []*period.Period
	err := s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		prev, err := last(ctx, r)
		if err != nil {
			return err
		}
		res = res[:0]
		for _, rg := range ranges {
			var p *period.Period
			if p, err = period.New(rg[0], rg[1], note); err != nil {
				return err
			}
			if err = p.CheckFollows(prev); err != nil {
				return err
			}
			if err = r.Periods().Insert(ctx, p); err != nil {
				return err
			}
			res, prev = append(res, p), p
		}
		return nil
	})
	return res, err
}

// CloseResult — итог закрытия периода.
type CloseResult struct {
	Period      *period.Period
	Closing     *ledger.Transaction // nil — все остатки доходов и расходов были нулевыми
	Revaluation *ledger.Transaction // nil — переоценка не выполнялась или не потребовалась
	Warnings    []shared.Warning
}

// Close закрывает период (domain/period/README.md): closing → [RevalueAll] → операция closing → снимки → closed;
// одна транзакция БД.
func (s *Periods) Close(ctx context.Context, id shared.PeriodID, revalue bool) (CloseResult, error) {
	var res CloseResult
	err := s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := app.RequireInit(ctx, r)
		if err != nil {
			return err
		}
		p, err := r.Periods().Get(ctx, id)
		if err != nil {
			return err
		}
		if err = checkCanClose(ctx, r, p); err != nil {
			return err
		}
		if err = p.BeginClosing(); err != nil { // 2.
			return err
		}
		if err = r.Periods().Save(ctx, p); err != nil {
			return err
		}
		to := p.Snapshot().DateTo
		txt := datatext.For(string(st.Language()))
		if revalue { // 3.
			var rr ledger.Result
			if rr, err = s.revalueAtClose(ctx, r, txt, to); err != nil {
				return err
			}
			res.Revaluation, res.Warnings = rr.Transaction, rr.Warnings
		}
		if res.Closing, err = s.postClosing(ctx, r, st, p, txt); err != nil { // 4.
			return err
		}
		if err = r.Periods().WriteSnapshots(ctx, id, to); err != nil { // 5.
			return err
		}
		p.MarkClosed(s.clock.Now()) // 6.
		res.Period = p
		return r.Periods().Save(ctx, p)
	})
	return res, err
}

// checkCanClose: все предыдущие периоды закрыты и в периоде нет черновиков.
func checkCanClose(ctx context.Context, r app.Repositories, p *period.Period) error {
	all, err := r.Periods().List(ctx)
	if err != nil {
		return err
	}
	for _, o := range all { // 1. все предыдущие периоды закрыты
		if o.Snapshot().DateTo < p.Snapshot().DateFrom && o.Snapshot().Status != shared.PeriodClosed {
			return shared.Conflict("period %d must be closed first", o.ID()).Reason("PERIOD_CLOSE_FIRST").With("period_id", int64(o.ID()))
		}
	}
	d, err := r.Transactions().DraftUpTo(ctx, p.Snapshot().DateTo)
	if err != nil {
		return err
	}
	if d != 0 { // черновик в закрытом периоде нельзя было бы ни провести, ни удалить
		return shared.Conflict("draft transaction %d must be posted or deleted first", d).Reason("PERIOD_HAS_DRAFTS").
			With("transaction_id", int64(d))
	}
	return nil
}

// revalueAtClose переоценивает все счета на конец периода.
func (s *Periods) revalueAtClose(ctx context.Context, r app.Repositories, txt datatext.Set, to shared.Date) (ledger.Result, error) {
	b := OpBase{Header: operations.Header{Date: to, Description: shared.Description(txt.RevalueText(int32(to))),
		LineMemos: []shared.Memo{shared.Memo(txt.RevalueMemo)}}}
	return s.ops.postTx(ctx, r, b, revalueAllBuilder(b, nil, nil))
}

// postClosing вставляет операцию closing (обнуление доходов и расходов на нераспределённый результат); nil — нечего закрывать.
func (s *Periods) postClosing(ctx context.Context, r app.Repositories, st *settings.Settings, p *period.Period,
	txt datatext.Set) (*ledger.Transaction, error) {
	_, base := engine(st, s.clock.Now())
	ret, err := ledger.ResolveSystem(ctx, r.SystemAccounts(), shared.SysRetainedEarnings)
	if err != nil {
		return nil, err
	}
	bals, err := r.Periods().ResultBalances(ctx, p.Snapshot().DateTo)
	if err != nil {
		return nil, err
	}
	if len(bals) > 0 {
		if err = retainedInBase(ctx, r, ret, base); err != nil {
			return nil, err
		}
	}
	ct, err := period.ClosingTransaction(p, base, ret, bals, s.clock.Now(), period.ClosingTexts{
		Description: shared.Description(txt.Closing), ZeroMemo: shared.Memo(txt.ClosingZero), ResultMemo: shared.Memo(txt.ClosingResult)})
	if err != nil || ct == nil {
		return nil, err
	}
	if err = r.Transactions().Insert(ctx, ct); err != nil {
		return nil, err
	}
	return ct, nil
}

// retainedInBase: итог периода — в базовой валюте, qty для счёта нераспределённого результата в другой commodity неизвестно.
func retainedInBase(ctx context.Context, r app.Repositories, ret shared.AccountID, base shared.CommodityID) error {
	a, err := r.Accounts().Get(ctx, ret)
	if err != nil {
		return err
	}
	if a.CommodityID() != base {
		return shared.NewError(shared.NameCommodityMismatch, "the retained earnings account must be in the base currency").
			Reason("RETAINED_EARNINGS_NOT_BASE").With("account_id", int64(ret))
	}
	return nil
}

// Reopen переоткрывает последний закрытый период: status = open, затем удаляются операция closing и снимки.
func (s *Periods) Reopen(ctx context.Context, id shared.PeriodID) (*period.Period, error) {
	var res *period.Period
	err := s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		p, err := r.Periods().Get(ctx, id)
		if err != nil {
			return err
		}
		if err = checkLastClosed(ctx, r, p); err != nil {
			return err
		}
		if err = p.Reopen(); err != nil {
			return err
		}
		if err = r.Periods().Save(ctx, p); err != nil {
			return err
		}
		tid, err := r.Periods().ClosingTxn(ctx, id)
		if err != nil {
			return err
		}
		if tid != 0 {
			if err = r.Transactions().Delete(ctx, tid); err != nil {
				return err
			}
		}
		res = p
		return r.Periods().DeleteSnapshots(ctx, id)
	})
	return res, err
}

// checkLastClosed: переоткрыть можно только последний закрытый период.
func checkLastClosed(ctx context.Context, r app.Repositories, p *period.Period) error {
	all, err := r.Periods().List(ctx)
	if err != nil {
		return err
	}
	for _, o := range all {
		if o.Snapshot().Status == shared.PeriodClosed && o.Snapshot().DateTo > p.Snapshot().DateTo {
			return shared.Conflict("only the last closed period can be reopened: period %d is closed later", o.ID()).Reason("PERIOD_REOPEN_ORDER").
				With("period_id", int64(o.ID()))
		}
	}
	return nil
}

// Delete удаляет последний период, если он открыт и без операции closing.
func (s *Periods) Delete(ctx context.Context, id shared.PeriodID) error {
	return s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		p, err := r.Periods().Get(ctx, id)
		if err != nil {
			return err
		}
		l, err := last(ctx, r)
		if err != nil {
			return err
		}
		if l.ID() != id {
			return shared.Conflict("only the last period can be deleted").Reason("PERIOD_DELETE_ORDER").With("last_period_id", int64(l.ID()))
		}
		if p.Snapshot().Status != shared.PeriodOpen {
			return shared.Conflict("period %d is %s, not open", id, p.Snapshot().Status).Reason("PERIOD_NOT_OPEN").With("status", string(p.Snapshot().Status))
		}
		tid, err := r.Periods().ClosingTxn(ctx, id)
		if err != nil {
			return err
		}
		if tid != 0 {
			return shared.Conflict("period %d has closing transaction %d", id, tid).Reason("PERIOD_HAS_CLOSING_TXN")
		}
		return r.Periods().Delete(ctx, id)
	})
}
