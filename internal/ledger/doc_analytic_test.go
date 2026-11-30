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

// tCheck - флаг «проверять иерархию» у тестовой аналитики.
var tCheck = map[AnalyticID]bool{tAnalytic: true}

func tValues(pairs []AnalyticPair) []AnalyticValueID {
	var res []AnalyticValueID
	for _, p := range pairs {
		res = append(res, p.Value)
	}
	return res
}

// Таблица истинности одной аналитики (root - «Спец», child - «Спец:Трасса», other - «Трасса»): итог - значение
// документа, иначе счета; значение документа вне значения счета - нарушение на поле документа.
func TestEntryAnalytic(t *testing.T) {
	cases := []struct {
		name      string
		doc, acc  AnalyticSet
		want      []AnalyticValueID
		violation bool
	}{
		{"empty/empty", AnalyticSet{}, AnalyticSet{}, nil, false},
		{"doc/empty", tSet(tOther), AnalyticSet{}, []AnalyticValueID{tOther.ID}, false},
		{"empty/acc", AnalyticSet{}, tSet(tRoot), []AnalyticValueID{tRoot.ID}, false},
		{"other/root", tSet(tOther), tSet(tRoot), []AnalyticValueID{tOther.ID}, true},
		{"root/root", tSet(tRoot), tSet(tRoot), []AnalyticValueID{tRoot.ID}, false},
		{"child/root", tSet(tChild), tSet(tRoot), []AnalyticValueID{tChild.ID}, false},
	}
	acc := AccountRef{ID: 1, FullCode: "A1"}
	for _, tc := range cases {
		pairs, vs := EntryAnalytic(acc, tc.acc, []AnalyticSource{{Field: "hdr", Set: tc.doc}}, tCheck)
		if got := tValues(pairs); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: values = %v, want %v", tc.name, got, tc.want)
		}
		if (len(vs) > 0) != tc.violation || (tc.violation && (vs[0].Field != "hdr" || vs[0].Key != KeyAccountAnalyticConflict ||
			vs[0].Params[ParamAccount] != "A1")) {
			t.Errorf("%s: violations = %+v", tc.name, vs)
		}
	}
	// Без флага «проверять иерархию» значение не проверяется.
	if _, vs := EntryAnalytic(acc, tSet(tRoot), []AnalyticSource{{Field: "hdr", Set: tSet(tOther)}}, nil); len(vs) != 0 {
		t.Errorf("unchecked analytic: %+v", vs)
	}
	// Строка перекрывает шапку и с шапкой не сверяется; нарушение - на поле источника итогового значения.
	list := []AnalyticSource{{Field: "hdr", Set: tSet(tOther)}, {Field: "line", Set: tSet(tChild)}}
	if pairs, vs := EntryAnalytic(acc, tSet(tRoot), list, tCheck); len(vs) != 0 || tValues(pairs)[0] != tChild.ID {
		t.Errorf("line over header: %v %+v", pairs, vs)
	}
	list = []AnalyticSource{{Field: "hdr", Set: tSet(tChild)}, {Field: "line", Set: tSet(tOther)}}
	if _, vs := EntryAnalytic(acc, tSet(tRoot), list, tCheck); len(vs) != 1 || vs[0].Field != "line" {
		t.Errorf("line violation: %+v", vs)
	}
	// Пустой источник ничего не перекрывает.
	list = []AnalyticSource{{Field: "hdr", Set: tSet(tChild)}, {Field: "line"}}
	if pairs, _ := EntryAnalytic(acc, tSet(tRoot), list, tCheck); tValues(pairs)[0] != tChild.ID {
		t.Errorf("empty line overrides header: %v", pairs)
	}
}

