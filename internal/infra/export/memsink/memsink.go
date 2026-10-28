// Package memsink — export.Sink в памяти для тестов и e2e: буфер на каждый path, учёт Commit и Abort.
package memsink

import (
	"bytes"
	"io/fs"
	"sync"

	"github.com/dv-proj/ledger-it/internal/domain/export"
)

// Sink — приёмник в памяти. Ошибки CreateErr, WriteErr и CommitErr (если заданы) возвращают
// соответствующие операции — так тесты проверяют отказ приёмника. Поля задаются до использования.
type Sink struct {
	CreateErr, WriteErr, CommitErr error

	mu      sync.Mutex
	files   map[string][]byte // зафиксированное содержимое по path
	commits []string
	aborts  []string
}

var (
	_ export.Sink   = (*Sink)(nil)
	_ export.Reader = (*Sink)(nil)
)

// New создаёт пустой приёмник.
func New() *Sink { return &Sink{files: map[string][]byte{}} }

// Put задаёт «прежнее» содержимое path (как существующий файл).
func (s *Sink) Put(path string, data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[path] = bytes.Clone(data)
}

// File возвращает зафиксированное содержимое path.
func (s *Sink) File(path string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.files[path]
	return b, ok
}

// ReadFile реализует export.Reader: зафиксированное (или заданное Put) содержимое path; нет файла → fs.ErrNotExist.
func (s *Sink) ReadFile(path string) ([]byte, error) {
	b, ok := s.File(path)
	if !ok {
		return nil, fs.ErrNotExist
	}
	return bytes.Clone(b), nil
}

// Commits возвращает пути, по которым вызван Commit (по порядку).
func (s *Sink) Commits() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.commits...)
}

// Aborts возвращает пути, по которым вызван Abort (по порядку).
func (s *Sink) Aborts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.aborts...)
}

// Create открывает запись в памяти; до Commit содержимое path не меняется.
func (s *Sink) Create(path string) (export.SinkFile, error) {
	if s.CreateErr != nil {
		return nil, s.CreateErr
	}
	return &file{s: s, path: path}, nil
}

type file struct {
	s    *Sink
	path string
	buf  bytes.Buffer
	done bool
}

func (f *file) Write(p []byte) (int, error) {
	if f.s.WriteErr != nil {
		return 0, f.s.WriteErr
	}
	return f.buf.Write(p)
}

func (f *file) Commit() error {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	if f.s.CommitErr != nil {
		return f.s.CommitErr
	}
	if f.done {
		return nil
	}
	f.done = true
	f.s.files[f.path] = bytes.Clone(f.buf.Bytes())
	f.s.commits = append(f.s.commits, f.path)
	return nil
}

func (f *file) Abort() {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	if f.done {
		return
	}
	f.done = true
	f.s.aborts = append(f.s.aborts, f.path)
}
