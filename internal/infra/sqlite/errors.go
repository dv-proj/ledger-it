package sqlite

import (
	"errors"
	"regexp"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Тексты RAISE(ABORT, '<CODE>') из триггеров → имя доменной ошибки (и деталь reason, если коды различаются).
var raiseNames = map[string]shared.ErrorName{
	"POSTING_IMMUTABLE":  shared.NameImmutable,
	"TXN_DATE_IMMUTABLE": shared.NameImmutable,
	"TXN_KIND_IMMUTABLE": shared.NameImmutable,
	"ACCOUNT_IS_GROUP":   shared.NameValidation,
	"COMMODITY_MISMATCH": shared.NameCommodityMismatch,
	"DATE_MISMATCH":      shared.NameValidation,
	"ACCOUNT_CLOSED":     shared.NameAccountClosed,
	"PERIOD_CLOSED":      shared.NamePeriodClosed,
	"INVALID_CODE":       shared.NameInvalidCode,
	"INVALID_SEPARATOR":  shared.NameInvalidSeparator,
	"TXN_IS_DRAFT":       shared.NameConflict,
	"DRAFT_HAS_POSTINGS": shared.NameConflict,
}

var uniqueRe = regexp.MustCompile(`UNIQUE constraint failed: (.+)`)

// mapErr переводит ошибки SQLite в доменные: RAISE-коды, FK/NOT NULL/CHECK → VALIDATION, UNIQUE → CONFLICT
// (дубликат кода счёта → INVALID_CODE). Прочие ошибки возвращаются как есть.
func mapErr(err error) error {
	if err == nil {
		return nil
	}
	var se *sqlite.Error
	if !errors.As(err, &se) {
		return err
	}
	msg := se.Error()
	if name, ok := raiseNames[raiseText(msg)]; ok {
		return shared.NewError(name, "%s", raiseText(msg)).Reason(raiseText(msg))
	}
	switch se.Code() {
	case sqlite3.SQLITE_CONSTRAINT_UNIQUE, sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY:
		what := ""
		if m := uniqueRe.FindStringSubmatch(msg); m != nil {
			what = strings.SplitN(m[1], " (", 2)[0]
		}
		if strings.Contains(what, "ux_accounts_parent_code") || strings.Contains(what, "accounts.full_code") {
			return shared.InvalidCode("duplicate account code in the parent group").Reason("ACCOUNT_CODE_DUPLICATE")
		}
		return shared.Conflict("duplicate value: %s", what).Reason("DUPLICATE_VALUE").With("constraint", what)
	case sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY:
		return shared.NewError(shared.NameValidation, "referenced object does not exist or is in use").Reason("REFERENCE_VIOLATION").With("constraint", "foreign key")
	case sqlite3.SQLITE_CONSTRAINT_NOTNULL, sqlite3.SQLITE_CONSTRAINT_CHECK:
		return shared.NewError(shared.NameValidation, "%s", msg).Reason("CONSTRAINT_FAILED")
	}
	return err
}

// raiseText извлекает текст RAISE из сообщения вида "constraint failed: TEXT (1811)".
func raiseText(msg string) string {
	if i := strings.LastIndex(msg, " ("); i > 0 {
		msg = msg[:i]
	}
	return strings.TrimPrefix(msg, "constraint failed: ")
}
