package database

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Полные коды контрагентов тестового справочника (ledger.TestCounterparties).
var (
	cpPartners = string(ledger.TestCounterpartyPartners)
	cpLandlord = cpPartners + ledger.FullCodeSeparator + string(ledger.TestCounterpartyLandlord)
	cpFriend   = cpPartners + ledger.FullCodeSeparator + string(ledger.TestCounterpartyFriend)
	cpEmployer = string(ledger.TestCounterpartyEmployer)
	cpTax      = string(ledger.TestCounterpartyTax)
	cpUnion    = string(ledger.TestCounterpartyUnion)
	cpBank     = string(ledger.TestCounterpartyBank)
)

// counterpartyTree возвращает полные коды контрагентов в порядке lft с отступом по уровню (как accounts tree).
func (e *testEnv) counterpartyTree() []string {
	e.t.Helper()
	list, err := e.svc.ListCounterparties(e.ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	res := make([]string, len(list))
	for i, c := range list {
		res[i] = ind(int(c.Level), c.FullCode)
	}
	return res
}

// counterparties возвращает контрагентов по полному коду.
func (e *testEnv) counterparties() map[string]ledger.Counterparty {
	e.t.Helper()
	list, err := e.svc.ListCounterparties(e.ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	res := map[string]ledger.Counterparty{}
	for _, c := range list {
		res[c.FullCode] = c
	}
	return res
}

// counterpartyID возвращает id контрагента по полному коду.
func (e *testEnv) counterpartyID(fullCode string) ledger.CounterpartyID {
	e.t.Helper()
	return ledger.CounterpartyID(e.queryInt(`SELECT id FROM counterparty WHERE full_code = ?`, fullCode))
}

// counterpartyDump возвращает содержимое справочника целиком: по нему проверяется, что отклоненная правка
// ничего не меняет.
func (e *testEnv) counterpartyDump() string {
	e.t.Helper()
	return e.queryStr(`SELECT ifnull(group_concat(x, ';'), '') FROM (SELECT id || '|' || lft || '|' || rgt || '|' ||
	  level || '|' || code || '|' || full_code || '|' || name AS x FROM counterparty ORDER BY id)`)
}

// createCounterparty создает контрагента и проверяет отсутствие нарушений и инварианты дерева.
func (e *testEnv) createCounterparty(in ledger.CounterpartyInput) ledger.Counterparty {
	e.t.Helper()
	c, vs, err := e.svc.CreateCounterparty(e.ctx, in)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create counterparty %+v: violations = %+v, err = %v", in, vs, err)
	}
	assertNestedSetOf(e.t, e, tableCounterparties)
	return c
}

// updateCounterparty изменяет контрагента и проверяет отсутствие нарушений и инварианты дерева.
func (e *testEnv) updateCounterparty(id ledger.CounterpartyID, in ledger.CounterpartyInput) ledger.Counterparty {
	e.t.Helper()
	c, vs, err := e.svc.UpdateCounterparty(e.ctx, id, in)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("update counterparty %d: violations = %+v, err = %v", id, vs, err)
	}
	assertNestedSetOf(e.t, e, tableCounterparties)
	return c
}

// counterpartyInput возвращает значения контрагента с полным кодом fullCode для изменения отдельных полей.
func (e *testEnv) counterpartyInput(fullCode string) ledger.CounterpartyInput {
	e.t.Helper()
	c, ok := e.counterparties()[fullCode]
	if !ok {
		e.t.Fatalf("counterparty %q not found", fullCode)
	}
	return ledger.CounterpartyInput{Parent: c.ParentID, Code: c.Code, Name: c.Name, IncomeAccount: c.IncomeAccount.ID,
		WriteoffAccount: c.WriteoffAccount.ID}
}

// violationPairs возвращает нарушения как пары "поле, ключ".
func violationPairs(vs []ledger.Violation) [][2]string {
	res := make([][2]string, len(vs))
	for i, v := range vs {
		res[i] = [2]string{v.Field, v.Key}
	}
	return res
}

