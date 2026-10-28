package sqlite

import (
	"context"
	"database/sql"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// LookupKeyColumn — имя ключевой колонки справочной таблицы (для внешних тестов на тестовой БД).
func LookupKeyColumn(t shared.LookupTable) (string, bool) {
	s, ok := lookupSpecs[t]
	return s.key, ok
}

// LookupList читает справочную таблицу тем же кодом, что API.
func LookupList(db *sql.DB, t shared.LookupTable) ([]app.KindItem, error) {
	return lookupRepo{db}.List(context.Background(), t)
}
