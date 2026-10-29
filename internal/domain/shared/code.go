package shared

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxCodeLen — максимальная длина кода элемента (в символах).
const MaxCodeLen = 64

// CodeDelimiter — разделитель кодов в хранимом полном коде.
const CodeDelimiter = "|"

type (
	// Code — код элемента справочника.
	Code string
	// FullCode — коды от корня через '|'.
	FullCode string
	// Separator — разделитель отображения (один символ).
	Separator string
)

// NewCode проверяет код: непустой, без пробельных символов по краям, ≤ 64 символов, без '|'.
func NewCode(s string) (Code, error) {
	switch {
	case s == "":
		return "", InvalidCode("code is empty").Reason("CODE_EMPTY")
	case strings.TrimSpace(s) != s:
		return "", InvalidCode("code has leading or trailing whitespace").Reason("CODE_HAS_PADDING")
	case utf8.RuneCountInString(s) > MaxCodeLen:
		return "", InvalidCode("code is longer than %d characters", MaxCodeLen).Reason("CODE_TOO_LONG").With("max", MaxCodeLen)
	case strings.Contains(s, CodeDelimiter):
		return "", InvalidCode("code contains %q", CodeDelimiter).Reason("CODE_HAS_DELIMITER").With("delimiter", CodeDelimiter)
	}
	return Code(s), nil
}

// ValidateFor проверяет код для счёта: дополнительно без текущего разделителя отображения.
func (c Code) ValidateFor(sep Separator) error {
	if _, err := NewCode(string(c)); err != nil {
		return err
	}
	if sep != "" && strings.Contains(string(c), string(sep)) {
		return InvalidCode("code contains the display separator %q", string(sep)).Reason("CODE_HAS_SEPARATOR").With("separator", string(sep))
	}
	return nil
}

// NewSeparator проверяет разделитель: ровно один символ, не '|', не пробельный.
func NewSeparator(s string) (Separator, error) {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 || n != len(s) || r == utf8.RuneError {
		return "", InvalidSeparator("separator must be exactly one character").Reason("SEPARATOR_NOT_ONE_CHAR")
	}
	if s == CodeDelimiter {
		return "", InvalidSeparator("separator must not be %q", CodeDelimiter).Reason("SEPARATOR_IS_DELIMITER").With("delimiter", CodeDelimiter)
	}
	if unicode.IsSpace(r) {
		return "", InvalidSeparator("separator must not be whitespace").Reason("SEPARATOR_IS_SPACE")
	}
	return Separator(s), nil
}

// Append добавляет код к полному коду.
func (f FullCode) Append(c Code) FullCode {
	if f == "" {
		return FullCode(c)
	}
	return f + CodeDelimiter + FullCode(c)
}

// Parent возвращает полный код родителя ("" для корня).
func (f FullCode) Parent() FullCode {
	if i := strings.LastIndex(string(f), CodeDelimiter); i >= 0 {
		return f[:i]
	}
	return ""
}

// Codes разбивает полный код на коды от корня.
func (f FullCode) Codes() []Code {
	if f == "" {
		return nil
	}
	parts := strings.Split(string(f), CodeDelimiter)
	res := make([]Code, len(parts))
	for i, p := range parts {
		res[i] = Code(p)
	}
	return res
}

// Last возвращает последний код (код самого элемента).
func (f FullCode) Last() Code {
	cs := f.Codes()
	if len(cs) == 0 {
		return ""
	}
	return cs[len(cs)-1]
}

// Display заменяет '|' на разделитель отображения.
func (f FullCode) Display(sep Separator) DisplayCode {
	return DisplayCode(strings.ReplaceAll(string(f), CodeDelimiter, string(sep)))
}

// ParseDisplayCode принимает хранимую форму (A|B) или форму отображения (A:B) и возвращает хранимую.
func ParseDisplayCode(s string, sep Separator) (FullCode, error) {
	if s == "" {
		return "", InvalidCode("code is empty").Reason("CODE_EMPTY")
	}
	if sep != "" && sep != CodeDelimiter {
		s = strings.ReplaceAll(s, string(sep), CodeDelimiter)
	}
	for _, p := range strings.Split(s, CodeDelimiter) {
		if _, err := NewCode(p); err != nil {
			return "", err
		}
	}
	return FullCode(s), nil
}
