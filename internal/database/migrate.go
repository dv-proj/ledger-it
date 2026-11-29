package database

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/pressly/goose/v3"
	"modernc.org/sqlite" // драйвер SQLite без cgo
)

// ApplicationID - значение PRAGMA application_id файлов БД приложения (ASCII "LEDI").
const ApplicationID int64 = 0x4C454449

// sqliteHeader - первые 16 байт любого файла SQLite.
const sqliteHeader = "SQLite format 3\x00"

// busyTimeoutMS - сколько ждать снятия блокировки файла.
const busyTimeoutMS = 5000

//go:embed migrations/*.sql
var migrationsFS embed.FS

// migrationsDir возвращает файловую систему с миграциями.
func migrationsDir() fs.FS {
	sub, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		panic(fmt.Sprintf("embedded migrations: %v", err)) // каталог встроен при сборке
	}
	return sub
}

// newProvider создает провайдер миграций goose для db.
func newProvider(db *sql.DB) (*goose.Provider, error) {
	p, err := goose.NewProvider(goose.DialectSQLite3, db, migrationsDir())
	if err != nil {
		return nil, fmt.Errorf("create migration provider: %w", err)
	}
	return p, nil
}

// versionRange возвращает номера первой (начальная схема) и последней известных приложению миграций.
func versionRange(p *goose.Provider) (first, latest int64) {
	for i, src := range p.ListSources() {
		if i == 0 || src.Version < first {
			first = src.Version
		}
		latest = max(latest, src.Version)
	}
	return first, latest
}

// latestVersion возвращает номер последней известной приложению миграции.
func latestVersion(p *goose.Provider) int64 {
	_, latest := versionRange(p)
	return latest
}

// dsn строит строку подключения: foreign_keys и busy_timeout действуют на каждом соединении.
func dsn(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("absolute path of %q: %w", path, err)
	}
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // Windows: C:/dir/file -> /C:/dir/file
	}
	u := url.URL{Scheme: "file", Path: p}
	q := url.Values{}
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", busyTimeoutMS))
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// openSQL открывает единственное соединение с файлом; сам файл при этом может не существовать
// (создается SQLite), поэтому вызывающий отвечает за проверки. Кэш подготовленных запросов выключен.
func openSQL(ctx context.Context, path string) (*sql.DB, error) {
	db, _, err := openSQLCached(ctx, path)
	return db, err
}

// openSQLCached - openSQL, возвращающая и выключатель кэша подготовленных запросов соединения (см. stmtcache.go):
// вызывающий включает кэш после миграций и начальной настройки.
func openSQLCached(ctx context.Context, path string) (*sql.DB, *stmtCacheSwitch, error) {
	conn, err := dsn(path)
	if err != nil {
		return nil, nil, err
	}
	base, err := sqlite.NewConnector(conn)
	if err != nil {
		return nil, nil, fmt.Errorf("open database %q: %w", path, err)
	}
	sw := &stmtCacheSwitch{}
	db := sql.OpenDB(cachingConnector{Connector: base, sw: sw})
	db.SetMaxOpenConns(1)
	if err = db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, nil, fmt.Errorf("open database %q: %w", path, err)
	}
	return db, sw, nil
}

