package ledger

import (
	"fmt"
	"strconv"
	"strings"
)

// CostMethod - способ оценки номенклатуры (cost_method.id, item_group.cost_method_id). Задается группой с наследованием: пустое
// собственное значение - значение ближайшего предка; без заданного у предков действует CostAverage.
type CostMethod string

const (
	// CostAverage - средняя стоимость.
	CostAverage CostMethod = "average"
	// CostFIFO - партионный учет FIFO.
	CostFIFO CostMethod = "fifo"
)

// CostMethods возвращает все способы оценки в порядке показа (sort_order).
func CostMethods() []CostMethod { return []CostMethod{CostAverage, CostFIFO} }

// NameKey возвращает ключ i18n названия способа оценки (строка cost_method на языке БД).
func (m CostMethod) NameKey() string { return "cost_method." + string(m) }

// Поле, параметры и ключи нарушений способа оценки.
const (
	// FieldItemGroupCostMethod - поле нарушений способа оценки группы.
	FieldItemGroupCostMethod = "cost_method_id"
	// ParamItems - параметр нарушения: названия первых затронутых номенклатур через запятую.
	ParamItems = "items"

	// KeyItemGroupCostMethodInvalid - недопустимое значение способа оценки группы.
	KeyItemGroupCostMethodInvalid = "error.item_group_cost_method_invalid"
	// KeyItemCostMethodLocked - изменение меняет действующий способ оценки номенклатуры с остатками или проведенными
	// строками по складам.
	KeyItemCostMethodLocked = "error.item_cost_method_locked"
)

// costMethodLockedNames - сколько названий номенклатуры показывать в нарушении KeyItemCostMethodLocked.
const costMethodLockedNames = 3

// Valid сообщает, что способ - одно из известных значений (без пустого).
func (m CostMethod) Valid() bool { return m == CostAverage || m == CostFIFO }

// ValidOwn сообщает, что значение допустимо как собственное значение группы: пустое (наследовать) или известное.
func (m CostMethod) ValidOwn() bool { return m == "" || m.Valid() }

// DBValue возвращает значение столбца item_group.cost_method_id: пустое - NULL.
func (m CostMethod) DBValue() any {
	if m == "" {
		return nil
	}
	return string(m)
}

// ItemGroupCostMethodInvalid создает нарушение "недопустимое значение способа оценки группы".
func ItemGroupCostMethodInvalid(m CostMethod) Violation {
	return Violation{Field: FieldItemGroupCostMethod, Key: KeyItemGroupCostMethodInvalid,
		Message: fmt.Sprintf("invalid cost method %q", string(m))}
}

// ItemCostMethodLocked создает нарушение "изменение меняет действующий способ оценки номенклатуры с остатками или
// проведенными строками по складам". field - измененное поле; names - названия затронутых номенклатур (в параметр
// попадают первые несколько, число - всех).
func ItemCostMethodLocked(field string, names []string) Violation {
	shown := names
	if len(shown) > costMethodLockedNames {
		shown = append(shown[:costMethodLockedNames:costMethodLockedNames], "…")
	}
	return Violation{Field: field, Key: KeyItemCostMethodLocked,
		Params: map[string]string{ParamCount: strconv.Itoa(len(names)), ParamItems: strings.Join(shown, ", ")},
		Message: fmt.Sprintf("cost method of %d item(s) with stock or posted location lines cannot change: %s",
			len(names), strings.Join(shown, ", "))}
}
