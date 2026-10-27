package sqlite

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// БД новее программы не мигрируется и не открывается (ErrNewerDB); миграции не зависят от способа подключения.
func TestMigrateNewerDB(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	latest, err := LatestVersion()
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, "PRAGMA user_version = "+strconv.Itoa(latest+1))
	if err = Migrate(ctx, db); !errors.Is(err, ErrNewerDB) {
		t.Fatalf("Migrate: err = %v; want ErrNewerDB", err)
	}
	if v, _ := SchemaVersion(ctx, db); v != latest+1 {
		t.Fatalf("version changed to %d", v)
	}
}

func TestMigrateOlderDB(t *testing.T) {
	ctx := context.Background()
	db, err := openMemoryRaw(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = MigrateTo(ctx, db, 1); err != nil {
		t.Fatal(err)
	}
	if v, _ := SchemaVersion(ctx, db); v != 1 {
		t.Fatalf("setup version = %d; want 1", v)
	}
	if err = Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	latest, _ := LatestVersion()
	if v, _ := SchemaVersion(ctx, db); v != latest {
		t.Fatalf("version = %d; want %d", v, latest)
	}
}

// Файл, не являющийся базой SQLite, не открывается и не портится.
func TestOpenNotSQLite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.ledger")
	content := []byte("hello, this is not a database at all, definitely not one")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(context.Background(), path); !errors.Is(err, ErrNotLedgerDB) {
		t.Fatalf("err = %v; want ErrNotLedgerDB", err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, content) {
		t.Fatal("file changed by refused Open")
	}
}