func TestCounterpartyNoDatabase(t *testing.T) {
	svc := New()
	if _, err := svc.ListCounterparties(t.Context()); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("list: err = %v", err)
	}
	if _, _, err := svc.CreateCounterparty(t.Context(), ledger.CounterpartyInput{}); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("create: err = %v", err)
	}
	if _, _, err := svc.UpdateCounterparty(t.Context(), 1, ledger.CounterpartyInput{}); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("update: err = %v", err)
	}
	if _, err := svc.DeleteCounterparty(t.Context(), 1); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("delete: err = %v", err)
	}
}

func TestCounterpartiesEmptyByDefault(t *testing.T) {
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	if got := env.counterpartyTree(); len(got) != 0 {
		t.Errorf("counterparties of a new database = %v, want none", got)
	}
}

func TestListCounterparties(t *testing.T) {
	env := accountEnv(t)
	want := []string{cpPartners, ind(1, cpLandlord), ind(1, cpFriend), cpEmployer, cpTax, cpUnion, cpBank}
	if got := env.counterpartyTree(); !reflect.DeepEqual(got, want) {
		t.Fatalf("tree = %v, want %v", got, want)
	}
	assertNestedSetOf(t, env, tableCounterparties)
	byCode := env.counterparties()
	partners, landlord := byCode[cpPartners], byCode[cpLandlord]
	if !partners.HasChildren || partners.ParentID != 0 || landlord.ParentID != partners.ID || landlord.HasChildren {
		t.Errorf("partners = %+v, landlord = %+v", partners, landlord)
	}
	if byCode[cpEmployer].ParentID != 0 || byCode[cpEmployer].HasChildren || byCode[cpEmployer].Name == "" {
		t.Errorf("employer = %+v", byCode[cpEmployer])
	}
	// Тестовые операции используют арендодателя и друга (займы), а договоры - работодателя; группа свободна.
	for code, want := range map[string]bool{cpPartners: false, cpLandlord: true, cpFriend: true, cpEmployer: true} {
		if byCode[code].HasOperations != want {
			t.Errorf("%s has_operations = %v, want %v", code, byCode[code].HasOperations, want)
		}
	}
}

func TestCreateCounterparty(t *testing.T) {
	env := accountEnv(t)
	top := env.createCounterparty(ledger.CounterpartyInput{Code: "SHOP", Name: "  Shop  "})
	if top.FullCode != "SHOP" || top.Level != 0 || top.ParentID != 0 || top.Name != "Shop" || top.HasChildren || top.HasOperations {
		t.Errorf("top = %+v", top)
	}
	child := env.createCounterparty(ledger.CounterpartyInput{Parent: env.counterpartyID(cpPartners), Code: "NEIGHBOR", Name: "Neighbor"})
	if child.FullCode != cpPartners+"~NEIGHBOR" || child.Level != 1 || child.ParentID != env.counterpartyID(cpPartners) {
		t.Errorf("child = %+v", child)
	}
	// Новый потомок встает последним среди потомков родителя; корень - после последнего корня.
	want := []string{cpPartners, ind(1, cpLandlord), ind(1, cpFriend), ind(1, child.FullCode), cpEmployer, cpTax, cpUnion, cpBank, "SHOP"}
	if got := env.counterpartyTree(); !reflect.DeepEqual(got, want) {
		t.Errorf("tree = %v, want %v", got, want)
	}
	if !env.counterparties()[cpPartners].HasChildren {
		t.Error("parent must have children")
	}
}

