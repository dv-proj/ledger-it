package shared

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestParseDate(t *testing.T) {
	ok := []int32{20261027, 20240229, 20000229, 19000101, 20261231}
	for _, v := range ok {
		if d, err := ParseDate(v); err != nil || int32(d) != v {
			t.Errorf("ParseDate(%d) = %v, %v", v, d, err)
		}
	}
	bad := []int32{0, -1, 20261301, 20260001, 20260230, 20230229, 19000229, 20261032, 20260100, 12, 100000101}
	for _, v := range bad {
		if _, err := ParseDate(v); !errors.Is(err, ErrValidation) {
			t.Errorf("ParseDate(%d): want VALIDATION, got %v", v, err)
		}
	}
}

func TestParseDateTime(t *testing.T) {
	if dt, err := ParseDateTime(20261027143005); err != nil || dt.Date() != 20261027 {
		t.Fatalf("got %v %v", dt, err)
	}
	for _, v := range []int64{-1, 20261027240000, 20261027146000, 20261027140060, 20260230000000, 999999999999999} {
		if _, err := ParseDateTime(v); err == nil {
			t.Errorf("ParseDateTime(%d): want error", v)
		}
	}
}

func TestAddDays(t *testing.T) {
	cases := []struct {
		d    Date
		n    int
		want Date
	}{
		{20261027, 0, 20261027},
		{20261027, 5, 20261101},
		{20261231, 1, 20270101},
		{20270101, -1, 20261231},
		{20240228, 1, 20240229}, // високосный год
		{20240229, 1, 20240301},
		{20230228, 1, 20230301},
		{20000228, 2, 20000301}, // 2000 — високосный
		{19000228, 1, 19000301}, // 1900 — нет
		{20240301, -1, 20240229},
		{20261027, 365, 20271027},
		{20240101, 366, 20250101},
	}
	for _, c := range cases {
		if got := c.d.AddDays(c.n); got != c.want {
			t.Errorf("%d.AddDays(%d) = %d, want %d", c.d, c.n, got, c.want)
		}
	}
	if !Date(20260101).Before(20260102) || Date(20260102).Before(20260102) {
		t.Error("Before")
	}
}

func TestAddSubNegOverflow(t *testing.T) {
	if _, err := Amount(math.MaxInt64).Add(1); !errors.Is(err, ErrOverflow) {
		t.Error("Amount.Add overflow")
	}
	if _, err := Amount(math.MinInt64).Add(-1); !errors.Is(err, ErrOverflow) {
		t.Error("Amount.Add underflow")
	}
	if _, err := Amount(math.MinInt64).Neg(); !errors.Is(err, ErrOverflow) {
		t.Error("Amount.Neg")
	}
	if _, err := Amount(0).Sub(math.MinInt64); !errors.Is(err, ErrOverflow) {
		t.Error("Amount.Sub")
	}
	if v, err := Amount(5).Sub(7); err != nil || v != -2 {
		t.Error("Amount.Sub value")
	}
	if _, err := Quantity(math.MaxInt64).Add(1); !errors.Is(err, ErrOverflow) {
		t.Error("Quantity.Add overflow")
	}
	if _, err := Quantity(math.MinInt64).Neg(); !errors.Is(err, ErrOverflow) {
		t.Error("Quantity.Neg")
	}
	if v, err := Quantity(math.MaxInt64).Sub(math.MaxInt64); err != nil || v != 0 {
		t.Error("Quantity.Sub")
	}
}

