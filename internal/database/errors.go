package database

import (
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

var (
	// ErrEmptyPath - передан пустой путь.
	ErrEmptyPath = errors.New("empty database path")
	// ErrNoDatabase - операция требует открытой БД, а она не открыта.
	ErrNoDatabase = errors.New("no database is open")
	// ErrNotSQLite - файл не является базой данных SQLite.
	ErrNotSQLite = errors.New("file is not a SQLite database")
	// ErrForeignDatabase - БД SQLite создана не этим приложением.
	ErrForeignDatabase = errors.New("database was not created by this application")
)

// UnsupportedSchemaError - БД предварительной версии схемы (номер ниже начальной миграции): ее схема
// несовместима с текущей, и файл не открывается (миграций с таких версий нет).
type UnsupportedSchemaError struct {
	DBVersion  int64
	MinVersion int64
}

// Error реализует интерфейс error.
func (e *UnsupportedSchemaError) Error() string {
	return fmt.Sprintf("database schema version %d is from a pre-release format older than supported version %d "+
		"and cannot be upgraded: create a new database", e.DBVersion, e.MinVersion)
}

// NewerVersionError - схема БД новее, чем поддерживает приложение.
type NewerVersionError struct {
	DBVersion  int64
	AppVersion int64
}

// Error реализует интерфейс error.
func (e *NewerVersionError) Error() string {
	return fmt.Sprintf("database schema version %d is newer than supported version %d: update the application",
		e.DBVersion, e.AppVersion)
}

// ValidationError - некорректные параметры создания БД (ошибка пользователя, а не сбой).
type ValidationError struct {
	Err error
	// Violations - нарушения по полям (пусто, если ошибка не относится к полям, например пустой путь).
	Violations []ledger.Violation
}

// Error реализует интерфейс error.
func (e *ValidationError) Error() string { return e.Err.Error() }

// Unwrap возвращает причину.
func (e *ValidationError) Unwrap() error { return e.Err }

// invalidf создает ошибку проверки параметров.
func invalidf(format string, args ...any) error {
	return &ValidationError{Err: fmt.Errorf(format, args...)}
}

// violationsError создает ошибку проверки из нарушений; для пустого списка возвращает nil.
func violationsError(vs []ledger.Violation) error {
	if len(vs) == 0 {
		return nil
	}
	return &ValidationError{Err: errors.New(ledger.ViolationsText(vs)), Violations: vs}
}
