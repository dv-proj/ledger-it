package ledger

import (
	"errors"
	"strings"
)

// KindID - вид счёта.
type KindID string

// Виды счетов.
const (
	KindAssets      KindID = "assets"
	KindLiabilities KindID = "liabilities"
	KindEquity      KindID = "equity"
	KindIncome      KindID = "income"
	KindExpenses    KindID = "expenses"
)

// Kinds возвращает виды счетов в порядке плана счетов.
func Kinds() []KindID {
	return []KindID{KindAssets, KindLiabilities, KindEquity, KindIncome, KindExpenses}
}

// NameKey возвращает ключ перевода названия вида.
func (k KindID) NameKey() string { return "ledger_kind." + string(k) }

// AccountCode - один сегмент кода счёта.
type AccountCode string

const (
	// FullCodeSeparator - внутренний разделитель сегментов полного кода.
	FullCodeSeparator = "~"
	// DefaultSeparator - разделитель по умолчанию при отображении.
	DefaultSeparator = ":"
)

// Validate проверяет сегмент кода.
func (c AccountCode) Validate() error {
	s := string(c)
	switch {
	case s == "":
		return errors.New("account code is empty")
	case strings.Contains(s, FullCodeSeparator):
		return errors.New("account code contains the full code separator")
	case strings.TrimSpace(s) != s:
		return errors.New("account code has leading or trailing spaces")
	}
	return nil
}

// FullCode склеивает сегменты во внутренний полный код.
func FullCode(segments ...AccountCode) string {
	parts := make([]string, len(segments))
	for i, s := range segments {
		parts[i] = string(s)
	}
	return strings.Join(parts, FullCodeSeparator)
}

// ValidateSeparator проверяет разделитель для отображения кодов.
func ValidateSeparator(sep string) error { return firstViolation(separatorViolations(sep)) }
