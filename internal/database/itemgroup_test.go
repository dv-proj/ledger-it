package database

import (
	"errors"
	"reflect"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// groupTree возвращает полные коды групп номенклатуры в порядке lft с отступом по уровню.
func (e *testEnv) groupTree() []string {
	e.t.Helper()
	list, err := e.svc.ListItemGroups(e.ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	res := make([]string, len(list))
	for i, g := range list {
		res[i] = ind(int(g.Level), g.FullCode)
	}
	return res
}

// group создает группу под родителем parent (0 - верхний уровень) и проверяет инварианты дерева.
func (e *testEnv) group(parent ledger.ItemGroupID, code string) ledger.ItemGroup {
	e.t.Helper()
	g, vs, err := e.svc.CreateItemGroup(e.ctx, ledger.ItemGroupInput{Parent: parent, Code: ledger.ItemGroupCode(code), Name: code})
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create item group %s: %v, %v", code, vs, err)
	}
	assertNestedSetOf(e.t, e, tableItemGroups)
	return g
}

func TestItemGroupsEmptyByDefault(t *testing.T) {
	env := itemEnv(t)
	if got := env.groupTree(); len(got) != 0 {
		t.Errorf("item groups of a new database = %v, want none", got)
	}
}

func TestCreateItemGroupBuildsTree(t *testing.T) {
	env := itemEnv(t)
	a := env.group(0, "A")
	b := env.group(a.ID, "B")
	env.group(0, "C")
	d := env.group(a.ID, "D")
	env.group(b.ID, "E")
	want := []string{"A", ind(1, "A~B"), ind(2, "A~B~E"), ind(1, "A~D"), "C"}
	if got := env.groupTree(); !reflect.DeepEqual(got, want) {
		t.Errorf("tree = %v, want %v", got, want)
	}
	list, _ := env.svc.ListItemGroups(env.ctx)
	byCode := map[string]ledger.ItemGroup{}
	for _, g := range list {
		byCode[g.FullCode] = g
	}
	if g := byCode["A"]; !g.HasChildren || g.ParentID != 0 || g.Level != 0 {
		t.Errorf("A = %+v", g)
	}
	if g := byCode["A~D"]; g.HasChildren || g.ParentID != a.ID || g.ID != d.ID || g.Level != 1 {
		t.Errorf("A~D = %+v", g)
	}
	if g := byCode["A~B~E"]; g.ParentID != b.ID || g.Level != 2 {
		t.Errorf("A~B~E = %+v", g)
	}
}

func TestItemGroupViolations(t *testing.T) {
	env := itemEnv(t)
	a := env.group(0, "A")
	env.group(a.ID, "B")
	tests := []struct {
		name string
		in   ledger.ItemGroupInput
		want [][2]string
	}{
		{"empty code", ledger.ItemGroupInput{Name: "n"}, [][2]string{{"code", "error.item_group_code_invalid"}}},
		{"code with separator", ledger.ItemGroupInput{Code: "X~Y", Name: "n"}, [][2]string{{"code", "error.item_group_code_invalid"}}},
		{"empty name", ledger.ItemGroupInput{Code: "X", Name: " "}, [][2]string{{"name", "error.item_group_name_required"}}},
		{"duplicate at the top level", ledger.ItemGroupInput{Code: "A", Name: "n"}, [][2]string{{"code", "error.item_group_code_duplicate"}}},
		{"duplicate under a parent", ledger.ItemGroupInput{Parent: a.ID, Code: "B", Name: "n"},
			[][2]string{{"code", "error.item_group_code_duplicate"}}},
		{"unknown parent", ledger.ItemGroupInput{Parent: 999, Code: "X", Name: "n"}, [][2]string{{"parent_id", "error.item_group_parent_unknown"}}},
		{"all at once", ledger.ItemGroupInput{Parent: 999, Code: "", Name: ""}, [][2]string{{"code", "error.item_group_code_invalid"},
			{"name", "error.item_group_name_required"}, {"parent_id", "error.item_group_parent_unknown"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := env.groupTree()
			_, vs, err := env.svc.CreateItemGroup(env.ctx, tt.in)
			if err != nil || !reflect.DeepEqual(violationPairs(vs), tt.want) {
				t.Errorf("violations = %v, err = %v, want %v", violationPairs(vs), err, tt.want)
			}
			if got := env.groupTree(); !reflect.DeepEqual(got, before) {
				t.Errorf("tree changed to %v", got)
			}
		})
	}
}

func TestUpdateItemGroupRenameRecomputesFullCodes(t *testing.T) {
	env := itemEnv(t)
	a := env.group(0, "A")
	b := env.group(a.ID, "B")
	env.group(b.ID, "C")
	g, vs, err := env.svc.UpdateItemGroup(env.ctx, a.ID, ledger.ItemGroupInput{Code: "Z", Name: "Zed"})
	if err != nil || len(vs) > 0 || g.FullCode != "Z" || g.Name != "Zed" {
		t.Fatalf("update: %+v, %v, %v", g, vs, err)
	}
	if got, want := env.groupTree(), []string{"Z", ind(1, "Z~B"), ind(2, "Z~B~C")}; !reflect.DeepEqual(got, want) {
		t.Errorf("tree = %v, want %v", got, want)
	}
	assertNestedSetOf(t, env, tableItemGroups)
}

func TestUpdateItemGroupMovesSubtree(t *testing.T) {
	env := itemEnv(t)
	a := env.group(0, "A")
	b := env.group(a.ID, "B")
	env.group(b.ID, "C")
	d := env.group(0, "D")
	env.group(0, "E")
	env.group(d.ID, "F")
	// Под другого родителя, вместе с поддеревом: по коду B встает перед F, а не последним потомком D.
	g, vs, err := env.svc.UpdateItemGroup(env.ctx, b.ID, ledger.ItemGroupInput{Parent: d.ID, Code: "B", Name: "B"})
	if err != nil || len(vs) > 0 || g.ParentID != d.ID || g.FullCode != "D~B" || g.Level != 1 {
		t.Fatalf("move: %+v, %v, %v", g, vs, err)
	}
	want := []string{"A", "D", ind(1, "D~B"), ind(2, "D~B~C"), ind(1, "D~F"), "E"}
	if got := env.groupTree(); !reflect.DeepEqual(got, want) {
		t.Errorf("tree = %v, want %v", got, want)
	}
	assertNestedSetOf(t, env, tableItemGroups)
	// На верхний уровень.
	if g, vs, err = env.svc.UpdateItemGroup(env.ctx, b.ID, ledger.ItemGroupInput{Code: "B", Name: "B"}); err != nil || len(vs) > 0 ||
		g.ParentID != 0 || g.FullCode != "B" || g.Level != 0 {
		t.Fatalf("move to the top: %+v, %v, %v", g, vs, err)
	}
	// Среди корней B встает по коду между A и D, а не после последнего корня.
	want = []string{"A", "B", ind(1, "B~C"), "D", ind(1, "D~F"), "E"}
	if got := env.groupTree(); !reflect.DeepEqual(got, want) {
		t.Errorf("tree = %v, want %v", got, want)
	}
	assertNestedSetOf(t, env, tableItemGroups)
}

func TestUpdateItemGroupRejections(t *testing.T) {
	env := itemEnv(t)
	a := env.group(0, "A")
	b := env.group(a.ID, "B")
	c := env.group(b.ID, "C")
	env.group(0, "B") // верхний "B" занят: перенос A~B наверх конфликтует
	before := env.groupTree()
	tests := []struct {
		name string
		id   ledger.ItemGroupID
		in   ledger.ItemGroupInput
		want [][2]string
	}{
		{"into itself", a.ID, ledger.ItemGroupInput{Parent: a.ID, Code: "A", Name: "n"}, [][2]string{{"parent_id", "error.item_group_parent_cycle"}}},
		{"into its descendant", a.ID, ledger.ItemGroupInput{Parent: c.ID, Code: "A", Name: "n"}, [][2]string{{"parent_id", "error.item_group_parent_cycle"}}},
		{"move onto a taken code", b.ID, ledger.ItemGroupInput{Code: "B", Name: "n"}, [][2]string{{"parent_id", "error.item_group_code_duplicate"}}},
		{"rename to a taken code", a.ID, ledger.ItemGroupInput{Code: "B", Name: "n"}, [][2]string{{"code", "error.item_group_code_duplicate"}}},
		{"unknown parent", b.ID, ledger.ItemGroupInput{Parent: 999, Code: "B", Name: "n"}, [][2]string{{"parent_id", "error.item_group_parent_unknown"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, vs, err := env.svc.UpdateItemGroup(env.ctx, tt.id, tt.in)
			if err != nil || !reflect.DeepEqual(violationPairs(vs), tt.want) {
				t.Errorf("violations = %v, err = %v, want %v", violationPairs(vs), err, tt.want)
			}
			if got := env.groupTree(); !reflect.DeepEqual(got, before) {
				t.Errorf("tree changed to %v", got)
			}
		})
	}
	if _, _, err := env.svc.UpdateItemGroup(env.ctx, 999, ledger.ItemGroupInput{Code: "X", Name: "n"}); !errors.Is(err, ErrItemGroupNotFound) {
		t.Errorf("update unknown: err = %v", err)
	}
}

func TestDeleteItemGroup(t *testing.T) {
	env := itemEnv(t)
	a := env.group(0, "A")
	b := env.group(a.ID, "B")
	c := env.group(0, "C")
	env.goods(b.ID, "Pen")
	// Есть подгруппы.
	vs, err := env.svc.DeleteItemGroup(env.ctx, a.ID)
	if want := [][2]string{{"id", "error.item_group_has_children"}}; err != nil || !reflect.DeepEqual(violationPairs(vs), want) {
		t.Errorf("delete with children: %v, %v", violationPairs(vs), err)
	}
	// Есть номенклатура.
	vs, err = env.svc.DeleteItemGroup(env.ctx, b.ID)
	if want := [][2]string{{"id", "error.item_group_has_items"}}; err != nil || !reflect.DeepEqual(violationPairs(vs), want) {
		t.Errorf("delete with items: %v, %v", violationPairs(vs), err)
	}
	list, _ := env.svc.ListItemGroups(env.ctx)
	for _, g := range list {
		if g.ID == b.ID && !g.HasItems || g.ID == a.ID && g.HasItems {
			t.Errorf("has_items flag of %s is wrong", g.FullCode)
		}
	}
	// Пустая группа удаляется, дыра в нумерации закрывается.
	env.group(0, "D")
	if vs, err = env.svc.DeleteItemGroup(env.ctx, c.ID); err != nil || len(vs) > 0 {
		t.Fatalf("delete leaf: %v, %v", vs, err)
	}
	assertNestedSetOf(t, env, tableItemGroups)
	if got, want := env.groupTree(), []string{"A", ind(1, "A~B"), "D"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tree = %v, want %v", got, want)
	}
	if _, err = env.svc.DeleteItemGroup(env.ctx, c.ID); !errors.Is(err, ErrItemGroupNotFound) {
		t.Errorf("delete unknown: err = %v", err)
	}
}
