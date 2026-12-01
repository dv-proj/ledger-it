package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// incomeExpenseShell - то, что сервис отчета «Доходы и расходы» требует от оболочки: отчет по открытой БД.
//
//go:generate minimock -i incomeExpenseShell -o incomeexpenseshell_mock_test.go -n IncomeExpenseShellMock -p api
type incomeExpenseShell interface {
	GetIncomeExpense(ctx context.Context, f ledger.IncomeExpenseFilter) (ledger.IncomeExpenseReport, []ledger.Violation, error)
}

// IncomeExpenseService реализует ledgerpb.IncomeExpenseServiceServer (только чтение).
type IncomeExpenseService struct {
	shell incomeExpenseShell
}

var _ ledgerpb.IncomeExpenseServiceServer = (*IncomeExpenseService)(nil)

// NewIncomeExpenseService создает сервис отчета «Доходы и расходы» поверх оболочки.
func NewIncomeExpenseService(sh incomeExpenseShell) *IncomeExpenseService {
	return &IncomeExpenseService{shell: sh}
}

// GetIncomeExpense строит отчет; неверные параметры - нарушения (отрезков нет).
func (s *IncomeExpenseService) GetIncomeExpense(ctx context.Context,
	req *ledgerpb.IncomeExpenseRequest) (*ledgerpb.IncomeExpenseReport, error) {
	r, vs, err := s.shell.GetIncomeExpense(ctx, ledger.IncomeExpenseFilter{DateFrom: req.GetDateFrom(),
		DateTo: req.GetDateTo(), Split: incomeExpenseSplitFromProto(req.GetSplit())})
	if err != nil {
		return nil, err
	}
	if len(vs) > 0 {
		return &ledgerpb.IncomeExpenseReport{Periods: []*ledgerpb.IncomeExpensePeriod{},
			Violations: validationResult(vs).Violations, Currency: incomeExpenseCurrency(r.Currency)}, nil
	}
	res := &ledgerpb.IncomeExpenseReport{Periods: make([]*ledgerpb.IncomeExpensePeriod, len(r.Periods)),
		Violations: []*ledgerpb.Violation{}, Currency: incomeExpenseCurrency(r.Currency)}
	for i, p := range r.Periods {
		rows := make([]*ledgerpb.IncomeExpenseRow, len(p.Rows))
		for j, row := range p.Rows {
			rows[j] = &ledgerpb.IncomeExpenseRow{Account: accountRefToProto(row.Account), ParentId: int64(row.ParentID),
				Level: row.Level, IsLeaf: row.IsLeaf, Kind: string(row.Kind), Currency: currencyToProto(row.Currency),
				Own: int64(row.Own), Total: int64(row.Total), ReportOwn: int64(row.ReportOwn),
				ReportTotal: int64(row.ReportTotal)}
		}
		res.Periods[i] = &ledgerpb.IncomeExpensePeriod{DateFrom: p.DateFrom, DateTo: p.DateTo, Rows: rows}
	}
	return res, nil
}

// incomeExpenseCurrency переводит валюту отчета в API; пустая (ошибка до чтения валюты) - nil.
func incomeExpenseCurrency(c ledger.Currency) *ledgerpb.Currency {
	if c.ID == "" {
		return nil
	}
	return currencyToProto(c)
}

// incomeExpenseSplitFromProto переводит разбивку из API; неизвестное значение - без разбивки.
func incomeExpenseSplitFromProto(s ledgerpb.IncomeExpenseSplit) ledger.IncomeExpenseSplit {
	switch s {
	case ledgerpb.IncomeExpenseSplit_INCOME_EXPENSE_SPLIT_DAY:
		return ledger.SplitDay
	case ledgerpb.IncomeExpenseSplit_INCOME_EXPENSE_SPLIT_WEEK:
		return ledger.SplitWeek
	case ledgerpb.IncomeExpenseSplit_INCOME_EXPENSE_SPLIT_MONTH:
		return ledger.SplitMonth
	default:
		return ledger.SplitNone
	}
}
