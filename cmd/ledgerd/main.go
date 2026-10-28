// Команда ledgerd — headless JSON-RPC сервер Legder It.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dv-proj/ledger-it/internal/demo"
	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/server"
	appversion "github.com/dv-proj/ledger-it/internal/version"
)

// version — версия сборки (internal/version, задаётся через -ldflags).
var version = appversion.Version

func main() {
	if err := run(); err != nil {
		slog.Error("ledgerd", "err", err)
		os.Exit(1)
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func run() error {
	db := flag.String("db", envOr("LEDGER_DB", "./ledger.db"), "путь к файлу БД (LEDGER_DB)")
	addr := flag.String("addr", envOr("LEDGER_ADDR", "127.0.0.1:8080"), "адрес сервера (LEDGER_ADDR)")
	buildDemo := flag.Bool("demo", false, "создать тестовую БД и выйти")
	lang := flag.String("lang", i18n.Default, "язык данных тестовой БД с -demo: RU_ru или EN_us")
	wal := flag.Bool("wal", os.Getenv("LEDGER_WAL") == "1", "режим журнала WAL (LEDGER_WAL=1); по умолчанию выключен")
	flag.Parse()

	if *buildDemo {
		if err := demo.BuildFile(context.Background(), *db, *lang); err != nil {
			return err //nolint:wrapcheck // уже содержит контекст
		}
		slog.Info("test database created", "db", *db)
		return nil
	}

	h, closer, err := server.New(server.Config{DBPath: *db, WAL: *wal, Version: version})
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}
	defer closer.Close()

	srv := &http.Server{Addr: *addr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	slog.Info("ledgerd started", "addr", *addr, "db", *db, "version", version)

	select {
	case lerr := <-errc:
		return lerr
	case <-ctx.Done():
	}
	slog.Info("shutting down")
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(sctx)
}
