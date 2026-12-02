package database

import (
	"errors"
	"reflect"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// itemNames возвращает названия номенклатуры из списка.
func itemNames(items []ledger.Item) []string {
	res := make([]string, len(items))
	for i, it := range items {
		res[i] = it.Name
	}
	return res
}

func TestCreateItem(t *testing.T) {
	env := itemEnv(t)
	g := env.createGroup("G")
	it, vs, err := env.svc.CreateItem(env.ctx, ledger.ItemInput{Group: g.ID, SKU: " A-1 ", Name: "  Pen  ",
		Type: ledger.ItemTypeItem, Unit: env.unitByCode("kg")})
	if err != nil || len(vs) > 0 {
		t.Fatalf("create: %v, %v", vs, err)
	}
	if it.ID == 0 || it.SKU != "A-1" || it.Name != "Pen" || it.Group.ID != g.ID || it.Group.FullCode != "G" ||
		it.Type.ID != ledger.ItemTypeItem || it.Type.Label != "item" || it.Unit.Code != "kg" || it.Unit.Denom != 1000 ||
		it.Unit.Name != "kg" || it.HasStocks {
		t.Errorf("item = %+v", it)
	}
}

func TestItemEmptySKUIsStoredAsNull(t *testing.T) {
	env := itemEnv(t)
	g := env.createGroup("G")
	// Несколько номенклатур без артикула допустимы; пустая строка и пробелы - то же, что NULL.
	a := env.createItem(ledger.ItemInput{Group: g.ID, SKU: "", Name: "A", Type: ledger.ItemTypeItem, Unit: env.unitByCode("pcs")})
	b := env.createItem(ledger.ItemInput{Group: g.ID, SKU: "  ", Name: "B", Type: ledger.ItemTypeItem, Unit: env.unitByCode("pcs")})
	if a.SKU != "" || b.SKU != "" {
		t.Errorf("skus = %q, %q", a.SKU, b.SKU)
	}
	if got := env.queryInt(`SELECT count(*) FROM item WHERE sku IS NULL`); got != 2 {
		t.Errorf("items with NULL sku = %d, want 2", got)
	}
	// Очистка артикула при изменении тоже дает NULL.
	c := env.createItem(ledger.ItemInput{Group: g.ID, SKU: "X", Name: "C", Type: ledger.ItemTypeItem, Unit: env.unitByCode("pcs")})
	u, vs, err := env.svc.UpdateItem(env.ctx, c.ID, ledger.ItemInput{Group: g.ID, SKU: "", Name: "C", Type: ledger.ItemTypeItem,
		Unit: env.unitByCode("pcs")})
	if err != nil || len(vs) > 0 || u.SKU != "" || env.queryInt(`SELECT count(*) FROM item WHERE sku IS NULL`) != 3 {
		t.Errorf("clear sku: %+v, %v, %v", u, vs, err)
	}
}

func TestItemViolations(t *testing.T) {
	env := itemEnv(t)
	g := env.createGroup("G")
	g2 := env.createGroup("H")
	pcs := env.unitByCode("pcs")
	env.createItem(ledger.ItemInput{Group: g.ID, SKU: "S1", Name: "Pen", Type: ledger.ItemTypeItem, Unit: pcs})
	tests := []struct {
		name string
		in   ledger.ItemInput
		want [][2]string
	}{
		{"empty name", ledger.ItemInput{Group: g.ID, Name: " ", Type: "item", Unit: pcs}, [][2]string{{"name", "error.item_name_required"}}},
		{"unknown group", ledger.ItemInput{Group: 999, Name: "x", Type: "item", Unit: pcs}, [][2]string{{"item_group_id", "error.item_group_unknown"}}},
		{"no group", ledger.ItemInput{Name: "x", Type: "item", Unit: pcs}, [][2]string{{"item_group_id", "error.item_group_unknown"}}},
		{"unknown type", ledger.ItemInput{Group: g.ID, Name: "x", Type: "goods", Unit: pcs}, [][2]string{{"item_type_id", "error.item_type_unknown"}}},
		{"empty type", ledger.ItemInput{Group: g.ID, Name: "x", Unit: pcs}, [][2]string{{"item_type_id", "error.item_type_unknown"}}},
		{"unknown unit", ledger.ItemInput{Group: g.ID, Name: "x", Type: "item", Unit: 999}, [][2]string{{"unit_id", "error.item_unit_unknown"}}},
		{"duplicate name in group", ledger.ItemInput{Group: g.ID, Name: "Pen", Type: "item", Unit: pcs}, [][2]string{{"name", "error.item_name_duplicate"}}},
		{"duplicate sku", ledger.ItemInput{Group: g2.ID, SKU: "S1", Name: "Pen", Type: "item", Unit: pcs}, [][2]string{{"sku", "error.item_sku_duplicate"}}},
		{"all at once", ledger.ItemInput{Group: g.ID, SKU: "S1", Name: "Pen", Type: "x", Unit: 999},
			[][2]string{{"item_type_id", "error.item_type_unknown"}, {"unit_id", "error.item_unit_unknown"},
				{"name", "error.item_name_duplicate"}, {"sku", "error.item_sku_duplicate"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := env.queryInt(`SELECT count(*) FROM item`)
			_, vs, err := env.svc.CreateItem(env.ctx, tt.in)
			if err != nil || !reflect.DeepEqual(violationPairs(vs), tt.want) {
				t.Errorf("violations = %v, err = %v, want %v", violationPairs(vs), err, tt.want)
			}
			if env.queryInt(`SELECT count(*) FROM item`) != before {
				t.Error("a rejected item must not be saved")
			}
		})
	}
	// Одно название в разных группах допустимо.
	env.createItem(ledger.ItemInput{Group: g2.ID, Name: "Pen", Type: ledger.ItemTypeItem, Unit: pcs})
}

func TestUpdateItem(t *testing.T) {
	env := itemEnv(t)
	g, h := env.createGroup("G"), env.createGroup("H")
	pcs := env.unitByCode("pcs")
	it := env.createItem(ledger.ItemInput{Group: g.ID, SKU: "S1", Name: "Pen", Type: ledger.ItemTypeItem, Unit: pcs})
	// Сохранение без изменений не конфликтует само с собой; перенос в другую группу допустим.
	u, vs, err := env.svc.UpdateItem(env.ctx, it.ID, ledger.ItemInput{Group: h.ID, SKU: "S1", Name: "Pen", Type: ledger.ItemTypeItem, Unit: pcs})
	if err != nil || len(vs) > 0 || u.Group.ID != h.ID || u.Group.FullCode != "H" {
		t.Fatalf("move: %+v, %v, %v", u, vs, err)
	}
	// Без остатков: можно сменить тип и единицу.
	u, vs, err = env.svc.UpdateItem(env.ctx, it.ID, ledger.ItemInput{Group: h.ID, Name: "Pen", Type: ledger.ItemTypeService,
		Unit: env.unitByCode("h")})
	if err != nil || len(vs) > 0 || u.Type.ID != ledger.ItemTypeService || u.Unit.Code != "h" || u.SKU != "" {
		t.Errorf("change type: %+v, %v, %v", u, vs, err)
	}
	if _, _, err = env.svc.UpdateItem(env.ctx, 999, ledger.ItemInput{Group: g.ID, Name: "x", Type: "item", Unit: pcs}); !errors.Is(err, ErrItemNotFound) {
		t.Errorf("update unknown: err = %v", err)
	}
	// Нарушения при изменении: название занято другой номенклатурой группы.
	other := env.createItem(ledger.ItemInput{Group: h.ID, Name: "Pencil", Type: ledger.ItemTypeItem, Unit: pcs})
	_, vs, err = env.svc.UpdateItem(env.ctx, other.ID, ledger.ItemInput{Group: h.ID, Name: "Pen", Type: ledger.ItemTypeItem, Unit: pcs})
	if want := [][2]string{{"name", "error.item_name_duplicate"}}; err != nil || !reflect.DeepEqual(violationPairs(vs), want) {
		t.Errorf("duplicate on update: %v, %v", violationPairs(vs), err)
	}
}

func TestItemWithStocksIsLocked(t *testing.T) {
	env := itemEnv(t)
	g := env.createGroup("G")
	loc := env.mainLocation()
	it := env.goods(g.ID, "Pen")
	if err := env.putStock(it.ID, loc, "USD", 0, 0); err != nil { // даже нулевая строка остатка
		t.Fatal(err)
	}
	in := ledger.ItemInput{Group: g.ID, Name: "Pen", Type: ledger.ItemTypeItem, Unit: env.unitByCode("pcs")}
	// Другое поле меняется свободно.
	in.Name = "Pen 2"
	if u, vs, err := env.svc.UpdateItem(env.ctx, it.ID, in); err != nil || len(vs) > 0 || !u.HasStocks {
		t.Fatalf("rename: %+v, %v, %v", u, vs, err)
	}
	in.Type, in.Unit = ledger.ItemTypeService, env.unitByCode("kg")
	_, vs, err := env.svc.UpdateItem(env.ctx, it.ID, in)
	if want := [][2]string{{"item_type_id", "error.item_has_stocks"}, {"unit_id", "error.item_unit_locked"}}; err != nil ||
		!reflect.DeepEqual(violationPairs(vs), want) {
		t.Errorf("update with stocks: %v, %v, want %v", violationPairs(vs), err, want)
	}
	if got := env.queryStr(`SELECT item_type_id FROM item WHERE id = ?`, int64(it.ID)); got != "item" {
		t.Errorf("type after a rejected update = %q", got)
	}
	// Удаление запрещено, пока есть хотя бы одна строка остатка.
	vs, err = env.svc.DeleteItem(env.ctx, it.ID)
	if want := [][2]string{{"id", "error.item_has_stocks"}}; err != nil || !reflect.DeepEqual(violationPairs(vs), want) {
		t.Errorf("delete with stocks: %v, %v", violationPairs(vs), err)
	}
	if err = env.execStock(`DELETE FROM item_stocks`); err != nil {
		t.Fatal(err)
	}
	if vs, err = env.svc.DeleteItem(env.ctx, it.ID); err != nil || len(vs) > 0 {
		t.Errorf("delete without stocks: %v, %v", vs, err)
	}
	if _, err = env.svc.DeleteItem(env.ctx, it.ID); !errors.Is(err, ErrItemNotFound) {
		t.Errorf("delete unknown: err = %v", err)
	}
}

func TestListItemsFilters(t *testing.T) {
	env := itemEnv(t)
	a := env.group(0, "A")
	b := env.group(a.ID, "B")
	c := env.group(0, "C")
	pcs := env.unitByCode("pcs")
	mk := func(g ledger.ItemGroupID, sku, name string) {
		env.createItem(ledger.ItemInput{Group: g, SKU: sku, Name: name, Type: ledger.ItemTypeItem, Unit: pcs})
	}
	mk(c.ID, "", "Zeta")
	mk(b.ID, "SKU-77", "Бумага")
	mk(a.ID, "", "Alpha")
	mk(a.ID, "ab-1", "Beta")
	tests := []struct {
		name string
		f    ledger.ItemFilter
		want []string
	}{
		{"all, by group order then name", ledger.ItemFilter{}, []string{"Alpha", "Beta", "Бумага", "Zeta"}},
		{"group only", ledger.ItemFilter{Group: a.ID}, []string{"Alpha", "Beta"}},
		{"group with subgroups", ledger.ItemFilter{Group: a.ID, Subgroups: true}, []string{"Alpha", "Beta", "Бумага"}},
		{"subgroup", ledger.ItemFilter{Group: b.ID, Subgroups: true}, []string{"Бумага"}},
		{"unknown group", ledger.ItemFilter{Group: 999}, nil},
		{"unknown group with subgroups", ledger.ItemFilter{Group: 999, Subgroups: true}, nil},
		{"search by name, case-insensitive", ledger.ItemFilter{Search: "ALP"}, []string{"Alpha"}},
		{"search by sku", ledger.ItemFilter{Search: "sku-7"}, []string{"Бумага"}},
		{"search in Cyrillic ignores case", ledger.ItemFilter{Search: "бУм"}, []string{"Бумага"}},
		{"search within a group", ledger.ItemFilter{Group: a.ID, Subgroups: true, Search: "a"}, []string{"Alpha", "Beta"}},
		{"search with no match", ledger.ItemFilter{Search: "nothing"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list, err := env.svc.ListItems(env.ctx, tt.f)
			if err != nil || (len(list) != len(tt.want)) || (len(list) > 0 && !reflect.DeepEqual(itemNames(list), tt.want)) {
				t.Errorf("items = %v, err = %v, want %v", itemNames(list), err, tt.want)
			}
		})
	}
	list, _ := env.svc.ListItems(env.ctx, ledger.ItemFilter{Search: "beta"})
	if len(list) != 1 || list[0].SKU != "ab-1" || list[0].Group.FullCode != "A" || list[0].Unit.Code != "pcs" || list[0].Type.ID != "item" {
		t.Errorf("item = %+v", list)
	}
}
