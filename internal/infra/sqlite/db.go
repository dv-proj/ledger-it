package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"embed"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"

	_ "modernc.org/sqlite" // драйвер SQLite без cgo
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// ErrNewerDB — БД создана более новой версией программы (PRAGMA user_version больше числа встроенных миграций).
// Старая программа не открывает такую БД: не мигрирует и ничего не пишет.
var ErrNewerDB = errors.New("база создана более новой версией программы")

// ErrNotLedgerDB — файл не является базой SQLite.
var ErrNotLedgerDB = errors.New("файл не является базой данных Legder It")

// sqliteMagic — заголовок файла SQLite; user_version лежит в заголовке по смещению 60 (big-endian).
var sqliteMagic = []byte("SQLite format 3\x00")

// precheckFile читает заголовок существующего непустого файла до открытия драйвером (PRAGMA journal_mode
// на открытии уже пишет в файл), отсекает не-SQLite файлы и БД новее поддерживаемой версии.
// Окончательная проверка — в MigrateTo (учитывает WAL).
func precheckFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return nil //nolint:nilerr // нет файла — будет создан; прочие ошибки поймает драйвер
	}
	defer f.Close()
	hdr := make([]byte, 64)
	n, err := io.ReadFull(f, hdr)
	if n == 0 {
		return nil // пустой файл — новая БД
	}
	if err != nil || !bytes.HasPrefix(hdr, sqliteMagic) {
		return ErrNotLedgerDB
	}
	latest, err := LatestVersion()
	if err != nil {
		return err
	}
	if v := int(binary.BigEndian.Uint32(hdr[60:64])); v > latest {
		return fmt.Errorf("%w: schema version %d, supported %d", ErrNewerDB, v, latest)
	}
	return nil
}

// Option — параметр Open.
type Option func(*openOptions)

type openOptions struct{ wal bool }

// WithWAL включает режим журнала WAL (рядом с файлом БД появляются -wal и -shm). По умолчанию режим выключен:
// journal_mode=DELETE, причём БД, ранее открытая в WAL, возвращается в DELETE.
func WithWAL(on bool) Option { return func(o *openOptions) { o.wal = on } }

// dsn строит строку подключения: PRAGMA задаются в DSN и действуют на каждое соединение.
func dsn(path string, wal bool) string {
	journal := "journal_mode(DELETE)"
	if wal {
		journal = "journal_mode(WAL)"
	}
	q := url.Values{}
	for _, p := range []string{"foreign_keys(1)", journal, "busy_timeout(5000)"} {
		q.Add("_pragma", p)
	}
	return "file:" + path + "?" + q.Encode()
}

// Open открывает файл БД с нужными PRAGMA (foreign_keys, journal_mode, busy_timeout) и одним соединением,
// затем применяет недостающие миграции.
func Open(ctx context.Context, path string, opts ...Option) (*sql.DB, error) {
	if err := precheckFile(path); err != nil {
		return nil, err
	}
	var o openOptions
	for _, opt := range opts {
		opt(&o)
	}
	db, err := sql.Open("sqlite", dsn(path, o.wal))
	if err != nil {
		return nil, fmt.Errorf("sqlite open: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err = Migrate(ctx, db); err != nil {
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
		v, serr := strconv.Atoi(num)
		if !ok || serr != nil {
			return nil, fmt.Errorf("bad migration file name %q", e.Name())
		}
		body, serr := migrationsFS.ReadFile("migrations/" + e.Name())
		if serr != nil {
			return nil, serr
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
	if cur > len(ms) {
		return fmt.Errorf("%w: schema version %d, supported %d", ErrNewerDB, cur, len(ms))
	}
	for _, m := range ms {
		if m.version <= cur || m.version > target {
			continue
		}
		if err = applyMigration(ctx, db, m); err != nil {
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
	// внешние ключи на время миграции отключаются (пересоздание таблиц); PRAGMA действует только вне транзакции,
	// целостность проверяет foreign_key_check перед COMMIT
	if _, err = conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		return err
	}
	defer func() { _, _ = conn.ExecContext(context.WithoutCancel(ctx), "PRAGMA foreign_keys = ON") }()
	if _, err = conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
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
