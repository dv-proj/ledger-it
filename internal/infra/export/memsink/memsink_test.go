package memsink

import (
	"errors"
	"testing"
)

func TestSinkCommitAbort(t *testing.T) {
	s := New()
	s.Put("/a", []byte("old"))
	f, _ := s.Create("/a")
	_, _ = f.Write([]byte("new"))
	if b, _ := s.File("/a"); string(b) != "old" {
		t.Fatal("content changed before commit")
	}
	if err := f.Commit(); err != nil {
		t.Fatal(err)
	}
	if b, _ := s.File("/a"); string(b) != "new" || len(s.Commits()) != 1 {
		t.Fatal("commit")
	}
	f.Abort()
	g, _ := s.Create("/b")
	g.Abort()
	if len(s.Aborts()) != 1 || s.Aborts()[0] != "/b" {
		t.Fatalf("aborts %v", s.Aborts())
	}
	if _, ok := s.File("/b"); ok {
		t.Fatal("aborted file stored")
	}
	s.WriteErr = errors.New("disk full")
	h, _ := s.Create("/c")
	if _, err := h.Write([]byte("x")); err == nil {
		t.Fatal("write error expected")
	}
}
