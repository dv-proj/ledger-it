package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCreateAndCheckDBFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.ledger")

	if err := createDBFile(path); err != nil {
		t.Fatal(err)
	}

	if fi, _ := os.Stat(path); fi.Size() != 0 {
		t.Fatalf("new db must be empty, size %d", fi.Size())
	}

	if err := checkDBFile(path); err != nil {
		t.Fatalf("empty file must be accepted: %v", err)
	}

	if err := os.WriteFile(path, []byte("not sqlite at all, just text"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := checkDBFile(path); err == nil {
		t.Fatal("foreign file must be rejected")
	}
}

func TestWithDBExt(t *testing.T) {
	if got := withDBExt("x"); got != "x.ledger" {
		t.Errorf("got %q", got)
	}

	if got := withDBExt("x.LEDGER"); got != "x.LEDGER" {
		t.Errorf("got %q", got)
	}
}