// checkFile проверяет, что файл существует и является файлом SQLite (пустой файл допустим).
func checkFile(path string) error {
	st, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("database file %q: %w", path, err)
	}
	if st.IsDir() {
		return fmt.Errorf("database path %q is a directory", path)
	}
	if st.Size() == 0 {
		return nil
	}
	f, err := os.Open(path) //nolint:gosec // путь выбран пользователем в диалоге
	if err != nil {
		return fmt.Errorf("open database file %q: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, len(sqliteHeader))
	if _, err = io.ReadFull(f, head); err != nil || string(head) != sqliteHeader {
		return fmt.Errorf("%w: %q", ErrNotSQLite, path)
	}
	return nil
}

// dbInfo - служебные сведения о файле БД.
type dbInfo struct {
	appID   int64
	version int64
	tables  int64
}

// inspect читает application_id, user_version и число объектов схемы.
func inspect(ctx context.Context, db *sql.DB) (dbInfo, error) {
	var info dbInfo
	queries := []struct {
		sql string
		dst *int64
	}{
		{"PRAGMA application_id", &info.appID},
		{"PRAGMA user_version", &info.version},
		{"SELECT count(*) FROM sqlite_master", &info.tables},
	}
	for _, q := range queries {
		if err := db.QueryRowContext(ctx, q.sql).Scan(q.dst); err != nil {
			return dbInfo{}, fmt.Errorf("%s: %w", q.sql, err)
		}
	}
	return info, nil
}

// checkInfo сверяет файл с приложением: чужая БД, схема предварительной версии (номер ниже первой миграции)
// и схема новее поддерживаемой - ошибки. Пустая БД (без объектов и application_id) считается новой.
func checkInfo(info dbInfo, first, latest int64) error {
	if info.appID == 0 && info.tables == 0 {
		return nil
	}
	if info.appID != ApplicationID {
		return fmt.Errorf("%w (application_id %d)", ErrForeignDatabase, info.appID)
	}
	if info.version > latest {
		return &NewerVersionError{DBVersion: info.version, AppVersion: latest}
	}
	if info.version > 0 && info.version < first {
		return &UnsupportedSchemaError{DBVersion: info.version, MinVersion: first}
	}
	return nil
}

// setJournalMode переключает режим журнала: WAL или DELETE.
func setJournalMode(ctx context.Context, db *sql.DB, wal bool) error {
	want := "delete"
	if wal {
		want = "wal"
	}
	var got string
	if err := db.QueryRowContext(ctx, "PRAGMA journal_mode = "+want).Scan(&got); err != nil {
		return fmt.Errorf("set journal mode %s: %w", want, err)
	}
	if !strings.EqualFold(got, want) {
		return fmt.Errorf("set journal mode %s: database uses %s", want, got)
	}
	return nil
}

// migrate применяет недостающие миграции и записывает application_id и user_version.
func migrate(ctx context.Context, db *sql.DB, p *goose.Provider) error {
	// application_id ставится до миграций: непустая БД всегда помечена приложением.
	if _, err := db.ExecContext(ctx, fmt.Sprintf("PRAGMA application_id = %d", ApplicationID)); err != nil {
		return fmt.Errorf("set application_id: %w", err)
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	version, err := p.GetDBVersion(ctx)
	if err != nil {
		return fmt.Errorf("read migration version: %w", err)
	}
	if _, err = db.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
		return fmt.Errorf("set user_version: %w", err)
	}
	return nil
}

// prepare проверяет БД, ставит режим журнала, применяет миграции и дописывает недостающие типы операций, виды
// счетов и типы номенклатуры. Файл БД остается нетронутым, пока не пройдены проверки на чужую БД и версию схемы.
func prepare(ctx context.Context, db *sql.DB, opts Options) error {
	p, err := newProvider(db)
	if err != nil {
		return err
	}
	info, err := inspect(ctx, db)
	if err != nil {
		return err
	}
	first, latest := versionRange(p)
	if err = checkInfo(info, first, latest); err != nil {
		return err
	}
	if err = setJournalMode(ctx, db, opts.WAL); err != nil {
		return err
	}
	if err = migrate(ctx, db, p); err != nil {
		return err
	}
	// Типы операций и виды счетов, добавленные в приложении после создания БД, дописываются при открытии.
	// Справочники пользователя (места хранения, единицы) добавляются один раз - при переходе с более старой схемы.
	return fillDictionaries(ctx, db, info.version > 0 && info.version < itemsSchemaVersion)
}

// openExisting открывает существующий файл БД и приводит схему к актуальной версии.
func openExisting(ctx context.Context, path string, opts Options) (*sql.DB, error) {
	if err := checkFile(path); err != nil {
		return nil, err
	}
	db, cache, err := openSQLCached(ctx, path)
	if err != nil {
		return nil, err
	}
	if err = prepare(ctx, db, opts); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open database %q: %w", path, err)
	}
	cache.enable() // миграции и начальная настройка - без кэша
	return db, nil
}

// removeSideFiles удаляет побочные файлы SQLite (-wal, -shm, -journal); отсутствие файлов не ошибка.
func removeSideFiles(path string) error {
	var errs []error
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if err := os.Remove(path + suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