func TestCreateCounterpartyViolations(t *testing.T) {
	tests := []struct {
		name string
		in   func(e *testEnv) ledger.CounterpartyInput
		want [][2]string
	}{
		{"empty code", func(*testEnv) ledger.CounterpartyInput { return ledger.CounterpartyInput{Code: "", Name: "n"} },
			[][2]string{{"code", "error.counterparty_code_invalid"}}},
		{"code with separator", func(*testEnv) ledger.CounterpartyInput { return ledger.CounterpartyInput{Code: "A~B", Name: "n"} },
			[][2]string{{"code", "error.counterparty_code_invalid"}}},
		{"code with edge spaces", func(*testEnv) ledger.CounterpartyInput { return ledger.CounterpartyInput{Code: " A", Name: "n"} },
			[][2]string{{"code", "error.counterparty_code_invalid"}}},
		{"empty name", func(*testEnv) ledger.CounterpartyInput { return ledger.CounterpartyInput{Code: "X", Name: "  "} },
			[][2]string{{"name", "error.counterparty_name_required"}}},
		{"duplicate at the top level", func(*testEnv) ledger.CounterpartyInput {
			return ledger.CounterpartyInput{Code: ledger.CounterpartyCode(cpEmployer), Name: "n"}
		}, [][2]string{{"code", "error.counterparty_code_duplicate"}}},
		{"duplicate under a parent", func(e *testEnv) ledger.CounterpartyInput {
			return ledger.CounterpartyInput{Parent: e.counterpartyID(cpPartners), Code: "LANDLORD", Name: "n"}
		}, [][2]string{{"code", "error.counterparty_code_duplicate"}}},
		{"unknown parent", func(*testEnv) ledger.CounterpartyInput {
			return ledger.CounterpartyInput{Parent: 9999, Code: "X", Name: "n"}
		}, [][2]string{{"parent_id", "error.counterparty_parent_unknown"}}},
		{"all violations at once", func(*testEnv) ledger.CounterpartyInput {
			return ledger.CounterpartyInput{Parent: 9999, Code: "", Name: ""}
		}, [][2]string{{"code", "error.counterparty_code_invalid"}, {"name", "error.counterparty_name_required"},
			{"parent_id", "error.counterparty_parent_unknown"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := accountEnv(t)
			before := env.counterpartyDump()
			_, vs, err := env.svc.CreateCounterparty(env.ctx, tt.in(env))
			if err != nil {
				t.Fatal(err)
			}
			if got := violationPairs(vs); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("violations = %v, want %v", got, tt.want)
			}
			if after := env.counterpartyDump(); after != before {
				t.Errorf("counterparties changed after a rejected create:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

func TestCounterpartyViolationParams(t *testing.T) {
	env := accountEnv(t)
	_, vs, _ := env.svc.CreateCounterparty(env.ctx, ledger.CounterpartyInput{Parent: env.counterpartyID(cpPartners),
		Code: "FRIEND", Name: "n"})
	if len(vs) != 1 || vs[0].Params["full_code"] != cpFriend {
		t.Errorf("duplicate = %+v", vs)
	}
	_, vs, _ = env.svc.CreateCounterparty(env.ctx, ledger.CounterpartyInput{Parent: 9999, Code: "X", Name: "n"})
	if len(vs) != 1 || vs[0].Params["id"] != "9999" {
		t.Errorf("unknown parent = %+v", vs)
	}
}

func TestUpdateCounterpartyRenamesSubtree(t *testing.T) {
	env := accountEnv(t)
	partners := env.counterpartyID(cpPartners)
	in := env.counterpartyInput(cpPartners)
	in.Code, in.Name = "PEOPLE", "People"
	got := env.updateCounterparty(partners, in)
	if got.FullCode != "PEOPLE" || got.Name != "People" || got.ID != partners {
		t.Errorf("updated = %+v", got)
	}
	want := []string{"PEOPLE", ind(1, "PEOPLE~LANDLORD"), ind(1, "PEOPLE~FRIEND"), cpEmployer, cpTax, cpUnion, cpBank}
	if tree := env.counterpartyTree(); !reflect.DeepEqual(tree, want) {
		t.Errorf("tree = %v, want %v", tree, want)
	}
	// Название и код без смены родителя и кода: полные коды потомков не трогаются.
	in = env.counterpartyInput("PEOPLE~LANDLORD")
	in.Name = "Renamed"
	if c := env.updateCounterparty(env.counterpartyID("PEOPLE~LANDLORD"), in); c.Name != "Renamed" || c.FullCode != "PEOPLE~LANDLORD" {
		t.Errorf("renamed = %+v", c)
	}
}

func TestUpdateCounterpartyMove(t *testing.T) {
	env := accountEnv(t)
	partners, employer := env.counterpartyID(cpPartners), env.counterpartyID(cpEmployer)
	// Группа с потомками - под работодателя (на уровень глубже).
	in := env.counterpartyInput(cpPartners)
	in.Parent = employer
	moved := env.updateCounterparty(partners, in)
	if moved.ParentID != employer || moved.Level != 1 || moved.FullCode != cpEmployer+"~"+cpPartners {
		t.Errorf("moved = %+v", moved)
	}
	want := []string{cpEmployer, ind(1, cpEmployer+"~"+cpPartners), ind(2, cpEmployer+"~"+cpPartners+"~LANDLORD"),
		ind(2, cpEmployer+"~"+cpPartners+"~FRIEND"), cpTax, cpUnion, cpBank}
	if tree := env.counterpartyTree(); !reflect.DeepEqual(tree, want) {
		t.Fatalf("tree = %v, want %v", tree, want)
	}
	if !env.counterparties()[cpEmployer].HasChildren {
		t.Error("new parent must have children")
	}
	// Потомок - на верхний уровень.
	friend := cpEmployer + "~" + cpPartners + "~FRIEND"
	in = env.counterpartyInput(friend)
	in.Parent = 0
	top := env.updateCounterparty(env.counterpartyID(friend), in)
	if top.Level != 0 || top.FullCode != "FRIEND" || top.ParentID != 0 {
		t.Errorf("top = %+v", top)
	}
	want = []string{cpEmployer, ind(1, cpEmployer+"~"+cpPartners), ind(2, cpEmployer+"~"+cpPartners+"~LANDLORD"), cpTax, cpUnion, cpBank, "FRIEND"}
	if tree := env.counterpartyTree(); !reflect.DeepEqual(tree, want) {
		t.Errorf("tree = %v, want %v", tree, want)
	}
}

func TestUpdateCounterpartyViolations(t *testing.T) {
	tests := []struct {
		name string
		code string // полный код изменяемого контрагента
		edit func(e *testEnv, in *ledger.CounterpartyInput)
		want [][2]string
	}{
		{"cycle into itself", cpPartners, func(e *testEnv, in *ledger.CounterpartyInput) { in.Parent = e.counterpartyID(cpPartners) },
			[][2]string{{"parent_id", "error.counterparty_parent_cycle"}}},
		{"cycle into a descendant", cpPartners, func(e *testEnv, in *ledger.CounterpartyInput) { in.Parent = e.counterpartyID(cpLandlord) },
			[][2]string{{"parent_id", "error.counterparty_parent_cycle"}}},
		{"unknown parent", cpEmployer, func(_ *testEnv, in *ledger.CounterpartyInput) { in.Parent = 9999 },
			[][2]string{{"parent_id", "error.counterparty_parent_unknown"}}},
		{"duplicate on rename", cpEmployer, func(_ *testEnv, in *ledger.CounterpartyInput) { in.Code = ledger.CounterpartyCode(cpPartners) },
			[][2]string{{"code", "error.counterparty_code_duplicate"}}},
		{"duplicate on move", cpFriend, func(e *testEnv, in *ledger.CounterpartyInput) {
			in.Parent = 0
			in.Code = ledger.CounterpartyCode(cpEmployer)
		}, [][2]string{{"code", "error.counterparty_code_duplicate"}}},
		{"invalid code and empty name", cpEmployer, func(_ *testEnv, in *ledger.CounterpartyInput) { in.Code, in.Name = "A~B", "" },
			[][2]string{{"code", "error.counterparty_code_invalid"}, {"name", "error.counterparty_name_required"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := accountEnv(t)
			in := env.counterpartyInput(tt.code)
			tt.edit(env, &in)
			before := env.counterpartyDump()
			_, vs, err := env.svc.UpdateCounterparty(env.ctx, env.counterpartyID(tt.code), in)
			if err != nil {
				t.Fatal(err)
			}
			if got := violationPairs(vs); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("violations = %v, want %v", got, tt.want)
			}
			if env.counterpartyDump() != before {
				t.Errorf("counterparties changed after a rejected update")
			}
		})
	}
}

// Перенос группы под контрагента, у которого уже есть потомок с тем же кодом, что у потомка группы, отклоняется
// целиком: полные коды поддерева проверяются все.
func TestUpdateCounterpartyMoveSubtreeDuplicate(t *testing.T) {
	env := accountEnv(t)
	employer := env.createCounterparty(ledger.CounterpartyInput{Code: "TOP", Name: "Top"})
	env.createCounterparty(ledger.CounterpartyInput{Parent: employer.ID, Code: ledger.CounterpartyCode(cpPartners), Name: "Clash"})
	env.createCounterparty(ledger.CounterpartyInput{Parent: employer.ID, Code: ledger.CounterpartyCode(cpPartners + "X"), Name: "No clash"})
	// Группа PARTNERS сама станет TOP~PARTNERS - такой код уже занят.
	in := env.counterpartyInput(cpPartners)
	in.Parent = employer.ID
	before := env.counterpartyDump()
	_, vs, err := env.svc.UpdateCounterparty(env.ctx, env.counterpartyID(cpPartners), in)
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) == 0 || vs[0].Key != ledger.KeyCounterpartyCodeDuplicate || vs[0].Field != "parent_id" ||
		vs[0].Params["full_code"] != "TOP~"+cpPartners {
		t.Errorf("violations = %+v", vs)
	}
	if env.counterpartyDump() != before {
		t.Error("counterparties changed after a rejected move")
	}
}

func TestUpdateCounterpartyUnknownID(t *testing.T) {
	env := accountEnv(t)
	for _, id := range []ledger.CounterpartyID{0, -1, 9999} {
		if _, _, err := env.svc.UpdateCounterparty(env.ctx, id, ledger.CounterpartyInput{Code: "X", Name: "n"}); !errors.Is(err, ErrCounterpartyNotFound) {
			t.Errorf("id %d: err = %v", id, err)
		}
	}
	if _, err := env.svc.DeleteCounterparty(env.ctx, 9999); !errors.Is(err, ErrCounterpartyNotFound) {
		t.Errorf("delete: err = %v", err)
	}
}

func TestDeleteCounterparty(t *testing.T) {
	env := accountEnv(t)
	leaf := env.createCounterparty(ledger.CounterpartyInput{Parent: env.counterpartyID(cpEmployer), Code: "BOSS", Name: "Boss"})
	// Лист без проводок удаляется, нумерация закрывается.
	if vs, err := env.svc.DeleteCounterparty(env.ctx, leaf.ID); err != nil || len(vs) > 0 {
		t.Fatalf("delete leaf: violations = %+v, err = %v", vs, err)
	}
	assertNestedSetOf(t, env, tableCounterparties)
	want := []string{cpPartners, ind(1, cpLandlord), ind(1, cpFriend), cpEmployer, cpTax, cpUnion, cpBank}
	if got := env.counterpartyTree(); !reflect.DeepEqual(got, want) {
		t.Errorf("tree = %v, want %v", got, want)
	}
	// Корень без ссылок удаляется, правее лежащие узлы сдвигаются.
	first := env.createCounterparty(ledger.CounterpartyInput{Code: "FIRST", Name: "First"})
	env.createCounterparty(ledger.CounterpartyInput{Code: "SECOND", Name: "Second"})
	if vs, err := env.svc.DeleteCounterparty(env.ctx, first.ID); err != nil || len(vs) > 0 {
		t.Fatalf("delete root: violations = %+v, err = %v", vs, err)
	}
	assertNestedSetOf(t, env, tableCounterparties)
}

func TestDeleteCounterpartyViolations(t *testing.T) {
	env := accountEnv(t)
	before := env.counterpartyDump()
	// Группа с потомками, среди которых есть использованные в проводках: нарушения "есть потомки".
	vs, err := env.svc.DeleteCounterparty(env.ctx, env.counterpartyID(cpPartners))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := violationPairs(vs), [][2]string{{"id", "error.counterparty_has_children"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("group: violations = %v, want %v", got, want)
	}
	// Лист с проводками в проведенных операциях.
	vs, err = env.svc.DeleteCounterparty(env.ctx, env.counterpartyID(cpLandlord))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := violationPairs(vs), [][2]string{{"id", "error.counterparty_has_operations"},
		{"id", "error.counterparty_default_of_account"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("used leaf: violations = %v, want %v", got, want)
	}
	if env.counterpartyDump() != before {
		t.Error("counterparties changed after rejected deletes")
	}
	// Оба нарушения вместе: у группы есть потомки, и у нее самой есть проводка.
	partners := env.counterpartyID(cpPartners)
	env.saveBatch(ledger.BatchInput{DateTime: postDT, Lines: []ledger.BatchLineInput{
		{AccountID: env.accountID(cCash), Amount: 1, CounterpartyID: partners}}})
	vs, _ = env.svc.DeleteCounterparty(env.ctx, partners)
	if got, want := violationPairs(vs), [][2]string{{"id", "error.counterparty_has_children"},
		{"id", "error.counterparty_has_operations"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("both: violations = %v, want %v", got, want)
	}
}

// Контрагент, использованный только в черновике, тоже не удаляется; после удаления черновика - удаляется.
func TestDeleteCounterpartyUsedInDraft(t *testing.T) {
	env := accountEnv(t)
	const code = "TEMP"
	emp := env.createCounterparty(ledger.CounterpartyInput{Code: code, Name: "Temp"}).ID
	b := env.saveBatch(ledger.BatchInput{DateTime: postDT, Lines: []ledger.BatchLineInput{
		{AccountID: env.accountID(cCash), Amount: 1, CounterpartyID: emp}}})
	if !env.counterparties()[code].HasOperations {
		t.Error("has_operations must be true for a draft line")
	}
	vs, err := env.svc.DeleteCounterparty(env.ctx, emp)
	if err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyCounterpartyHasOperations {
		t.Fatalf("violations = %+v, err = %v", vs, err)
	}
	if _, derr := env.svc.DeleteBatch(env.ctx, b.ID); derr != nil {
		t.Fatal(derr)
	}
	if vs, err = env.svc.DeleteCounterparty(env.ctx, emp); err != nil || len(vs) > 0 {
		t.Errorf("after deleting the draft: violations = %+v, err = %v", vs, err)
	}
}

func TestCounterpartyRandomOperationsKeepTree(t *testing.T) {
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	var ids []ledger.CounterpartyID
	for i := 0; i < 12; i++ {
		var parent ledger.CounterpartyID
		if i > 0 && i%3 != 0 {
			parent = ids[(i*7)%len(ids)]
		}
		c := env.createCounterparty(ledger.CounterpartyInput{Parent: parent, Code: ledger.CounterpartyCode("C" + itoa(int64(i))), Name: "n"})
		ids = append(ids, c.ID)
	}
	for i := 0; i < 20; i++ {
		id, newParent := ids[(i*5)%len(ids)], ids[(i*11+3)%len(ids)]
		if i%4 == 0 {
			newParent = 0
		}
		cur := env.counterpartyByID(id)
		in := ledger.CounterpartyInput{Parent: newParent, Code: cur.Code, Name: cur.Name}
		if _, vs, err := env.svc.UpdateCounterparty(env.ctx, id, in); err != nil {
			t.Fatal(err)
		} else if len(vs) == 0 {
			assertNestedSetOf(t, env, tableCounterparties)
			assertFullCodesMatchTree(t, env)
		}
	}
}

// counterpartyByID возвращает контрагента по id.
func (e *testEnv) counterpartyByID(id ledger.CounterpartyID) ledger.Counterparty {
	e.t.Helper()
	for _, c := range e.counterparties() {
		if c.ID == id {
			return c
		}
	}
	e.t.Fatalf("counterparty %d not found", id)
	return ledger.Counterparty{}
}

// assertFullCodesMatchTree проверяет, что полный код каждого контрагента равен кодам цепочки его предков и его собственному.
func assertFullCodesMatchTree(t *testing.T, env *testEnv) {
	t.Helper()
	list, err := env.svc.ListCounterparties(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[ledger.CounterpartyID]ledger.Counterparty{}
	for _, c := range list {
		byID[c.ID] = c
	}
	for _, c := range list {
		codes := []string{string(c.Code)}
		for p := c.ParentID; p != 0; p = byID[p].ParentID {
			codes = append([]string{string(byID[p].Code)}, codes...)
		}
		if got := strings.Join(codes, ledger.FullCodeSeparator); got != c.FullCode {
			t.Errorf("counterparty %d: full code %q, want %q", c.ID, c.FullCode, got)
		}
	}
}
