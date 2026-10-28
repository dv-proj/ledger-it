// Package server собирает http.Handler (JSON-RPC + healthz); общий для ledgerd и десктопа.
package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	apirpc "github.com/dv-proj/ledger-it/internal/api/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/app/commands"
	"github.com/dv-proj/ledger-it/internal/app/queries"
	"github.com/dv-proj/ledger-it/internal/domain/export"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
	infraexport "github.com/dv-proj/ledger-it/internal/infra/export"
	"github.com/dv-proj/ledger-it/internal/infra/export/osfs"
	"github.com/dv-proj/ledger-it/internal/infra/sqlite"
	"github.com/dv-proj/ledger-it/internal/platform/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/version"
)

// Config — параметры сборки сервера.
type Config struct {
	DBPath  string       // путь к файлу БД (создаётся и мигрируется при старте)
	DB      *sql.DB      // уже открытая и мигрированная БД (тесты, БД в памяти); вместо DBPath, закрывает её вызывающий
	WAL     bool         // режим журнала WAL для DBPath (по умолчанию выключен)
	Version string       // версия сборки
	Clock   shared.Clock // nil → системные часы
	Logger  *slog.Logger // nil → slog.Default()

	ExportSink    export.Sink    // приёмник файлов выгрузки; nil → файловая система ОС (osfs)
	ExportWriters export.Writers // писатели форматов выгрузки; nil → exportWriters(UILanguage)
	ImportReader  export.Reader  // чтение файлов импорта; nil → ExportSink, если он умеет читать, иначе ФС ОС (osfs)
	UILanguage    string         // язык UI для заголовков CSV/ODS (internal/i18n); пусто → i18n.Default
}

// exportWriters — писатели форматов выгрузки по умолчанию. Писатель формата регистрируется здесь:
// reg.Register(export.FormatJSON, …); незарегистрированный формат Export отклоняет с VALIDATION.
func exportWriters(uiLang string) export.Writers {
	reg := export.Registry{}
	reg.Register(export.FormatCSV, infraexport.NewCSV(infraexport.NewTranslate(uiLang)))
	reg.Register(export.FormatJSON, infraexport.JSONWriter{})
	reg.Register(export.FormatODS, infraexport.NewODS(infraexport.NewTranslate(uiLang)))
	return reg
}

// New собирает обработчик и функцию освобождения ресурсов (БД и т.п.).
func New(cfg Config) (http.Handler, io.Closer, error) {
	if cfg.Clock == nil {
		cfg.Clock = shared.SystemClock{}
	}
	if cfg.Version == "" {
		cfg.Version = version.Version
	}
	db, closeDB := cfg.DB, func() error { return nil }
	if db == nil {
		if cfg.DBPath == "" {
			return nil, nil, errors.New("server: DBPath or DB is required")
		}
		var err error
		if db, err = sqlite.Open(context.Background(), cfg.DBPath, sqlite.WithWAL(cfg.WAL)); err != nil {
			return nil, nil, fmt.Errorf("server: %w", err)
		}
		closeDB = db.Close
	}
	if cfg.ExportSink == nil {
		cfg.ExportSink = osfs.Sink{}
	}
	if cfg.ImportReader == nil {
		if rd, ok := cfg.ExportSink.(export.Reader); ok {
			cfg.ImportReader = rd
		} else {
			cfg.ImportReader = osfs.Reader{}
		}
	}
	if cfg.ExportWriters == nil {
		cfg.ExportWriters = exportWriters(cfg.UILanguage)
	}
	uow := sqlite.NewUnitOfWork(db)
	qSys, qSet, qCat, qAcc := queries.NewSystem(uow), queries.NewSettings(uow), queries.NewCatalog(uow), queries.NewAccounts(uow)

	reg := jsonrpc.NewRegistry()
	ledgerv1.RegisterSystemService(reg, apirpc.NewSystem(cfg.Clock, cfg.Version, commands.NewSystem(uow, cfg.Clock), qSys))
	ledgerv1.RegisterSettingsService(reg, apirpc.NewSettings(commands.NewSettings(uow, cfg.Clock), qSet))
	ledgerv1.RegisterDictionaryService(reg, apirpc.NewDictionary(commands.NewCatalog(uow, cfg.Clock), qCat, qSys))
	ledgerv1.RegisterAccountService(reg, apirpc.NewAccount(commands.NewAccounts(uow, cfg.Clock), qAcc))
	ledgerv1.RegisterTransactionService(reg, apirpc.NewTransaction(commands.NewTransactions(uow, cfg.Clock), queries.NewTransactions(uow)))
	ledgerv1.RegisterOperationService(reg, apirpc.NewOperation(commands.NewOperations(uow, cfg.Clock)))
	ledgerv1.RegisterPriceService(reg, apirpc.NewPrice(commands.NewPrices(uow, cfg.Clock), queries.NewPrices(uow)))
	ledgerv1.RegisterPeriodService(reg, apirpc.NewPeriod(commands.NewPeriods(uow, cfg.Clock), queries.NewPeriods(uow)))
	ledgerv1.RegisterReportService(reg, apirpc.NewReport(queries.NewReports(uow)))
	ledgerv1.RegisterExportService(reg, apirpc.NewExport(queries.NewExporter(uow, cfg.Clock, cfg.ExportSink, cfg.ExportWriters, cfg.Version),
		queries.NewChartExporter(uow, cfg.ExportSink), commands.NewChartImporter(uow, cfg.Clock, cfg.ImportReader)))

	mux := http.NewServeMux()
	mux.Handle("POST /rpc", jsonrpc.NewHandler(reg, cfg.Logger))
	mux.HandleFunc("/rpc", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, "ok") })
	return mux, closerFunc(closeDB), nil
}

type closerFunc func() error

func (f closerFunc) Close() error { return f() }
