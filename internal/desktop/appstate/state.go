// Package appstate хранит состояние приложения между запусками:
// геометрию окна, путь к последней открытой БД, размеры диалогов и ширины столбцов.
package appstate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	appDir    = "ledger-it"
	stateFile = "state.json"
)

// Window — геометрия главного окна. Нулевые Width/Height означают,
// что геометрия еще не сохранялась.
type Window struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximised bool `json:"maximised"`
}

// HasGeometry сообщает, сохранены ли размеры и положение окна.
func (w Window) HasGeometry() bool {
	return w.Width > 0 && w.Height > 0
}

// Size — размер диалогового окна в CSS-пикселях.
type Size struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// State — сохраняемое состояние приложения.
type State struct {
	Window Window `json:"window"`
	// Language — код языка интерфейса (internal/i18n); пусто — язык по умолчанию. Влияет только на интерфейс, не на данные БД.
	Language string `json:"language,omitempty"`
	// WAL — режим журнала WAL для открываемых БД; по умолчанию выключен. Свойство окружения (диск, синхронизация), не данных.
	WAL bool `json:"wal,omitempty"`
	// LastDB — путь к БД, открытой при закрытии приложения; пусто, если БД была закрыта.
	LastDB string `json:"lastDb,omitempty"`
	// ExportPath — полный путь последнего успешного экспорта; пусто — экспорта ещё не было.
	ExportPath string `json:"exportPath,omitempty"`
	// Dialogs — размеры диалогов, измененные пользователем, по имени диалога (BaseDialog name).
	Dialogs map[string]Size `json:"dialogs,omitempty"`
	// Columns — ширины столбцов таблиц, измененные пользователем: имя таблицы → ключ столбца → ширина в CSS-пикселях.
	Columns map[string]map[string]int `json:"columns,omitempty"`
}

// DefaultPath возвращает путь к файлу состояния в пользовательском каталоге настроек.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("user config dir: %w", err)
	}

	return filepath.Join(dir, appDir, stateFile), nil
}

// Load читает состояние из файла. Отсутствующий файл — не ошибка,
// возвращается пустое состояние.
func Load(path string) (State, error) {
	var st State

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return st, nil
		}

		return st, fmt.Errorf("read state: %w", err)
	}

	if err = json.Unmarshal(data, &st); err != nil {
		return State{}, fmt.Errorf("parse state: %w", err)
	}

	return st, nil
}

// Save атомарно записывает состояние в файл, создавая каталог при необходимости.
func Save(path string, st State) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}

	if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}

	tmp := path + ".tmp"
	if err = os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write state: %w", err)
	}

	if err = os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)

		return fmt.Errorf("write state: %w", err)
	}

	return nil
}
