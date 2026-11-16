package ledger

import (
	"fmt"
	"strconv"
	"time"
)

// Пути полей и ключи переводов нарушений курса валют.
const (
	FieldRateDateTime     = "date_time"
	FieldRateFromCurrency = "from_currency_id"
	FieldRateToCurrency   = "to_currency_id"
	FieldRateFromAmount   = "from_amount"
	FieldRateToAmount     = "to_amount"

	KeyRateDateInvalid     = "error.rate_date_invalid"
	KeyRateCurrencyUnknown = "error.rate_currency_unknown"
	KeyRateCurrencySame    = "error.rate_currency_same"
	KeyRateAmountInvalid   = "error.rate_amount_invalid"
	KeyRateDuplicate       = "error.rate_duplicate"
)

// rateDateTimeLayout - формат date_time курса: целое YYYYMMDDhhmmss (UTC).
const rateDateTimeLayout = "20060102150405"

// RateID - идентификатор курса валют.
type RateID int64

// ExchangeRateInput - значения курса при создании и изменении (до нормализации).
// Курс: FromAmount единиц валюты From в обмен на ToAmount единиц валюты To.
type ExchangeRateInput struct {
	// DateTime - дата и время в UTC, целое YYYYMMDDhhmmss.
	DateTime   int64
	From, To   CurrencyID
	FromAmount Amount
	ToAmount   Amount
}

// ExchangeRate - сохраненный курс: валюты в порядке From < To, суммы сокращены на общий делитель.
type ExchangeRate struct {
	ID         RateID
	DateTime   int64
	From, To   Currency
	FromAmount Amount
	ToAmount   Amount
}

// RateFilter - фильтр списка курсов.
type RateFilter struct {
	// DateFrom и DateTo - границы date_time включительно; 0 - без ограничения.
	DateFrom, DateTo int64
	// Currency - валюта, участвующая с любой стороны; пусто - любая.
	Currency CurrencyID
}

// Normalize приводит курс к каноническому виду: если From > To, валюты и суммы меняются местами,
// затем обе суммы делятся на их наибольший общий делитель. Суммы, не превышающие нуля,
// не сокращаются (такой курс не пройдет проверку).
func (in ExchangeRateInput) Normalize() ExchangeRateInput {
	if in.From > in.To {
		in.From, in.To = in.To, in.From
		in.FromAmount, in.ToAmount = in.ToAmount, in.FromAmount
	}
	if in.FromAmount > 0 && in.ToAmount > 0 {
		g := GCD(in.FromAmount, in.ToAmount)
		in.FromAmount /= g
		in.ToAmount /= g
	}
	return in
}

// GCD возвращает наибольший общий делитель положительных сумм (алгоритм Евклида).
func GCD(a, b Amount) Amount {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// ValidDateTime сообщает, что v - корректные дата и время UTC в формате YYYYMMDDhhmmss.
func ValidDateTime(v int64) bool {
	s := strconv.FormatInt(v, 10)
	if len(s) != len(rateDateTimeLayout) {
		return false
	}
	_, err := time.Parse(rateDateTimeLayout, s)
	return err == nil
}

// RateViolations проверяет значения курса, не обращаясь к БД: дату, различие валют и суммы.
// Существование валют и дубликаты проверяет слой БД. Возвращает все нарушения.
func (in ExchangeRateInput) RateViolations() []Violation {
	var res []Violation
	if !ValidDateTime(in.DateTime) {
		res = append(res, Violation{Field: FieldRateDateTime, Key: KeyRateDateInvalid,
			Message: fmt.Sprintf("invalid date-time %d, want YYYYMMDDhhmmss", in.DateTime)})
	}
	if in.From == in.To {
		res = append(res, Violation{Field: FieldRateToCurrency, Key: KeyRateCurrencySame,
			Message: fmt.Sprintf("exchange rate currencies must differ, got %q twice", in.From)})
	}
	if in.FromAmount <= 0 {
		res = append(res, Violation{Field: FieldRateFromAmount, Key: KeyRateAmountInvalid,
			Message: fmt.Sprintf("invalid from amount %d, must be greater than zero", in.FromAmount)})
	}
	if in.ToAmount <= 0 {
		res = append(res, Violation{Field: FieldRateToAmount, Key: KeyRateAmountInvalid,
			Message: fmt.Sprintf("invalid to amount %d, must be greater than zero", in.ToAmount)})
	}
	return res
}

// UnknownRateCurrency создает нарушение "валюты нет в справочнике БД" для поля field.
func UnknownRateCurrency(field string, id CurrencyID) Violation {
	return Violation{Field: field, Key: KeyRateCurrencyUnknown, Params: map[string]string{"id": string(id)},
		Message: fmt.Sprintf("unknown currency %q", id)}
}

// DuplicateRate создает нарушение "курс на это время для этой пары уже есть".
func DuplicateRate(in ExchangeRateInput) Violation {
	return Violation{Field: FieldRateDateTime, Key: KeyRateDuplicate,
		Message: fmt.Sprintf("exchange rate %s/%s at %d already exists", in.From, in.To, in.DateTime)}
}
