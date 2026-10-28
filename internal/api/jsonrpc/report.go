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
		return &ledgerv1.AccountLedgerResponse{AccountId: int64(l.AccountID), OpeningQty: int64(l.Opening.Qty),
			OpeningValue: int64(l.Opening.Value),
			ClosingQty:   int64(l.Closing.Qty), ClosingValue: int64(l.Closing.Value),
			Rows: mapSlice(l.Rows, func(r app.LedgerRow) *ledgerv1.LedgerRow {
				return &ledgerv1.LedgerRow{TxnId: int64(r.TxnID), PostingId: int64(r.PostingID), LineNo: int32(r.LineNo), Date: int32(r.Date),
					OperationType: string(r.OperationType), CounterpartyId: int64(r.CounterpartyID), Qty: int64(r.Qty), Value: int64(r.Value),
					RunningQty: int64(r.Running.Qty), RunningValue: int64(r.Running.Value), Memo: string(r.Memo), Description: string(r.Description)}
			})}
	})
}

// TrialBalance — ОСВ за период.
func (s *Report) TrialBalance(ctx context.Context, req *ledgerv1.TrialBalanceRequest) (*ledgerv1.TrialBalanceResponse, error) {
	f := app.TrialBalanceFilter{RollupGroups: req.GetRollupGroups(), IncludeClosing: req.GetIncludeClosing()}
	var err error
	if f.From, err = dateOf("date_from", req.GetDateFrom()); err != nil {
		return nil, mapErr(err)
	}
	if f.To, err = dateOf("date_to", req.GetDateTo()); err != nil {
		return nil, mapErr(err)
	}
	tb, err := s.qry.TrialBalance(ctx, f)
	return call(tb, err, func(tb app.TrialBalance) *ledgerv1.TrialBalanceResponse {
		return &ledgerv1.TrialBalanceResponse{
			Rows: mapSlice(tb.Rows, func(r app.TrialBalanceRow) *ledgerv1.TrialBalanceRow {
				return &ledgerv1.TrialBalanceRow{AccountId: int64(r.AccountID), FullCode: string(r.FullCode), DisplayCode: string(r.DisplayCode),
					Depth: r.Depth, IsGroup: r.IsGroup, OpeningQty: int64(r.OpeningQty), OpeningValue: int64(r.OpeningValue),
					DebitQty: int64(r.DebitQty), DebitValue: int64(r.DebitValue), CreditQty: int64(r.CreditQty), CreditValue: int64(r.CreditValue),
					ClosingQty: int64(r.ClosingQty), ClosingValue: int64(r.ClosingValue)}
			}),
			TotalOpeningValue: int64(tb.TotalOpening), TotalDebitValue: int64(tb.TotalDebit),
			TotalCreditValue: int64(tb.TotalCredit), TotalClosingValue: int64(tb.TotalClosing)}
	})
}

// IncomeExpense — обороты доходов и расходов без closing, результат.
func (s *Report) IncomeExpense(ctx context.Context, req *ledgerv1.IncomeExpenseRequest) (*ledgerv1.IncomeExpenseResponse, error) {
	f := app.IncomeExpenseFilter{RollupGroups: req.GetRollupGroups()}
	var err error
	if f.From, err = dateOf("date_from", req.GetDateFrom()); err != nil {
		return nil, mapErr(err)
	}
	if f.To, err = dateOf("date_to", req.GetDateTo()); err != nil {
		return nil, mapErr(err)
	}
	ie, err := s.qry.IncomeExpense(ctx, f)
	return call(ie, err, func(ie app.IncomeExpense) *ledgerv1.IncomeExpenseResponse {
		return &ledgerv1.IncomeExpenseResponse{
			Rows: mapSlice(ie.Rows, func(r app.IncomeExpenseRow) *ledgerv1.IncomeExpenseRow {
				return &ledgerv1.IncomeExpenseRow{AccountId: int64(r.AccountID), FullCode: string(r.FullCode), DisplayCode: string(r.DisplayCode),
					Depth: r.Depth, IsGroup: r.IsGroup, Type: string(r.Type), Value: int64(r.Value)}
			}),
			TotalIncome: int64(ie.TotalIncome), TotalExpense: int64(ie.TotalExpense), Result: int64(ie.Result)}
	})
}

// ByCounterparty — обороты по контрагентам.
func (s *Report) ByCounterparty(ctx context.Context, req *ledgerv1.ByCounterpartyRequest) (*ledgerv1.ByCounterpartyResponse, error) {
	f := app.CounterpartyFilter{}
	var err error
	if f.KindID, err = id[shared.CounterpartyKindID]("kind_id", req.GetKindId()); err != nil {
		return nil, mapErr(err)
	}
	if f.From, err = dateOf("date_from", req.GetDateFrom()); err != nil {
		return nil, mapErr(err)
	}
	if f.To, err = dateOf("date_to", req.GetDateTo()); err != nil {
		return nil, mapErr(err)
	}
	if f.CounterpartyID, err = id[shared.CounterpartyID]("counterparty_id", req.GetCounterpartyId()); err != nil {
		return nil, mapErr(err)
	}
	rows, err := s.qry.ByCounterparty(ctx, f)
	return call(rows, err, func(rs []app.CounterpartyRow) *ledgerv1.ByCounterpartyResponse {
		return &ledgerv1.ByCounterpartyResponse{Rows: mapSlice(rs, func(r app.CounterpartyRow) *ledgerv1.ByCounterpartyRow {
			return &ledgerv1.ByCounterpartyRow{CounterpartyId: int64(r.CounterpartyID), AccountId: int64(r.AccountID),
				DebitValue: int64(r.DebitValue), CreditValue: int64(r.CreditValue)}
		})}
	})
}

// NetWorth — чистая стоимость (балансовая или по последним ценам).
func (s *Report) NetWorth(ctx context.Context, req *ledgerv1.NetWorthRequest) (*ledgerv1.NetWorthResponse, error) {
	asOf, err := dateOf("as_of", req.GetAsOf())
	if err != nil {
		return nil, mapErr(err)
	}
	nw, err := s.qry.NetWorth(ctx, asOf, req.GetAtMarket())
	return call(nw, err, func(nw app.NetWorth) *ledgerv1.NetWorthResponse {
		return &ledgerv1.NetWorthResponse{Assets: int64(nw.Assets), Liabilities: int64(nw.Liabilities), Net: int64(nw.Net), Warnings: nw.Warnings}
	})
}
