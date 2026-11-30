package database

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// analyticEnv создает новую БД без тестовых данных (с аналитиками по умолчанию) и оставляет ее открытой.
func analyticEnv(t *testing.T) *testEnv {
	t.Helper()
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	return env
}

// createAnalytic создает аналитику и проверяет отсутствие нарушений.
func (e *testEnv) createAnalytic(code, name string) ledger.Analytic {
	e.t.Helper()
	a, vs, err := e.svc.CreateAnalytic(e.ctx, ledger.AnalyticInput{Code: ledger.AnalyticCode(code), Name: name})
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create analytic %q: violations = %+v, err = %v", code, vs, err)
	}
	return a
}

// createValue создает значение аналитики и проверяет отсутствие нарушений и инварианты леса значений.
func (e *testEnv) createValue(analytic ledger.AnalyticID, parent ledger.AnalyticValueID, code string) ledger.AnalyticValue {
	e.t.Helper()
	v, vs, err := e.svc.CreateAnalyticValue(e.ctx, ledger.AnalyticValueInput{Analytic: analytic, Parent: parent,
		Code: ledger.AnalyticValueCode(code), Name: code + " name"})
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create analytic value %q: violations = %+v, err = %v", code, vs, err)
	}
	e.assertAnalyticForest()
	return v
}

// addSet находит или создает набор и проверяет отсутствие нарушений.
func (e *testEnv) addSet(pairs ...ledger.AnalyticPair) (ledger.AnalyticSet, bool) {
	e.t.Helper()
	set, created, vs, err := e.svc.AddAnalyticSet(e.ctx, pairs)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("add analytic set %+v: violations = %+v, err = %v", pairs, vs, err)
	}
	return set, created
}

// valueTree возвращает полные коды значений аналитики в порядке lft с отступом по уровню.
func (e *testEnv) valueTree(analytic ledger.AnalyticID) []string {
	e.t.Helper()
	list, err := e.svc.ListAnalyticValues(e.ctx, analytic)
	if err != nil {
		e.t.Fatal(err)
	}
	res := make([]string, len(list))
	for i, v := range list {
		res[i] = ind(int(v.Level), v.FullCode)
	}
	return res
}

// setIDs возвращает id наборов, удовлетворяющих условиям.
func (e *testEnv) setIDs(conds ...ledger.AnalyticPair) []ledger.AnalyticSetID {
	e.t.Helper()
	sets, err := e.svc.ListAnalyticSets(e.ctx, ledger.AnalyticSetFilter{Conditions: conds})
	if err != nil {
		e.t.Fatal(err)
	}
	res := []ledger.AnalyticSetID{}
	for _, s := range sets {
		res = append(res, s.ID)
	}
	return res
}

// assertAnalyticForest проверяет инварианты леса значений аналитик: сквозная нумерация вложенных множеств, уровень
// по полному коду (первый сегмент - код аналитики), полный код начинается с кода аналитики, родитель - той же
// аналитики, а полный код потомка начинается с полного кода родителя.
func (e *testEnv) assertAnalyticForest() {
	e.t.Helper()
	type node struct {
		lft, rgt, level, analytic int64
		full, analyticCode        string
	}
	var nodes []node
	err := scanRows(e.ctx, e.svc.DB(), `SELECT v.lft, v.rgt, v.level, v.analytic_id, v.full_code, a.code
	  FROM analytic_value v JOIN analytic_table a ON a.id = v.analytic_id ORDER BY v.lft`, nil,
		func(scan func(...any) error) error {
			var n node
			if err := scan(&n.lft, &n.rgt, &n.level, &n.analytic, &n.full, &n.analyticCode); err != nil {
				return err
			}
			nodes = append(nodes, n)
			return nil
		})
	if err != nil {
		e.t.Fatal(err)
	}
	seen := map[int64]bool{}
	for i, n := range nodes {
		if n.lft >= n.rgt || seen[n.lft] || seen[n.rgt] {
			e.t.Fatalf("broken numbering at %+v", n)
		}
		seen[n.lft], seen[n.rgt] = true, true
		if want := int64(strings.Count(n.full, ledger.FullCodeSeparator)) - 1; n.level != want {
			e.t.Errorf("%s: level = %d, want %d", n.full, n.level, want)
		}
		if !strings.HasPrefix(n.full, n.analyticCode+ledger.FullCodeSeparator) {
			e.t.Errorf("%s: full code does not start with analytic code %q", n.full, n.analyticCode)
		}
		descendants := 0
		for j := i - 1; j >= 0; j-- {
			if p := nodes[j]; p.lft < n.lft && p.rgt > n.rgt {
				if p.analytic != n.analytic || !strings.HasPrefix(n.full, p.full+ledger.FullCodeSeparator) {
					e.t.Errorf("%s: ancestor %s is of another analytic or prefix", n.full, p.full)
				}
				break
			}
		}
		for _, m := range nodes {
			if m.lft > n.lft && m.rgt < n.rgt {
				descendants++
			}
		}
		if int64(descendants*2) != n.rgt-n.lft-1 {
			e.t.Errorf("%s: %d descendants do not fit into [%d, %d]", n.full, descendants, n.lft, n.rgt)
		}
	}
	for i := int64(1); i <= int64(len(nodes)*2); i++ {
		if !seen[i] {
			e.t.Fatalf("number %d is missing", i)
		}
	}
}