func TestMulDiv(t *testing.T) {
	cases := []struct {
		v        Amount
		num, den Quantity
		want     Amount
	}{
		{10, 1, 3, 3},    // 3.33
		{10, 2, 3, 7},    // 6.67
		{5, 1, 2, 3},     // 2.5 → 3
		{-5, 1, 2, -3},   // -2.5 → -3
		{5, -1, 2, -3},   // -2.5 → -3
		{-5, -1, 2, 3},   // 2.5 → 3
		{5, 1, -2, -3},   // -2.5 → -3
		{-5, -1, -2, -3}, // -2.5 → -3
		{7, 1, 4, 2},     // 1.75
		{-7, 1, 4, -2},
		{1, 1, 3, 0},
		{0, 5, 7, 0},
		{math.MaxInt64, 2, 2, math.MaxInt64}, // промежуточное произведение не помещается в int64
		{math.MaxInt64, math.MaxInt64, math.MaxInt64, math.MaxInt64},
		{math.MinInt64, 1, 1, math.MinInt64},
	}
	for _, c := range cases {
		got, err := MulDiv(c.v, c.num, c.den)
		if err != nil || got != c.want {
			t.Errorf("MulDiv(%d,%d,%d) = %d, %v; want %d", c.v, c.num, c.den, got, err, c.want)
		}
	}
	if _, err := MulDiv(math.MaxInt64, 2, 1); !errors.Is(err, ErrOverflow) {
		t.Errorf("want OVERFLOW, got %v", err)
	}
	if _, err := MulDiv(math.MinInt64, -1, 1); !errors.Is(err, ErrOverflow) {
		t.Errorf("want OVERFLOW, got %v", err)
	}
	if _, err := MulDiv(1, 1, 0); !errors.Is(err, ErrValidation) {
		t.Errorf("division by zero: %v", err)
	}
}

func TestAllocate(t *testing.T) {
	cases := []struct {
		total Amount
		w     []Quantity
		want  []Amount
	}{
		{100, []Quantity{1, 1, 1}, []Amount{34, 33, 33}}, // остаток 1 → первой из наибольших
		{100, []Quantity{1, 2, 1}, []Amount{25, 50, 25}},
		{100, []Quantity{3, 3, 4}, []Amount{30, 30, 40}},
		{10, []Quantity{1, 1, 1}, []Amount{4, 3, 3}},
		{-100, []Quantity{1, 1, 1}, []Amount{-34, -33, -33}},
		{7, []Quantity{1, 2}, []Amount{2, 5}}, // 2.33→2, 4.67→4, остаток 1 → второй
		{5, []Quantity{1, 1}, []Amount{3, 2}}, // 2.5→2, 2.5→2, остаток 1 → первой
		{0, []Quantity{5, 6}, []Amount{0, 0}},
		{9, []Quantity{0, 9}, []Amount{0, 9}},
	}
	for _, c := range cases {
		got, err := Allocate(c.total, c.w)
		if err != nil {
			t.Errorf("Allocate(%d,%v): %v", c.total, c.w, err)
			continue
		}
		var sum Amount
		for _, g := range got {
			sum += g
		}
		if sum != c.total {
			t.Errorf("Allocate(%d,%v) sum = %d", c.total, c.w, sum)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("Allocate(%d,%v) = %v, want %v", c.total, c.w, got, c.want)
		}
	}
	for _, w := range [][]Quantity{nil, {0, 0}, {-1, 2}} {
		if _, err := Allocate(10, w); !errors.Is(err, ErrValidation) {
			t.Errorf("Allocate weights %v: %v", w, err)
		}
	}
	if _, err := Allocate(1, []Quantity{math.MaxInt64, 1}); !errors.Is(err, ErrOverflow) {
		t.Errorf("weights sum overflow: %v", err)
	}
	if _, err := Allocate(math.MaxInt64, []Quantity{1, 1}); err != nil {
		t.Errorf("max total: %v", err)
	}
}

func TestFormat(t *testing.T) {
	cases := []struct {
		q    Quantity
		s    Scale
		want string
	}{
		{15000000, 2, "150000.00"},
		{250, 0, "250"},
		{5, 2, "0.05"},
		{-5, 2, "-0.05"},
		{-150050, 2, "-1500.50"},
		{0, 3, "0.000"},
		{123456789, 9, "0.123456789"},
		{math.MinInt64, 2, "-92233720368547758.08"},
	}
	for _, c := range cases {
		if got := Format(c.q, c.s); got != c.want {
			t.Errorf("Format(%d,%d) = %q, want %q", c.q, c.s, got, c.want)
		}
	}
	if _, err := NewScale(10); err == nil {
		t.Error("scale 10")
	}
	if s, err := NewScale(9); err != nil || s != 9 {
		t.Error("scale 9")
	}
}

