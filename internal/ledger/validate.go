package ledger

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dv-proj/ledger-it/internal/i18n"
)

// Пути полей и ключи переводов нарушений параметров создания БД.
const (
	FieldTitle          = "title"
	FieldLanguage       = "language"
	FieldCurrencyID     = "currency.id"
	FieldCurrencySymbol = "currency.symbol"
	FieldCurrencyName   = "currency.name"
	FieldCurrencyDenom  = "currency.denom"
	FieldSeparator      = "separator"

	KeyTitleRequired    = "dialog.create_db.error.title_required"
	KeyLanguageUnknown  = "dialog.create_db.error.language_unknown"
	KeyCodeInvalid      = "dialog.create_db.error.code_invalid"
	KeySymbolInvalid    = "dialog.create_db.error.symbol_invalid"
	KeyNameRequired     = "dialog.create_db.error.name_required"
	KeyNameConflict     = "dialog.create_db.error.name_conflict"
	KeyDenomInvalid     = "dialog.create_db.error.denom_invalid"
	KeySeparatorInvalid = "dialog.create_db.error.separator_invalid"
)

// Violation - нарушение правила проверки в одном поле.
type Violation struct {
	// Field - путь к полю, например "currency.id".
	Field string
	// Key - ключ перевода сообщения для пользователя.
	Key string
	// Params - параметры подстановки в перевод.
	Params map[string]string
	// Message - сообщение на английском (для лога и ошибки).
	Message string
}

// ViolationsText склеивает сообщения нарушений в одну строку.
func ViolationsText(vs []Violation) string {
	msgs := make([]string, len(vs))
	for i, v := range vs {
		msgs[i] = v.Message
	}
	return strings.Join(msgs, "; ")
}

// ValidateCreateParams проверяет весь набор параметров создания БД (кроме пути) и возвращает ВСЕ нарушения.
// Пустой результат - параметры корректны.
func ValidateCreateParams(title string, lang i18n.Lang, cur Currency, separator string) []Violation {
	var res []Violation
	if strings.TrimSpace(title) == "" {
		res = append(res, Violation{Field: FieldTitle, Key: KeyTitleRequired, Message: "database title is empty"})
	}
	langOK := i18n.Exists(lang)
	if !langOK {
		res = append(res, Violation{Field: FieldLanguage, Key: KeyLanguageUnknown,
			Message: fmt.Sprintf("unknown language %q", lang)})
	}
	res = append(res, currencyViolations(cur)...)
	if langOK {
		if v, ok := nameConflict(lang, cur); ok {
			res = append(res, v)
		}
	}
	return append(res, separatorViolations(separator)...)
}

// nameConflict ищет встроенную валюту ISO с другим кодом, но тем же названием на языке БД.
func nameConflict(lang i18n.Lang, cur Currency) (Violation, bool) {
	if strings.TrimSpace(cur.Name) == "" {
		return Violation{}, false
	}
	for _, c := range ISOCurrencies(lang) {
		if c.ID != cur.ID && c.Name == cur.Name {
			return Violation{Field: FieldCurrencyName, Key: KeyNameConflict, Params: map[string]string{"id": string(c.ID)},
				Message: fmt.Sprintf("currency name %q is already used by currency %s", cur.Name, c.ID)}, true
		}
	}
	return Violation{}, false
}

// currencyViolations возвращает нарушения самой валюты (без сравнения со справочником).
func currencyViolations(c Currency) []Violation {
	var res []Violation
	if !currencyIDRe.MatchString(string(c.ID)) {
		res = append(res, Violation{Field: FieldCurrencyID, Key: KeyCodeInvalid,
			Message: fmt.Sprintf("invalid currency id %q", c.ID)})
	}
	switch {
	case strings.TrimSpace(c.Name) == "":
		res = append(res, Violation{Field: FieldCurrencyName, Key: KeyNameRequired, Message: "currency name is empty"})
	case strings.TrimSpace(c.Name) != c.Name:
		res = append(res, Violation{Field: FieldCurrencyName, Key: KeyNameRequired,
			Message: "currency name has leading or trailing spaces"})
	}
	switch {
	case strings.TrimSpace(c.Symbol) != c.Symbol:
		res = append(res, Violation{Field: FieldCurrencySymbol, Key: KeySymbolInvalid,
			Message: "currency symbol has leading or trailing spaces"})
	case utf8.RuneCountInString(c.Symbol) > maxSymbolRunes:
		res = append(res, Violation{Field: FieldCurrencySymbol, Key: KeySymbolInvalid,
			Message: fmt.Sprintf("currency symbol is longer than %d characters", maxSymbolRunes)})
	}
	if !c.Denom.Valid() {
		res = append(res, Violation{Field: FieldCurrencyDenom, Key: KeyDenomInvalid,
			Message: fmt.Sprintf("invalid currency denom %d", c.Denom)})
	}
	return res
}

// separatorViolations проверяет разделитель для отображения кодов.
func separatorViolations(sep string) []Violation {
	var msg string
	r, _ := utf8.DecodeRuneInString(sep)
	switch {
	case utf8.RuneCountInString(sep) != 1:
		msg = "separator must be exactly one character"
	case sep == FullCodeSeparator:
		msg = "separator must not be the full code separator"
	case unicode.IsLetter(r), unicode.IsDigit(r), unicode.IsSpace(r):
		msg = "separator must not be a letter, digit or whitespace"
	default:
		return nil
	}
	return []Violation{{Field: FieldSeparator, Key: KeySeparatorInvalid, Message: msg}}
}

// violationError - ошибка с текстом нарушения.
type violationError struct{ msg string }

// Error реализует интерфейс error.
func (e violationError) Error() string { return e.msg }

// firstViolation возвращает первое нарушение как ошибку или nil.
func firstViolation(vs []Violation) error {
	if len(vs) == 0 {
		return nil
	}
	return violationError{msg: vs[0].Message}
}
