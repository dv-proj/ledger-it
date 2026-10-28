package ledger

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/pricing"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Repository — хранилище агрегата Transaction (реализация в infra).
type Repository interface {
	// Insert записывает шапку и проводки и присваивает id (Transaction.Stored).
	Insert(ctx context.Context, t *Transaction) error
	// Get возвращает операцию с проводками или NOT_FOUND.
	Get(ctx context.Context, id shared.TransactionID) (*Transaction, error)
	// FindByIdempotencyKey возвращает операцию по ключу или NOT_FOUND.
	FindByIdempotencyKey(ctx context.Context, key shared.IdempotencyKey) (*Transaction, error)
	// Update перезаписывает сохранённую операцию t.ID(): шапку (включая дату, вид, тип, признак черновика и
	// параметры) и проводки.
	Update(ctx context.Context, t *Transaction) error
	// DraftUpTo возвращает id черновика с датой ≤ d (0 = нет).
	DraftUpTo(ctx context.Context, d shared.Date) (shared.TransactionID, error)
	// SaveHeader сохраняет изменяемые поля шапки (описание, контрагент, updated_at).
	SaveHeader(ctx context.Context, t *Transaction) error
	// Delete удаляет операцию с проводками.
	Delete(ctx context.Context, id shared.TransactionID) error
	// ReversedBy возвращает id сторно операции (0 = не сторнирована).
	ReversedBy(ctx context.Context, id shared.TransactionID) (shared.TransactionID, error)
}

// Balance — остаток счёта: количество и балансовая стоимость.
type Balance struct {
	Qty   shared.Quantity
	Value shared.Amount
}

// BalanceReader — остатки на дату по проводкам.
type BalanceReader interface {
	// BalanceAt — сумма проводок счёта с date ≤ d.
	BalanceAt(ctx context.Context, acc shared.AccountID, d shared.Date) (Balance, error)
	// HasLaterDecrease — есть ли проводки с date > after, уменьшающие позицию: qty < 0 для дебетовых счетов
	// (debitNormal = true), qty > 0 для кредитовых.
	HasLaterDecrease(ctx context.Context, acc shared.AccountID, after shared.Date, debitNormal bool) (bool, error)
}

// AccountSource — чтение счетов (chart.Repository подходит).
type AccountSource interface {
	Get(ctx context.Context, id shared.AccountID) (*chart.Account, error)
}

// SystemSource — привязки системных кодов (chart.SystemAccountRepository подходит).
type SystemSource interface {
	Get(ctx context.Context, code shared.SystemAccountCode) (chart.SystemBinding, error)
}

// Repositories — зависимости PostingService в одной транзакции БД.
type Repositories struct {
	Transactions Repository
	Accounts     AccountSource
	Balances     BalanceReader
	Prices       pricing.PriceBook
	System       SystemSource
}

// ResolveSystem возвращает id счёта системного кода; не привязан → NOT_FOUND.
func ResolveSystem(ctx context.Context, s SystemSource, code shared.SystemAccountCode) (shared.AccountID, error) {
	b, err := s.Get(ctx, code)
	if err != nil {
		return 0, err
	}
	if b.AccountID == 0 {
		return 0, shared.NotFound("system account", code).With("system_code", string(code))
	}
	return b.AccountID, nil
}
