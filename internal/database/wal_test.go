package database

import (
	"testing"
)

func TestJournalMode(t *testing.T) {
	for _, wal := range []bool{false, true} {
		name := map[bool]string{false: "delete", true: "wal"}[wal]
		t.Run("create "+name, func(t *testing.T) {
			env := newTestEnv(t)
			env.create("a.ledgerit", env.params(), Options{WAL: wal})
			if got := env.queryStr("PRAGMA journal_mode"); got != name {
				t.Errorf("journal_mode = %q, want %q", got, name)
			}
		})
	}
}

func TestJournalModeFollowsFlagOnEveryOpen(t *testing.T) {
	env := newTestEnv(t)
	path := env.create("a.ledgerit", env.params(), Options{WAL: true})
	if err := env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		wal  bool
		want string
	}{{false, "delete"}, {true, "wal"}, {false, "delete"}} {
		if err := env.svc.Open(env.ctx, path, Options{WAL: step.wal}); err != nil {
			t.Fatal(err)
		}
		if got := env.queryStr("PRAGMA journal_mode"); got != step.want {
			t.Errorf("WAL=%v: journal_mode = %q, want %q", step.wal, got, step.want)
		}
		if err := env.svc.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSetWAL(t *testing.T) {
	env := newTestEnv(t)
	if err := env.svc.SetWAL(env.ctx, true); err != nil {
		t.Fatalf("SetWAL without a database must be a no-op: %v", err)
	}
	env.create("a.ledgerit", env.params(), Options{})
	for _, step := range []struct {
		enabled bool
		want    string
	}{{true, "wal"}, {true, "wal"}, {false, "delete"}} {
		if err := env.svc.SetWAL(env.ctx, step.enabled); err != nil {
			t.Fatal(err)
		}
		if got := env.queryStr("PRAGMA journal_mode"); got != step.want {
			t.Errorf("SetWAL(%v): journal_mode = %q, want %q", step.enabled, got, step.want)
		}
	}
	if got := env.queryStr("SELECT title FROM settings"); got != "Home" {
		t.Errorf("data is unreadable after switching: %q", got)
	}
}
