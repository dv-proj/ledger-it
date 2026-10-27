package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	_ "modernc.org/sqlite" // драйвер SQLite без cgo
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Open открывает файл БД с нужными PRAGMA (foreign_keys, WAL, busy_timeout) и одним соединением,
// затем применяет недостающие миграции.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	q := url.Values{}
	for _, p := range []string{"foreign_keys(1)", "journal_mode(WAL)", "busy_timeout(5000)"} {
		q.Add("_pragma", p)
	}
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, fmt.Errorf("sqlite open: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := Migrate(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

type migration struct {
	version int
	name    string
	sql     string
}

func loadMigrations() ([]migration, error) {
	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		return nil, err
	}
	var res []migration
	for _, e := range entries {
		num, _, ok := strings.Cut(e.Name(), "_")
		v, err := strconv.Atoi(num)
		if !ok || err != nil {
			return nil, fmt.Errorf("bad migration file name %q", e.Name())
		}
		body, err := migrationsFS.ReadFile("migrations/" + e.Name())
		if err != nil {
			return nil, err
		}
		res = append(res, migration{v, e.Name(), string(body)})
	}
	sort.Slice(res, func(i, j int) bool { return res[i].version < res[j].version })
	for i, m := range res {
		if m.version != i+1 {
			return nil, fmt.Errorf("migration numbers must go 1..N without gaps, got %s at position %d", m.name, i+1)
		}
	}
	return res, nil
}

// LatestVersion — номер последней встроенной миграции.
func LatestVersion() (int, error) {
	ms, err := loadMigrations()
	return len(ms), err
}

// Migrate применяет все встроенные миграции с номером больше PRAGMA user_version.
func Migrate(ctx context.Context, db *sql.DB) error {
	ms, err := loadMigrations()
	if err != nil {
		return err
	}
	return MigrateTo(ctx, db, len(ms))
}

// MigrateTo применяет миграции до версии target включительно (для тестов миграций на заполненной БД).
func MigrateTo(ctx context.Context, db *sql.DB, target int) error {
	ms, err := loadMigrations()
	if err != nil {
		return err
	}
	cur, err := SchemaVersion(ctx, db)
	if err != nil {
		return err
	}
	for _, m := range ms {
		if m.version <= cur || m.version > target {
			continue
		}
		if err := applyMigration(ctx, db, m); err != nil {
			return fmt.Errorf("migration %s: %w", m.name, err)
		}
	}
	return nil
}

// applyMigration выполняет файл миграции и ставит user_version в одной транзакции.
func applyMigration(ctx context.Context, db *sql.DB, m migration) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, m.sql)
	if err == nil {
		_, err = conn.ExecContext(ctx, "PRAGMA user_version = "+strconv.Itoa(m.version))
	}
	if err == nil {
		var bad int
		// миграция не должна оставлять нарушений внешних ключей
		err = conn.QueryRowContext(ctx, "SELECT count(*) FROM pragma_foreign_key_check").Scan(&bad)
		if err == nil && bad > 0 {
			err = fmt.Errorf("foreign_key_check reports %d violations", bad)
		}
	}
	if err != nil {
		_, _ = conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK")
		return err
	}
	_, err = conn.ExecContext(ctx, "COMMIT")
	return err
}

// SchemaVersion возвращает PRAGMA user_version.
func SchemaVersion(ctx context.Context, q dbtx) (int, error) {
	var v int
	err := q.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v)
	return v, err
}
