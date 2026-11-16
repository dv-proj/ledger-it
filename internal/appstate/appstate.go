// Package appstate - состояние приложения, сохраняемое между запусками.
package appstate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/i18n"
)

// WindowKey - ключ окна приложения.
type WindowKey string

// WindowMain - главное окно.
const WindowMain WindowKey = "main"

// Размеры окна: минимальный и по умолчанию.
const (
	MinWidth      = 640
	MinHeight     = 480
	DefaultWidth  = 1024
	DefaultHeight = 768
)

// Window - состояние окна.
type Window struct {
	X           int  `json:"x"`
	Y           int  `json:"y"`
	Width       int  `json:"width"`
	Height      int  `json:"height"`
	Maximised   bool `json:"maximised"`
	HasPosition bool `json:"has_position"`
}

// DialogBounds - положение и размер диалога.
type DialogBounds struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	HasBounds bool `json:"has_bounds"`
}

// DefaultWindow - состояние окна по умолчанию.
func DefaultWindow() Window {
	return Window{Width: DefaultWidth, Height: DefaultHeight}
}

// State - сохраняемое состояние приложения.
type State struct {
	Language i18n.Lang            `json:"language"`
	DBPath   database.Path        `json:"db_path"`
	WAL      bool                 `json:"wal"`
	Windows  map[WindowKey]Window `json:"windows"`
	// Dialogs - положение и размер диалогов по их ключам.
	Dialogs map[string]DialogBounds `json:"dialogs"`
	// Columns - ширины столбцов таблиц в px: ключ таблицы -> ключ столбца -> ширина.
	Columns map[string]map[string]int `json:"columns"`
}

// Default возвращает состояние по умолчанию; язык определяется по окружению.
func Default() State {
	return State{Language: i18n.Detect(os.Getenv), Windows: map[WindowKey]Window{},
		Dialogs: map[string]DialogBounds{}, Columns: map[string]map[string]int{}}
}

// Window возвращает состояние окна или значение по умолчанию.
func (s State) Window(key WindowKey) Window {
	if w, ok := s.Windows[key]; ok {
		return w
	}
	return DefaultWindow()
}

// normalise исправляет некорректные значения.
func (s *State) normalise() {
	if !i18n.Exists(s.Language) {
		s.Language = i18n.Detect(os.Getenv)
	}
	if s.Windows == nil {
		s.Windows = map[WindowKey]Window{}
	}
	if s.Dialogs == nil {
		s.Dialogs = map[string]DialogBounds{}
	}
	for k, b := range s.Dialogs {
		if b.Width <= 0 || b.Height <= 0 {
			delete(s.Dialogs, k)
		}
	}
	if s.Columns == nil {
		s.Columns = map[string]map[string]int{}
	}
	for t, cols := range s.Columns {
		for c, w := range cols {
			if w <= 0 {
				delete(cols, c)
			}
		}
		if len(cols) == 0 {
			delete(s.Columns, t)
		}
	}
	for k, w := range s.Windows {
		if w.Width < MinWidth || w.Height < MinHeight {
			w.Width, w.Height = DefaultWidth, DefaultHeight
			s.Windows[k] = w
		}
	}
}

// Store - хранилище состояния в JSON-файле.
type Store struct {
	path string
}

// NewStore создает хранилище для файла path.
func NewStore(path string) *Store {
	return &Store{path: path}
}

// DefaultPath возвращает путь к файлу состояния: <UserConfigDir>/ledger-it/state.json.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("user config dir: %w", err)
	}
	return filepath.Join(dir, "ledger-it", "state.json"), nil
}

// Load читает состояние. Отсутствие файла - не ошибка; при битом файле возвращаются
// значения по умолчанию и ошибка, которую вызывающий может записать в лог.
func (s *Store) Load() (State, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Default(), fmt.Errorf("read state: %w", err)
	}
	var st State
	if err = json.Unmarshal(data, &st); err != nil {
		return Default(), fmt.Errorf("parse state %s: %w", s.path, err)
	}
	st.normalise()
	return st, nil
}

// Save атомарно записывает состояние: временный файл в том же каталоге и переименование.
func (s *Store) Save(st State) error {
	if s.path == "" {
		return errors.New("state file path is not set")
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	dir := filepath.Dir(s.path)
	if err = os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, "state-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp state file: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err = tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write state: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("close temp state file: %w", err)
	}
	if err = os.Rename(tmp.Name(), s.path); err != nil {
		return fmt.Errorf("replace state file: %w", err)
	}
	return nil
}
