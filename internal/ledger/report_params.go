package ledger

import (
	"errors"
	"fmt"
)

// ReportParams - сохраняемые параметры отчета: плоский набор "ключ = значение". Значения - коды, а не
// представление: id числами, даты числами YYYYMMDD или YYYYMMDDhhmmss, флаги - bool, перечисления - строковые коды.
// Допустимые типы значений: string, bool, float64 (числа JSON), nil.
type ReportParams map[string]any

// ErrInvalidReportParams - неверный идентификатор отчета или параметры.
var ErrInvalidReportParams = errors.New("invalid report params")

// ValidateReportParams проверяет идентификатор отчета и параметры: идентификатор и ключи непустые, значения скалярные.
func ValidateReportParams(report string, params ReportParams) error {
	if report == "" {
		return fmt.Errorf("%w: empty report id", ErrInvalidReportParams)
	}
	for k, v := range params {
		if k == "" {
			return fmt.Errorf("%w: empty key", ErrInvalidReportParams)
		}
		switch v.(type) {
		case nil, string, bool, float64:
		default:
			return fmt.Errorf("%w: value of %q is not a scalar (%T)", ErrInvalidReportParams, k, v)
		}
	}
	return nil
}
