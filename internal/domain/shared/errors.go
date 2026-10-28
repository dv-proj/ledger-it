package shared

import (
	"errors"
	"fmt"
)

// ErrorName — имя доменной ошибки (совпадает с error.data.name в API и с текстом RAISE в SQLite).
type ErrorName string

// Имена доменных ошибок (api/jsonrpc/README.md).
const (
	NameNotFound          ErrorName = "NOT_FOUND"
	NameValidation        ErrorName = "VALIDATION"
	NamePeriodClosed      ErrorName = "PERIOD_CLOSED"
	NameUnbalanced        ErrorName = "UNBALANCED"
	NameInsufficientQty   ErrorName = "INSUFFICIENT_QTY"
	NameNoPrice           ErrorName = "NO_PRICE"
	NameConflict          ErrorName = "CONFLICT"
	NameNotInitialized    ErrorName = "NOT_INITIALIZED"
	NameOverflow          ErrorName = "OVERFLOW"
	NameAccountClosed     ErrorName = "ACCOUNT_CLOSED"
	NamePeriodClosing     ErrorName = "PERIOD_CLOSING"
	NameImmutable         ErrorName = "IMMUTABLE"
	NameCommodityMismatch ErrorName = "COMMODITY_MISMATCH"
	NameInvalidCode       ErrorName = "INVALID_CODE"
	NameInvalidSeparator  ErrorName = "INVALID_SEPARATOR"
	NameTreeConflict      ErrorName = "TREE_CONFLICT"
	NameExportWriteFailed ErrorName = "EXPORT_WRITE_FAILED"
)

// Error — типизированная доменная ошибка: имя + подробности.
type Error struct {
	Name    ErrorName
	Message string
	Details map[string]any
}

// NewError создаёт ошибку с именем и сообщением.
func NewError(name ErrorName, format string, args ...any) *Error {
	return &Error{Name: name, Message: fmt.Sprintf(format, args...)}
}

func (e *Error) Error() string {
	if e.Message == "" {
		return string(e.Name)
	}
	return string(e.Name) + ": " + e.Message
}

// Is сопоставляет ошибки по имени: errors.Is(err, shared.ErrConflict).
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Name == e.Name
}

// Sentinel-значения для errors.Is.
var (
	ErrNotFound          = &Error{Name: NameNotFound}
	ErrValidation        = &Error{Name: NameValidation}
	ErrPeriodClosed      = &Error{Name: NamePeriodClosed}
	ErrUnbalanced        = &Error{Name: NameUnbalanced}
	ErrInsufficientQty   = &Error{Name: NameInsufficientQty}
	ErrNoPrice           = &Error{Name: NameNoPrice}
	ErrConflict          = &Error{Name: NameConflict}
	ErrNotInitialized    = &Error{Name: NameNotInitialized}
	ErrOverflow          = &Error{Name: NameOverflow}
	ErrAccountClosed     = &Error{Name: NameAccountClosed}
	ErrPeriodClosing     = &Error{Name: NamePeriodClosing}
	ErrImmutable         = &Error{Name: NameImmutable}
	ErrCommodityMismatch = &Error{Name: NameCommodityMismatch}
	ErrInvalidCode       = &Error{Name: NameInvalidCode}
	ErrInvalidSeparator  = &Error{Name: NameInvalidSeparator}
	ErrTreeConflict      = &Error{Name: NameTreeConflict}
	ErrExportWriteFailed = &Error{Name: NameExportWriteFailed}
)

// With возвращает копию ошибки с дополнительной подробностью.
func (e *Error) With(key string, val any) *Error {
	c := *e
	c.Details = make(map[string]any, len(e.Details)+1)
	for k, v := range e.Details {
		c.Details[k] = v
	}
	c.Details[key] = val
	return &c
}

// Reason задаёт стабильный код причины (UPPER_SNAKE): UI переводит его ключом reason.<КОД>,
// подставляя остальные details как {параметры}. Message остаётся запасным английским текстом.
func (e *Error) Reason(code string) *Error { return e.With("reason", code) }

// Validation — ошибка VALIDATION с именем поля.
func Validation(field, msg string) *Error {
	return NewError(NameValidation, "%s", msg).With("field", field)
}

// NotFound — ошибка NOT_FOUND для объекта what.
func NotFound(what string, key any) *Error {
	return NewError(NameNotFound, "%s not found: %v", what, key).With("object", what)
}

// Conflict — ошибка CONFLICT.
func Conflict(format string, args ...any) *Error { return NewError(NameConflict, format, args...) }

// InvalidCode — ошибка INVALID_CODE.
func InvalidCode(format string, args ...any) *Error {
	return NewError(NameInvalidCode, format, args...)
}

// InvalidSeparator — ошибка INVALID_SEPARATOR.
func InvalidSeparator(format string, args ...any) *Error {
	return NewError(NameInvalidSeparator, format, args...)
}

// TreeConflict — ошибка TREE_CONFLICT.
func TreeConflict(format string, args ...any) *Error {
	return NewError(NameTreeConflict, format, args...)
}

// ExportWriteFailed — ошибка EXPORT_WRITE_FAILED: сбой записи файла выгрузки (нет места, нет прав…).
func ExportWriteFailed(cause error) *Error {
	return NewError(NameExportWriteFailed, "export write failed: %v", cause)
}

// Overflow — ошибка OVERFLOW.
func Overflow() *Error { return NewError(NameOverflow, "int64 overflow") }

// AsError извлекает доменную ошибку из цепочки.
func AsError(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}

// IsNotFound — ошибка NOT_FOUND.
func IsNotFound(err error) bool { return errors.Is(err, ErrNotFound) }
