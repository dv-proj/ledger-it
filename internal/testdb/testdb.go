// Package testdb — общая тестовая БД для тестов: сценарий internal/demo строится один раз на процесс
// в БД в памяти, каждому тесту достаётся своя независимая копия в памяти (файлов нет).
package testdb

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/dv-proj/ledger-it/internal/demo"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
	"github.com/dv-proj/ledger-it/internal/infra/sqlite"
	"github.com/dv-proj/ledger-it/internal/platform/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/server"
)

// Today — «сегодня» тестов и месяц сценария: предыдущий месяц от Today — октябрь 2026, период закрыт; следующий месяц открыт.
var Today = time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)

const (
	DateFrom  int32 = 20261001 // первый день месяца сценария
	DateTo    int32 = 20261031 // последний день месяца сценария
	NextMonth int32 = 20261101 // первый день открытого месяца после сценария
)

// Языки данных, для которых строится шаблон.
const (
	RU = "RU_ru"
	EN = "EN_us"
)

var (
	mu        sync.Mutex
	templates = map[string][]byte{}
)

// template возвращает образ БД сценария на языке lang (строит при первом обращении).
func template(tb testing.TB, lang string) []byte {
	tb.Helper()
	mu.Lock()
	defer mu.Unlock()
	if b, ok := templates[lang]; ok {
		return b
	}
	ctx := context.Background()
	db, err := sqlite.OpenMemory(ctx, nil)
	if err != nil {
		tb.Fatal(err)
	}
	defer db.Close()
	if err = demo.BuildDB(ctx, db, lang, Today); err != nil {
		tb.Fatal(err)
	}
	b, err := sqlite.Serialize(ctx, db)
	if err != nil {
		tb.Fatal(err)
	}
	templates[lang] = b
	return b
}

// DB возвращает собственную копию тестовой БД в памяти (закрывается по окончании теста).
func DB(tb testing.TB, lang string) *sql.DB {
	tb.Helper()
	db, err := sqlite.OpenMemory(context.Background(), template(tb, lang))
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = db.Close() })
	return db
}

// Handler поднимает сервер поверх переданной БД в памяти; время сервера — Today.
func Handler(tb testing.TB, db *sql.DB) demo.Clients {
	tb.Helper()
	h, _, err := server.New(server.Config{DB: db, Version: "test", Clock: shared.FixedClock(shared.DateTime(todayStamp())),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		tb.Fatal(err)
	}
	ts := httptest.NewServer(h)
	tb.Cleanup(ts.Close)
	return demo.NewClients(jsonrpc.NewClient(ts.URL+"/rpc", ts.Client()))
}

// Server — копия тестовой БД на языке lang, сервер поверх неё и клиенты.
func Server(tb testing.TB, lang string) (demo.Clients, *sql.DB) {
	tb.Helper()
	db := DB(tb, lang)
	return Handler(tb, db), db
}

func todayStamp() int64 {
	t := Today
	return int64(t.Year())*10_000_000_000 + int64(t.Month())*100_000_000 + int64(t.Day())*1_000_000 +
		int64(t.Hour())*10_000 + int64(t.Minute())*100 + int64(t.Second())
}
