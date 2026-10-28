package export

import (
	"errors"
	"fmt"
	"io"
)

// Sink — приёмник результата: единственное место, где появляется файловая система.
type Sink interface {
	// Create открывает запись результата по path. Ничего не публикуется до Commit.
	// Каталог не существует или недоступен → *DirMissingError; прочие ошибки — ошибки записи.
	Create(path string) (SinkFile, error)
}

// SinkFile — результат в процессе записи.
type SinkFile interface {
	io.Writer
	// Commit фиксирует результат по path (атомарно заменяя прежний).
	Commit() error
	// Abort отбрасывает результат, прежнее содержимое по path не затрагивается; безопасен после Commit/Abort.
	Abort()
}

// ErrDirMissing — каталог результата не существует или недоступен (errors.Is).
var ErrDirMissing = errors.New("export: directory is missing")

// DirMissingError — типизированная ошибка Sink.Create «каталога нет».
type DirMissingError struct{ Dir string }

func (e *DirMissingError) Error() string {
	return fmt.Sprintf("export: directory %q is missing", e.Dir)
}

// Is сопоставляет с ErrDirMissing.
func (e *DirMissingError) Is(target error) bool { return target == ErrDirMissing }

// MaxImportBytes — предельный размер читаемого файла импорта.
const MaxImportBytes = 64 << 20

// ErrFileTooLarge — файл импорта больше MaxImportBytes (errors.Is).
var ErrFileTooLarge = errors.New("export: file is too large")

// Reader читает файл импорта целиком: единственное место чтения с ФС (парный к Sink).
type Reader interface {
	// ReadFile возвращает содержимое path; нет файла → ошибка, для которой errors.Is(err, fs.ErrNotExist);
	// размер больше MaxImportBytes → ErrFileTooLarge.
	ReadFile(path string) ([]byte, error)
}
