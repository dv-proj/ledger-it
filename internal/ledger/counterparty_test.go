package ledger

import (
	"reflect"
	"testing"
)

func TestCounterpartyCodeValidate(t *testing.T) {
	for code, ok := range map[CounterpartyCode]bool{"A": true, "ООО Ромашка": true, "": false, "A~B": false, " A": false, "A ": false} {
		if err := code.Validate(); (err == nil) != ok {
			t.Errorf("Validate(%q) = %v, want ok = %v", code, err, ok)
		}
	}
	if got := CounterpartyCode("").Validate().Error(); got != "counterparty code is empty" {
		t.Errorf("message = %q", got)
	}
	if got := AccountCode("").Validate().Error(); got != "account code is empty" {
		t.Errorf("account message = %q", got)
	}
}

func TestCounterpartyFullCode(t *testing.T) {
	if got := CounterpartyFullCode("A", "B", "C"); got != "A~B~C" {
		t.Errorf("full code = %q", got)
	}
	if got := CounterpartyFullCode("A"); got != "A" {
		t.Errorf("single full code = %q", got)
	}
}

func TestCounterpartyInputViolations(t *testing.T) {
	if vs := CounterpartyInputViolations(CounterpartyInput{Code: "A", Name: "n"}); len(vs) != 0 {
		t.Errorf("violations = %+v", vs)
	}
	vs := CounterpartyInputViolations(CounterpartyInput{Code: "A~", Name: " "})
	want := []vk{{FieldCounterpartyCode, KeyCounterpartyCodeInvalid}, {FieldCounterpartyName, KeyCounterpartyNameRequired}}
	if got := keysOf(vs); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
}

func TestBuildCounterpartyTree(t *testing.T) {
	rows := []CounterpartyRow{
		{ID: 1, Lft: 1, Rgt: 6}, {ID: 2, Lft: 2, Rgt: 3}, {ID: 3, Lft: 4, Rgt: 5}, {ID: 4, Lft: 7, Rgt: 8},
		{ID: 5, Lft: 9, Rgt: 14}, {ID: 6, Lft: 10, Rgt: 13}, {ID: 7, Lft: 11, Rgt: 12},
	}
	type pc struct {
		parent   CounterpartyID
		children bool
	}
	want := map[CounterpartyID]pc{1: {0, true}, 2: {1, false}, 3: {1, false}, 4: {0, false}, 5: {0, true}, 6: {5, true}, 7: {6, false}}
	got := BuildCounterpartyTree(rows)
	if len(got) != len(rows) {
		t.Fatalf("rows = %d", len(got))
	}
	for _, c := range got {
		if w := want[c.ID]; c.ParentID != w.parent || c.HasChildren != w.children {
			t.Errorf("counterparty %d: parent = %d, children = %v, want %+v", c.ID, c.ParentID, c.HasChildren, w)
		}
	}
	if got = BuildCounterpartyTree(nil); len(got) != 0 {
		t.Errorf("empty tree = %v", got)
	}
}

func TestCounterpartyRequirementDB(t *testing.T) {
	for r, want := range map[CounterpartyRequirement]any{RequirementInherit: nil, RequirementYes: 1, RequirementNo: 0} {
		if got := r.DBValue(); got != want {
			t.Errorf("DBValue(%v) = %v, want %v", r, got, want)
		}
	}
	if RequirementFromDB(0, true) != RequirementInherit || RequirementFromDB(1, false) != RequirementYes ||
		RequirementFromDB(0, false) != RequirementNo {
		t.Error("RequirementFromDB does not invert DBValue")
	}
	if !RequirementNo.Valid() || CounterpartyRequirement(3).Valid() || CounterpartyRequirement(-1).Valid() {
		t.Error("Valid is wrong")
	}
}

func TestBatchCounterpartyViolations(t *testing.T) {
	for _, v := range []Violation{BatchCounterpartyRequired(3), BatchCounterpartyForbidden(3), UnknownBatchCounterparty(3, 9)} {
		if v.Field != "lines[3].counterparty_id" || v.Message == "" {
			t.Errorf("violation = %+v", v)
		}
	}
	if v := UnknownBatchCounterparty(0, 9); v.Params["id"] != "9" || v.Key != KeyBatchCounterpartyUnknown {
		t.Errorf("unknown = %+v", v)
	}
	if v := AccountCounterpartyTrading(5); v.Field != "counterparty_required" || v.Key != KeyAccountCounterpartyTrading {
		t.Errorf("trading = %+v", v)
	}
}

func TestCounterpartyDuplicateParams(t *testing.T) {
	if v := CounterpartyCodeDuplicate(FieldCounterpartyParent, "A~B"); v.Params["full_code"] != "A~B" || v.Field != "parent_id" {
		t.Errorf("duplicate = %+v", v)
	}
	if v := CounterpartyParentUnknown(7); v.Params["id"] != "7" || v.Key != KeyCounterpartyParentUnknown {
		t.Errorf("unknown parent = %+v", v)
	}
	if CounterpartyParentCycle(1, 2).Key != KeyCounterpartyParentCycle || CounterpartyHasChildren(1).Key != KeyCounterpartyHasChildren ||
		CounterpartyHasOperations(1).Field != FieldCounterpartyID {
		t.Error("unexpected delete violations")
	}
}

func TestTestCounterparties(t *testing.T) {
	if got := DefaultCounterparties(); len(got) != 0 {
		t.Errorf("default counterparties = %v, want none", got)
	}
	tree := TestCounterparties()
	if len(tree) == 0 {
		t.Fatal("test counterparties are empty")
	}
	var walk func(nodes []ChartCounterparty, seen map[string]bool)
	walk = func(nodes []ChartCounterparty, seen map[string]bool) {
		for _, n := range nodes {
			if err := n.Code.Validate(); err != nil || n.NameKey == "" || seen[string(n.Code)] {
				t.Errorf("counterparty %+v: err = %v, duplicate = %v", n, err, seen[string(n.Code)])
			}
			seen[string(n.Code)] = true
			walk(n.Children, map[string]bool{})
		}
	}
	walk(tree, map[string]bool{})
}

func TestTestChartCounterpartyRequirements(t *testing.T) {
	got := map[string]CounterpartyRequirement{}
	var walk func(accs []ChartAccount)
	walk = func(accs []ChartAccount) {
		for _, a := range accs {
			if a.CounterpartyRequired != RequirementInherit {
				got[a.NameKey] = a.CounterpartyRequired
			}
			walk(a.Children)
		}
	}
	walk(TestChart("USD"))
	want := map[string]CounterpartyRequirement{"account.housing": RequirementYes, "account.utilities": RequirementNo,
		"account.loans": RequirementYes, "account.salary": RequirementYes, "account.taxes": RequirementYes,
		"account.deposit_interest": RequirementYes, "account.loan_interest": RequirementYes}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("requirements = %v, want %v", got, want)
	}
	walk2 := DefaultChart()
	for _, a := range walk2 {
		if a.CounterpartyRequired != RequirementInherit {
			t.Errorf("default chart account %s has a requirement", a.NameKey)
		}
	}
}