func TestSeedAnalytics(t *testing.T) {
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		t.Run(string(lang), func(t *testing.T) {
			env := newTestEnv(t)
			p := env.params()
			p.Language = lang
			env.create("a.ledgerit", p, Options{})
			list, err := env.svc.ListAnalytics(env.ctx)
			if err != nil {
				t.Fatal(err)
			}
			defaults := ledger.DefaultAnalytics()
			if len(list) != len(defaults) {
				t.Fatalf("analytics = %+v", list)
			}
			for i, d := range defaults {
				a := list[i]
				if a.Code != d.Code || a.Name != i18n.T(lang, d.NameKey) || a.SortOrder != int64(i+1)*ledger.AnalyticSortStep {
					t.Errorf("analytic %d = %+v, want %+v", i, a, d)
				}
				values, err := env.svc.ListAnalyticValues(env.ctx, a.ID)
				if err != nil {
					t.Fatal(err)
				}
				if len(values) != 1 || values[0].Code != "MAIN" || values[0].Level != 0 || values[0].ParentID != 0 ||
					values[0].FullCode != string(d.Code)+"~MAIN" || values[0].Name != i18n.T(lang, ledger.DefaultAnalyticValueNameKey) {
					t.Errorf("values of %s = %+v", a.Code, values)
				}
			}
			if got := []string{string(list[0].Code), string(list[1].Code), string(list[2].Code)}; !reflect.DeepEqual(got,
				[]string{"PROJECT", "COST_CENTER", "COUNTERPARTY"}) {
				t.Errorf("order = %v", got)
			}
			env.assertAnalyticForest()
		})
	}
}

