// Package app — слой приложения: сценарии, UnitOfWork, транзакционные границы.
package app

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/datatext"
	"github.com/dv-proj/ledger-it/internal/domain/catalog"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/export"
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/period"
	"github.com/dv-proj/ledger-it/internal/domain/pricing"
	"github.com/dv-proj/ledger-it/internal/domain/settings"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// LookupKey — ключ строки справочной таблицы перечислений.
type LookupKey string

// KindItem — строка справочной таблицы перечислений.
type KindItem struct {
	Code      LookupKey
	Name      shared.Name
	SortOrder int32
	Extra     map[string]string // остальные колонки в текстовом виде
}

// LookupReader читает справочные таблицы перечислений.
type LookupReader interface {
	List(ctx context.Context, table shared.LookupTable) ([]KindItem, error)
}

// Seeder записывает строки справочников и начальные настройки (только System.Init).
type Seeder interface {
	// Seed наполняет справочные таблицы названиями на языке txt; повторный вызов безопасен.
	Seed(ctx context.Context, txt datatext.Set) error
}

// BalanceFix — исправленное расхождение остатка счёта.
type BalanceFix struct {
	AccountID          shared.AccountID
	OldQty, NewQty     shared.Quantity
	OldValue, NewValue shared.Amount
}

// IntegrityCode — код проблемы целостности.
type IntegrityCode string

// Коды проблем целостности (System.CheckIntegrity).
const (
	IssueTxnUnbalanced   IntegrityCode = "TXN_UNBALANCED"
	IssueTxnFewPostings  IntegrityCode = "TXN_FEW_POSTINGS"
	IssueBaseQtyValue    IntegrityCode = "BASE_QTY_NE_VALUE"
	IssueBalanceMismatch IntegrityCode = "BALANCE_MISMATCH"
	IssuePostingOnGroup  IntegrityCode = "POSTING_ON_GROUP"
	IssuePurposeRef      IntegrityCode = "PURPOSE_REF_MISSING"
	IssueTreeInvariant   IntegrityCode = "TREE_INVARIANT"
)

// IntegrityIssue — найденная проблема целостности.
type IntegrityIssue struct {
	Code      IntegrityCode
	Message   string
	TxnID     shared.TransactionID
	AccountID shared.AccountID
}

// Maintenance — служебные операции над данными (схема, остатки, проверки SQL).
type Maintenance interface {
	// SchemaVersion возвращает PRAGMA user_version.
	SchemaVersion(ctx context.Context) (int, error)
	// RecalculateBalances пересчитывает accounts.balance_* из проводок (пусто = все счета).
	RecalculateBalances(ctx context.Context, ids []shared.AccountID) ([]BalanceFix, error)
	// Integrity выполняет SQL-проверки целостности (кроме дерева счетов).
	Integrity(ctx context.Context) ([]IntegrityIssue, error)
}

// TreeRow — узел плоского списка дерева счетов с агрегированными остатками.
type TreeRow struct {
	Account    chart.Snapshot
	Qty        shared.Quantity
	QtyDefined bool // false — у листьев группы разные commodity
	Value      shared.Amount
}

// AccountTreeReader — read-модель дерева счетов.
type AccountTreeReader interface {
	// Tree возвращает поддерево root (0 = весь лес) по lft; maxDepth — глубина относительно корня (0 = без ограничения).
	Tree(ctx context.Context, root shared.AccountID, maxDepth int) ([]TreeRow, error)
}

// Repositories — репозитории и read-модели, привязанные к одной транзакции.
type Repositories interface {
	Settings() settings.Repository
	Commodities() catalog.CommodityRepository
	Warehouses() catalog.WarehouseRepository
	Counterparties() catalog.CounterpartyRepository
	CounterpartyKinds() catalog.CounterpartyKindRepository
	Accounts() chart.Repository
	Purposes() chart.PurposeRepository
	SystemAccounts() chart.SystemAccountRepository
	Subjects() chart.SubjectSource
	Lookups() LookupReader
	Seeder() Seeder
	Maintenance() Maintenance
	AccountTree() AccountTreeReader
	Transactions() ledger.Repository
	Balances() ledger.BalanceReader
	Prices() pricing.Repository
	Journal() JournalReader
	Reports() ReportReader
	Periods() period.Repository
	// ExportSource — источник выгрузки операций с датой в [from, to] поверх этой транзакции.
	ExportSource(from, to shared.Date) export.Source
}

// UnitOfWork выполняет fn в одной транзакции SQLite; ошибка fn → откат.
type UnitOfWork interface {
	// Do — запись: BEGIN IMMEDIATE.
	Do(ctx context.Context, fn func(ctx context.Context, r Repositories) error) error
	// View — чтение: транзакция без блокировки записи.
	View(ctx context.Context, fn func(ctx context.Context, r Repositories) error) error
}

// Deps собирает зависимости доменных сервисов плана счетов из репозиториев транзакции.
func Deps(r Repositories) chart.Deps {
	return chart.Deps{Accounts: r.Accounts(), Purposes: r.Purposes(), System: r.SystemAccounts(), Subjects: r.Subjects()}
}

// RequireInit загружает настройки и возвращает NOT_INITIALIZED, если System.Init ещё не вызывался.
func RequireInit(ctx context.Context, r Repositories) (*settings.Settings, error) {
	s, err := r.Settings().Load(ctx)
	if err != nil {
		return nil, err
	}
	if !s.IsInitialized() {
		return nil, shared.NewError(shared.NameNotInitialized, "the system is not initialized: call System.Init").Reason("SYSTEM_NOT_INITIALIZED")
	}
	return s, nil
}
