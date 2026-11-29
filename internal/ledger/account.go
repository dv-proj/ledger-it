package ledger

import (
	"fmt"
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
	// KindTrading - торговые счета: группа торговых счетов верхнего уровня и счета валют под ней.
	KindTrading KindID = "trading"
)

// Kinds возвращает виды счетов в порядке плана счетов.
func Kinds() []KindID {
	return []KindID{KindAssets, KindLiabilities, KindEquity, KindIncome, KindExpenses, KindTrading}
}

// Kind - вид счета с названием на языке БД.
type Kind struct {
	ID   KindID
	Name string
	// InvertSign - остатки счетов вида показываются с обратным знаком. Остатки в БД и API всегда в учетном
	// знаке (дебет +, кредит -): инверсия - только отображение.
	InvertSign bool
}

// InvertSign сообщает, что остатки счетов вида показываются с обратным знаком (пассивы, капитал, доходы).
func (k KindID) InvertSign() bool {
	switch k {
	case KindLiabilities, KindEquity, KindIncome:
		return true
	}
	return false
}

// NameKey возвращает ключ перевода названия вида.
func (k KindID) NameKey() string { return "account_kind." + string(k) }

// AccountCode - один сегмент кода счёта.
type AccountCode string

const (
	// FullCodeSeparator - внутренний разделитель сегментов полного кода.
	FullCodeSeparator = "~"
	// DefaultSeparator - разделитель по умолчанию при отображении.
	DefaultSeparator = ":"
)

// Validate проверяет сегмент кода.
func (c AccountCode) Validate() error { return validateCodeSegment("account", string(c)) }

// validateCodeSegment проверяет сегмент кода сущности what: он непуст, без разделителя полного кода и
// без краевых пробелов. Правила общие для счетов и наборов аналитик.
func validateCodeSegment(what, s string) error {
	switch {
	case s == "":
		return fmt.Errorf("%s code is empty", what)
	case strings.Contains(s, FullCodeSeparator):
		return fmt.Errorf("%s code contains the full code separator", what)
	case strings.TrimSpace(s) != s:
		return fmt.Errorf("%s code has leading or trailing spaces", what)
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
