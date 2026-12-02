package main

import (
	"context"
	"embed"
	"log"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

	"github.com/dv-proj/ledger-it/internal/api"
	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/appstate"
	"github.com/dv-proj/ledger-it/internal/cli"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/shell"
)

//go:embed all:frontend/dist
var assets embed.FS

// appTitle - заголовок главного окна.
const appTitle = "Ledger It"

// version - версия приложения; подставляется при сборке через -ldflags "-X main.version=...".
var version = "dev"

// loadState загружает сохраненное состояние; при ошибке пишет в лог и возвращает значения по умолчанию.
func loadState(logger *slog.Logger) (*appstate.Store, appstate.State) {
	path, err := appstate.DefaultPath()
	if err != nil {
		logger.Error("state path is unavailable, state will not be saved", "err", err)
	}
	store := appstate.NewStore(path)
	state, err := store.Load()
	if err != nil {
		logger.Error("failed to load state, using defaults", "err", err)
	}
	return store, state
}

// newRPC создает диспетчер прикладного API (JSON-RPC 2.0) со всеми сервисами; общий для GUI и командной строки.
func newRPC(sh *shell.Shell, logger *slog.Logger) *jsonrpc.Server {
	rpc := jsonrpc.NewServer(logger)
	ledgerpb.RegisterDatabaseServiceServer(rpc, api.NewDatabaseService(sh))
	ledgerpb.RegisterCurrencyServiceServer(rpc, api.NewCurrencyService(sh))
	ledgerpb.RegisterExchangeRateServiceServer(rpc, api.NewExchangeRateService(sh))
	ledgerpb.RegisterAccountServiceServer(rpc, api.NewAccountService(sh))
	ledgerpb.RegisterAnalyticServiceServer(rpc, api.NewAnalyticService(sh))
	ledgerpb.RegisterLocationServiceServer(rpc, api.NewLocationService(sh))
	ledgerpb.RegisterUnitServiceServer(rpc, api.NewUnitService(sh))
	ledgerpb.RegisterEnumServiceServer(rpc, api.NewEnumService(sh))
	ledgerpb.RegisterItemGroupServiceServer(rpc, api.NewItemGroupService(sh))
	ledgerpb.RegisterItemServiceServer(rpc, api.NewItemService(sh))
	ledgerpb.RegisterItemStockServiceServer(rpc, api.NewItemStockService(sh))
	ledgerpb.RegisterItemLotServiceServer(rpc, api.NewItemLotService(sh))
	ledgerpb.RegisterAccountActivityServiceServer(rpc, api.NewAccountActivityService(sh))
	ledgerpb.RegisterTrialBalanceServiceServer(rpc, api.NewTrialBalanceService(sh))
	ledgerpb.RegisterIncomeExpenseServiceServer(rpc, api.NewIncomeExpenseService(sh))
	ledgerpb.RegisterReportParamsServiceServer(rpc, api.NewReportParamsService(sh))
	ledgerpb.RegisterBatchServiceServer(rpc, api.NewBatchService(sh))
	ledgerpb.RegisterExchangeServiceServer(rpc, api.NewExchangeService(sh))
	ledgerpb.RegisterInventServiceServer(rpc, api.NewInventService(sh))
	ledgerpb.RegisterPurchServiceServer(rpc, api.NewPurchService(sh))
	ledgerpb.RegisterAccountMovementServiceServer(rpc, api.NewAccountMovementService(sh))
	ledgerpb.RegisterPeriodCloseServiceServer(rpc, api.NewPeriodCloseService(sh))
	ledgerpb.RegisterRecountServiceServer(rpc, api.NewRecountService(sh))
	ledgerpb.RegisterSalesServiceServer(rpc, api.NewSalesService(sh))
	ledgerpb.RegisterContractServiceServer(rpc, api.NewContractService(sh))
	ledgerpb.RegisterContractSalaryAccountServiceServer(rpc, api.NewContractSalaryAccountService(sh))
	ledgerpb.RegisterReferenceServiceServer(rpc, api.NewReferenceService())
	return rpc
}

// runCLI выполняет команды из ключей запуска без окна; состояние GUI (state.json) не меняется:
// язык и флаг WAL читаются, путь открытой БД не запоминается.
func runCLI(args []string, logger *slog.Logger) int {
	path, err := appstate.DefaultPath()
	if err != nil {
		logger.Warn("state path is unavailable, using defaults", "err", err)
	}
	store := appstate.NewReadOnlyStore(path)
	state, err := store.Load()
	if err != nil {
		logger.Warn("failed to load state, using defaults", "err", err)
	}
	sh := shell.New(store, database.New(), state, version, logger)
	ctx := context.Background()
	code := cli.Main(ctx, args, cli.Env{
		Open:   func(ctx context.Context, p string) error { return sh.OpenDatabase(ctx, database.Path(p)) },
		RPC:    newRPC(sh, logger),
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	})
	if err = sh.CloseDatabase(); err != nil {
		logger.Error("failed to close database", "err", err)
	}
	return code
}

// localeDirs - каталоги внешних локалей по возрастанию приоритета: i18n рядом с исполняемым файлом,
// затем i18n в каталоге настроек пользователя.
func localeDirs(logger *slog.Logger) []string {
	var dirs []string
	if exe, err := os.Executable(); err != nil {
		logger.Warn("executable path is unavailable", "err", err)
	} else {
		if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil {
			exe = resolved
		}
		dirs = append(dirs, filepath.Join(filepath.Dir(exe), "i18n"))
	}
	if state, err := appstate.DefaultPath(); err == nil {
		dirs = append(dirs, filepath.Join(filepath.Dir(state), "i18n"))
	}
	return dirs
}

func main() {
	logger := slog.Default()
	i18n.LoadExternal(localeDirs(logger), logger)
	if args := os.Args[1:]; cli.IsCLI(args) {
		os.Exit(runCLI(args, logger))
	}
	store, state := loadState(logger)
	sh := shell.New(store, database.New(), state, version, logger)
	app := NewApp(sh, logger)

	// Прикладной API: JSON-RPC 2.0 по POST /rpc через middleware файлового сервера Wails.
	rpc := newRPC(sh, logger)

	win := state.Window(appstate.WindowMain)
	startState := options.Normal
	if win.Maximised {
		startState = options.Maximised
	}

	err := wails.Run(&options.App{
		Title:            appTitle,
		Width:            win.Width,
		Height:           win.Height,
		MinWidth:         appstate.MinWidth,
		MinHeight:        appstate.MinHeight,
		WindowStartState: startState,
		AssetServer: &assetserver.Options{
			Assets:     assets,
			Middleware: rpc.Middleware("/rpc"),
		},
		OnStartup:     app.startup,
		OnBeforeClose: app.beforeClose,
		OnShutdown:    app.shutdown,
		Bind: []any{
			app,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
