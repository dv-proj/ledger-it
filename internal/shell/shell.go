// Package shell - логика оболочки приложения, не зависящая от рантайма Wails.
package shell

import (
	"fmt"
	"log/slog"
	"sync"

	"github.com/dv-proj/ledger-it/internal/appstate"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/i18n"
)

// Snapshot - данные для фронтенда о текущем состоянии оболочки.
type Snapshot struct {
	Language  i18n.Lang
	Languages []i18n.Lang
	DBPath    database.Path
	Version   string
}

// db - сервис БД, который использует оболочка.
type db interface {
	Open(path database.Path) error
	Create(path database.Path) error
	Close() error
}

// Shell хранит состояние оболочки и сохраняет каждое изменение через Store.
type Shell struct {
	mu      sync.Mutex
	store   *appstate.Store
	db      db
	state   appstate.State
	version string
	log     *slog.Logger
}

// New создает оболочку с уже загруженным состоянием.
func New(store *appstate.Store, db db, state appstate.State, version string, log *slog.Logger) *Shell {
	return &Shell{store: store, db: db, state: state, version: version, log: log}
}

// Snapshot возвращает текущее состояние оболочки.
func (s *Shell) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Snapshot{Language: s.state.Language, Languages: i18n.Languages(), DBPath: s.state.DBPath, Version: s.version}
}

// Language возвращает текущий язык.
func (s *Shell) Language() i18n.Lang {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Language
}

// Window возвращает сохраненное состояние окна.
func (s *Shell) Window(key appstate.WindowKey) appstate.Window {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Window(key)
}

// SetLanguage переключает язык; неизвестный язык - ошибка.
func (s *Shell) SetLanguage(lang i18n.Lang) error {
	if !i18n.Exists(lang) {
		return fmt.Errorf("unknown language %q", lang)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Language = lang
	s.persistLocked()
	return nil
}

// OpenDatabase открывает БД по выбранному пути и запоминает его.
func (s *Shell) OpenDatabase(path database.Path) error {
	return s.setDatabase(path, s.db.Open, "open")
}

// CreateDatabase создает БД по выбранному пути и запоминает его.
func (s *Shell) CreateDatabase(path database.Path) error {
	return s.setDatabase(path, s.db.Create, "create")
}

func (s *Shell) setDatabase(path database.Path, do func(database.Path) error, what string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := do(path); err != nil {
		return fmt.Errorf("%s database %q: %w", what, path, err)
	}
	s.state.DBPath = path
	s.persistLocked()
	return nil
}

// CloseDatabase закрывает БД и забывает путь.
func (s *Shell) CloseDatabase() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.db.Close(); err != nil {
		return fmt.Errorf("close database: %w", err)
	}
	s.state.DBPath = ""
	s.persistLocked()
	return nil
}

// OpenLastDatabase открывает БД, запомненную в прошлом запуске. При ошибке пишет в лог
// и забывает путь.
func (s *Shell) OpenLastDatabase() {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.state.DBPath
	if path == "" {
		return
	}
	if err := s.db.Open(path); err != nil {
		s.log.Error("failed to open the last database", "path", path, "err", err)
		s.state.DBPath = ""
		s.persistLocked()
	}
}

// SaveWindow сохраняет состояние окна. Для развернутого окна запоминается только флаг,
// размер и позиция остаются прежними.
func (s *Shell) SaveWindow(key appstate.WindowKey, w appstate.Window) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if w.Maximised {
		prev := s.state.Window(key)
		prev.Maximised = true
		w = prev
	} else {
		w.HasPosition = true
	}
	s.state.Windows[key] = w
	s.persistLocked()
}

// persistLocked сохраняет состояние; ошибка только пишется в лог, действие пользователя
// в текущем сеансе остается в силе.
func (s *Shell) persistLocked() {
	if err := s.store.Save(s.state); err != nil {
		s.log.Error("failed to save state", "err", err)
	}
}
