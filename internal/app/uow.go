// Пакет app — слой приложения: сценарии, UnitOfWork, транзакционные границы.
package app

import "context"

// Repositories — набор репозиториев агрегатов внутри транзакции (пока пуст, наполняется с этапа 1).
type Repositories interface{}

// UnitOfWork выполняет fn в одной транзакции SQLite (BEGIN IMMEDIATE); ошибка fn → откат.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context, r Repositories) error) error
}
