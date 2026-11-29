package database

import (
	"errors"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// enumEnv создает окружение с новой БД для тестов перечислений.
func enumEnv(t *testing.T) *testEnv {
	t.Helper()
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	return env
}

// enumItems возвращает строки перечисления code по порядку показа.
func (e *testEnv) enumItems(code ledger.EnumCode) []ledger.EnumItem {
	e.t.Helper()
	list, err := e.svc.ListEnumItems(e.ctx, code)
	if err != nil {
		e.t.Fatal(err)
	}
	return list
}

// enumItem возвращает строку id перечисления code.
func (e *testEnv) enumItem(code ledger.EnumCode, id ledger.EnumItemID) ledger.EnumItem {
	e.t.Helper()
	for _, it := range e.enumItems(code) {
		if it.ID == id {
			return it
		}
	}
	e.t.Fatalf("%s item %q not found", code, id)
	return ledger.EnumItem{}
}

// updateEnum изменяет строки перечисления и проверяет, что ошибки нет.
func (e *testEnv) updateEnum(code ledger.EnumCode, items ...ledger.EnumItem) ([]ledger.EnumItem, []ledger.Violation) {
	e.t.Helper()
	list, vs, err := e.svc.UpdateEnumItems(e.ctx, code, items)
	if err != nil {
		e.t.Fatal(err)
	}
	return list, vs
}

func TestListEnumItemsOrder(t *testing.T) {
	env := enumEnv(t)
	for code := range enumTables {
		list := env.enumItems(code)
		if len(list) == 0 {
			t.Errorf("%s: empty list", code)
		}
		for i := 1; i < len(list); i++ {
			if list[i-1].SortOrder >= list[i].SortOrder {
				t.Errorf("%s: not ordered by sort_order: %+v", code, list)
			}
		}
	}
	kinds := env.enumItems("account_kind")
	if kinds[0].ID != "assets" || kinds[0].Label == "" || kinds[0].SortOrder != 100 {
		t.Errorf("first account kind = %+v", kinds[0])
	}
}

func TestEnumUnknownCode(t *testing.T) {
	env := enumEnv(t)
	if _, err := env.svc.ListEnumItems(env.ctx, "unit"); !errors.Is(err, ledger.ErrUnknownEnum) {
		t.Errorf("list: err = %v, want ErrUnknownEnum", err)
	}
	if _, _, err := env.svc.UpdateEnumItems(env.ctx, "item_type; DROP TABLE item", nil); !errors.Is(err, ledger.ErrUnknownEnum) {
		t.Errorf("update: err = %v, want ErrUnknownEnum", err)
	}
}

func TestUpdateEnumRename(t *testing.T) {
	env := enumEnv(t)
	// У account_kind столбец названия - name.
	assets := env.enumItem("account_kind", "assets")
	list, vs := env.updateEnum("account_kind", ledger.EnumItem{ID: "assets", Label: " My assets ", SortOrder: 50})
	if len(vs) > 0 {
		t.Fatalf("violations: %v", vs)
	}
	if list[0] != (ledger.EnumItem{ID: "assets", Label: " My assets ", SortOrder: 50}) || len(list) != 6 {
		t.Errorf("list = %+v (before %+v)", list, assets)
	}
	if got := env.queryStr(`SELECT name FROM account_kind WHERE id = 'assets'`); got != " My assets " {
		t.Errorf("stored name = %q", got)
	}
}

func TestUpdateEnumSwap(t *testing.T) {
	env := enumEnv(t)
	a, b := env.enumItem("item_type", "item"), env.enumItem("item_type", "service")
	_, vs := env.updateEnum("item_type",
		ledger.EnumItem{ID: a.ID, Label: b.Label, SortOrder: b.SortOrder},
		ledger.EnumItem{ID: b.ID, Label: a.Label, SortOrder: a.SortOrder})
	if len(vs) > 0 {
		t.Fatalf("violations: %v", vs)
	}
	if got := env.enumItem("item_type", a.ID); got.Label != b.Label || got.SortOrder != b.SortOrder {
		t.Errorf("%s = %+v", a.ID, got)
	}
	if got := env.enumItem("item_type", b.ID); got.Label != a.Label || got.SortOrder != a.SortOrder {
		t.Errorf("%s = %+v", b.ID, got)
	}
}

func TestUpdateEnumViolations(t *testing.T) {
	env := enumEnv(t)
	before := env.enumItems("ledger_operation")
	general, exchange := before[0], before[1]
	_, vs := env.updateEnum("ledger_operation",
		ledger.EnumItem{ID: "invent_income", Label: "Renamed", SortOrder: 1}, // корректная строка не сохраняется
		ledger.EnumItem{ID: general.ID, Label: "", SortOrder: general.SortOrder},
		ledger.EnumItem{ID: exchange.ID, Label: before[3].Label, SortOrder: before[4].SortOrder},
	)
	want := []ledger.Violation{
		ledger.EnumLabelRequired(1, general.ID),
		ledger.EnumLabelDuplicate(2, before[3].Label),
		ledger.EnumSortOrderDuplicate(2, before[4].SortOrder),
	}
	if !reflect.DeepEqual(vs, want) {
		t.Errorf("violations = %+v, want %+v", vs, want)
	}
	if vs[0].Field != "items[1].label" || vs[2].Field != "items[2].sort_order" || vs[2].Params["sort_order"] != strconv.FormatInt(before[4].SortOrder, 10) ||
		vs[1].Params["label"] != before[3].Label || vs[0].Key != ledger.KeyEnumLabelRequired {
		t.Errorf("violation details = %+v", vs)
	}
	if after := env.enumItems("ledger_operation"); !reflect.DeepEqual(after, before) {
		t.Errorf("rows changed after violations:\n%+v\nwant\n%+v", after, before)
	}
}

func TestUpdateEnumErrors(t *testing.T) {
	env := enumEnv(t)
	before := env.enumItems("contract_state")
	for name, items := range map[string][]ledger.EnumItem{
		"unknown id":   {{ID: before[0].ID, Label: "X", SortOrder: 1}, {ID: "nope", Label: "Y", SortOrder: 2}},
		"duplicate id": {{ID: before[0].ID, Label: "X", SortOrder: 1}, {ID: before[0].ID, Label: "Y", SortOrder: 2}},
	} {
		_, vs, err := env.svc.UpdateEnumItems(env.ctx, "contract_state", items)
		if err == nil || len(vs) > 0 {
			t.Errorf("%s: vs = %v, err = %v", name, vs, err)
		}
		if name == "unknown id" && !errors.Is(err, ledger.ErrEnumItemNotFound) {
			t.Errorf("%s: err = %v, want ErrEnumItemNotFound", name, err)
		}
	}
	if after := env.enumItems("contract_state"); !reflect.DeepEqual(after, before) {
		t.Errorf("rows changed after error: %+v", after)
	}
}

func TestUpdateEnumNoDatabase(t *testing.T) {
	env := newTestEnv(t)
	if _, err := env.svc.ListEnumItems(env.ctx, "item_type"); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("list: err = %v", err)
	}
	if _, _, err := env.svc.UpdateEnumItems(env.ctx, "item_type", nil); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("update: err = %v", err)
	}
}

