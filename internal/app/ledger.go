package app

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Page — постраничная выборка (Limit 0 = 100, максимум 1000).
type Page struct{ Limit, Offset int32 }

// Normalize применяет значения по умолчанию и ограничения.
func (p Page) Normalize() Page {
	switch {
	case p.Limit <= 0:
		p.Limit = 100
	case p.Limit > 1000:
		p.Limit = 1000
	}
	if p.Offset < 0 {
		p.Offset = 0
	}
	return p
}

// TxnFilter — фильтр журнала (нулевые значения = без фильтра).
type TxnFilter struct {
	From, To        shared.Date
	AccountID       shared.AccountID
	CounterpartyID  shared.CounterpartyID
	OperationType   shared.OperationType
	Kind            shared.TransactionKind
	IncludePostings bool
	Page            Page
}

// JournalReader — read-модель журнала операций.
type JournalReader interface {
	// List возвращает страницу операций (date DESC, id DESC) и общее число по фильтру.
	List(ctx context.Context, f TxnFilter) ([]*ledger.Transaction, int64, error)
}

// BalanceFilter — фильтр отчёта Balances.
type BalanceFilter struct {
	AsOf        shared.Date // 0 = текущие остатки (accounts.balance_*)
	AccountIDs  []shared.AccountID
	Roles       []shared.AccountRole
	IncludeZero bool
}

// BalanceRow — остаток листового счёта.
type BalanceRow struct {
	AccountID   shared.AccountID
	FullCode    shared.FullCode
	DisplayCode shared.DisplayCode
	Depth       int32
	CommodityID shared.CommodityID
	Qty         shared.Quantity
	Value       shared.Amount
}

// LedgerFilter — параметры карточки счёта (нулевые даты = без ограничения).
type LedgerFilter struct {
	AccountID shared.AccountID
	From, To  shared.Date
}

// LedgerRow — проводка карточки счёта с нарастающим остатком.
type LedgerRow struct {
	TxnID          shared.TransactionID
	PostingID      shared.PostingID
	LineNo         shared.LineNo
	Date           shared.Date
	OperationType  shared.OperationType
	CounterpartyID shared.CounterpartyID
	Qty            shared.Quantity
	Value          shared.Amount
	Running        ledger.Balance
	Memo           shared.Memo
	Description    shared.Description
}

// AccountLedger — карточка счёта.
type AccountLedger struct {
	AccountID shared.AccountID
	Opening   ledger.Balance
	Rows      []LedgerRow
	Closing   ledger.Balance
}

// ReportReader — read-модель отчётов.
type ReportReader interface {
	FinancialReports
	// Balances — текущие остатки листьев (accounts.balance_*) по lft.
	Balances(ctx context.Context, f BalanceFilter, sep shared.Separator) ([]BalanceRow, error)
	// AccountLedger — карточка счёта.
	AccountLedger(ctx context.Context, f LedgerFilter) (AccountLedger, error)
	// Stock — остатки запасов по складам и товарам.
	Stock(ctx context.Context, f StockFilter) ([]StockRow, error)
	// Consumption — потребление за период.
	Consumption(ctx context.Context, f ConsumptionFilter) ([]ConsumptionRow, error)
}

// Ledger собирает зависимости движка проведения из репозиториев транзакции.
func Ledger(r Repositories) ledger.Repositories {
	return ledger.Repositories{Transactions: r.Transactions(), Accounts: r.Accounts(), Balances: r.Balances(),
		Prices: r.Prices(), System: r.SystemAccounts()}
}
