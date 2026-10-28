package app

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// TrialBalanceFilter — параметры ОСВ (To = 0 — без ограничения).
type TrialBalanceFilter struct {
	From, To       shared.Date
	RollupGroups   bool
	IncludeClosing bool
}

// TrialBalanceRow — строка ОСВ (счёт или свёртка группы).
type TrialBalanceRow struct {
	AccountID                 shared.AccountID
	FullCode                  shared.FullCode
	DisplayCode               shared.DisplayCode
	Depth                     int32
	IsGroup                   bool
	OpeningQty, DebitQty      shared.Quantity
	CreditQty, ClosingQty     shared.Quantity
	OpeningValue, DebitValue  shared.Amount
	CreditValue, ClosingValue shared.Amount
}

// TrialBalance — ОСВ с итогами по листьям.
type TrialBalance struct {
	Rows                                                []TrialBalanceRow
	TotalOpening, TotalDebit, TotalCredit, TotalClosing shared.Amount
}

// IncomeExpenseFilter — параметры отчёта о доходах и расходах.
type IncomeExpenseFilter struct {
	From, To     shared.Date
	RollupGroups bool
}

// IncomeExpenseRow — оборот счёта (или группы) доходов/расходов.
type IncomeExpenseRow struct {
	AccountID   shared.AccountID
	FullCode    shared.FullCode
	DisplayCode shared.DisplayCode
	Depth       int32
	IsGroup     bool
	Type        shared.AccountType
	Value       shared.Amount
}

// IncomeExpense — доходы, расходы и результат.
type IncomeExpense struct {
	Rows                              []IncomeExpenseRow
	TotalIncome, TotalExpense, Result shared.Amount
}

// CounterpartyFilter — параметры отчёта по контрагентам.
type CounterpartyFilter struct {
	From, To       shared.Date
	CounterpartyID shared.CounterpartyID
	KindID         shared.CounterpartyKindID
}

// CounterpartyRow — обороты контрагента по счёту.
type CounterpartyRow struct {
	CounterpartyID shared.CounterpartyID
	AccountID      shared.AccountID
	DebitValue     shared.Amount
	CreditValue    shared.Amount
}

// NetWorthLeaf — остаток листового счёта актива/обязательства для отчёта о чистой стоимости.
type NetWorthLeaf struct {
	Type        shared.AccountType
	CommodityID shared.CommodityID
	Qty         shared.Quantity
	Value       shared.Amount
}

// NetWorth — чистая стоимость.
type NetWorth struct {
	Assets, Liabilities, Net shared.Amount
	Warnings                 []string
}

// FinancialReports — финансовые отчёты этапа 7 (часть ReportReader).
type FinancialReports interface {
	// TrialBalance — оборотно-сальдовая ведомость.
	TrialBalance(ctx context.Context, f TrialBalanceFilter, sep shared.Separator) (TrialBalance, error)
	// IncomeExpense — обороты доходов и расходов без closing.
	IncomeExpense(ctx context.Context, f IncomeExpenseFilter, sep shared.Separator) (IncomeExpense, error)
	// ByCounterparty — обороты по контрагентам.
	ByCounterparty(ctx context.Context, f CounterpartyFilter) ([]CounterpartyRow, error)
	// NetWorthLeaves — остатки листьев активов и обязательств на дату (0 = текущие).
	NetWorthLeaves(ctx context.Context, asOf shared.Date) ([]NetWorthLeaf, error)
}
