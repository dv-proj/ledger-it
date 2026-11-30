package ledger

import (
	"reflect"
	"testing"
)

// Дерево значений одной аналитики для тестов: root (1..6) с потомком child (2..3), отдельное other (7..8).
var (
	tAnalytic = AnalyticID(1)
	tRoot     = AnalyticValue{AnalyticValueRow: AnalyticValueRow{ID: 1, Analytic: 1, Lft: 1, Rgt: 6, FullCode: "R", Name: "root"}}
	tChild    = AnalyticValue{AnalyticValueRow: AnalyticValueRow{ID: 2, Analytic: 1, Lft: 2, Rgt: 3, FullCode: "R~C", Name: "child"}}
	tOther    = AnalyticValue{AnalyticValueRow: AnalyticValueRow{ID: 3, Analytic: 1, Lft: 7, Rgt: 8, FullCode: "O", Name: "other"}}
)

func tSet(v ...AnalyticValue) AnalyticSet {
	var s AnalyticSet
	for _, x := range v {
		s.Items = append(s.Items, AnalyticSetItem{Analytic: x.Analytic, Value: x})
	}
	return s
}

func tAcc(id AccountID) InventAccount {
	return InventAccount{AccountRef: AccountRef{ID: id, FullCode: "A" + string(rune('0'+id))}}
}

func analyticFieldKeys(vs []Violation) []string {
	var res []string
	for _, v := range vs {
		res = append(res, v.Field+" "+v.Key)
	}
	return res
}

func TestAnalyticValueWithin(t *testing.T) {
	if !AnalyticValueWithin(tRoot, tRoot) || !AnalyticValueWithin(tChild, tRoot) {
		t.Error("same value or value below must fit")
	}
	if AnalyticValueWithin(tRoot, tChild) || AnalyticValueWithin(tOther, tRoot) {
		t.Error("parent or value of another branch must not fit")
	}
}

// Совместимость счетов с аналитикой закупки: значение строки перекрывает шапку, значение ниже значения счета
// подходит, отсутствующая в документе аналитика не проверяется, нарушение шапки по нескольким строкам - одно.
func TestPurchAccountAnalyticViolations(t *testing.T) {
	goods := LineItem{Type: ItemType{ID: ItemTypeItem}}
	tbl := PurchTable{Account: tAcc(1), Lines: []PurchLine{
		{Item: goods, Account: tAcc(2)},
		{Item: goods, Account: tAcc(2), Expensed: true, ExpenseAccount: tAcc(3)},
		{Item: goods, Account: tAcc(2)},
	}}
	a := DocAnalytics{
		Header:   tSet(tOther),
		Lines:    []AnalyticSet{{}, {}, tSet(tChild)},
		Accounts: map[AccountID]AnalyticSet{2: tSet(tRoot), 3: tSet(tRoot)},
	}
	// Шапка other вне root у счета склада (строки 0 и 1 - одно нарушение) и счета расходов строки 1;
	// строка 2 перекрывает шапку значением child - подходит.
	got := analyticFieldKeys(PurchAccountAnalyticViolations(tbl, a))
	want := []string{FieldPurchAnalyticSet + " " + KeyAccountAnalyticConflict,
		FieldPurchAnalyticSet + " " + KeyAccountAnalyticConflict}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}

	// Строка с значением вне области - нарушение на поле набора строки.
	a.Header, a.Lines = AnalyticSet{}, []AnalyticSet{{}, {}, tSet(tOther)}
	got = analyticFieldKeys(PurchAccountAnalyticViolations(tbl, a))
	want = []string{LineAnalyticSetField(2) + " " + KeyAccountAnalyticConflict}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("line violations = %v, want %v", got, want)
	}

	// Аналитики нет в документе - значение возьмется из счета, нарушения нет.
	a.Lines = nil
	if vs := PurchAccountAnalyticViolations(tbl, a); len(vs) != 0 {
		t.Errorf("no document analytic: %+v", vs)
	}
}

// Совместимость счетов продажи с аналитикой шапки: проверяются счет оплаты и, если есть товар, счет склада.
func TestSalesAccountAnalyticViolations(t *testing.T) {
	service := LineItem{Type: ItemType{ID: ItemTypeService}}
	tbl := SalesTable{Account: tAcc(1), LocationAccount: tAcc(2), Lines: []SalesLine{{Item: service}}}
	a := DocAnalytics{Header: tSet(tOther), Accounts: map[AccountID]AnalyticSet{2: tSet(tRoot)}}
	if vs := SalesAccountAnalyticViolations(tbl, a); len(vs) != 0 {
		t.Errorf("services only: stock account must not be checked: %+v", vs)
	}
	tbl.Lines = append(tbl.Lines, SalesLine{Item: LineItem{Type: ItemType{ID: ItemTypeItem}}})
	if vs := SalesAccountAnalyticViolations(tbl, a); len(vs) != 1 || vs[0].Field != FieldSalesAnalyticSet ||
		vs[0].Key != KeyAccountAnalyticConflict {
		t.Errorf("goods: %+v", vs)
	}
}
