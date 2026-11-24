package ledger

import (
	"fmt"
	"strconv"
	"strings"
)

// Пути полей и ключи переводов нарушений создания, изменения и удаления группы номенклатуры.
const (
	FieldItemGroupParent = "parent_id"
	FieldItemGroupCode   = "code"
	FieldItemGroupName   = "name"
	// FieldItemGroupID - поле нарушений удаления группы.
	FieldItemGroupID = "id"
	// FieldItemGroupDefaultAccount - поле нарушений счета учета по умолчанию.
	FieldItemGroupDefaultAccount = "default_account_id"

	KeyItemGroupCodeInvalid   = "error.item_group_code_invalid"
	KeyItemGroupCodeDuplicate = "error.item_group_code_duplicate"
	KeyItemGroupNameRequired  = "error.item_group_name_required"
	KeyItemGroupParentUnknown = "error.item_group_parent_unknown"
	KeyItemGroupParentCycle   = "error.item_group_parent_cycle"
	KeyItemGroupHasChildren   = "error.item_group_has_children"
	KeyItemGroupHasItems      = "error.item_group_has_items"
	// KeyItemGroupDefaultAccountUnknown - счета учета по умолчанию нет в справочнике.
	KeyItemGroupDefaultAccountUnknown = "error.item_group_default_account_unknown"
	// KeyItemGroupDefaultAccountInvalid - счет учета по умолчанию виртуальный или торговый.
	KeyItemGroupDefaultAccountInvalid = "error.item_group_default_account_invalid"
)

// ItemGroupID - идентификатор группы номенклатуры (item_group.id).
type ItemGroupID int64

// ItemGroupCode - один сегмент кода группы номенклатуры; правила те же, что у кода счета.
type ItemGroupCode string

// Validate проверяет сегмент кода.
func (c ItemGroupCode) Validate() error { return validateCodeSegment("item group", string(c)) }

// ItemGroupFullCode склеивает сегменты во внутренний полный код.
func ItemGroupFullCode(segments ...ItemGroupCode) string {
	parts := make([]string, len(segments))
	for i, s := range segments {
		parts[i] = string(s)
	}
	return strings.Join(parts, FullCodeSeparator)
}

// ItemGroupRow - строка таблицы групп номенклатуры (вложенные множества).
type ItemGroupRow struct {
	ID       ItemGroupID
	Lft, Rgt int64
	// Level - глубина вложенности: 0 у групп верхнего уровня.
	Level int32
	Code  ItemGroupCode
	// FullCode - коды предков и самой группы через FullCodeSeparator.
	FullCode string
	Name     string
	// HasItems - в группе (непосредственно) есть номенклатура.
	HasItems bool
	// DefaultAccount - собственный счет учета по умолчанию; нулевой ID - не задан.
	DefaultAccount AccountRef
	// DefaultAccountEffective - действующий счет: собственный либо ближайшей группы-предка с заданным; нулевой ID - нет.
	DefaultAccountEffective AccountRef
}

// ItemGroup - группа номенклатуры в дереве с вычисленным родителем.
type ItemGroup struct {
	ItemGroupRow
	// ParentID - ближайший предок; 0 у групп верхнего уровня.
	ParentID    ItemGroupID
	HasChildren bool
}

// BuildItemGroupTree вычисляет родителя и признак наличия потомков у строк, упорядоченных по lft.
func BuildItemGroupTree(rows []ItemGroupRow) []ItemGroup {
	parents := treeParents(len(rows), func(i int) int64 { return rows[i].Lft }, func(i int) int64 { return rows[i].Rgt })
	res := make([]ItemGroup, len(rows))
	for i, r := range rows {
		res[i] = ItemGroup{ItemGroupRow: r, HasChildren: r.Rgt-r.Lft > 1}
		if parents[i] >= 0 {
			res[i].ParentID = rows[parents[i]].ID
		}
	}
	return res
}

// ItemGroupInput - значения группы номенклатуры при создании и изменении.
type ItemGroupInput struct {
	// Parent - родитель; 0 - группа верхнего уровня.
	Parent ItemGroupID
	Code   ItemGroupCode
	Name   string
	// DefaultAccount - счет учета по умолчанию (не виртуальный и не торговый); 0 - не задан.
	DefaultAccount AccountID
}

// ItemGroupInputViolations проверяет значения группы, не требующие БД: сегмент кода и название.
func ItemGroupInputViolations(in ItemGroupInput) []Violation {
	var vs []Violation
	if in.Code.Validate() != nil {
		vs = append(vs, ItemGroupCodeInvalid(in.Code))
	}
	if strings.TrimSpace(in.Name) == "" {
		vs = append(vs, Violation{Field: FieldItemGroupName, Key: KeyItemGroupNameRequired, Message: "item group name is empty"})
	}
	return vs
}

// ItemGroupCodeInvalid создает нарушение "сегмент кода пуст, содержит '~' или краевые пробелы".
func ItemGroupCodeInvalid(code ItemGroupCode) Violation {
	return Violation{Field: FieldItemGroupCode, Key: KeyItemGroupCodeInvalid,
		Message: fmt.Sprintf("item group code %q is invalid: %v", string(code), code.Validate())}
}

// ItemGroupCodeDuplicate создает нарушение "полный код уже занят другой группой". Field - поле, изменение
// которого привело к конфликту (код или родитель).
func ItemGroupCodeDuplicate(field, fullCode string) Violation {
	return Violation{Field: field, Key: KeyItemGroupCodeDuplicate, Params: map[string]string{ParamFullCode: fullCode},
		Message: fmt.Sprintf("item group with full code %q already exists", fullCode)}
}

// ItemGroupParentUnknown создает нарушение "родителя нет".
func ItemGroupParentUnknown(id ItemGroupID) Violation {
	return Violation{Field: FieldItemGroupParent, Key: KeyItemGroupParentUnknown,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("parent item group %d does not exist", id)}
}

// ItemGroupParentCycle создает нарушение "родитель - сама группа или ее потомок".
func ItemGroupParentCycle(id, parent ItemGroupID) Violation {
	return Violation{Field: FieldItemGroupParent, Key: KeyItemGroupParentCycle,
		Message: fmt.Sprintf("item group %d cannot be moved under its own subtree (item group %d)", id, parent)}
}

// ItemGroupHasChildren создает нарушение "у группы есть подгруппы, удалить нельзя".
func ItemGroupHasChildren(id ItemGroupID) Violation {
	return Violation{Field: FieldItemGroupID, Key: KeyItemGroupHasChildren,
		Message: fmt.Sprintf("item group %d has children", id)}
}

// ItemGroupHasItems создает нарушение "в группе есть номенклатура, удалить нельзя".
func ItemGroupHasItems(id ItemGroupID) Violation {
	return Violation{Field: FieldItemGroupID, Key: KeyItemGroupHasItems,
		Message: fmt.Sprintf("item group %d has items", id)}
}

// ItemGroupDefaultAccountUnknown создает нарушение "счета учета по умолчанию нет в справочнике".
func ItemGroupDefaultAccountUnknown(id AccountID) Violation {
	return Violation{Field: FieldItemGroupDefaultAccount, Key: KeyItemGroupDefaultAccountUnknown,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("default account %d does not exist", id)}
}

// ItemGroupDefaultAccountInvalid создает нарушение "счет учета по умолчанию виртуальный или торговый".
func ItemGroupDefaultAccountInvalid(id AccountID) Violation {
	return Violation{Field: FieldItemGroupDefaultAccount, Key: KeyItemGroupDefaultAccountInvalid,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("default account %d is virtual or trading", id)}
}
