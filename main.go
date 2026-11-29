package main

import (
	"embed"
	"log"
	"log/slog"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

	"github.com/dv-proj/ledger-it/internal/api"
	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/appstate"
	"github.com/dv-proj/ledger-it/internal/database"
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

func main() {
	logger := slog.Default()
	store, state := loadState(logger)
	sh := shell.New(store, database.New(), state, version, logger)
	app := NewApp(sh, logger)

	// Прикладной API: JSON-RPC 2.0 по POST /rpc через middleware файлового сервера Wails.
	rpc := jsonrpc.NewServer(logger)
	ledgerpb.RegisterDatabaseServiceServer(rpc, api.NewDatabaseService(sh))
	ledgerpb.RegisterCurrencyServiceServer(rpc, api.NewCurrencyService(sh))
	ledgerpb.RegisterExchangeRateServiceServer(rpc, api.NewExchangeRateService(sh))
	ledgerpb.RegisterAccountServiceServer(rpc, api.NewAccountService(sh))
	ledgerpb.RegisterCounterpartyServiceServer(rpc, api.NewCounterpartyService(sh))
	ledgerpb.RegisterAnalyticServiceServer(rpc, api.NewAnalyticService(sh))
	ledgerpb.RegisterLocationServiceServer(rpc, api.NewLocationService(sh))
	ledgerpb.RegisterUnitServiceServer(rpc, api.NewUnitService(sh))
	ledgerpb.RegisterItemGroupServiceServer(rpc, api.NewItemGroupService(sh))
	ledgerpb.RegisterItemServiceServer(rpc, api.NewItemService(sh))
	ledgerpb.RegisterItemStockServiceServer(rpc, api.NewItemStockService(sh))
	ledgerpb.RegisterAccountActivityServiceServer(rpc, api.NewAccountActivityService(sh))
	ledgerpb.RegisterReportParamsServiceServer(rpc, api.NewReportParamsService(sh))
	ledgerpb.RegisterBatchServiceServer(rpc, api.NewBatchService(sh))
	ledgerpb.RegisterExchangeServiceServer(rpc, api.NewExchangeService(sh))
	ledgerpb.RegisterInventServiceServer(rpc, api.NewInventService(sh))
	ledgerpb.RegisterPurchServiceServer(rpc, api.NewPurchService(sh))
	ledgerpb.RegisterAccountMovementServiceServer(rpc, api.NewAccountMovementService(sh))
	ledgerpb.RegisterPeriodCloseServiceServer(rpc, api.NewPeriodCloseService(sh))
	ledgerpb.RegisterSalesServiceServer(rpc, api.NewSalesService(sh))
	ledgerpb.RegisterContractServiceServer(rpc, api.NewContractService(sh))
	ledgerpb.RegisterContractSalaryAccountServiceServer(rpc, api.NewContractSalaryAccountService(sh))
	ledgerpb.RegisterReferenceServiceServer(rpc, api.NewReferenceService())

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
		Bind: []any{
			app,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
