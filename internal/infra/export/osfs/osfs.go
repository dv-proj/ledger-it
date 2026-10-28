// Package osfs — export.Sink и export.Reader на файловой системе ОС: запись во временный файл рядом, Commit = Sync + rename.
package osfs

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	"github.com/dv-proj/ledger-it/internal/domain/export"
)

// TmpSuffix — суффикс временного файла рядом с результатом.
const TmpSuffix = ".tmp"

// Sink — приёмник на ОС.
type Sink struct{}

var _ export.Sink = Sink{}

// Create открывает <path>.tmp в каталоге результата; нет каталога → *export.DirMissingError.
func (Sink) Create(path string) (export.SinkFile, error) {
	dir := filepath.Dir(path)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		if err == nil || errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return nil, &export.DirMissingError{Dir: dir}
		}
		return nil, err
	}
	tmp := path + TmpSuffix
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644) //nolint:gosec // файл экспорта должен читаться пользователем
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return nil, &export.DirMissingError{Dir: dir}
		}
		return nil, err
	}
	return &file{f: f, path: path, tmp: tmp}, nil
}

type file struct {
	f         *os.File
	path, tmp string
	once      sync.Once
}

func (f *file) Write(p []byte) (int, error) { return f.f.Write(p) }

// Commit сбрасывает данные на диск, закрывает файл и заменяет им результат; при ошибке временный файл удаляется.
func (f *file) Commit() (err error) {
	done := false
	f.once.Do(func() {
		done = true
		defer func() {
			if err != nil {
				_ = f.f.Close()
				_ = os.Remove(f.tmp)
			}
		}()
		if err = f.f.Sync(); err != nil {
			return
		}
		if err = f.f.Close(); err != nil {
			return
		}
		err = os.Rename(f.tmp, f.path)
		if err != nil {
			_ = os.Remove(f.tmp)
		}
	})
	if !done {
		return errors.New("osfs: file is already finished")
	}
	return err
}

// Abort закрывает и удаляет временный файл; результат не затрагивается.
func (f *file) Abort() {
	f.once.Do(func() {
		_ = f.f.Close()
		_ = os.Remove(f.tmp)
	})
}

// Reader — чтение файлов импорта с ФС ОС.
type Reader struct{}

var _ export.Reader = Reader{}

// ReadFile читает path целиком, не более export.MaxImportBytes.
func (Reader) ReadFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, export.MaxImportBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > export.MaxImportBytes {
		return nil, export.ErrFileTooLarge
	}
	return data, nil
}