// Аналитика проводок закупки: оплата сверяется только с шапкой, проводки строки - с шапкой и строкой по своему счету;
// нарушение шапки по нескольким проводкам одного счета - одно.
func TestPurchEntryAnalytics(t *testing.T) {
	hdr, stock, exp := tAcc(1), tAcc(2), tAcc(3)
	goods := LineItem{ID: 1, Type: ItemType{ID: ItemTypeItem}}
	tbl := PurchTable{AnalyticSet: AnalyticSetRef{ID: 7}, Account: hdr, Location: LocationRef{ID: 9}, LocationAccount: stock, Lines: []PurchLine{
		{Item: goods, Qty: 1, Amount: 10, Account: stock},
		{Item: goods, Qty: 1, Amount: 10, Account: stock, Expensed: true, ExpenseAccount: exp, ExpenseBase: exp},
		{Item: goods, Qty: 1, Amount: 10, Account: stock},
	}}
	plan, vs := PurchPostViolations(tbl)
	if len(vs) != 0 {
		t.Fatalf("plan violations %v", vs)
	}
	if got := plan.EntryAccounts(); !reflect.DeepEqual(got, []AccountID{1, 2, 2, 2, 3, 2}) {
		t.Errorf("entry accounts = %v", got)
	}
	a := DocAnalytics{
		Header: tSet(tOther),
		Lines:  []AnalyticSet{{}, {}, tSet(tChild)},
		Accounts: map[AccountID]DocAccount{1: {AccountRef: hdr.AccountRef, Set: tSet(tOther)},
			2: {AccountRef: stock.AccountRef, Set: tSet(tRoot)}, 3: {AccountRef: exp.AccountRef, Set: tSet(tRoot)}},
		CheckHierarchy: tCheck,
	}
	// Шапка other вне root у счета склада (строки 0, 1 и списание - одно нарушение) и счета расходов строки 1;
	// строка 2 перекрывает шапку значением child.
	sets, vs := plan.EntryAnalytics(a)
	want := []string{FieldPurchAnalyticSet + " " + KeyAccountAnalyticConflict,
		FieldPurchAnalyticSet + " " + KeyAccountAnalyticConflict}
	if got := analyticFieldKeys(vs); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
	if got := tValues(sets[3]); !reflect.DeepEqual(got, []AnalyticValueID{tChild.ID}) {
		t.Errorf("line 2 values = %v", got)
	}
	// Строка со значением вне области счета - нарушение на поле набора строки; оплата строку не видит.
	a.Header, a.Lines = AnalyticSet{}, []AnalyticSet{{}, {}, tSet(tOther)}
	sets, vs = plan.EntryAnalytics(a)
	if got := analyticFieldKeys(vs); !reflect.DeepEqual(got, []string{LineAnalyticSetField(2) + " " + KeyAccountAnalyticConflict}) {
		t.Errorf("line violations = %v", got)
	}
	// Аналитики нет в документе - значения берутся из счетов.
	a.Lines = nil
	sets, vs = plan.EntryAnalytics(a)
	if len(vs) != 0 || !reflect.DeepEqual(tValues(sets[0]), []AnalyticValueID{tOther.ID}) ||
		!reflect.DeepEqual(tValues(sets[1]), []AnalyticValueID{tRoot.ID}) {
		t.Errorf("account values: %v %+v", sets, vs)
	}
}

// Аналитика проводок продажи: все проводки по своим счетам сверяются с шапкой, включая доход.
func TestSalesEntryAnalytics(t *testing.T) {
	hdr, income := tAcc(1), tAcc(2)
	tbl := SalesTable{AnalyticSet: AnalyticSetRef{ID: 7}, Account: hdr, Lines: []SalesLine{{Item: LineItem{ID: 2, Type: ItemType{ID: ItemTypeService}}, Qty: 1,
		Amount: 10, Account: income, IncomeBase: income}}}
	plan, vs := SalesPostViolations(tbl)
	if len(vs) != 0 {
		t.Fatalf("plan violations %v", vs)
	}
	a := DocAnalytics{Header: tSet(tOther), Lines: []AnalyticSet{tSet(tRoot)},
		Accounts: map[AccountID]DocAccount{2: {AccountRef: income.AccountRef, Set: tSet(tRoot)}}, CheckHierarchy: tCheck}
	if _, vs := plan.EntryAnalytics(a); len(vs) != 1 || vs[0].Field != FieldSalesAnalyticSet ||
		vs[0].Params[ParamAccount] != income.FullCode {
		t.Errorf("income: %+v", vs)
	}
}
