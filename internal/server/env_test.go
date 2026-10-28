package server_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
	"github.com/dv-proj/ledger-it/internal/infra/sqlite"
	"github.com/dv-proj/ledger-it/internal/platform/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/server"
	"github.com/dv-proj/ledger-it/internal/testdb"
)

// env — сервер на временной БД и сгенерированные клиенты.
type env struct {
	t    *testing.T
	ctx  context.Context
	sys  *ledgerv1.SystemServiceClient
	set  *ledgerv1.SettingsServiceClient
	dict *ledgerv1.DictionaryServiceClient
	acc  *ledgerv1.AccountServiceClient
	txn  *ledgerv1.TransactionServiceClient
	op   *ledgerv1.OperationServiceClient
	pr   *ledgerv1.PriceServiceClient
	rep  *ledgerv1.ReportServiceClient
	per  *ledgerv1.PeriodServiceClient
	db   *sql.DB // БД в памяти (для прямой правки данных в тестах целостности)
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db, err := sqlite.OpenMemory(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return envAt(t, db)
}

// newDemoEnv — сервер на копии тестовой БД (internal/testdb, данные EN_us; «сегодня» — testdb.Today).
func newDemoEnv(t *testing.T) *env {
	t.Helper()
	return envAt(t, testdb.DB(t, testdb.EN))
}

func envAt(t *testing.T, db *sql.DB) *env {
	t.Helper()
	h, closer, err := server.New(server.Config{DB: db, Version: "test",
		Clock: shared.FixedClock(20261027143005), Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closer.Close() })
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	c := jsonrpc.NewClient(ts.URL+"/rpc", ts.Client())
	return &env{t, context.Background(), ledgerv1.NewSystemServiceClient(c), ledgerv1.NewSettingsServiceClient(c),
		ledgerv1.NewDictionaryServiceClient(c), ledgerv1.NewAccountServiceClient(c), ledgerv1.NewTransactionServiceClient(c),
		ledgerv1.NewOperationServiceClient(c), ledgerv1.NewPriceServiceClient(c), ledgerv1.NewReportServiceClient(c), ledgerv1.NewPeriodServiceClient(c), db}
}

// initRUB инициализирует систему с планом по умолчанию.
func (e *env) initRUB() {
	e.t.Helper()
	if _, err := e.sys.Init(e.ctx, &ledgerv1.InitRequest{BaseCode: "RUB", BaseName: "Рубль", BaseUnit: "RUB", BaseScale: 2, CreateDefaultChart: true, Language: "EN_us"}); err != nil {
		e.t.Fatal(err)
	}
}

// errName возвращает имя прикладной ошибки ("" если ошибки нет или она не прикладная).
func errName(err error) string {
	var je *jsonrpc.Error
	if errors.As(err, &je) {
		return je.Name()
	}
	if err != nil {
		return "?" + err.Error()
	}
	return ""
}

func wantErr(t *testing.T, err error, name string) {
	t.Helper()
	if got := errName(err); got != name {
		t.Fatalf("error = %v, want %s", err, name)
	}
}

// must возвращает значение или завершает тест паникой с причиной (panic в goroutine теста = падение теста).
func must[T any](v T, err error) T {
	if err != nil {
		panic(fmt.Sprintf("unexpected error: %v", err))
	}
	return v
}

// byCode возвращает счёт по полному коду (любая форма).
func (e *env) byCode(full string) *ledgerv1.Account {
	e.t.Helper()
	return must(e.acc.GetByFullCode(e.ctx, &ledgerv1.GetAccountByFullCodeRequest{FullCode: full}))
}

func (e *env) listAll() []*ledgerv1.Account {
	return must(e.acc.List(e.ctx, &ledgerv1.ListAccountsRequest{IncludeGroups: true, IncludeClosed: true})).Items
}

func ptr[T any](v T) *T { return &v }
