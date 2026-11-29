package database

import (
	"errors"
	"fmt"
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
	// ErrDictionaryFill - не удалось дополнить перечисления БД при создании или открытии (например, для новой строки
	// не нашлось свободного названия); работать с такой БД нельзя.
	ErrDictionaryFill = errors.New("failed to fill database enumerations")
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
