package osfs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dv-proj/ledger-it/internal/domain/export"
)

// Единственный тест выгрузки с файловой системой (t.TempDir): временный файл, Commit, Abort, замена.
func TestSinkFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.json")
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }

	// существующий файл заменяется атомарно: до Commit содержимое прежнее, .tmp лежит рядом
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Sink{}.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("new")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "old" || !exists(path+TmpSuffix) {
		t.Fatalf("before commit: %q tmp=%v", b, exists(path+TmpSuffix))
	}
	if err := f.Commit(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "new" || exists(path+TmpSuffix) {
		t.Fatalf("after commit: %q tmp=%v", b, exists(path+TmpSuffix))
	}
	f.Abort() // после Commit безопасен
	if !exists(path) {
		t.Fatal("abort after commit removed the result")
	}

	// Abort: ни целевого, ни .tmp (для нового имени), прежний файл не тронут (для существующего)
	fresh := filepath.Join(dir, "fresh.csv")
	f, err = Sink{}.Create(fresh)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write([]byte("x"))
	f.Abort()
	if exists(fresh) || exists(fresh+TmpSuffix) {
		t.Fatal("abort left files")
	}
	f, _ = Sink{}.Create(path)
	_, _ = f.Write([]byte("zzz"))
	f.Abort()
	if b, _ := os.ReadFile(path); string(b) != "new" || exists(path+TmpSuffix) {
		t.Fatalf("abort changed existing: %q", b)
	}

	// каталога нет
	_, err = Sink{}.Create(filepath.Join(dir, "nope", "a.json"))
	if !errors.Is(err, export.ErrDirMissing) {
		t.Fatalf("missing dir: %v", err)
	}
}

// Reader читает файл целиком и отличает отсутствующий файл.
func TestReaderReadFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "in.json")
	if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, err := (Reader{}).ReadFile(path); err != nil || string(b) != "data" {
		t.Fatalf("ReadFile = %q, %v", b, err)
	}
	if _, err := (Reader{}).ReadFile(path + ".none"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}
}
