package jsonrpc

import (
	"context"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/app/commands"
	"github.com/dv-proj/ledger-it/internal/app/queries"
	"github.com/dv-proj/ledger-it/internal/domain/period"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Period реализует ledgerv1.PeriodServiceServer.
type Period struct {
	cmd *commands.Periods
	qry *queries.Periods
}

var _ ledgerv1.PeriodServiceServer = (*Period)(nil)

// NewPeriod создаёт адаптер PeriodService.
func NewPeriod(cmd *commands.Periods, qry *queries.Periods) *Period { return &Period{cmd, qry} }

func periodMsg(p *period.Period, closing shared.TransactionID) *ledgerv1.Period {
	s := p.Snapshot()
	return &ledgerv1.Period{Id: int64(s.ID), DateFrom: int32(s.DateFrom), DateTo: int32(s.DateTo), Status: string(s.Status),
		ClosedAt: int64(s.ClosedAt), Note: string(s.Note), ClosingTxnId: int64(closing)}
}

func periodList(ps []*period.Period) *ledgerv1.ListPeriodsResponse {
	return &ledgerv1.ListPeriodsResponse{Items: mapSlice(ps, func(p *period.Period) *ledgerv1.Period { return periodMsg(p, 0) })}
}

// requiredDate разбирает обязательную дату.
func requiredDate(field string, v int32) (shared.Date, error) {
	d, err := dateOf(field, v)
	if err == nil && d == 0 {
		err = shared.Validation(field, field+" is required").Reason("REQUIRED")
	}
	return d, err
}

// Create создаёт период.
func (s *Period) Create(ctx context.Context, req *ledgerv1.CreatePeriodRequest) (*ledgerv1.Period, error) {
	from, err := requiredDate("date_from", req.GetDateFrom())
	if err != nil {
		return nil, mapErr(err)
	}
	to, err := requiredDate("date_to", req.GetDateTo())
	if err != nil {
		return nil, mapErr(err)
	}
	p, err := s.cmd.Create(ctx, from, to, shared.Note(req.GetNote()))
	return call(p, err, func(p *period.Period) *ledgerv1.Period { return periodMsg(p, 0) })
}

// Generate создаёт серию периодов.
func (s *Period) Generate(ctx context.Context, req *ledgerv1.GeneratePeriodsRequest) (*ledgerv1.ListPeriodsResponse, error) {
	start, err := requiredDate("start", req.GetStart())
	if err != nil {
		return nil, mapErr(err)
	}
	ps, err := s.cmd.Generate(ctx, start, period.Unit(req.GetUnit()), req.GetStep(), req.GetCount())
	return call(ps, err, periodList)
}

// List возвращает все периоды.
func (s *Period) List(ctx context.Context, _ *ledgerv1.Empty) (*ledgerv1.ListPeriodsResponse, error) {
	items, err := s.qry.List(ctx)
	return call(items, err, func(is []queries.PeriodItem) *ledgerv1.ListPeriodsResponse {
		return &ledgerv1.ListPeriodsResponse{Items: mapSlice(is, func(i queries.PeriodItem) *ledgerv1.Period {
			return periodMsg(i.Period,
				i.ClosingTxn)
		})}
	})
}

// Close закрывает период.
func (s *Period) Close(ctx context.Context, req *ledgerv1.ClosePeriodRequest) (*ledgerv1.ClosePeriodResponse, error) {
	pid, err := id[shared.PeriodID]("id", req.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	r, err := s.cmd.Close(ctx, pid, req.GetRevalueCurrencies())
	return call(r, err, func(r commands.CloseResult) *ledgerv1.ClosePeriodResponse {
		out := &ledgerv1.ClosePeriodResponse{Warnings: mapSlice(r.Warnings, func(w shared.Warning) string { return string(w) })}
		if r.Closing != nil {
			out.ClosingTxnId = int64(r.Closing.ID())
		}
		if r.Revaluation != nil {
			out.RevaluationTxnId = int64(r.Revaluation.ID())
		}
		out.Period = periodMsg(r.Period, shared.TransactionID(out.ClosingTxnId))
		return out
	})
}

// Reopen переоткрывает последний закрытый период.
func (s *Period) Reopen(ctx context.Context, req *ledgerv1.IdRequest) (*ledgerv1.Period, error) {
	pid, err := id[shared.PeriodID]("id", req.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	p, err := s.cmd.Reopen(ctx, pid)
	return call(p, err, func(p *period.Period) *ledgerv1.Period { return periodMsg(p, 0) })
}

// Delete удаляет последний открытый период.
func (s *Period) Delete(ctx context.Context, req *ledgerv1.IdRequest) (*ledgerv1.Empty, error) {
	pid, err := id[shared.PeriodID]("id", req.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	return call(struct{}{}, s.cmd.Delete(ctx, pid), func(struct{}) *ledgerv1.Empty { return &ledgerv1.Empty{} })
}
