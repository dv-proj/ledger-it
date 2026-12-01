package ledger

import (
	"fmt"
	"strconv"
	"strings"
)

// Пути полей и ключи переводов нарушений создания, изменения и удаления номенклатуры.
const (
	FieldItemGroup = "item_group_id"
	FieldItemSKU   = "sku"
	FieldItemName  = "name"
	FieldItemType  = "item_type_id"
	FieldItemUnit  = "unit_id"
	// FieldItemID - поле нарушений удаления номенклатуры.
	FieldItemID = "id"

	KeyItemGroupUnknown  = "error.item_group_unknown"
	KeyItemNameRequired  = "error.item_name_required"
	KeyItemNameDuplicate = "error.item_name_duplicate"
	KeyItemSKUDuplicate  = "error.item_sku_duplicate"
	KeyItemTypeUnknown   = "error.item_type_unknown"
	KeyItemUnitUnknown   = "error.item_unit_unknown"
	// KeyItemHasStocks - у номенклатуры есть остатки (любые строки item_stocks): удалить или сделать услугой нельзя.
	KeyItemHasStocks = "error.item_has_stocks"
	// KeyItemUnitLocked - единицу измерения нельзя сменить, пока есть остатки или проводки с номенклатурой
	// (количества записаны в ее единицах).
	KeyItemUnitLocked = "error.item_unit_locked"
	// KeyItemHasOperations - номенклатура есть в проводках (проведенных или черновых): удалить нельзя.
	KeyItemHasOperations = "error.item_has_operations"
)

// ItemID - идентификатор номенклатуры (item.id).
type ItemID int64

// ItemTypeID - тип номенклатуры (item_type.id).
type ItemTypeID string

// Типы номенклатуры.
const (
	// ItemTypeItem - товарно-материальная ценность: может иметь остатки.
	ItemTypeItem ItemTypeID = "item"
	// ItemTypeService - услуга: остатков не имеет.
	ItemTypeService ItemTypeID = "service"
)

// ItemTypes возвращает все типы номенклатуры в порядке показа (sort_order).
func ItemTypes() []ItemTypeID { return []ItemTypeID{ItemTypeItem, ItemTypeService} }

// Valid сообщает, что тип одно из известных значений.
func (t ItemTypeID) Valid() bool { return t == ItemTypeItem || t == ItemTypeService }

// NameKey возвращает ключ перевода названия типа.
func (t ItemTypeID) NameKey() string { return "item_type." + string(t) }

// ItemType - тип номенклатуры с названием на языке БД.
type ItemType struct {
	ID    ItemTypeID
	Label string
}

// ItemGroupRef - краткие сведения о группе номенклатуры.
type ItemGroupRef struct {
	ID       ItemGroupID
	FullCode string
	Name     string
}

// UnitRef - краткие сведения о единице измерения.
type UnitRef struct {
	ID    UnitID
	Code  string
	Name  string
	Denom Denom
}

// Item - номенклатура с данными справочников.
type Item struct {
	ID ItemID
	// SKU - артикул; пусто - не задан.
	SKU   string
	Name  string
	Group ItemGroupRef
	Type  ItemType
	Unit  UnitRef
	// HasStocks - есть остатки (любые строки item_stocks).
	HasStocks bool
	// HasOperations - номенклатура есть в проводках (ledger_trans), проведенных или черновых.
	HasOperations bool
	// CostMethodEffective - действующий способ оценки (группы номенклатуры с наследованием), только чтение.
	CostMethodEffective CostMethod
}

// ItemInput - значения номенклатуры при создании и изменении.
type ItemInput struct {
	Group ItemGroupID
	// SKU - артикул; пустая строка (после обрезки пробелов) означает "не задан".
	SKU  string
	Name string
	Type ItemTypeID
	Unit UnitID
}

// ItemFilter - фильтр списка номенклатуры; нулевые значения - без ограничения.
type ItemFilter struct {
	// Group - группа; с Subgroups - вместе с подгруппами.
	Group     ItemGroupID
	Subgroups bool
	// Search - подстрока названия или артикула без учета регистра.
	Search string
}

// ItemInputViolations проверяет значения номенклатуры, не требующие БД: название и тип.
func ItemInputViolations(in ItemInput) []Violation {
	var vs []Violation
	if strings.TrimSpace(in.Name) == "" {
		vs = append(vs, Violation{Field: FieldItemName, Key: KeyItemNameRequired, Message: "item name is empty"})
	}
	if !in.Type.Valid() {
		vs = append(vs, Violation{Field: FieldItemType, Key: KeyItemTypeUnknown, Params: map[string]string{"id": string(in.Type)},
			Message: fmt.Sprintf("unknown item type %q", string(in.Type))})
	}
	return vs
}

// ItemGroupUnknown создает нарушение "группы номенклатуры нет".
func ItemGroupUnknown(id ItemGroupID) Violation {
	return Violation{Field: FieldItemGroup, Key: KeyItemGroupUnknown,
		Params: map[string]string{"id": strconv.FormatInt(int64(id), 10)}, Message: fmt.Sprintf("item group %d does not exist", id)}
}

// ItemUnitUnknown создает нарушение "единицы измерения нет".
func ItemUnitUnknown(id UnitID) Violation {
	return Violation{Field: FieldItemUnit, Key: KeyItemUnitUnknown,
		Params: map[string]string{"id": strconv.FormatInt(int64(id), 10)}, Message: fmt.Sprintf("unit %d does not exist", id)}
}

// ItemNameDuplicate создает нарушение "в группе уже есть номенклатура с таким названием".
func ItemNameDuplicate(name string) Violation {
	return Violation{Field: FieldItemName, Key: KeyItemNameDuplicate, Params: map[string]string{ParamName: name},
		Message: fmt.Sprintf("item with name %q already exists in the group", name)}
}

// ItemSKUDuplicate создает нарушение "артикул уже занят другой номенклатурой".
func ItemSKUDuplicate(sku string) Violation {
	return Violation{Field: FieldItemSKU, Key: KeyItemSKUDuplicate, Params: map[string]string{"sku": sku},
		Message: fmt.Sprintf("item with SKU %q already exists", sku)}
}

// ItemHasStocks создает нарушение "у номенклатуры есть остатки": field - "id" (удаление) или "item_type_id"
// (смена типа на услугу).
func ItemHasStocks(field string, id ItemID) Violation {
	return Violation{Field: field, Key: KeyItemHasStocks, Params: map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("item %d has stock balances", id)}
}

// ItemInInventJournal создает нарушение "номенклатуру из строки складского журнала нельзя сделать услугой".
func ItemInInventJournal(id ItemID) Violation {
	return Violation{Field: FieldItemType, Key: KeyItemHasOperations, Params: map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("item %d is used in inventory journal lines and cannot become a service", id)}
}

// ItemUnitLocked создает нарушение "единицу измерения нельзя сменить: есть остатки или проводки".
func ItemUnitLocked(id ItemID) Violation {
	return Violation{Field: FieldItemUnit, Key: KeyItemUnitLocked, Params: map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("the unit of item %d cannot be changed: it has stock balances or operations", id)}
}

// ItemHasOperations создает нарушение "номенклатура есть в проводках, удалить нельзя".
func ItemHasOperations(id ItemID) Violation {
	return Violation{Field: FieldItemID, Key: KeyItemHasOperations, Params: map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("item %d is used in batch lines", id)}
}