func TestAnalyticSchemaConstraints(t *testing.T) {
	env := analyticEnv(t)
	a := env.createAnalytic("A", "A")
	b := env.createAnalytic("B", "B")
	a1 := env.createValue(a.ID, 0, "1")
	b1 := env.createValue(b.ID, 0, "1")
	set, _ := env.addSet(ledger.AnalyticPair{Analytic: a.ID, Value: a1.ID})
	tests := []struct {
		name    string
		query   string
		args    []any
		wantErr string
	}{
		{"analytic duplicate code", `INSERT INTO analytic_table (code, name, sort_order) VALUES ('A', 'x', 1)`, nil, "UNIQUE"},
		{"analytic code with tilde", `INSERT INTO analytic_table (code, name, sort_order) VALUES ('X~Y', 'x', 1)`, nil, "CHECK"},
		{"analytic empty code", `INSERT INTO analytic_table (code, name, sort_order) VALUES ('', 'x', 1)`, nil, "CHECK"},
		{"analytic empty name", `INSERT INTO analytic_table (code, name, sort_order) VALUES ('X', '', 1)`, nil, "CHECK"},
		{"analytic check hierarchy not bool", `UPDATE analytic_table SET check_hierarchy = 2 WHERE id = ?`,
			[]any{int64(a.ID)}, "CHECK"},
		{"value duplicate full code", `INSERT INTO analytic_value (analytic_id, lft, rgt, level, code, full_code, name)
		  VALUES (?, 100, 101, 0, '1', 'A~1', 'x')`, []any{int64(a.ID)}, "UNIQUE"},
		{"value code with tilde", `INSERT INTO analytic_value (analytic_id, lft, rgt, level, code, full_code, name)
		  VALUES (?, 100, 101, 0, '1~2', 'A~1~2', 'x')`, []any{int64(a.ID)}, "CHECK"},
		{"value unknown analytic", `INSERT INTO analytic_value (analytic_id, lft, rgt, level, code, full_code, name)
		  VALUES (999, 100, 101, 0, '9', 'Q~9', 'x')`, nil, "FOREIGN KEY"},
		{"value rgt not above lft", `INSERT INTO analytic_value (analytic_id, lft, rgt, level, code, full_code, name)
		  VALUES (?, 100, 100, 0, '9', 'A~9', 'x')`, []any{int64(a.ID)}, "CHECK"},
		{"set empty signature", `INSERT INTO analytic_set (signature) VALUES ('')`, nil, "CHECK"},
		{"set duplicate signature", `INSERT INTO analytic_set (signature) VALUES (?)`, []any{set.Signature}, "UNIQUE"},
		{"item value of another analytic", `INSERT INTO analytic_set_item (set_id, analytic_id, value_id) VALUES (?, ?, ?)`,
			[]any{int64(set.ID), int64(b.ID), int64(a1.ID)}, "FOREIGN KEY"},
		{"item second value of an analytic", `INSERT INTO analytic_set_item (set_id, analytic_id, value_id) VALUES (?, ?, ?)`,
			[]any{int64(set.ID), int64(a.ID), int64(a1.ID)}, "UNIQUE"},
		{"item unknown set", `INSERT INTO analytic_set_item (set_id, analytic_id, value_id) VALUES (999, ?, ?)`,
			[]any{int64(b.ID), int64(b1.ID)}, "FOREIGN KEY"},
		{"item update", `UPDATE analytic_set_item SET value_id = value_id`, nil, "cannot update an analytic set item"},
		{"value id update referenced", `UPDATE analytic_value SET id = 999 WHERE id = ?`, []any{int64(a1.ID)}, "FOREIGN KEY"},
		{"item valid insert", `INSERT INTO analytic_set_item (set_id, analytic_id, value_id) VALUES (?, ?, ?)`,
			[]any{int64(set.ID), int64(b.ID), int64(b1.ID)}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx, err := env.svc.DB().BeginTx(env.ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			_, err = tx.ExecContext(env.ctx, tt.query, tt.args...)
			switch {
			case tt.wantErr == "" && err != nil:
				t.Errorf("unexpected error: %v", err)
			case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
				t.Errorf("err = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestAnalyticCascades(t *testing.T) {
	env := analyticEnv(t)
	a := env.createAnalytic("A", "A")
	b := env.createAnalytic("B", "B")
	a1 := env.createValue(a.ID, 0, "1")
	a2 := env.createValue(a.ID, 0, "2")
	a21 := env.createValue(a.ID, a2.ID, "1")
	b1 := env.createValue(b.ID, 0, "1")
	// Значения B и C встают между деревьями A: удаление A оставляет дыры в середине леса.
	c := env.createAnalytic("C", "C")
	c1 := env.createValue(c.ID, 0, "1")
	a3 := env.createValue(a.ID, 0, "3")
	sA1B1, _ := env.addSet(ledger.AnalyticPair{Analytic: a.ID, Value: a1.ID}, ledger.AnalyticPair{Analytic: b.ID, Value: b1.ID})
	sA21, _ := env.addSet(ledger.AnalyticPair{Analytic: a.ID, Value: a21.ID})
	sB1C1, _ := env.addSet(ledger.AnalyticPair{Analytic: b.ID, Value: b1.ID}, ledger.AnalyticPair{Analytic: c.ID, Value: c1.ID})
	sA3C1, _ := env.addSet(ledger.AnalyticPair{Analytic: a.ID, Value: a3.ID}, ledger.AnalyticPair{Analytic: c.ID, Value: c1.ID})

	// Удаление значения удаляет содержащие его наборы целиком.
	if vs, err := env.svc.DeleteAnalyticValue(env.ctx, a1.ID); err != nil || len(vs) > 0 {
		t.Fatalf("delete value: vs = %+v, err = %v", vs, err)
	}
	env.assertAnalyticForest()
	if got, want := env.setIDs(), []ledger.AnalyticSetID{sA21.ID, sB1C1.ID, sA3C1.ID}; !reflect.DeepEqual(got, want) {
		t.Errorf("sets after value delete = %v, want %v", got, want)
	}
	if n := env.queryInt(`SELECT count(*) FROM analytic_set_item WHERE set_id = ?`, int64(sA1B1.ID)); n != 0 {
		t.Errorf("items of the deleted set = %d", n)
	}

	// Удаление набора удаляет его состав; триггер на удаление состава не мешает.
	if err := env.exec(`DELETE FROM analytic_set WHERE id = ?`, int64(sB1C1.ID)); err != nil {
		t.Fatalf("delete set: %v", err)
	}
	if n := env.queryInt(`SELECT count(*) FROM analytic_set_item WHERE set_id = ?`, int64(sB1C1.ID)); n != 0 {
		t.Errorf("items of the deleted set = %d", n)
	}
	if got, want := env.setIDs(), []ledger.AnalyticSetID{sA21.ID, sA3C1.ID}; !reflect.DeepEqual(got, want) {
		t.Errorf("sets after set delete = %v, want %v", got, want)
	}

	// Удаление аналитики удаляет ее значения и наборы с ними; нумерация леса остается сквозной.
	if vs, err := env.svc.DeleteAnalytic(env.ctx, a.ID); err != nil || len(vs) > 0 {
		t.Fatalf("delete analytic: vs = %+v, err = %v", vs, err)
	}
	env.assertAnalyticForest()
	if n := env.queryInt(`SELECT count(*) FROM analytic_value WHERE analytic_id = ?`, int64(a.ID)); n != 0 {
		t.Errorf("values of the deleted analytic = %d", n)
	}
	if got := env.setIDs(); len(got) != 0 {
		t.Errorf("sets after analytic delete = %v", got)
	}
	if n := env.queryInt(`SELECT count(*) FROM analytic_set_item`); n != 0 {
		t.Errorf("set items after analytic delete = %d", n)
	}
	if got, want := env.valueTree(c.ID), []string{"C~1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("values of C = %v", got)
	}
	// После удаления лес по-прежнему принимает новые значения.
	env.createValue(c.ID, c1.ID, "2")
	env.createValue(b.ID, 0, "2")

	if vs, err := env.svc.DeleteAnalytic(env.ctx, a.ID); err != nil ||
		!reflect.DeepEqual(violationKeys(vs), [][2]string{{"id", ledger.KeyAnalyticUnknown}}) {
		t.Errorf("delete unknown analytic: vs = %+v, err = %v", vs, err)
	}
}

func TestDeleteAnalyticValueViolations(t *testing.T) {
	env := analyticEnv(t)
	a := env.createAnalytic("A", "A")
	g := env.createValue(a.ID, 0, "G")
	env.createValue(a.ID, g.ID, "1")
	tests := []struct {
		name string
		id   ledger.AnalyticValueID
		want [][2]string
	}{
		{"has children", g.ID, [][2]string{{"id", ledger.KeyAnalyticValueHasChildren}}},
		{"unknown", 999, [][2]string{{"id", ledger.KeyAnalyticValueUnknown}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vs, err := env.svc.DeleteAnalyticValue(env.ctx, tt.id)
			if err != nil || !reflect.DeepEqual(violationKeys(vs), tt.want) {
				t.Errorf("vs = %+v, err = %v", vs, err)
			}
		})
	}
}

func TestAnalyticViolations(t *testing.T) {
	env := analyticEnv(t)
	a := env.createAnalytic("A", "Alpha")
	tests := []struct {
		name string
		id   ledger.AnalyticID
		in   ledger.AnalyticInput
		want [][2]string
	}{
		{"invalid code", 0, ledger.AnalyticInput{Code: "A~B", Name: "n"}, [][2]string{{"code", ledger.KeyAnalyticCodeInvalid}}},
		{"empty code and name", 0, ledger.AnalyticInput{Name: " "},
			[][2]string{{"code", ledger.KeyAnalyticCodeInvalid}, {"name", ledger.KeyAnalyticNameRequired}}},
		{"duplicate code", 0, ledger.AnalyticInput{Code: "PROJECT", Name: "n"}, [][2]string{{"code", ledger.KeyAnalyticCodeDuplicate}}},
		{"duplicate code on update", a.ID, ledger.AnalyticInput{Code: "PROJECT", Name: "n"},
			[][2]string{{"code", ledger.KeyAnalyticCodeDuplicate}}},
		{"unknown id", 999, ledger.AnalyticInput{Code: "Z", Name: "n"}, [][2]string{{"id", ledger.KeyAnalyticUnknown}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var (
				vs  []ledger.Violation
				err error
			)
			if tt.id == 0 {
				_, vs, err = env.svc.CreateAnalytic(env.ctx, tt.in)
			} else {
				_, vs, err = env.svc.UpdateAnalytic(env.ctx, tt.id, tt.in)
			}
			if err != nil || !reflect.DeepEqual(violationKeys(vs), tt.want) {
				t.Errorf("vs = %+v, err = %v", vs, err)
			}
		})
	}
	// Код самой аналитики при изменении не считается занятым.
	if got, vs, err := env.svc.UpdateAnalytic(env.ctx, a.ID, ledger.AnalyticInput{Code: "A", Name: " Beta "}); err != nil ||
		len(vs) > 0 || got.Name != "Beta" || got.Code != "A" {
		t.Errorf("update = %+v, vs = %+v, err = %v", got, vs, err)
	}
}

// Признак check_hierarchy сохраняется при создании и изменении и читается списком; по умолчанию - false.
func TestAnalyticCheckHierarchy(t *testing.T) {
	env := analyticEnv(t)
	a := env.createAnalytic("A", "A")
	if a.CheckHierarchy {
		t.Fatalf("created without flag: CheckHierarchy = true")
	}
	b, vs, err := env.svc.CreateAnalytic(env.ctx, ledger.AnalyticInput{Code: "B", Name: "B", CheckHierarchy: true})
	if err != nil || len(vs) > 0 || !b.CheckHierarchy {
		t.Fatalf("create = %+v, vs = %+v, err = %v", b, vs, err)
	}
	got, vs, err := env.svc.UpdateAnalytic(env.ctx, a.ID, ledger.AnalyticInput{Code: "A", Name: "A", CheckHierarchy: true})
	if err != nil || len(vs) > 0 || !got.CheckHierarchy {
		t.Fatalf("update on = %+v, vs = %+v, err = %v", got, vs, err)
	}
	if got, vs, err = env.svc.UpdateAnalytic(env.ctx, b.ID, ledger.AnalyticInput{Code: "B", Name: "B"}); err != nil ||
		len(vs) > 0 || got.CheckHierarchy {
		t.Fatalf("update off = %+v, vs = %+v, err = %v", got, vs, err)
	}
	list, err := env.svc.ListAnalytics(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	flags := map[ledger.AnalyticCode]bool{}
	for _, x := range list {
		flags[x.Code] = x.CheckHierarchy
	}
	if !flags["A"] || flags["B"] {
		t.Errorf("list flags = %v, want A=true, B=false", flags)
	}
}

func TestAnalyticCodeChangeRewritesFullCodes(t *testing.T) {
	env := analyticEnv(t)
	a := env.createAnalytic("A", "A")
	b := env.createAnalytic("B", "B")
	g := env.createValue(a.ID, 0, "G")
	env.createValue(a.ID, g.ID, "1")
	env.createValue(b.ID, 0, "G")
	got, vs, err := env.svc.UpdateAnalytic(env.ctx, a.ID, ledger.AnalyticInput{Code: "AA", Name: "A"})
	if err != nil || len(vs) > 0 || got.Code != "AA" {
		t.Fatalf("update = %+v, vs = %+v, err = %v", got, vs, err)
	}
	env.assertAnalyticForest()
	if got, want := env.valueTree(a.ID), []string{"AA~G", ind(1, "AA~G~1")}; !reflect.DeepEqual(got, want) {
		t.Errorf("values of A = %v, want %v", got, want)
	}
	if got, want := env.valueTree(b.ID), []string{"B~G"}; !reflect.DeepEqual(got, want) {
		t.Errorf("values of B = %v, want %v", got, want)
	}
	// Код, который короче прежнего и совпадает с его началом, тоже заменяет префикс целиком.
	if _, vs, err = env.svc.UpdateAnalytic(env.ctx, a.ID, ledger.AnalyticInput{Code: "A", Name: "A"}); err != nil || len(vs) > 0 {
		t.Fatalf("vs = %+v, err = %v", vs, err)
	}
	if got, want := env.valueTree(a.ID), []string{"A~G", ind(1, "A~G~1")}; !reflect.DeepEqual(got, want) {
		t.Errorf("values of A = %v, want %v", got, want)
	}
}

func TestAnalyticValueEdit(t *testing.T) {
	env := analyticEnv(t)
	a := env.createAnalytic("A", "A")
	g := env.createValue(a.ID, 0, "G")
	h := env.createValue(a.ID, 0, "H")
	x := env.createValue(a.ID, g.ID, "X")
	env.createValue(a.ID, x.ID, "Y")
	if x.FullCode != "A~G~X" || x.Level != 1 || x.ParentID != g.ID || x.Analytic != a.ID {
		t.Errorf("x = %+v", x)
	}
	// Перенос поддерева под другого родителя с переименованием.
	got, vs, err := env.svc.UpdateAnalyticValue(env.ctx, x.ID, ledger.AnalyticValueInput{Analytic: a.ID, Parent: h.ID,
		Code: "Z", Name: " Zed "})
	if err != nil || len(vs) > 0 {
		t.Fatalf("vs = %+v, err = %v", vs, err)
	}
	env.assertAnalyticForest()
	if got.FullCode != "A~H~Z" || got.ParentID != h.ID || got.Name != "Zed" || !got.HasChildren {
		t.Errorf("moved = %+v", got)
	}
	if got, want := env.valueTree(a.ID), []string{"A~G", "A~H", ind(1, "A~H~Z"), ind(2, "A~H~Z~Y")}; !reflect.DeepEqual(got, want) {
		t.Errorf("tree = %v, want %v", got, want)
	}
	// На верхний уровень аналитики.
	if got, vs, err = env.svc.UpdateAnalyticValue(env.ctx, x.ID, ledger.AnalyticValueInput{Analytic: a.ID, Code: "Z",
		Name: "Zed"}); err != nil || len(vs) > 0 || got.FullCode != "A~Z" || got.Level != 0 {
		t.Fatalf("got = %+v, vs = %+v, err = %v", got, vs, err)
	}
	env.assertAnalyticForest()
}

func TestAnalyticValueViolations(t *testing.T) {
	env := analyticEnv(t)
	a := env.createAnalytic("A", "A")
	b := env.createAnalytic("B", "B")
	g := env.createValue(a.ID, 0, "G")
	x := env.createValue(a.ID, g.ID, "X")
	env.createValue(a.ID, 0, "X")
	b1 := env.createValue(b.ID, 0, "1")
	tests := []struct {
		name string
		id   ledger.AnalyticValueID
		in   ledger.AnalyticValueInput
		want [][2]string
	}{
		{"invalid code and empty name", 0, ledger.AnalyticValueInput{Analytic: a.ID, Code: "1~2"},
			[][2]string{{"code", ledger.KeyAnalyticValueCodeInvalid}, {"name", ledger.KeyAnalyticValueNameRequired}}},
		{"unknown analytic", 0, ledger.AnalyticValueInput{Analytic: 999, Code: "Q", Name: "n"},
			[][2]string{{"analytic_id", ledger.KeyAnalyticUnknown}}},
		{"unknown parent", 0, ledger.AnalyticValueInput{Analytic: a.ID, Parent: 999, Code: "Q", Name: "n"},
			[][2]string{{"parent_id", ledger.KeyAnalyticValueParentUnknown}}},
		{"parent of another analytic", 0, ledger.AnalyticValueInput{Analytic: a.ID, Parent: b1.ID, Code: "Q", Name: "n"},
			[][2]string{{"parent_id", ledger.KeyAnalyticValueParentOtherAnalytic}}},
		{"duplicate full code", 0, ledger.AnalyticValueInput{Analytic: a.ID, Parent: g.ID, Code: "X", Name: "n"},
			[][2]string{{"code", ledger.KeyAnalyticValueCodeDuplicate}}},
		{"move to another analytic", x.ID, ledger.AnalyticValueInput{Analytic: b.ID, Code: "X", Name: "n"},
			[][2]string{{"analytic_id", ledger.KeyAnalyticValueAnalyticChange}}},
		{"move under itself", g.ID, ledger.AnalyticValueInput{Analytic: a.ID, Parent: x.ID, Code: "G", Name: "n"},
			[][2]string{{"parent_id", ledger.KeyAnalyticValueParentCycle}}},
		{"move to a taken full code", x.ID, ledger.AnalyticValueInput{Analytic: a.ID, Code: "X", Name: "n"},
			[][2]string{{"parent_id", ledger.KeyAnalyticValueCodeDuplicate}}},
		{"unknown id", 999, ledger.AnalyticValueInput{Analytic: a.ID, Code: "Q", Name: "n"},
			[][2]string{{"id", ledger.KeyAnalyticValueUnknown}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var (
				vs  []ledger.Violation
				err error
			)
			before := env.queryStr(`SELECT group_concat(id || '|' || analytic_id || '|' || lft || '|' || rgt || '|' ||
			  full_code, ';') FROM analytic_value`)
			if tt.id == 0 {
				_, vs, err = env.svc.CreateAnalyticValue(env.ctx, tt.in)
			} else {
				_, vs, err = env.svc.UpdateAnalyticValue(env.ctx, tt.id, tt.in)
			}
			if err != nil || !reflect.DeepEqual(violationKeys(vs), tt.want) {
				t.Errorf("vs = %+v, err = %v", vs, err)
			}
			if after := env.queryStr(`SELECT group_concat(id || '|' || analytic_id || '|' || lft || '|' || rgt || '|' ||
			  full_code, ';') FROM analytic_value`); after != before {
				t.Errorf("values changed: %s -> %s", before, after)
			}
		})
	}
}

func TestAddAnalyticSet(t *testing.T) {
	env := analyticEnv(t)
	a := env.createAnalytic("A", "A")
	b := env.createAnalytic("B", "B")
	g := env.createValue(a.ID, 0, "G")
	b1 := env.createValue(b.ID, 0, "1")
	// Порядок приоритета: B выше A.
	if _, err := env.svc.MoveAnalytic(env.ctx, b.ID, true); err != nil {
		t.Fatal(err)
	}
	set, created := env.addSet(ledger.AnalyticPair{Analytic: b.ID, Value: b1.ID}, ledger.AnalyticPair{Analytic: a.ID, Value: g.ID})
	if !created {
		t.Error("the first add did not create a set")
	}
	wantSig := ledger.AnalyticSignature([]ledger.AnalyticPair{{Analytic: a.ID, Value: g.ID}, {Analytic: b.ID, Value: b1.ID}})
	if set.Signature != wantSig || !strings.HasPrefix(wantSig, itoa(int64(a.ID))+":"+itoa(int64(g.ID))+"|") {
		t.Errorf("signature = %q, want %q", set.Signature, wantSig)
	}
	if len(set.Items) != 2 || set.Items[0].Analytic != b.ID || set.Items[1].Analytic != a.ID ||
		set.Items[1].Value.FullCode != "A~G" || set.Items[0].Value.ID != b1.ID {
		t.Errorf("items = %+v", set.Items)
	}
	// Тот же состав в другом порядке - тот же набор.
	again, created := env.addSet(ledger.AnalyticPair{Analytic: a.ID, Value: g.ID}, ledger.AnalyticPair{Analytic: b.ID, Value: b1.ID})
	if created || again.ID != set.ID {
		t.Errorf("again = %+v, created = %v, want set %d", again, created, set.ID)
	}
	other, created := env.addSet(ledger.AnalyticPair{Analytic: a.ID, Value: g.ID})
	if !created || other.ID == set.ID {
		t.Errorf("other = %+v, created = %v", other, created)
	}
	if n := env.queryInt(`SELECT count(*) FROM analytic_set`); n != 2 {
		t.Errorf("sets = %d", n)
	}
}

func TestAddAnalyticSetViolations(t *testing.T) {
	env := analyticEnv(t)
	a := env.createAnalytic("A", "A")
	b := env.createAnalytic("B", "B")
	a1 := env.createValue(a.ID, 0, "1")
	b1 := env.createValue(b.ID, 0, "1")
	tests := []struct {
		name  string
		pairs []ledger.AnalyticPair
		want  []string
	}{
		{"empty", nil, []string{ledger.KeyAnalyticSetEmpty}},
		{"duplicate analytic", []ledger.AnalyticPair{{Analytic: a.ID, Value: a1.ID}, {Analytic: a.ID, Value: a1.ID}},
			[]string{ledger.KeyAnalyticSetDuplicateAnalytic}},
		{"unknown analytic", []ledger.AnalyticPair{{Analytic: 999, Value: a1.ID}}, []string{ledger.KeyAnalyticUnknown}},
		{"unknown value", []ledger.AnalyticPair{{Analytic: a.ID, Value: 999}}, []string{ledger.KeyAnalyticValueUnknown}},
		{"value of another analytic", []ledger.AnalyticPair{{Analytic: a.ID, Value: b1.ID}},
			[]string{ledger.KeyAnalyticValueOtherAnalytic}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, vs, err := env.svc.AddAnalyticSet(env.ctx, tt.pairs)
			if err != nil {
				t.Fatal(err)
			}
			var keys []string
			for _, v := range vs {
				if v.Field != ledger.FieldAnalyticSetItems {
					t.Errorf("field = %q", v.Field)
				}
				keys = append(keys, v.Key)
			}
			if !reflect.DeepEqual(keys, tt.want) {
				t.Errorf("keys = %v, want %v", keys, tt.want)
			}
		})
	}
	if n := env.queryInt(`SELECT count(*) FROM analytic_set`); n != 0 {
		t.Errorf("sets = %d", n)
	}
}

func TestListAnalyticSetsFilter(t *testing.T) {
	env := analyticEnv(t)
	a := env.createAnalytic("A", "A")
	b := env.createAnalytic("B", "B")
	g := env.createValue(a.ID, 0, "G")
	g1 := env.createValue(a.ID, g.ID, "1")
	g11 := env.createValue(a.ID, g1.ID, "1")
	h := env.createValue(a.ID, 0, "H")
	b1 := env.createValue(b.ID, 0, "1")
	b2 := env.createValue(b.ID, 0, "2")
	pa := func(v ledger.AnalyticValueID) ledger.AnalyticPair {
		return ledger.AnalyticPair{Analytic: a.ID, Value: v}
	}
	pb := func(v ledger.AnalyticValueID) ledger.AnalyticPair {
		return ledger.AnalyticPair{Analytic: b.ID, Value: v}
	}
	sG, _ := env.addSet(pa(g.ID))
	sG11B1, _ := env.addSet(pa(g11.ID), pb(b1.ID))
	sHB1, _ := env.addSet(pa(h.ID), pb(b1.ID))
	sB2, _ := env.addSet(pb(b2.ID))
	sG1B2, _ := env.addSet(pa(g1.ID), pb(b2.ID))
	tests := []struct {
		name  string
		conds []ledger.AnalyticPair
		want  []ledger.AnalyticSetID
	}{
		{"no conditions", nil, []ledger.AnalyticSetID{sG.ID, sG11B1.ID, sHB1.ID, sB2.ID, sG1B2.ID}},
		{"group includes descendants", []ledger.AnalyticPair{pa(g.ID)}, []ledger.AnalyticSetID{sG.ID, sG11B1.ID, sG1B2.ID}},
		{"subgroup", []ledger.AnalyticPair{pa(g1.ID)}, []ledger.AnalyticSetID{sG11B1.ID, sG1B2.ID}},
		{"leaf", []ledger.AnalyticPair{pa(g11.ID)}, []ledger.AnalyticSetID{sG11B1.ID}},
		{"and", []ledger.AnalyticPair{pa(g.ID), pb(b1.ID)}, []ledger.AnalyticSetID{sG11B1.ID}},
		{"other analytic only", []ledger.AnalyticPair{pb(b2.ID)}, []ledger.AnalyticSetID{sB2.ID, sG1B2.ID}},
		{"value of another analytic", []ledger.AnalyticPair{{Analytic: b.ID, Value: g.ID}}, []ledger.AnalyticSetID{}},
		{"unknown value", []ledger.AnalyticPair{pa(999)}, []ledger.AnalyticSetID{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := env.setIDs(tt.conds...); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("sets = %v, want %v", got, tt.want)
			}
		})
	}
	sets, err := env.svc.ListAnalyticSets(env.ctx, ledger.AnalyticSetFilter{Conditions: []ledger.AnalyticPair{pa(g11.ID)}})
	if err != nil || len(sets) != 1 {
		t.Fatalf("sets = %+v, err = %v", sets, err)
	}
	if it := sets[0].Items; len(it) != 2 || it[0].Analytic != a.ID || it[0].Value.ParentID != g1.ID || it[0].Value.Level != 2 ||
		it[1].Analytic != b.ID || it[1].Value.FullCode != "B~1" {
		t.Errorf("items = %+v", it)
	}
}

func TestMoveAnalytic(t *testing.T) {
	env := analyticEnv(t)
	a := env.createAnalytic("A", "A")
	b := env.createAnalytic("B", "B")
	if a.SortOrder != 4*ledger.AnalyticSortStep || b.SortOrder != 5*ledger.AnalyticSortStep {
		t.Errorf("sort orders = %d, %d", a.SortOrder, b.SortOrder)
	}
	codes := func(list []ledger.Analytic) string {
		res := make([]string, len(list))
		for i, x := range list {
			res[i] = string(x.Code)
		}
		return strings.Join(res, ",")
	}
	steps := []struct {
		id   ledger.AnalyticID
		up   bool
		want string
	}{
		{b.ID, true, "PROJECT,COST_CENTER,COUNTERPARTY,B,A"},
		{b.ID, true, "PROJECT,COST_CENTER,B,COUNTERPARTY,A"},
		{a.ID, false, "PROJECT,COST_CENTER,B,COUNTERPARTY,A"},
		{a.ID, true, "PROJECT,COST_CENTER,B,A,COUNTERPARTY"},
	}
	for i, st := range steps {
		list, err := env.svc.MoveAnalytic(env.ctx, st.id, st.up)
		if err != nil {
			t.Fatal(err)
		}
		if got := codes(list); got != st.want {
			t.Errorf("step %d: order = %s, want %s", i, got, st.want)
		}
	}
	first, err := env.svc.ListAnalytics(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if list, err := env.svc.MoveAnalytic(env.ctx, first[0].ID, true); err != nil || codes(list) != codes(first) {
		t.Errorf("move the first up: %s, err = %v", codes(list), err)
	}
	if _, err = env.svc.MoveAnalytic(env.ctx, 999, true); err == nil {
		t.Error("moving an unknown analytic succeeded")
	}
	// Новая аналитика встает последней.
	if c := env.createAnalytic("C", "C"); c.SortOrder != 6*ledger.AnalyticSortStep {
		t.Errorf("sort order of a new analytic = %d", c.SortOrder)
	}
}

// Миграция 38 на БД версии 37 с данными: столбец check_hierarchy добавляется со значением 0 у всех аналитик,
// аналитики сохраняются; откат удаляет столбец.
func TestMigrationAnalyticCheckHierarchy(t *testing.T) {
	env := newTestEnv(t)
	p := env.params()
	p.TestData = true
	path := env.createPlain("m38.ledgerit", p, Options{})
	analytics := env.queryInt(`SELECT count(*) FROM analytic_table`)
	if analytics == 0 {
		t.Fatal("test data has no analytics")
	}
	if err := env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	prov, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = prov.DownTo(env.ctx, 37); err != nil {
		t.Fatal(err)
	}
	const col = `SELECT count(*) FROM pragma_table_info('analytic_table') WHERE name = 'check_hierarchy'`
	if queryInt(t, db, col) != 0 {
		t.Fatal("the column is left after Down")
	}
	mustExecDB(t, env, db, "PRAGMA user_version = 37")
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}

	if err = env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryInt("PRAGMA user_version"); got != latestSchemaVersion {
		t.Errorf("user_version = %d", got)
	}
	if got := env.queryInt(`SELECT count(*) FROM analytic_table`); got != analytics {
		t.Errorf("analytics = %d, want %d", got, analytics)
	}
	if got := env.queryInt(`SELECT count(*) FROM analytic_table WHERE check_hierarchy <> 0`); got != 0 {
		t.Errorf("analytics with the flag set = %d, want 0", got)
	}
}
