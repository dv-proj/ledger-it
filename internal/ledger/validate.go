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
	FieldCodeSeparator  = "code_separator"
	FieldDateFormat     = "date_format"
	FieldTimeFormat     = "time_format"
	FieldDecimalSep     = "decimal_separator"
	// FieldDefaultCurrency - поле только настроек БД (в параметрах создания валюта передается целиком).
	FieldDefaultCurrency = "default_currency_id"

	KeyTitleRequired    = "dialog.create_db.error.title_required"
	KeyLanguageUnknown  = "dialog.create_db.error.language_unknown"
	KeyCodeInvalid      = "dialog.create_db.error.code_invalid"
	KeySymbolInvalid    = "dialog.create_db.error.symbol_invalid"
	KeyNameRequired     = "dialog.create_db.error.name_required"
	KeyNameConflict     = "dialog.create_db.error.name_conflict"
	KeyDenomInvalid     = "dialog.create_db.error.denom_invalid"
	KeySeparatorInvalid = "dialog.create_db.error.separator_invalid"

	KeyDateFormatInvalid      = "error.date_format_invalid"
	KeyTimeFormatInvalid      = "error.time_format_invalid"
	KeyDecimalSepInvalid      = "error.decimal_separator_invalid"
	KeyDefaultCurrencyUnknown = "error.default_currency_unknown"
)

// Токены форматов даты и времени.
const (
	tokenYear   = "YYYY"
	tokenYear2  = "YY"
	tokenMonth  = "MM"
	tokenDay    = "DD"
	tokenHour   = "hh"
	tokenMinute = "mm"
	tokenSecond = "ss"
)

// Formats - форматы отображения данных БД.
type Formats struct {
	// CodeSeparator - разделитель кодов счетов при отображении.
	CodeSeparator string
	// DateFormat - формат даты: токены YYYY (или YY - две цифры года), MM, DD.
	DateFormat string
	// TimeFormat - формат времени: токены hh, mm и необязательный ss.
	TimeFormat string
	// DecimalSeparator - разделитель дробной части числа.
	DecimalSeparator string
}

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
func ValidateCreateParams(title string, lang i18n.Lang, cur Currency, f Formats) []Violation {
	res := titleLanguageViolations(title, lang)
	res = append(res, currencyViolations(cur)...)
	if i18n.Exists(lang) {
		if v, ok := nameConflict(lang, cur); ok {
			res = append(res, v)
		}
	}
	return append(res, FormatViolations(f)...)
}

// ValidateSettings проверяет изменяемые настройки БД, не обращаясь к БД: название, язык и форматы.
// Существование валюты по умолчанию и конфликт разделителя кодов с кодами счетов проверяет слой БД.
func ValidateSettings(title string, lang i18n.Lang, f Formats) []Violation {
	return append(titleLanguageViolations(title, lang), FormatViolations(f)...)
}

// titleLanguageViolations проверяет название и язык БД.
func titleLanguageViolations(title string, lang i18n.Lang) []Violation {
	var res []Violation
	if strings.TrimSpace(title) == "" {
		res = append(res, Violation{Field: FieldTitle, Key: KeyTitleRequired, Message: "database title is empty"})
	}
	if !i18n.Exists(lang) {
		res = append(res, Violation{Field: FieldLanguage, Key: KeyLanguageUnknown,
			Message: fmt.Sprintf("unknown language %q", lang)})
	}
	return res
}

// FormatViolations проверяет форматы отображения: разделитель кодов, форматы даты и времени,
// разделитель дробной части.
func FormatViolations(f Formats) []Violation {
	res := separatorViolations(f.CodeSeparator)
	if msg := dateFormatProblem(f.DateFormat); msg != "" {
		res = append(res, Violation{Field: FieldDateFormat, Key: KeyDateFormatInvalid, Message: msg})
	}
	if msg := timeFormatProblem(f.TimeFormat); msg != "" {
		res = append(res, Violation{Field: FieldTimeFormat, Key: KeyTimeFormatInvalid, Message: msg})
	}
	if msg := decimalSeparatorProblem(f.DecimalSeparator); msg != "" {
		res = append(res, Violation{Field: FieldDecimalSep, Key: KeyDecimalSepInvalid, Message: msg})
	}
	return res
}

