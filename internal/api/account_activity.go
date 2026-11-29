package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// accountActivityShell - то, что сервис отчета «Движение по счету» требует от оболочки: отчет по открытой БД.
//
//go:generate minimock -i accountActivityShell -o accountactivityshell_mock_test.go -n AccountActivityShellMock -p api
type accountActivityShell interface {
	GetAccountActivity(ctx context.Context, f ledger.AccountActivityFilter) (ledger.AccountActivityReport, []ledger.Violation, error)
}

// AccountActivityService реализует ledgerpb.AccountActivityServiceServer (только чтение).
type AccountActivityService struct {
	shell accountActivityShell
}

var _ ledgerpb.AccountActivityServiceServer = (*AccountActivityService)(nil)

// NewAccountActivityService создает сервис отчета «Движение по счету» поверх оболочки.
func NewAccountActivityService(sh accountActivityShell) *AccountActivityService {
	return &AccountActivityService{shell: sh}
}

// GetAccountActivity строит отчет; неверные параметры - нарушения (строк и итогов нет).
func (s *AccountActivityService) GetAccountActivity(ctx context.Context,
	req *ledgerpb.AccountActivityRequest) (*ledgerpb.AccountActivityReport, error) {
	r, vs, err := s.shell.GetAccountActivity(ctx, ledger.AccountActivityFilter{Account: ledger.AccountID(req.GetAccountId()),
		DateFrom: req.GetDateFrom(), DateTo: req.GetDateTo(), ExcludeSubaccounts: req.GetExcludeSubaccounts(),
		Posted: postedFilterFromProto(req.GetPosted())})
	if err != nil {
		return nil, err
	}
	if len(vs) > 0 {
		return &ledgerpb.AccountActivityReport{Lines: []*ledgerpb.AccountActivityLine{},
			Totals: []*ledgerpb.AccountActivityTotal{}, Violations: validationResult(vs).Violations}, nil
	}
	res := &ledgerpb.AccountActivityReport{Account: accountRefToProto(r.Account),
		Lines:  make([]*ledgerpb.AccountActivityLine, len(r.Lines)),
		Totals: make([]*ledgerpb.AccountActivityTotal, len(r.Totals)), Violations: []*ledgerpb.Violation{}}
	for i, l := range r.Lines {
		res.Lines[i] = accountActivityLineToProto(l)
	}
	for i, t := range r.Totals {
		res.Totals[i] = &ledgerpb.AccountActivityTotal{Currency: currencyToProto(t.Currency), Opening: int64(t.Opening),
			Debit: int64(t.Debit), Credit: int64(t.Credit), Closing: int64(t.Closing), LineCount: t.LineCount}
	}
	return res, nil
}

// accountActivityLineToProto переводит строку отчета в сообщение API: набор аналитик передается всегда (id = 0 - не
// выбран), место хранения и номенклатура - только если заданы.
func accountActivityLineToProto(l ledger.AccountActivityLine) *ledgerpb.AccountActivityLine {
	line := &ledgerpb.AccountActivityLine{TransId: l.TransID, BatchId: int64(l.BatchID), DateTime: l.DateTime,
		Operation: operationToProto(l.Operation), Posted: l.Posted, BatchNotes: l.BatchNotes,
		Account: accountRefToProto(l.Account), Currency: currencyToProto(l.Currency), Amount: int64(l.Amount),
		AnalyticSet: analyticSetRefToProto(l.AnalyticSet), Note: l.Note, Qty: int64(l.Qty),
		BalanceBefore: int64(l.BalanceBefore), BalanceAfter: int64(l.BalanceAfter)}
	if l.Location.ID != 0 {
		line.Location = locationRefToProto(l.Location)
	}
	if l.Item.ID != 0 {
		line.Item = lineItemToProto(l.Item)
	}
	return line
}