func TestNewCode(t *testing.T) {
	for _, s := range []string{"A", "HOME", "Склад_HOME", strings.Repeat("я", 64), "a b", "a:b"} {
		if _, err := NewCode(s); err != nil {
			t.Errorf("NewCode(%q): %v", s, err)
		}
	}
	for _, s := range []string{"", " A", "A ", "\tA", "A\n", "A|B", "|", strings.Repeat("a", 65), strings.Repeat("я", 65)} {
		if _, err := NewCode(s); !errors.Is(err, ErrInvalidCode) {
			t.Errorf("NewCode(%q): want INVALID_CODE, got %v", s, err)
		}
	}
	if err := Code("A:B").ValidateFor(":"); !errors.Is(err, ErrInvalidCode) {
		t.Error("separator in code")
	}
	if err := Code("A:B").ValidateFor("/"); err != nil {
		t.Error(err)
	}
}

func TestNewSeparator(t *testing.T) {
	for _, s := range []string{":", "/", ".", "→", "-"} {
		if _, err := NewSeparator(s); err != nil {
			t.Errorf("NewSeparator(%q): %v", s, err)
		}
	}
	for _, s := range []string{"", "|", " ", "\t", "\n", "\r", "ab", "::", " "} {
		if _, err := NewSeparator(s); !errors.Is(err, ErrInvalidSeparator) {
			t.Errorf("NewSeparator(%q): want INVALID_SEPARATOR, got %v", s, err)
		}
	}
}

func TestFullCode(t *testing.T) {
	f := FullCode("").Append("EXPENSE").Append("CONSUMPTION").Append("FOOD")
	if f != "EXPENSE|CONSUMPTION|FOOD" || f.Parent() != "EXPENSE|CONSUMPTION" || f.Parent().Parent().Parent() != "" {
		t.Fatalf("append/parent: %q", f)
	}
	if !reflect.DeepEqual(f.Codes(), []Code{"EXPENSE", "CONSUMPTION", "FOOD"}) || f.Last() != "FOOD" {
		t.Errorf("codes: %v", f.Codes())
	}
	if FullCode("").Codes() != nil {
		t.Error("empty codes")
	}
	if f.Display(":") != "EXPENSE:CONSUMPTION:FOOD" || f.Display("/") != "EXPENSE/CONSUMPTION/FOOD" {
		t.Error("display")
	}
	for _, in := range []string{"A|B|C", "A:B:C"} {
		if got, err := ParseDisplayCode(in, ":"); err != nil || got != "A|B|C" {
			t.Errorf("ParseDisplayCode(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "A||B", "|A", "A|", " A|B"} {
		if _, err := ParseDisplayCode(in, ":"); !errors.Is(err, ErrInvalidCode) {
			t.Errorf("ParseDisplayCode(%q): %v", in, err)
		}
	}
}

func TestErrors(t *testing.T) {
	err := Validation("kind", "bad").With("x", 1)
	if !errors.Is(err, ErrValidation) || errors.Is(err, ErrConflict) || err.Details["field"] != "kind" || err.Details["x"] != 1 {
		t.Fatalf("%v %v", err, err.Details)
	}
	if ErrValidation.Details != nil {
		t.Error("sentinel mutated")
	}
	if e, ok := AsError(NotFound("account", 7)); !ok || e.Name != NameNotFound {
		t.Error("AsError")
	}
}

func TestNestedSet(t *testing.T) {
	s := NestedSet{Left: 2, Right: 7}
	if s.IsLeaf() || s.Descendants() != 2 || !s.Contains(NestedSet{Left: 3, Right: 4}) || s.Contains(NestedSet{Left: 1, Right: 4}) {
		t.Error("nested set helpers")
	}
	if !(NestedSet{Left: 3, Right: 4}).IsLeaf() {
		t.Error("leaf")
	}
}

func TestEnumValuesUnique(t *testing.T) {
	for tbl, vs := range EnumValues() {
		seen := map[string]bool{}
		for _, v := range vs {
			if seen[v] {
				t.Errorf("%s: duplicate %s", tbl, v)
			}
			seen[v] = true
		}
	}
}
