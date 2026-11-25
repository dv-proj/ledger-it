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
	// FieldItemGroupExpenseOnPurchase и FieldItemGroupExpenseAccount - поля нарушений признака "сразу в расход" и
	// счета расходов группы.
	FieldItemGroupExpenseOnPurchase = "expense_on_purchase"
	FieldItemGroupExpenseAccount    = "expense_account_id"
	// FieldItemGroupIncomeAccount - поле нарушений счета дохода группы.
	FieldItemGroupIncomeAccount = "income_account_id"
	// FieldItemGroupCostAccount - поле нарушений счета себестоимости продаж группы.
	FieldItemGroupCostAccount = "cost_account_id"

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
	// KeyItemGroupExpenseAccountUnknown - счета расходов группы нет в справочнике.
	KeyItemGroupExpenseAccountUnknown = "error.item_group_expense_account_unknown"
	// KeyItemGroupExpenseAccountInvalid - счет расходов группы виртуальный или торговый.
	KeyItemGroupExpenseAccountInvalid = "error.item_group_expense_account_invalid"
	// KeyItemGroupIncomeAccountUnknown - счета дохода группы нет в справочнике.
	KeyItemGroupIncomeAccountUnknown = "error.item_group_income_account_unknown"
	// KeyItemGroupIncomeAccountInvalid - счет дохода группы виртуальный или торговый.
	KeyItemGroupIncomeAccountInvalid = "error.item_group_income_account_invalid"
	// KeyItemGroupCostAccountUnknown - счета себестоимости группы нет в справочнике.
	KeyItemGroupCostAccountUnknown = "error.item_group_cost_account_unknown"
	// KeyItemGroupCostAccountInvalid - счет себестоимости группы виртуальный или торговый.
	KeyItemGroupCostAccountInvalid = "error.item_group_cost_account_invalid"
	// KeyItemGroupExpenseOnPurchaseInvalid - недопустимое значение признака "сразу в расход".
	KeyItemGroupExpenseOnPurchaseInvalid = "error.item_group_expense_on_purchase_invalid"
)

// ExpenseOnPurchase - признак группы номенклатуры "при закупке сразу списывать в расход": остаток товара,
// поступивший закупкой, тут же списывается на счет расходов группы.
type ExpenseOnPurchase int

const (
	// ExpenseInherit - значение берется у ближайшего предка с заданным значением (иначе "нет"); в БД NULL.
	ExpenseInherit ExpenseOnPurchase = iota
	// ExpenseYes - закупленный товар сразу списывается в расход; в БД 1.
	ExpenseYes
	// ExpenseNo - закупленный товар остается на остатке; в БД 0.
	ExpenseNo
)

// Valid сообщает, что значение одно из трех известных.
func (e ExpenseOnPurchase) Valid() bool { return e >= ExpenseInherit && e <= ExpenseNo }

// DBValue возвращает значение для столбца item_group.expense_on_purchase: nil, 1 или 0.
func (e ExpenseOnPurchase) DBValue() any {
	switch e {
	case ExpenseYes:
		return 1
	case ExpenseNo:
		return 0
	}
	return nil
}

