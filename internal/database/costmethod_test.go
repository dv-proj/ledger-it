package database

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// groupWithMethod создает группу под parent (0 - верхний уровень) со способом оценки m (пусто - наследовать).
func (e *testEnv) groupWithMethod(parent ledger.ItemGroupID, code string, m ledger.CostMethod) ledger.ItemGroup {
	e.t.Helper()
	g, vs, err := e.svc.CreateItemGroup(e.ctx, ledger.ItemGroupInput{Parent: parent, Code: ledger.ItemGroupCode(code),
		Name: code, CostMethod: m})
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create item group %s: %v, %v", code, vs, err)
	}
	return g
}

// costMethodsOf возвращает действующие способы оценки номенклатуры.
func (e *testEnv) costMethodsOf(items ...ledger.ItemID) map[ledger.ItemID]ledger.CostMethod {
	e.t.Helper()
	res, err := itemCostMethods(e.ctx, e.svc.DB(), items)
	if err != nil {
		e.t.Fatal(err)
	}
	return res
}

// groupInput возвращает значения группы g для изменения.
func groupInput(g ledger.ItemGroup) ledger.ItemGroupInput {
	return ledger.ItemGroupInput{Parent: g.ParentID, Code: g.Code, Name: g.Name, CostMethod: g.CostMethod}
}

