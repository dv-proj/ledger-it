package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// periodCloseShell - то, что сервис закрытия периода требует от оболочки: закрытия открытой БД.
//
//go:generate minimock -i periodCloseShell -o periodcloseshell_mock_test.go -n PeriodCloseShellMock -p api
type periodCloseShell interface {
	ListPeriodCloses(ctx context.Context) (ledger.PeriodCloseList, error)
	PreviewPeriodClose(ctx context.Context, in ledger.PeriodCloseInput) (ledger.PeriodClosePreview, error)
	ClosePeriod(ctx context.Context, in ledger.PeriodCloseInput) (ledger.PeriodClose, []ledger.Violation, error)
	ReopenLastPeriod(ctx context.Context) ([]ledger.Violation, error)
}

// PeriodCloseService реализует ledgerpb.PeriodCloseServiceServer.
type PeriodCloseService struct {
	shell periodCloseShell
}

var _ ledgerpb.PeriodCloseServiceServer = (*PeriodCloseService)(nil)

// NewPeriodCloseService создает сервис закрытия периода поверх оболочки.
func NewPeriodCloseService(sh periodCloseShell) *PeriodCloseService {
	return &PeriodCloseService{shell: sh}
}

// ListPeriodCloses возвращает закрытия по убыванию даты и дату действующего запрета.
func (s *PeriodCloseService) ListPeriodCloses(ctx context.Context,
	_ *ledgerpb.ListPeriodClosesRequest) (*ledgerpb.ListPeriodClosesResponse, error) {
	list, err := s.shell.ListPeriodCloses(ctx)
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListPeriodClosesResponse{PeriodCloses: make([]*ledgerpb.PeriodClose, len(list.Closes)),
		ClosedThrough: list.ClosedThrough}
	for i, c := range list.Closes {
		res.PeriodCloses[i] = periodCloseToProto(c)
	}
	return res, nil
}

// PreviewPeriodClose считает закрытие без записи.
func (s *PeriodCloseService) PreviewPeriodClose(ctx context.Context,
	req *ledgerpb.PeriodCloseInput) (*ledgerpb.PeriodClosePreview, error) {
	p, err := s.shell.PreviewPeriodClose(ctx, periodCloseInput(req))
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.PeriodClosePreview{CloseDate: p.CloseDate,
		Accounts:   make([]*ledgerpb.PeriodCloseAccount, len(p.Accounts)),
		Lines:      make([]*ledgerpb.PeriodCloseLine, len(p.Lines)),
		Totals:     periodCloseTotalsToProto(p.Totals),
		Violations: validationResult(p.Violations).Violations}
	for i, a := range p.Accounts {
		res.Accounts[i] = &ledgerpb.PeriodCloseAccount{Currency: currencyToProto(a.Currency),
			IncomeAccount: accountRefToProto(a.Income), ExpenseAccount: accountRefToProto(a.Expense)}
	}
	for i, l := range p.Lines {
		res.Lines[i] = &ledgerpb.PeriodCloseLine{Account: accountRefToProto(l.Account),
			Counterparty: counterpartyRefToProto(l.Counterparty), Currency: currencyToProto(l.Currency), Amount: int64(l.Amount)}
	}
	return res, nil
}

// ClosePeriod закрывает период; при нарушениях возвращает их, ничего не меняя.
func (s *PeriodCloseService) ClosePeriod(ctx context.Context, req *ledgerpb.PeriodCloseInput) (*ledgerpb.ClosePeriodResult, error) {
	c, vs, err := s.shell.ClosePeriod(ctx, periodCloseInput(req))
	if err != nil {
		return nil, err
	}
	if len(vs) > 0 {
		return &ledgerpb.ClosePeriodResult{Violations: validationResult(vs).Violations}, nil
	}
	return &ledgerpb.ClosePeriodResult{PeriodClose: periodCloseToProto(c), Violations: []*ledgerpb.Violation{}}, nil
}

// ReopenLastPeriod отменяет последнее закрытие; закрытий нет - нарушение.
func (s *PeriodCloseService) ReopenLastPeriod(ctx context.Context,
	_ *ledgerpb.ReopenLastPeriodRequest) (*ledgerpb.ReopenLastPeriodResponse, error) {
	vs, err := s.shell.ReopenLastPeriod(ctx)
	if err != nil {
		return nil, err
	}
	return &ledgerpb.ReopenLastPeriodResponse{Violations: validationResult(vs).Violations}, nil
}

// periodCloseInput переводит запрос в доменные типы.
func periodCloseInput(req *ledgerpb.PeriodCloseInput) ledger.PeriodCloseInput {
	in := ledger.PeriodCloseInput{CloseDate: req.GetCloseDate(), Note: req.GetNote(),
		Accounts: make([]ledger.PeriodCloseAccountInput, len(req.GetAccounts()))}
	for i, a := range req.GetAccounts() {
		in.Accounts[i] = ledger.PeriodCloseAccountInput{Currency: ledger.CurrencyID(a.GetCurrencyId()),
			Income: ledger.AccountID(a.GetIncomeAccountId()), Expense: ledger.AccountID(a.GetExpenseAccountId())}
	}
	return in
}

// periodCloseToProto переводит закрытие в сообщение API.
func periodCloseToProto(c ledger.PeriodClose) *ledgerpb.PeriodClose {
	return &ledgerpb.PeriodClose{Id: int64(c.ID), CloseDate: c.CloseDate, LedgerBatchId: int64(c.BatchID), CreatedAt: c.CreatedAt,
		Note: c.Note, Totals: periodCloseTotalsToProto(c.Totals)}
}

// periodCloseTotalsToProto переводит итоги закрытия по валютам в сообщения API.
func periodCloseTotalsToProto(totals []ledger.PeriodCloseTotal) []*ledgerpb.PeriodCloseTotal {
	res := make([]*ledgerpb.PeriodCloseTotal, len(totals))
	for i, t := range totals {
		res[i] = &ledgerpb.PeriodCloseTotal{Currency: currencyToProto(t.Currency), Income: int64(t.Income),
			Expense: int64(t.Expense), Result: int64(t.Result)}
	}
	return res
}
