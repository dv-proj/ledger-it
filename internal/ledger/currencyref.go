package ledger

import (
	"fmt"
	"strings"
)

// Поля нарушений справочника валют (валюта передается целиком, без префикса "currency.").
const (
	FieldRefCurrencyID     = "id"
	FieldRefCurrencySymbol = "symbol"
	FieldRefCurrencyName   = "name"
	FieldRefCurrencyDenom  = "denom"

	// KeyCurrencyUsed - код или точность валюты нельзя изменить (или валюту нельзя удалить),
	// пока на нее ссылаются другие таблицы БД; параметр {tables} - список таблиц через запятую.
	KeyCurrencyUsed = "error.currency_used"
	// KeyCurrencyIDDuplicate - валюта с таким кодом уже есть в БД; параметр {id} - код.
	KeyCurrencyIDDuplicate = "error.currency_id_duplicate"
)

// CurrencyRow - валюта справочника БД и признак того, что на нее ссылаются другие таблицы.
type CurrencyRow struct {
	Currency Currency
	Used     bool
}

// CurrencyRefViolations проверяет значения валюты справочника без обращения к БД и возвращает все нарушения
// в полях "id", "symbol", "name", "denom". Уникальность кода и названия проверяет слой БД.
func CurrencyRefViolations(c Currency) []Violation {
	vs := currencyViolations(c)
	for i := range vs {
		vs[i].Field = strings.TrimPrefix(vs[i].Field, "currency.")
	}
	return vs
}

// DuplicateCurrencyName создает нарушение "название уже занято валютой other".
func DuplicateCurrencyName(name string, other CurrencyID) Violation {
	return Violation{Field: FieldRefCurrencyName, Key: KeyNameConflict, Params: map[string]string{"id": string(other)},
		Message: fmt.Sprintf("currency name %q is already used by currency %s", name, other)}
}

// DuplicateCurrencyID создает нарушение "валюта с таким кодом уже есть".
func DuplicateCurrencyID(id CurrencyID) Violation {
	return Violation{Field: FieldRefCurrencyID, Key: KeyCurrencyIDDuplicate, Params: map[string]string{"id": string(id)},
		Message: fmt.Sprintf("currency %s already exists", id)}
}

// CurrencyUsed создает нарушение "валюта используется": field - "id" или "denom", tables - таблицы,
// в которых есть ссылки на валюту.
func CurrencyUsed(field string, id CurrencyID, tables []string) Violation {
	list := strings.Join(tables, ", ")
	return Violation{Field: field, Key: KeyCurrencyUsed, Params: map[string]string{"tables": list},
		Message: fmt.Sprintf("currency %s is used by: %s", id, list)}
}
