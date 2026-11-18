package ledger

import (
	"reflect"
	"testing"
)

func TestLocationInputViolations(t *testing.T) {
	if vs := LocationInputViolations(LocationInput{Code: "MAIN", Name: "Main"}); len(vs) != 0 {
		t.Errorf("violations = %+v", vs)
	}
	for _, code := range []string{"", "A~B", " A", "A "} {
		want := []vk{{FieldLocationCode, KeyLocationCodeInvalid}}
		if got := keysOf(LocationInputViolations(LocationInput{Code: code, Name: "n"})); !reflect.DeepEqual(got, want) {
			t.Errorf("code %q: violations = %v, want %v", code, got, want)
		}
	}
	want := []vk{{FieldLocationCode, KeyLocationCodeInvalid}, {FieldLocationName, KeyLocationNameRequired}}
	if got := keysOf(LocationInputViolations(LocationInput{Code: "", Name: " "})); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
}

func TestUnitInputViolations(t *testing.T) {
	if vs := UnitInputViolations(UnitInput{Code: "kg", Name: "kg", Denom: 1000}); len(vs) != 0 {
		t.Errorf("violations = %+v", vs)
	}
	// Код единицы может содержать "~": запрет разделителя действует только для кодов деревьев и мест хранения.
	if vs := UnitInputViolations(UnitInput{Code: "a~b", Name: "x", Denom: 1}); len(vs) != 0 {
		t.Errorf("code with ~: violations = %+v", vs)
	}
	want := []vk{{FieldUnitCode, KeyUnitCodeInvalid}, {FieldUnitName, KeyUnitNameRequired}, {FieldUnitDenom, KeyUnitDenomInvalid}}
	if got := keysOf(UnitInputViolations(UnitInput{Code: " ", Name: "", Denom: 0})); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
	for _, d := range []Denom{-1, 0, MaxUnitDenom + 1} {
		if vs := UnitInputViolations(UnitInput{Code: "x", Name: "x", Denom: d}); len(vs) != 1 || vs[0].Key != KeyUnitDenomInvalid {
			t.Errorf("denom %d: violations = %+v", d, vs)
		}
	}
	if vs := UnitInputViolations(UnitInput{Code: "x", Name: "x", Denom: MaxUnitDenom}); len(vs) != 0 {
		t.Errorf("max denom: violations = %+v", vs)
	}
}

func TestDefaultUnitsAreValid(t *testing.T) {
	seen := map[string]bool{}
	for _, u := range DefaultUnits() {
		if seen[u.Code] {
			t.Errorf("duplicate unit code %q", u.Code)
		}
		seen[u.Code] = true
		if vs := UnitInputViolations(UnitInput{Code: u.Code, Name: "x", Denom: u.Denom}); len(vs) != 0 {
			t.Errorf("unit %q: violations = %+v", u.Code, vs)
		}
	}
	if len(seen) != 4 {
		t.Errorf("default units = %d, want 4", len(seen))
	}
}

func TestItemGroupInputViolations(t *testing.T) {
	if vs := ItemGroupInputViolations(ItemGroupInput{Code: "A", Name: "n"}); len(vs) != 0 {
		t.Errorf("violations = %+v", vs)
	}
	want := []vk{{FieldItemGroupCode, KeyItemGroupCodeInvalid}, {FieldItemGroupName, KeyItemGroupNameRequired}}
	if got := keysOf(ItemGroupInputViolations(ItemGroupInput{Code: "A~", Name: " "})); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
	if got := ItemGroupFullCode("A", "B"); got != "A~B" {
		t.Errorf("full code = %q", got)
	}
}

func TestBuildItemGroupTree(t *testing.T) {
	rows := []ItemGroupRow{
		{ID: 1, Lft: 1, Rgt: 6}, {ID: 2, Lft: 2, Rgt: 3}, {ID: 3, Lft: 4, Rgt: 5}, {ID: 4, Lft: 7, Rgt: 8},
		{ID: 5, Lft: 9, Rgt: 14}, {ID: 6, Lft: 10, Rgt: 13}, {ID: 7, Lft: 11, Rgt: 12},
	}
	type pc struct {
		parent   ItemGroupID
		children bool
	}
	want := map[ItemGroupID]pc{1: {0, true}, 2: {1, false}, 3: {1, false}, 4: {0, false}, 5: {0, true}, 6: {5, true}, 7: {6, false}}
	got := BuildItemGroupTree(rows)
	if len(got) != len(rows) {
		t.Fatalf("rows = %d", len(got))
	}
	for _, g := range got {
		if w := want[g.ID]; g.ParentID != w.parent || g.HasChildren != w.children {
			t.Errorf("group %d: parent = %d, children = %v, want %+v", g.ID, g.ParentID, g.HasChildren, w)
		}
	}
	if len(BuildItemGroupTree(nil)) != 0 {
		t.Error("empty tree must stay empty")
	}
}

func TestItemInputViolations(t *testing.T) {
	if vs := ItemInputViolations(ItemInput{Name: "Pen", Type: ItemTypeItem}); len(vs) != 0 {
		t.Errorf("violations = %+v", vs)
	}
	want := []vk{{FieldItemName, KeyItemNameRequired}, {FieldItemType, KeyItemTypeUnknown}}
	if got := keysOf(ItemInputViolations(ItemInput{Name: " ", Type: "goods"})); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
}

func TestItemTypes(t *testing.T) {
	if got := ItemTypes(); !reflect.DeepEqual(got, []ItemTypeID{"item", "service"}) {
		t.Errorf("item types = %v", got)
	}
	for _, id := range ItemTypes() {
		if !id.Valid() || id.NameKey() != "item_type."+string(id) {
			t.Errorf("type %q: valid = %v, key = %q", id, id.Valid(), id.NameKey())
		}
	}
	if ItemTypeID("").Valid() || ItemTypeID("x").Valid() {
		t.Error("unknown types must be invalid")
	}
}

func TestItemViolationConstructors(t *testing.T) {
	if v := ItemHasStocks(FieldItemID, 5); v.Field != "id" || v.Key != KeyItemHasStocks || v.Params["id"] != "5" {
		t.Errorf("violation = %+v", v)
	}
	if v := UnitUsed(FieldUnitDenom, 2, 3); v.Field != "denom" || v.Key != KeyUnitUsed || v.Params["count"] != "3" {
		t.Errorf("violation = %+v", v)
	}
	if v := LocationHasStocks(4); v.Field != "id" || v.Key != KeyLocationHasStocks || v.Params["id"] != "4" {
		t.Errorf("violation = %+v", v)
	}
}