// dateFormatProblem возвращает описание нарушения формата даты или пустую строку.
// Год - ровно один из токенов YYYY или YY; YYYY проверяется первым, поэтому «YYYY» не читается как два «YY».
func dateFormatProblem(format string) string {
	if msg := layoutProblem("date format", format, []string{tokenMonth, tokenDay}, []string{tokenYear, tokenYear2}); msg != "" {
		return msg
	}
	if n := countTokens(format, tokenYear, tokenYear2, tokenMonth, tokenDay); n[tokenYear]+n[tokenYear2] != 1 {
		return fmt.Sprintf("date format must contain exactly one year token (%s or %s)", tokenYear, tokenYear2)
	}
	return ""
}

// timeFormatProblem возвращает описание нарушения формата времени или пустую строку.
func timeFormatProblem(format string) string {
	return layoutProblem("time format", format, []string{tokenHour, tokenMinute}, []string{tokenSecond})
}

// layoutProblem проверяет формат из токенов и разделителей: каждый обязательный токен встречается
// ровно один раз, необязательный - не более одного раза, остальные символы - не буквы и не цифры.
// Токены ищутся слева направо, поэтому лишняя буква (например, третья "M") - недопустимый символ.
func layoutProblem(name, format string, required, optional []string) string {
	all := append(append([]string(nil), required...), optional...)
	counts, bad := scanTokens(format, all)
	if bad != 0 {
		return fmt.Sprintf("%s has unexpected character %q", name, bad)
	}
	for _, tok := range required {
		if counts[tok] != 1 {
			return fmt.Sprintf("%s must contain %s exactly once", name, tok)
		}
	}
	for _, tok := range optional {
		if counts[tok] > 1 {
			return fmt.Sprintf("%s must contain %s at most once", name, tok)
		}
	}
	return ""
}

// scanTokens считает токены формата слева направо (раньше в списке - приоритетнее) и возвращает
// первый символ вне токенов, являющийся буквой или цифрой (0 - таких нет).
func scanTokens(format string, tokens []string) (map[string]int, rune) {
	counts := make(map[string]int, len(tokens))
	for i := 0; i < len(format); {
		if tok := tokenAt(format[i:], tokens); tok != "" {
			counts[tok]++
			i += len(tok)
			continue
		}
		r, size := utf8.DecodeRuneInString(format[i:])
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return counts, r
		}
		i += size
	}
	return counts, 0
}

// countTokens считает токены формата (без проверки остальных символов).
func countTokens(format string, tokens ...string) map[string]int {
	counts, _ := scanTokens(format, tokens)
	return counts
}

// FormatDate записывает дату ymd (YYYYMMDD) по формату даты БД (токены YYYY, YY, MM, DD; остальные символы - как
// есть). Для текста нарушений: интерфейс подставляет параметры в перевод без преобразования.
func FormatDate(ymd int64, format string) string {
	parts := map[string]string{
		tokenYear:  fmt.Sprintf("%04d", ymd/10000),
		tokenYear2: fmt.Sprintf("%02d", ymd/10000%100),
		tokenMonth: fmt.Sprintf("%02d", ymd/100%100),
		tokenDay:   fmt.Sprintf("%02d", ymd%100),
	}
	tokens := []string{tokenYear, tokenYear2, tokenMonth, tokenDay}
	var b strings.Builder
	for i := 0; i < len(format); {
		if tok := tokenAt(format[i:], tokens); tok != "" {
			b.WriteString(parts[tok])
			i += len(tok)
			continue
		}
		_, size := utf8.DecodeRuneInString(format[i:])
		b.WriteString(format[i : i+size])
		i += size
	}
	return b.String()
}

// tokenAt возвращает токен, с которого начинается s, или пустую строку.
func tokenAt(s string, tokens []string) string {
	for _, tok := range tokens {
		if strings.HasPrefix(s, tok) {
			return tok
		}
	}
	return ""
}

// decimalSeparatorProblem возвращает описание нарушения разделителя дробной части или пустую строку.
func decimalSeparatorProblem(sep string) string {
	r, _ := utf8.DecodeRuneInString(sep)
	switch {
	case utf8.RuneCountInString(sep) != 1:
		return "decimal code separator must be exactly one character"
	case unicode.IsLetter(r), unicode.IsDigit(r):
		return "decimal separator must not be a letter or digit"
	}
	return ""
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
		msg = "code separator must be exactly one character"
	case sep == FullCodeSeparator:
		msg = "code separator must not be the full code separator \"~\""
	case unicode.IsLetter(r), unicode.IsDigit(r), unicode.IsSpace(r):
		msg = "code separator must not be a letter, digit or whitespace"
	default:
		return nil
	}
	return []Violation{{Field: FieldCodeSeparator, Key: KeySeparatorInvalid, Message: msg}}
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
