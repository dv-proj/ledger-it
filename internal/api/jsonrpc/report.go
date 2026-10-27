package jsonrpc

import (
	"context"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/app/queries"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Report реализует ledgerv1.ReportServiceServer.
type Report struct{ qry *queries.Reports }

var _ ledgerv1.ReportServiceServer = (*Report)(nil)

// NewReport создаёт адаптер ReportService.
func NewReport(qry *queries.Reports) *Report { return &Report{qry} }

// Balances — остатки: текущие или на дату (снимок закрытого периода + проводки после него).
func (s *Report) Balances(ctx context.Context, req *ledgerv1.BalancesRequest) (*ledgerv1.BalancesResponse, error) {
	asOf, err := dateOf("as_of", req.GetAsOf())
	if err != nil {
		return nil, mapErr(err)
	}
	ids, err := idList("account_ids", req.GetAccountIds())
	if err != nil {
		return nil, mapErr(err)
	}
	f := app.BalanceFilter{AsOf: asOf, AccountIDs: ids, IncludeZero: req.GetIncludeZero(),
		Roles: mapSlice(req.GetRoles(), func(s string) shared.AccountRole { return shared.AccountRole(s) })}
	rows, err := s.qry.Balances(ctx, f)
	return call(rows, err, func(rs []app.BalanceRow) *ledgerv1.BalancesResponse {
		return &ledgerv1.BalancesResponse{Rows: mapSlice(rs, func(r app.BalanceRow) *ledgerv1.BalanceRow {
			return &ledgerv1.BalanceRow{AccountId: int64(r.AccountID), FullCode: string(r.FullCode), DisplayCode: string(r.DisplayCode),
				Depth: r.Depth, CommodityId: int64(r.CommodityID), Qty: int64(r.Qty), Value: int64(r.Value)}
		})}
	})
}

// AccountLedger — карточка счёта.
func (s *Report) AccountLedger(ctx context.Context, req *ledgerv1.AccountLedgerRequest) (*ledgerv1.AccountLedgerResponse, error) {
	f := app.LedgerFilter{}
	var err error
	if f.AccountID, err = id[shared.AccountID]("account_id", req.GetAccountId()); err != nil {
		return nil, mapErr(err)
	}
	if f.From, err = dateOf("date_from", req.GetDateFrom()); err != nil {
		return nil, mapErr(err)
	}
	if f.To, err = dateOf("date_to", req.GetDateTo()); err != nil {
		return nil, mapErr(err)
	}
	l, err := s.qry.AccountLedger(ctx, f)
	return call(l, err, func(l app.AccountLedger) *ledgerv1.AccountLedgerResponse {
		return &ledgerv1.AccountLedgerResponse{AccountId: int64(l.AccountID), OpeningQty: int64(l.Opening.Qty), OpeningValue: int64(l.Opening.Value),
			ClosingQty: int64(l.Closing.Qty), ClosingValue: int64(l.Closing.Value),
			Rows: mapSlice(l.Rows, func(r app.LedgerRow) *ledgerv1.LedgerRow {
				return &ledgerv1.LedgerRow{TxnId: int64(r.TxnID), PostingId: int64(r.PostingID), LineNo: int32(r.LineNo), Date: int32(r.Date),
					OperationType: string(r.OperationType), CounterpartyId: int64(r.CounterpartyID), Qty: int64(r.Qty), Value: int64(r.Value),
					RunningQty: int64(r.Running.Qty), RunningValue: int64(r.Running.Value), Memo: string(r.Memo), Description: string(r.Description)}
			})}
	})
}

// TrialBalance — этап 7.
func (s *Report) TrialBalance(context.Context, *ledgerv1.TrialBalanceRequest) (*ledgerv1.TrialBalanceResponse, error) {
	return nil, notImplemented("Report.TrialBalance")
}

// Stock — этап 5.
func (s *Report) Stock(context.Context, *ledgerv1.StockRequest) (*ledgerv1.StockResponse, error) {
	return nil, notImplemented("Report.Stock")
}

// Consumption — этап 5.
func (s *Report) Consumption(context.Context, *ledgerv1.ConsumptionRequest) (*ledgerv1.ConsumptionResponse, error) {
	return nil, notImplemented("Report.Consumption")
}

// IncomeExpense — этап 7.
func (s *Report) IncomeExpense(context.Context, *ledgerv1.IncomeExpenseRequest) (*ledgerv1.IncomeExpenseResponse, error) {
	return nil, notImplemented("Report.IncomeExpense")
}

// ByCounterparty — этап 7.
func (s *Report) ByCounterparty(context.Context, *ledgerv1.ByCounterpartyRequest) (*ledgerv1.ByCounterpartyResponse, error) {
	return nil, notImplemented("Report.ByCounterparty")
}

// NetWorth — этап 7.
func (s *Report) NetWorth(context.Context, *ledgerv1.NetWorthRequest) (*ledgerv1.NetWorthResponse, error) {
	return nil, notImplemented("Report.NetWorth")
}
