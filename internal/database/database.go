// Package database - ВРЕМЕННАЯ ЗАГЛУШКА сервиса БД.
//
// Файловых операций здесь нет: сервис лишь запоминает, какой путь "открыт".
// Заменить реальной реализацией (SQLite), сохранив назначение методов.
package database

import (
	"errors"
	"strings"
)

// Path - путь к файлу БД.
type Path string

// Extension - расширение файлов БД.
const Extension = ".ledger"

// ErrEmptyPath - передан пустой путь.
var ErrEmptyPath = errors.New("empty database path")

// WithExtension добавляет расширение БД, если пользователь его не указал.
func WithExtension(p Path) Path {
	if p == "" || strings.HasSuffix(strings.ToLower(string(p)), Extension) {
		return p
	}
	return p + Extension
}

// Service - ЗАГЛУШКА: хранит путь "открытой" БД. Не потокобезопасна.
type Service struct {
	path Path
}

// New создает сервис без открытой БД.
func New() *Service {
	return &Service{}
}

// Open "открывает" БД (заглушка).
func (s *Service) Open(path Path) error {
	if path == "" {
		return ErrEmptyPath
	}
	s.path = path
	return nil
}

// Create "создает" БД (заглушка).
func (s *Service) Create(path Path) error {
	return s.Open(path)
}

// Close "закрывает" БД; без открытой БД ничего не делает.
func (s *Service) Close() error {
	s.path = ""
	return nil
}

// Path возвращает путь открытой БД или пустую строку.
func (s *Service) Path() Path {
	return s.path
}
