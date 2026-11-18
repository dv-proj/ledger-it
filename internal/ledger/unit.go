package ledger

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Пути полей и ключи переводов нарушений единиц измерения.
const (
	FieldUnitCode  = "code"
	FieldUnitName  = "name"
	FieldUnitDenom = "denom"
	// FieldUnitID - поле нарушений удаления единицы измерения.
	FieldUnitID = "id"

	KeyUnitCodeInvalid   = "error.unit_code_invalid"
	KeyUnitCodeDuplicate = "error.unit_code_duplicate"
	KeyUnitNameRequired  = "error.unit_name_required"
	KeyUnitNameDuplicate = "error.unit_name_duplicate"
	KeyUnitDenomInvalid  = "error.unit_denom_invalid"
	// KeyUnitUsed - код или точность единицы нельзя изменить (или единицу нельзя удалить), пока на нее
	// ссылается номенклатура.
	KeyUnitUsed = "error.unit_used"
)

// MaxUnitDenom - наибольшая точность единицы измерения (значение должно помещаться в int32 протокола).
const MaxUnitDenom = math.MaxInt32

// UnitID - идентификатор единицы измерения (unit.id).
type UnitID int64

// Unit - единица измерения. Denom - число минимальных единиц в одной целой (1000 у килограмма - граммы).
type Unit struct {
	ID    UnitID
	Code  string
	Name  string
	Denom Denom
	// Used - на единицу ссылается номенклатура.
	Used bool
}

// UnitInput - значения единицы измерения при создании и изменении.
type UnitInput struct {
	Code  string
	Name  string
	Denom Denom
}

// UnitDefault - единица измерения, добавляемая в новую БД; название берется по ключу перевода.
type UnitDefault struct {
	Code    string
	NameKey string
	Denom   Denom
}

// DefaultUnits возвращает единицы измерения новой БД (коды не зависят от языка).
func DefaultUnits() []UnitDefault {
	return []UnitDefault{
		{Code: "pcs", NameKey: "unit.pcs", Denom: 1},
		{Code: "kg", NameKey: "unit.kg", Denom: 1000},
		{Code: "l", NameKey: "unit.l", Denom: 1000},
		{Code: "h", NameKey: "unit.h", Denom: 100},
	}
}

// UnitInputViolations проверяет значения единицы измерения, не требующие БД: код, название и точность.
func UnitInputViolations(in UnitInput) []Violation {
	var vs []Violation
	if err := validateTrimmedCode("unit", in.Code, false); err != nil {
		vs = append(vs, Violation{Field: FieldUnitCode, Key: KeyUnitCodeInvalid,
			Message: fmt.Sprintf("unit code %q is invalid: %v", in.Code, err)})
	}
	if strings.TrimSpace(in.Name) == "" {
		vs = append(vs, Violation{Field: FieldUnitName, Key: KeyUnitNameRequired, Message: "unit name is empty"})
	}
	if in.Denom < 1 || in.Denom > MaxUnitDenom {
		vs = append(vs, Violation{Field: FieldUnitDenom, Key: KeyUnitDenomInvalid,
			Message: fmt.Sprintf("unit denom %d must be between 1 and %d", in.Denom, MaxUnitDenom)})
	}
	return vs
}

// UnitCodeDuplicate создает нарушение "код уже занят другой единицей".
func UnitCodeDuplicate(code string) Violation {
	return Violation{Field: FieldUnitCode, Key: KeyUnitCodeDuplicate, Params: map[string]string{"code": code},
		Message: fmt.Sprintf("unit with code %q already exists", code)}
}

// UnitNameDuplicate создает нарушение "название уже занято другой единицей".
func UnitNameDuplicate(name string) Violation {
	return Violation{Field: FieldUnitName, Key: KeyUnitNameDuplicate, Params: map[string]string{ParamName: name},
		Message: fmt.Sprintf("unit with name %q already exists", name)}
}

// UnitUsed создает нарушение "единица используется номенклатурой": field - "code", "denom" (изменение) или
// "id" (удаление); count - число номенклатуры с этой единицей.
func UnitUsed(field string, id UnitID, count int64) Violation {
	return Violation{Field: field, Key: KeyUnitUsed, Params: map[string]string{"count": strconv.FormatInt(count, 10)},
		Message: fmt.Sprintf("unit %d is used by %d items", id, count)}
}
