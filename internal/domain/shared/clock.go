package shared

import "time"

// DateTime — момент времени в формате YYYYMMDDhhmmss (локальное время сервера).
type DateTime int64

// DateTimeOf переводит время в DateTime.
func DateTimeOf(t time.Time) DateTime {
	return DateTime(int64(t.Year())*1e10 + int64(t.Month())*1e8 + int64(t.Day())*1e6 +
		int64(t.Hour())*1e4 + int64(t.Minute())*1e2 + int64(t.Second()))
}

// Clock — единственный источник текущего времени (подменяется в тестах).
type Clock interface {
	Now() DateTime
}

// SystemClock — часы по локальному времени ОС.
type SystemClock struct{}

// Now возвращает текущее локальное время.
func (SystemClock) Now() DateTime { return DateTimeOf(time.Now()) }

// FixedClock — часы с фиксированным значением (для тестов).
type FixedClock DateTime

// Now возвращает зафиксированное время.
func (c FixedClock) Now() DateTime { return DateTime(c) }