// Правка пользователя переживает повторное заполнение перечислений, а недостающая строка, чье название из кода
// занято другой строкой, все равно добавляется: к названию дописывается число.
func TestSeedKeepsUserEnumEdits(t *testing.T) {
	env := enumEnv(t)
	item, service := env.enumItem("item_type", "item"), env.enumItem("item_type", "service")
	if err := env.exec(`DELETE FROM item_type WHERE id = 'service'`); err != nil {
		t.Fatal(err)
	}
	_, vs := env.updateEnum("item_type", ledger.EnumItem{ID: item.ID, Label: service.Label, SortOrder: 7})
	if len(vs) > 0 {
		t.Fatal(vs)
	}
	kind := ledger.EnumItem{ID: "income", Label: "My income", SortOrder: 5}
	if _, vs = env.updateEnum("account_kind", kind); len(vs) > 0 {
		t.Fatal(vs)
	}
	for range 2 {
		if err := fillDictionaries(env.ctx, env.svc.DB()); err != nil {
			t.Fatal(err)
		}
	}
	if got := env.enumItem("item_type", "item"); got.Label != service.Label || got.SortOrder != 7 {
		t.Errorf("item = %+v, want user values", got)
	}
	got := env.enumItem("item_type", "service")
	if !regexp.MustCompile(`^`+regexp.QuoteMeta(service.Label)+` [0-9]+$`).MatchString(got.Label) ||
		got.SortOrder != 107 { // после наибольшего (7 у строки item)
		t.Errorf("service = %+v, want label %q + number and sort order 107", got, service.Label)
	}
	if got := env.enumItem("account_kind", "income"); got != kind {
		t.Errorf("income = %+v, want %+v", got, kind)
	}
	if strings.Contains(env.queryStr(`SELECT group_concat(label) FROM item_type`), "\x01") {
		t.Error("temporary label left in item_type")
	}
}

// Если для недостающей строки не нашлось свободного названия, открытие БД завершается ошибкой ErrDictionaryFill.
func TestSeedNoFreeLabel(t *testing.T) {
	env := newTestEnv(t)
	path := env.create("a.ledgerit", env.params(), Options{})
	service := env.enumItem("item_type", "service")
	if err := env.exec(`DELETE FROM item_type WHERE id = 'service'`); err != nil {
		t.Fatal(err)
	}
	// Заняты название из кода и все варианты с числом.
	if err := env.exec(`WITH RECURSIVE n(i) AS (SELECT -1 UNION ALL SELECT i + 1 FROM n WHERE i < 9999)
		INSERT INTO item_type (id, label, sort_order)
		SELECT 'x' || i, CASE WHEN i < 0 THEN '` + service.Label + `' ELSE '` + service.Label + ` ' || i END, 10000 + i FROM n`); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Open(env.ctx, path, Options{}); !errors.Is(err, ErrDictionaryFill) {
		t.Errorf("open: err = %v, want ErrDictionaryFill", err)
	}
}