// ExpenseOnPurchaseFromDB переводит значение столбца expense_on_purchase (null - NULL) в признак.
func ExpenseOnPurchaseFromDB(value int64, null bool) ExpenseOnPurchase {
	switch {
	case null:
		return ExpenseInherit
	case value == 1:
		return ExpenseYes
	}
	return ExpenseNo
}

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
	// ExpenseOnPurchase - собственный признак "сразу в расход" (ExpenseInherit - не задан).
	ExpenseOnPurchase ExpenseOnPurchase
	// ExpenseOnPurchaseEffective - действующий признак: собственный либо ближайшей группы-предка с заданным; без
	// заданного значения - false.
	ExpenseOnPurchaseEffective bool
	// ExpenseAccount - собственный счет расходов группы; нулевой ID - не задан.
	ExpenseAccount AccountRef
	// ExpenseAccountEffective - действующий счет расходов: собственный либо ближайшей группы-предка с заданным; нулевой ID - нет.
	ExpenseAccountEffective AccountRef
	// IncomeAccount - собственный счет дохода группы; нулевой ID - не задан.
	IncomeAccount AccountRef
	// IncomeAccountEffective - действующий счет дохода: собственный либо ближайшей группы-предка с заданным; нулевой ID - нет.
	IncomeAccountEffective AccountRef
	// CostAccount - собственный счет себестоимости продаж группы; нулевой ID - не задан.
	CostAccount AccountRef
	// CostAccountEffective - действующий счет себестоимости: собственный либо ближайшей группы-предка с заданным;
	// нулевой ID - нет.
	CostAccountEffective AccountRef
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
	// ExpenseOnPurchase - признак "сразу в расход" (по умолчанию ExpenseInherit - наследовать).
	ExpenseOnPurchase ExpenseOnPurchase
	// ExpenseAccount - счет расходов группы (не виртуальный и не торговый); 0 - не задан.
	ExpenseAccount AccountID
	// IncomeAccount - счет дохода группы (не виртуальный и не торговый); 0 - не задан.
	IncomeAccount AccountID
	// CostAccount - счет себестоимости продаж группы (не виртуальный и не торговый); 0 - не задан.
	CostAccount AccountID
}

// ItemGroupInputViolations проверяет значения группы, не требующие БД: сегмент кода, название и признак
// "сразу в расход".
func ItemGroupInputViolations(in ItemGroupInput) []Violation {
	var vs []Violation
	if !in.ExpenseOnPurchase.Valid() {
		vs = append(vs, Violation{Field: FieldItemGroupExpenseOnPurchase, Key: KeyItemGroupExpenseOnPurchaseInvalid,
			Message: fmt.Sprintf("invalid expense-on-purchase value %d", in.ExpenseOnPurchase)})
	}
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

// ItemGroupExpenseAccountUnknown создает нарушение "счета расходов группы нет в справочнике".
func ItemGroupExpenseAccountUnknown(id AccountID) Violation {
	return Violation{Field: FieldItemGroupExpenseAccount, Key: KeyItemGroupExpenseAccountUnknown,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("expense account %d does not exist", id)}
}

// ItemGroupExpenseAccountInvalid создает нарушение "счет расходов группы виртуальный или торговый".
func ItemGroupExpenseAccountInvalid(id AccountID) Violation {
	return Violation{Field: FieldItemGroupExpenseAccount, Key: KeyItemGroupExpenseAccountInvalid,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("expense account %d is virtual or trading", id)}
}

// ItemGroupIncomeAccountUnknown создает нарушение "счета дохода группы нет в справочнике".
func ItemGroupIncomeAccountUnknown(id AccountID) Violation {
	return Violation{Field: FieldItemGroupIncomeAccount, Key: KeyItemGroupIncomeAccountUnknown,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("income account %d does not exist", id)}
}

// ItemGroupIncomeAccountInvalid создает нарушение "счет дохода группы виртуальный или торговый".
func ItemGroupIncomeAccountInvalid(id AccountID) Violation {
	return Violation{Field: FieldItemGroupIncomeAccount, Key: KeyItemGroupIncomeAccountInvalid,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("income account %d is virtual or trading", id)}
}

// ItemGroupCostAccountUnknown создает нарушение "счета себестоимости группы нет в справочнике".
func ItemGroupCostAccountUnknown(id AccountID) Violation {
	return Violation{Field: FieldItemGroupCostAccount, Key: KeyItemGroupCostAccountUnknown,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("cost of sales account %d does not exist", id)}
}

// ItemGroupCostAccountInvalid создает нарушение "счет себестоимости группы виртуальный или торговый".
func ItemGroupCostAccountInvalid(id AccountID) Violation {
	return Violation{Field: FieldItemGroupCostAccount, Key: KeyItemGroupCostAccountInvalid,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("cost of sales account %d is virtual or trading", id)}
}