func TestItemCostMethodInheritance(t *testing.T) {
	env := itemEnv(t)
	top := env.groupWithMethod(0, "A", ledger.CostFIFO)
	mid := env.groupWithMethod(top.ID, "B", "")
	low := env.groupWithMethod(mid.ID, "C", "")
	own := env.groupWithMethod(low.ID, "D", ledger.CostAverage)
	none := env.groupWithMethod(0, "N", "")
	items := map[string]ledger.Item{
		"own":         env.goods(top.ID, "own"),
		"parent":      env.goods(mid.ID, "parent"),
		"grandparent": env.goods(low.ID, "grandparent"),
		"override":    env.goods(own.ID, "override"),
		"none":        env.goods(none.ID, "none"),
	}
	want := map[string]ledger.CostMethod{"own": ledger.CostFIFO, "parent": ledger.CostFIFO,
		"grandparent": ledger.CostFIFO, "override": ledger.CostAverage, "none": ledger.CostAverage}
	ids := make([]ledger.ItemID, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID, it.ID) // повторы допустимы
	}
	got := env.costMethodsOf(ids...)
	if len(got) != len(items) {
		t.Errorf("methods = %v, want %d entries", got, len(items))
	}
	for name, it := range items {
		if got[it.ID] != want[name] {
			t.Errorf("method of %s = %q, want %q", name, got[it.ID], want[name])
		}
	}
	// Действующий способ в списке номенклатуры совпадает с itemCostMethods.
	all, err := env.svc.ListItems(env.ctx, ledger.ItemFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range all {
		if it.CostMethodEffective != got[it.ID] {
			t.Errorf("item %s: listed cost method %q, want %q", it.Name, it.CostMethodEffective, got[it.ID])
		}
	}
	// Собственное и действующее значения в списке групп.
	list, err := env.svc.ListItemGroups(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	byCode := map[ledger.ItemGroupCode]ledger.ItemGroup{}
	for _, g := range list {
		byCode[g.Code] = g
	}
	for code, w := range map[ledger.ItemGroupCode][2]ledger.CostMethod{
		"A": {ledger.CostFIFO, ledger.CostFIFO}, "B": {"", ledger.CostFIFO}, "C": {"", ledger.CostFIFO},
		"D": {ledger.CostAverage, ledger.CostAverage}, "N": {"", ledger.CostAverage},
	} {
		if g := byCode[code]; g.CostMethod != w[0] || g.CostMethodEffective != w[1] {
			t.Errorf("group %s: own %q, effective %q, want %v", code, g.CostMethod, g.CostMethodEffective, w)
		}
	}
	if _, err = itemCostMethods(env.ctx, env.svc.DB(), []ledger.ItemID{999}); err == nil {
		t.Error("unknown item: want an error")
	}
}

func TestItemGroupCostMethodInvalid(t *testing.T) {
	env := itemEnv(t)
	_, vs, err := env.svc.CreateItemGroup(env.ctx, ledger.ItemGroupInput{Code: "A", Name: "A", CostMethod: "lifo"})
	if want := [][2]string{{"cost_method_id", "error.item_group_cost_method_invalid"}}; err != nil ||
		!reflect.DeepEqual(violationPairs(vs), want) {
		t.Errorf("violations = %v, err = %v, want %v", violationPairs(vs), err, want)
	}
}

func TestItemCostMethodLock(t *testing.T) {
	tests := []struct {
		name string
		// change меняет справочник в среде с группами avg (average, подгруппа sub наследует) и fifo (fifo); в sub
		// лежит номенклатура Pen. Возвращает нарушения.
		change func(e *testEnv, avg, sub, fifo ledger.ItemGroup, pen ledger.Item) ([]ledger.Violation, error)
		field  string
	}{
		{"group cost method", func(e *testEnv, avg, _, _ ledger.ItemGroup, _ ledger.Item) ([]ledger.Violation, error) {
			in := groupInput(avg)
			in.CostMethod = ledger.CostFIFO
			_, vs, err := e.svc.UpdateItemGroup(e.ctx, avg.ID, in)
			return vs, err
		}, "cost_method_id"},
		{"own value of an inheriting group", func(e *testEnv, _, sub, _ ledger.ItemGroup, _ ledger.Item) ([]ledger.Violation, error) {
			in := groupInput(sub)
			in.CostMethod = ledger.CostFIFO
			_, vs, err := e.svc.UpdateItemGroup(e.ctx, sub.ID, in)
			return vs, err
		}, "cost_method_id"},
		{"group move", func(e *testEnv, _, sub, fifo ledger.ItemGroup, _ ledger.Item) ([]ledger.Violation, error) {
			in := groupInput(sub)
			in.Parent = fifo.ID
			_, vs, err := e.svc.UpdateItemGroup(e.ctx, sub.ID, in)
			return vs, err
		}, "parent_id"},
		{"item group change", func(e *testEnv, _, _, fifo ledger.ItemGroup, pen ledger.Item) ([]ledger.Violation, error) {
			_, vs, err := e.svc.UpdateItem(e.ctx, pen.ID, ledger.ItemInput{Group: fifo.ID, Name: pen.Name,
				Type: ledger.ItemTypeItem, Unit: pen.Unit.ID})
			return vs, err
		}, "item_group_id"},
	}
	for _, tt := range tests {
		for _, stock := range []bool{true, false} {
			name := tt.name + " without stock"
			if stock {
				name = tt.name + " with stock"
			}
			t.Run(name, func(t *testing.T) {
				env := itemEnv(t)
				avg := env.groupWithMethod(0, "A", ledger.CostAverage)
				sub := env.groupWithMethod(avg.ID, "S", "")
				fifo := env.groupWithMethod(0, "F", ledger.CostFIFO)
				pen := env.goods(sub.ID, "Pen")
				if stock {
					if err := env.putStock(pen.ID, env.mainLocation(), "USD", 1, 100); err != nil {
						t.Fatal(err)
					}
				} else if err := env.putStock(pen.ID, env.mainLocation(), "USD", 0, 0); err != nil { // нулевая строка не мешает
					t.Fatal(err)
				}
				vs, err := tt.change(env, avg, sub, fifo, pen)
				if err != nil {
					t.Fatal(err)
				}
				method := env.costMethodsOf(pen.ID)[pen.ID]
				if !stock {
					if len(vs) > 0 || method != ledger.CostFIFO {
						t.Errorf("violations = %v, method = %q, want none and fifo", vs, method)
					}
					return
				}
				want := [][2]string{{tt.field, ledger.KeyItemCostMethodLocked}}
				if !reflect.DeepEqual(violationPairs(vs), want) {
					t.Fatalf("violations = %v, want %v", violationPairs(vs), want)
				}
				if p := vs[0].Params; p[ledger.ParamCount] != "1" || p[ledger.ParamItems] != "Pen" {
					t.Errorf("params = %v", p)
				}
				if method != ledger.CostAverage {
					t.Errorf("method after a rejected change = %q, want average", method)
				}
			})
		}
	}
}

func TestItemCostMethodLockedNames(t *testing.T) {
	v := ledger.ItemCostMethodLocked("cost_method_id", []string{"a", "b", "c", "d", "e"})
	if v.Params[ledger.ParamCount] != "5" || v.Params[ledger.ParamItems] != "a, b, c, …" {
		t.Errorf("params = %v", v.Params)
	}
}

// Номенклатура FIFO продана целиком: строк остатка нет (0/0 удалены), но есть проведенные строки по складу - смена
// способа оценки запрещена.
func TestItemCostMethodLockPostedLines(t *testing.T) {
	env := newFIFOEnv(t)
	r := env.receipt(fifoDay(1), 10, 1000)
	env.post(env.expense(fifoDay(2), env.lotOf(r.ID), 10, 1000))
	if n := env.queryInt(`SELECT count(*) FROM item_stocks WHERE item_id = ?`, int64(env.item)); n != 0 {
		t.Fatalf("stock rows = %d, want 0", n)
	}
	groups, err := env.svc.ListItemGroups(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		if g.ID != env.group {
			continue
		}
		in := groupInput(g)
		in.CostMethod = ledger.CostAverage
		_, vs, err := env.svc.UpdateItemGroup(env.ctx, g.ID, in)
		if err != nil {
			t.Fatal(err)
		}
		if got := vkeys(vs); !reflect.DeepEqual(got, []string{ledger.KeyItemCostMethodLocked}) {
			t.Errorf("violations = %v, want %s", got, ledger.KeyItemCostMethodLocked)
		}
		return
	}
	t.Fatal("group not found")
}

// Способы оценки заводит код на языке БД; ссылка группы на неизвестный способ отклоняется внешним ключом.
func TestCostMethodEnum(t *testing.T) {
	env := itemEnv(t)
	var want strings.Builder
	for _, m := range ledger.CostMethods() {
		want.WriteString(string(m) + "=" + i18n.T("en_US", m.NameKey()) + ";")
	}
	if got := env.queryStr(`SELECT group_concat(id || '=' || label || ';', '') FROM
	  (SELECT id, label FROM cost_method ORDER BY sort_order)`); got != want.String() {
		t.Errorf("cost methods = %s, want %s", got, want.String())
	}
	items, err := env.svc.ListEnumItems(env.ctx, "cost_method")
	if err != nil || len(items) != len(ledger.CostMethods()) {
		t.Fatalf("ListEnumItems = %v, %v", items, err)
	}
	g := env.groupWithMethod(0, "G", ledger.CostFIFO)
	if err = env.exec(`UPDATE item_group SET cost_method_id = 'lifo' WHERE id = ?`, int64(g.ID)); err == nil ||
		!strings.Contains(err.Error(), "FOREIGN KEY") {
		t.Errorf("unknown cost method: err = %v, want FOREIGN KEY", err)
	}
}
