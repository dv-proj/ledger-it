// Package dbtest - помощники тестов, которым нужна настоящая БД приложения.
package dbtest

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Params возвращает параметры тестовой БД: английский язык, USD, тестовый план счетов.
func Params() database.CreateParams {
	return database.CreateParams{
		Title:            "Test DB",
		Language:         i18n.Default,
		Currency:         ledger.Currency{ID: "USD", Symbol: "$", Name: "US Dollar", Denom: 100},
		CodeSeparator:    ":",
		DateFormat:       "YYYY-MM-DD",
		TimeFormat:       "hh:mm:ss",
		DecimalSeparator: ".",
		TestData:         true,
	}
}

// NewPath возвращает путь к еще не существующему файлу БД во временном каталоге теста.
func NewPath(t testing.TB) database.Path {
	t.Helper()
	return database.Path(filepath.Join(t.TempDir(), "test"+database.Extension))
}

// Create создает во временном каталоге БД с тестовыми данными (TestData: true), открывает ее
// в сервисе и закрывает сервис по окончании теста.
func Create(t testing.TB) (*database.Service, database.Path) {
	t.Helper()
	return CreateWith(t, Params(), database.Options{})
}

// CreateWith создает и открывает БД с заданными параметрами; закрытие периода из тестовых данных отменяется.
func CreateWith(t testing.TB, params database.CreateParams, opts database.Options) (*database.Service, database.Path) {
	t.Helper()
	svc := database.New()
	path := NewPath(t)
	if vs, err := svc.Create(context.Background(), path, params, opts); err != nil || len(vs) > 0 {
		t.Fatalf("create test database: err = %v, violations = %+v", err, vs)
	}
	// Закрытие периода из тестовых данных отменяется: тесты проводят операции на произвольные прошлые даты.
	if params.TestData {
		if vs, err := svc.ReopenLastPeriod(context.Background()); err != nil || len(vs) > 0 {
			t.Fatalf("reopen the test data period: err = %v, violations = %+v", err, vs)
		}
	}
	t.Cleanup(func() { _ = svc.Close() })
	return svc, path
}
