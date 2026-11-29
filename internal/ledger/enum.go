package ledger

import (
	"errors"
	"fmt"
	"strconv"
)

// Ключи переводов и параметры нарушений правки перечислений.
const (
	KeyEnumLabelRequired      = "error.enum_label_required"
	KeyEnumLabelDuplicate     = "error.enum_label_duplicate"
	KeyEnumSortOrderDuplicate = "error.enum_sort_order_duplicate"

	ParamEnumLabel     = "label"
	ParamEnumSortOrder = "sort_order"
)

// ErrUnknownEnum - неизвестный код перечисления.
var ErrUnknownEnum = errors.New("unknown enum")

// ErrEnumItemNotFound - в перечислении нет строки с заданным id.
var ErrEnumItemNotFound = errors.New("enum item not found")

// EnumCode - код перечисления (имя таблицы-перечисления: "account_kind", "item_type" и т. п.).
type EnumCode string

// EnumItemID - код строки перечисления (первичный ключ таблицы).
type EnumItemID string

// EnumItem - строка перечисления: название на языке БД и порядок показа.
type EnumItem struct {
	ID        EnumItemID
	Label     string
	SortOrder int64
}

// enumItemField возвращает путь к полю строки index запроса правки: "items[<index>].<field>".
func enumItemField(index int, field string) string {
	return fmt.Sprintf("items[%d].%s", index, field)
}

// EnumLabelRequired создает нарушение "пустое название" для строки index запроса.
func EnumLabelRequired(index int, id EnumItemID) Violation {
	return Violation{Field: enumItemField(index, ParamEnumLabel), Key: KeyEnumLabelRequired,
		Message: fmt.Sprintf("enum item %q label is empty", id)}
}

// EnumLabelDuplicate создает нарушение "название занято другой строкой" для строки index запроса.
func EnumLabelDuplicate(index int, label string) Violation {
	return Violation{Field: enumItemField(index, ParamEnumLabel), Key: KeyEnumLabelDuplicate,
		Params:  map[string]string{ParamEnumLabel: label},
		Message: fmt.Sprintf("enum item with label %q already exists", label)}
}

// EnumSortOrderDuplicate создает нарушение "порядок показа занят другой строкой" для строки index запроса.
func EnumSortOrderDuplicate(index int, sortOrder int64) Violation {
	return Violation{Field: enumItemField(index, ParamEnumSortOrder), Key: KeyEnumSortOrderDuplicate,
		Params:  map[string]string{ParamEnumSortOrder: strconv.FormatInt(sortOrder, 10)},
		Message: fmt.Sprintf("enum item with sort order %d already exists", sortOrder)}
}
