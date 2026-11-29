// Package database - сервис БД приложения на SQLite: создание файла с миграциями и начальными данными,
// открытие с контролем версии схемы, режим журнала (WAL).
package database

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Path - путь к файлу БД.
type Path string

// Extension - расширение файлов БД.
const Extension = ".ledgerit"

// WithExtension добавляет расширение БД, если пользователь его не указал.
func WithExtension(p Path) Path {
	if p == "" || strings.HasSuffix(strings.ToLower(string(p)), Extension) {
		return p
	}
	return p + Extension
}

// Options - параметры открытия БД.
type Options struct {
	// WAL - использовать режим журнала WAL (иначе DELETE).
	WAL bool
}

// Info - сведения об открытой БД.
type Info struct {
	Path  Path
	Title string
}

// Settings - параметры БД (единственная строка таблицы settings).
type Settings struct {
	CreatedAt       time.Time
	Title           string
	DefaultCurrency ledger.CurrencyID
	Language        i18n.Lang
	// CodeSeparator, DateFormat, TimeFormat и DecimalSeparator - форматы отображения (см. ledger.Formats).
	CodeSeparator    string
	DateFormat       string
	TimeFormat       string
	DecimalSeparator string
}

// Service - сервис БД: держит единственное открытое соединение. Потокобезопасен.
type Service struct {
	mu   sync.Mutex
	path Path
	db   *sql.DB
	// stopKeepAlive останавливает фоновое чтение открытой БД; nil - БД не открыта.
	stopKeepAlive context.CancelFunc
}

// keepAliveInterval - период фонового чтения открытой БД. Держит активным сеанс сетевого диска (SMB):
// без обращений сервер или роутер закрывает простаивающий сеанс, и следующее чтение дает disk I/O error.
const keepAliveInterval = time.Minute

// New создает сервис без открытой БД.
func New() *Service {
	return &Service{}
}

// Open открывает существующий файл БД: проверяет, что это БД приложения, что версия схемы не новее
// поддерживаемой, применяет недостающие миграции и устанавливает режим журнала по opts.
// Ранее открытая БД закрывается только после успешного открытия новой.
func (s *Service) Open(ctx context.Context, path Path, opts Options) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.openLocked(ctx, path, opts)
}

func (s *Service) openLocked(ctx context.Context, path Path, opts Options) error {
	if path == "" {
		return ErrEmptyPath
	}
	db, err := openExisting(ctx, string(path), opts)
	if err != nil {
		return err
	}
	_ = s.closeLocked() // ошибка закрытия прежней БД не мешает работе с новой
	s.path, s.db = path, db
	kaCtx, cancel := context.WithCancel(context.Background())
	s.stopKeepAlive = cancel
	go keepAlive(kaCtx, db, keepAliveInterval)
	return nil
}

// keepAlive периодически читает db (заголовок файла и одну таблицу), пока не отменен ctx. Ошибки только
// пишутся в лог: пользователь увидит их при следующем обычном запросе.
func keepAlive(ctx context.Context, db *sql.DB, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			var n int64
			if err := db.QueryRowContext(ctx, "SELECT count(*) FROM settings").Scan(&n); err != nil && ctx.Err() == nil {
				slog.Warn("database keep-alive read failed", "err", err)
			}
		}
	}
}

// closeLocked закрывает соединение; ошибка закрытия не влияет на состояние сервиса.
func (s *Service) closeLocked() error {
	var err error
	if s.stopKeepAlive != nil {
		s.stopKeepAlive()
		s.stopKeepAlive = nil
	}
	if s.db != nil {
		err = s.db.Close()
	}
	s.path, s.db = "", nil
	return err
}

// Close закрывает БД; без открытой БД ничего не делает.
func (s *Service) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.closeLocked(); err != nil {
		return fmt.Errorf("close database: %w", err)
	}
	return nil
}

// Path возвращает путь открытой БД или пустую строку.
func (s *Service) Path() Path {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.path
}

// SetWAL переключает режим журнала открытой БД; без открытой БД ничего не делает.
func (s *Service) SetWAL(ctx context.Context, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}
	return setJournalMode(ctx, s.db, enabled)
}

// DB возвращает открытую БД для запросов (в том числе из тестов) или nil, если БД не открыта.
// Закрывать возвращенный объект нельзя.
func (s *Service) DB() *sql.DB {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db
}

// Settings читает параметры открытой БД.
func (s *Service) Settings(ctx context.Context) (Settings, error) {
	db := s.DB()
	if db == nil {
		return Settings{}, ErrNoDatabase
	}
	return readSettings(ctx, db)
}

// queryer - то, чем читают одну строку: *sql.DB или *sql.Tx.
type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// scanRows выполняет запрос query и передает каждую строку в row (scan - Scan текущей строки).
func scanRows(ctx context.Context, q rowsQueryer, query string, args []any, row func(scan func(...any) error) error) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err = row(rows.Scan); err != nil {
			return err
		}
	}
	return rows.Err()
}

// readSettings читает единственную строку settings.
func readSettings(ctx context.Context, q queryer) (Settings, error) {
	var (
		res     Settings
		created int64
	)
	err := q.QueryRowContext(ctx,
		`SELECT created_at, title, default_currency_id, language, code_separator, date_format, time_format,
		        decimal_separator FROM settings WHERE id = 1`).
		Scan(&created, &res.Title, &res.DefaultCurrency, &res.Language, &res.CodeSeparator, &res.DateFormat,
			&res.TimeFormat, &res.DecimalSeparator)
	if err != nil {
		return Settings{}, fmt.Errorf("read settings: %w", err)
	}
	if res.CreatedAt, err = ParseDateTime(created); err != nil {
		return Settings{}, err
	}
	return res, nil
}
