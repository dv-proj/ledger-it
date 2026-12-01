package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// trialBalanceShell - то, что сервис отчета «Оборотно-сальдовая ведомость» требует от оболочки: отчет по открытой БД.
//
//go:generate minimock -i trialBalanceShell -o trialbalanceshell_mock_test.go -n TrialBalanceShellMock -p api
type trialBalanceShell interface {
	GetTrialBalance(ctx context.Context, f ledger.TrialBalanceFilter) (ledger.TrialBalanceReport, []ledger.Violation, error)
}

// TrialBalanceService реализует ledgerpb.TrialBalanceServiceServer (только чтение).
type TrialBalanceService struct {
	shell trialBalanceShell
}

var _ ledgerpb.TrialBalanceServiceServer = (*TrialBalanceService)(nil)

// NewTrialBalanceService создает сервис отчета «Оборотно-сальдовая ведомость» поверх оболочки.
func NewTrialBalanceService(sh trialBalanceShell) *TrialBalanceService {
	return &TrialBalanceService{shell: sh}
}

// GetTrialBalance строит отчет; неверные параметры - нарушения (строк и итогов нет).
func (s *TrialBalanceService) GetTrialBalance(ctx context.Context,
	req *ledgerpb.TrialBalanceRequest) (*ledgerpb.TrialBalanceReport, error) {
	r, vs, err := s.shell.GetTrialBalance(ctx, ledger.TrialBalanceFilter{DateFrom: req.GetDateFrom(), DateTo: req.GetDateTo(),
		Posted: postedFilterFromProto(req.GetPosted()), Account: ledger.AccountID(req.GetAccountId()),
		ByAnalytics: req.GetByAnalytics(), IncludeZero: req.GetIncludeZero()})
	if err != nil {
		return nil, err
	}
	if len(vs) > 0 {
		return &ledgerpb.TrialBalanceReport{Rows: []*ledgerpb.TrialBalanceRow{}, Totals: []*ledgerpb.TrialBalanceTotal{},
			Violations: validationResult(vs).Violations}, nil
	}
	res := &ledgerpb.TrialBalanceReport{Rows: make([]*ledgerpb.TrialBalanceRow, len(r.Rows)),
		Totals: make([]*ledgerpb.TrialBalanceTotal, len(r.Totals)), Violations: []*ledgerpb.Violation{}}
	for i, row := range r.Rows {
		res.Rows[i] = trialBalanceRowToProto(row)
	}
	for i, t := range r.Totals {
		res.Totals[i] = &ledgerpb.TrialBalanceTotal{Currency: currencyToProto(t.Currency),
			OpeningDebit: int64(t.OpeningDebit), OpeningCredit: int64(t.OpeningCredit), Debit: int64(t.Debit),
			Credit: int64(t.Credit), ClosingDebit: int64(t.ClosingDebit), ClosingCredit: int64(t.ClosingCredit)}
	}
	return res, nil
}

// trialBalanceRowToProto переводит строку отчета в сообщение API: набор аналитик - только у строки аналитик (id = 0
// - проводки без набора).
func trialBalanceRowToProto(r ledger.TrialBalanceRow) *ledgerpb.TrialBalanceRow {
	row := &ledgerpb.TrialBalanceRow{Account: accountRefToProto(r.Account), Level: r.Level, IsLeaf: r.IsLeaf,
		Currency: currencyToProto(r.Currency), IsAnalytic: r.IsAnalytic, Opening: int64(r.Opening), Debit: int64(r.Debit),
		Credit: int64(r.Credit), Closing: int64(r.Closing)}
	if r.IsAnalytic {
		row.AnalyticSet = analyticSetRefToProto(r.AnalyticSet)
	}
	return row
}
