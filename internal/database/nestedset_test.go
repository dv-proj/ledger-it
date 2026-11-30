package database

import (
	"database/sql"
	"maps"
	"reflect"
	"slices"
	"testing"
)

// nestedRow - узел таблицы-дерева: границы и уровень.
type nestedRow struct {
	lft, rgt, level int64
}

// groupRows читает границы и уровни всех групп номенклатуры по id.
func (e *testEnv) groupRows() map[int64]nestedRow {
	e.t.Helper()
	rows, err := e.svc.DB().QueryContext(e.ctx, `SELECT id, lft, rgt, level FROM item_group`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	res := map[int64]nestedRow{}
	for rows.Next() {
		var id int64
		var r nestedRow
		if err = rows.Scan(&id, &r.lft, &r.rgt, &r.level); err != nil {
			e.t.Fatal(err)
		}
		res[id] = r
	}
	if err = rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return res
}

// ancestorsOf возвращает для каждого узла отсортированные id его предков (по вложенности границ).
func ancestorsOf(nodes map[int64]nestedRow) map[int64][]int64 {
	res := map[int64][]int64{}
	for id, n := range nodes {
		anc := []int64{}
		for pid, p := range nodes {
			if p.lft < n.lft && p.rgt > n.rgt {
				anc = append(anc, pid)
			}
		}
		slices.Sort(anc)
		res[id] = anc
	}
	return res
}

// insertUnsortedGroups вставляет дерево групп не по порядку кодов: корни Z (id 1), M (id 6), B (id 11); у Z
// потомки Y и A, у M - c, C, 9, 10 (побайтно "10" < "9" < "C" < "c").
func insertUnsortedGroups(t *testing.T, env *testEnv) {
	t.Helper()
	for _, r := range []struct {
		id, lft, rgt, level int64
		code, full          string
	}{
		{1, 1, 10, 0, "Z", "Z"},
		{2, 2, 5, 1, "Y", "Z~Y"},
		{3, 3, 4, 2, "B", "Z~Y~B"},
		{4, 6, 9, 1, "A", "Z~A"},
		{5, 7, 8, 2, "D", "Z~A~D"},
		{6, 11, 20, 0, "M", "M"},
		{7, 12, 13, 1, "c", "M~c"},
		{8, 14, 15, 1, "C", "M~C"},
		{9, 16, 17, 1, "9", "M~9"},
		{10, 18, 19, 1, "10", "M~10"},
		{11, 21, 22, 0, "B", "B"},
	} {
		if err := env.exec(`INSERT INTO item_group (id, lft, rgt, level, code, full_code, name) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			r.id, r.lft, r.rgt, r.level, r.code, r.full, r.code); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSortByCode(t *testing.T) {
	env := itemEnv(t)
	insertUnsortedGroups(t, env)
	before := env.groupRows()
	env.inTx(func(tx *sql.Tx) {
		if err := sortByCode(env.ctx, tx, tableItemGroups); err != nil {
			t.Fatal(err)
		}
	})
	want := []string{"B", "M", ind(1, "M~10"), ind(1, "M~9"), ind(1, "M~C"), ind(1, "M~c"),
		"Z", ind(1, "Z~A"), ind(2, "Z~A~D"), ind(1, "Z~Y"), ind(2, "Z~Y~B")}
	if got := env.groupTree(); !reflect.DeepEqual(got, want) {
		t.Errorf("tree = %v, want %v", got, want)
	}
	assertNestedSetOf(t, env, tableItemGroups)
	after := env.groupRows()
	// Границы - ровно числа 1..2n.
	var bounds []int64
	for _, n := range after {
		bounds = append(bounds, n.lft, n.rgt)
	}
	slices.Sort(bounds)
	for i, b := range bounds {
		if b != int64(i+1) {
			t.Fatalf("bounds = %v, want 1..%d", bounds, len(bounds))
		}
	}
	// Уровни и состав поддеревьев (предки каждого узла) не меняются.
	for id, n := range after {
		if n.level != before[id].level {
			t.Errorf("node %d: level = %d, want %d", id, n.level, before[id].level)
		}
	}
	if got, want := ancestorsOf(after), ancestorsOf(before); !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("ancestors = %v, want %v", got, want)
	}
	// Повторная сортировка упорядоченного дерева ничего не меняет.
	env.inTx(func(tx *sql.Tx) {
		if err := sortByCode(env.ctx, tx, tableItemGroups); err != nil {
			t.Fatal(err)
		}
	})
	if got := env.groupRows(); !reflect.DeepEqual(got, after) {
		t.Errorf("second sort changed bounds: %v, want %v", got, after)
	}
	// Через сервис: группа с наименьшим кодом встает первой среди братьев, а не последней.
	env.group(6, "0")
	env.group(0, "A")
	want = []string{"A", "B", "M", ind(1, "M~0"), ind(1, "M~10"), ind(1, "M~9"), ind(1, "M~C"), ind(1, "M~c"),
		"Z", ind(1, "Z~A"), ind(2, "Z~A~D"), ind(1, "Z~Y"), ind(2, "Z~Y~B")}
	if got := env.groupTree(); !reflect.DeepEqual(got, want) {
		t.Errorf("tree after creating groups = %v, want %v", got, want)
	}
}

func TestSortChildrenByCode(t *testing.T) {
	env := itemEnv(t)
	insertUnsortedGroups(t, env)
	sortChildren := func(parent int64) {
		t.Helper()
		env.inTx(func(tx *sql.Tx) {
			if err := sortChildrenByCode(env.ctx, tx, tableItemGroups, parent); err != nil {
				t.Fatal(err)
			}
		})
	}
	before := env.groupRows()
	// Группа M: сортируются только ее потомки, строки вне M не меняются.
	sortChildren(6)
	want := []string{"Z", ind(1, "Z~Y"), ind(2, "Z~Y~B"), ind(1, "Z~A"), ind(2, "Z~A~D"),
		"M", ind(1, "M~10"), ind(1, "M~9"), ind(1, "M~C"), ind(1, "M~c"), "B"}
	if got := env.groupTree(); !reflect.DeepEqual(got, want) {
		t.Errorf("tree after sorting M = %v, want %v", got, want)
	}
	after := env.groupRows()
	for _, id := range []int64{1, 2, 3, 4, 5, 6, 11} {
		if after[id] != before[id] {
			t.Errorf("node %d outside the group changed: %+v, want %+v", id, after[id], before[id])
		}
	}
	// Корни: поддеревья сдвигаются целиком, порядок внутри Z (Y, A) остается прежним.
	sortChildren(0)
	want = []string{"B", "M", ind(1, "M~10"), ind(1, "M~9"), ind(1, "M~C"), ind(1, "M~c"),
		"Z", ind(1, "Z~Y"), ind(2, "Z~Y~B"), ind(1, "Z~A"), ind(2, "Z~A~D")}
	if got := env.groupTree(); !reflect.DeepEqual(got, want) {
		t.Errorf("tree after sorting roots = %v, want %v", got, want)
	}
	assertNestedSetOf(t, env, tableItemGroups)
	if got, want := ancestorsOf(env.groupRows()), ancestorsOf(before); !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("ancestors = %v, want %v", got, want)
	}
	// Упорядоченная группа и лист без потомков ничего не меняют.
	sorted := env.groupRows()
	sortChildren(6)
	sortChildren(7)
	if got := env.groupRows(); !reflect.DeepEqual(got, sorted) {
		t.Errorf("sorting a sorted group changed bounds: %v, want %v", got, sorted)
	}
}
