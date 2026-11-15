package database

import (
	"errors"
	"testing"
)

func TestService(t *testing.T) {
	s := New()
	if s.Path() != "" {
		t.Fatal("a new service must have no open database")
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close with no database: %v", err)
	}
	for name, open := range map[string]func(Path) error{"Open": s.Open, "Create": s.Create} {
		if err := open(""); !errors.Is(err, ErrEmptyPath) {
			t.Errorf("%s: err = %v", name, err)
		}
		if err := open("/x/a.ledger"); err != nil || s.Path() != "/x/a.ledger" {
			t.Errorf("%s: err = %v, path = %q", name, err, s.Path())
		}
		if err := s.Close(); err != nil || s.Path() != "" {
			t.Errorf("Close: err = %v, path = %q", err, s.Path())
		}
	}
}

func TestWithExtension(t *testing.T) {
	for in, want := range map[string]Path{"a": "a.ledger", "a.ledger": "a.ledger", "a.LEDGER": "a.LEDGER", "": "", "a.db": "a.db.ledger"} {
		if got := WithExtension(Path(in)); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}
