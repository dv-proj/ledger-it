package export

import (
	"errors"
	"testing"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

func TestValidatePath(t *testing.T) {
	cases := []struct {
		path string
		f    Format
		zip  bool
		ok   bool
	}{
		{"/tmp/a.json", FormatJSON, false, true},
		{"/tmp/a.CSV", FormatCSV, false, true},
		{"/tmp/a.ods", FormatODS, false, true},
		{"/tmp/a.zip", FormatCSV, true, true},
		{"/tmp/a.zip", FormatCSV, false, false}, // .zip без флага
		{"/tmp/a.csv", FormatCSV, true, false},  // флаг без .zip
		{"/tmp/a.csv", FormatJSON, false, false},
		{"a.json", FormatJSON, false, false}, // относительный
		{"", FormatJSON, false, false},
		{"/tmp/.json", FormatJSON, false, false}, // пустое имя
		{"/tmp/dir/", FormatJSON, false, false},
	}
	for _, c := range cases {
		err := ValidatePath(c.path, c.f, c.zip)
		if (err == nil) != c.ok {
			t.Errorf("ValidatePath(%q,%s,%v) = %v, ok want %v", c.path, c.f, c.zip, err, c.ok)
		}
		if err != nil && !errors.Is(err, shared.ErrValidation) {
			t.Errorf("%q: error %v is not VALIDATION", c.path, err)
		}
	}
}

func TestFormatAndEntryName(t *testing.T) {
	if _, err := ParseFormat("xml"); !errors.Is(err, shared.ErrValidation) {
		t.Fatalf("xml: %v", err)
	}
	for _, f := range Formats {
		if got, err := ParseFormat(string(f)); err != nil || got != f {
			t.Fatalf("%s: %v %v", f, got, err)
		}
	}
	if got := ZipEntryName("/x/jan.zip", FormatCSV); got != "jan.csv" {
		t.Fatalf("entry %q", got)
	}
	if got := ZipEntryName("/x/jan.2026.ZIP", FormatODS); got != "jan.2026.ods" {
		t.Fatalf("entry %q", got)
	}
}

func TestDecimal(t *testing.T) {
	cases := []struct {
		v    int64
		s    shared.Scale
		want string
	}{
		{-125050, 2, "-1250.50"}, {3, 0, "3"}, {-3, 0, "-3"}, {-5, 2, "-0.05"}, {5, 2, "0.05"}, {0, 2, "0.00"},
		{100, 2, "1.00"}, {1, 9, "0.000000001"}, {-1, 9, "-0.000000001"}, {1234567890123, 3, "1234567890.123"},
		{-9223372036854775808, 2, "-92233720368547758.08"}, {9223372036854775807, 0, "9223372036854775807"},
	}
	for _, c := range cases {
		if got := Decimal(c.v, c.s); got != c.want {
			t.Errorf("Decimal(%d,%d) = %q, want %q", c.v, c.s, got, c.want)
		}
	}
	if QtyString(-5, 2) != "-0.05" || ValueString(-5, 2) != "-0.05" {
		t.Fatal("typed helpers")
	}
}

func TestDateStrings(t *testing.T) {
	if got := DateString(20261003); got != "2026-10-03" {
		t.Fatal(got)
	}
	if DateString(0) != "" || DateTimeString(0) != "" || DateTimeISOString(0) != "" {
		t.Fatal("zero must be empty")
	}
	if got := DateTimeString(20261027143005); got != "2026-10-27 14:30:05" {
		t.Fatal(got)
	}
	if got := DateTimeISOString(20261027143005); got != "2026-10-27T14:30:05" {
		t.Fatal(got)
	}
}

func TestRegistry(t *testing.T) {
	r := Registry{}
	if _, ok := r.Writer(FormatJSON); ok {
		t.Fatal("empty registry")
	}
	r.Register(FormatJSON, nil)
	if _, ok := r.Writer(FormatJSON); !ok {
		t.Fatal("registered")
	}
}

func TestDirMissingIs(t *testing.T) {
	var err error = &DirMissingError{Dir: "/x"}
	if !errors.Is(err, ErrDirMissing) {
		t.Fatal("errors.Is")
	}
}
