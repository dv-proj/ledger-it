// Package shell - логика оболочки приложения, не зависящая от рантайма Wails.
package shell

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/dv-proj/ledger-it/internal/appstate"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Snapshot - данные для фронтенда о текущем состоянии оболочки.
type Snapshot struct {
	Language  i18n.Lang
	Languages []i18n.Lang
	// Theme - тема оформления: "system", "light" или "dark".
	Theme  string
	DBPath database.Path
	// DBTitle - название открытой БД; пусто, если БД не открыта.
	DBTitle string
	// WAL - включен ли режим WAL.
	WAL bool
	// StartupError - ошибка открытия последней БД при старте; пусто, если ошибки не было.
	StartupError string
	Version      string
	// RecentDBs - ранее открытые БД, последняя открытая первой.
	RecentDBs []database.Path
}

// db - сервис БД, который использует оболочка.
type db interface {
	analyticDB
	Open(ctx context.Context, path database.Path, opts database.Options) error
	Create(ctx context.Context, path database.Path, params database.CreateParams,
		opts database.Options) ([]ledger.Violation, error)
	Close() error
	SetWAL(ctx context.Context, enabled bool) error
	Settings(ctx context.Context) (database.Settings, error)
	ValidateSettings(ctx context.Context, u database.SettingsUpdate) ([]ledger.Violation, error)
	UpdateSettings(ctx context.Context, u database.SettingsUpdate) ([]ledger.Violation, error)
	ListCurrencies(ctx context.Context) ([]ledger.Currency, error)
	ListCurrencyRows(ctx context.Context) ([]ledger.CurrencyRow, error)
	ListStandardCurrencies(ctx context.Context) ([]ledger.Currency, error)
	CreateCurrency(ctx context.Context, c ledger.Currency) (ledger.Currency, []ledger.Violation, error)
	UpdateCurrency(ctx context.Context, id ledger.CurrencyID, c ledger.Currency) (ledger.Currency, []ledger.Violation, error)
	DeleteCurrency(ctx context.Context, id ledger.CurrencyID) ([]ledger.Violation, error)
	ListExchangeRates(ctx context.Context, f ledger.RateFilter) ([]ledger.ExchangeRate, error)
	ResolveRate(ctx context.Context, from, to ledger.CurrencyID, at int64) (ledger.Amount, ledger.Amount, bool, error)
	CreateExchangeRate(ctx context.Context, in ledger.ExchangeRateInput) (ledger.ExchangeRate, []ledger.Violation, error)
	UpdateExchangeRate(ctx context.Context, id ledger.RateID, in ledger.ExchangeRateInput) (ledger.ExchangeRate, []ledger.Violation, error)
	DeleteExchangeRate(ctx context.Context, id ledger.RateID) ([]ledger.Violation, error)
	ListAccounts(ctx context.Context) ([]ledger.Account, error)
	ListKinds(ctx context.Context) ([]ledger.Kind, error)
	CreateAccount(ctx context.Context, in ledger.AccountInput) (ledger.Account, []ledger.Violation, error)
	UpdateAccount(ctx context.Context, id ledger.AccountID, in ledger.AccountInput) (ledger.Account, []ledger.Violation, error)
	GetAccountUsage(ctx context.Context, id ledger.AccountID) (ledger.AccountUsage, error)
	DeleteAccount(ctx context.Context, id, target ledger.AccountID) ([]ledger.Violation, error)
	ListLocations(ctx context.Context) ([]ledger.Location, error)
	CreateLocation(ctx context.Context, in ledger.LocationInput) (ledger.Location, []ledger.Violation, error)
	UpdateLocation(ctx context.Context, id ledger.LocationID, in ledger.LocationInput) (ledger.Location, []ledger.Violation, error)
	DeleteLocation(ctx context.Context, id ledger.LocationID) ([]ledger.Violation, error)
	ListUnits(ctx context.Context) ([]ledger.Unit, error)
	CreateUnit(ctx context.Context, in ledger.UnitInput) (ledger.Unit, []ledger.Violation, error)
	UpdateUnit(ctx context.Context, id ledger.UnitID, in ledger.UnitInput) (ledger.Unit, []ledger.Violation, error)
	DeleteUnit(ctx context.Context, id ledger.UnitID) ([]ledger.Violation, error)
	ListEnumItems(ctx context.Context, code ledger.EnumCode) ([]ledger.EnumItem, error)
	UpdateEnumItems(ctx context.Context, code ledger.EnumCode, items []ledger.EnumItem) ([]ledger.EnumItem, []ledger.Violation, error)
	ListItemGroups(ctx context.Context) ([]ledger.ItemGroup, error)
	CreateItemGroup(ctx context.Context, in ledger.ItemGroupInput) (ledger.ItemGroup, []ledger.Violation, error)
	UpdateItemGroup(ctx context.Context, id ledger.ItemGroupID,
		in ledger.ItemGroupInput) (ledger.ItemGroup, []ledger.Violation, error)
	DeleteItemGroup(ctx context.Context, id ledger.ItemGroupID) ([]ledger.Violation, error)
	ListItems(ctx context.Context, f ledger.ItemFilter) ([]ledger.Item, error)
	ListItemTypes(ctx context.Context) ([]ledger.ItemType, error)
	CreateItem(ctx context.Context, in ledger.ItemInput) (ledger.Item, []ledger.Violation, error)
	UpdateItem(ctx context.Context, id ledger.ItemID, in ledger.ItemInput) (ledger.Item, []ledger.Violation, error)
	DeleteItem(ctx context.Context, id ledger.ItemID) ([]ledger.Violation, error)
	ListItemStocks(ctx context.Context, f ledger.ItemStockFilter) ([]ledger.ItemStock, error)
	ListItemLots(ctx context.Context, f ledger.ItemLotFilter) ([]ledger.ItemLot, error)
	ListItemLotEntries(ctx context.Context, lot ledger.LotID) ([]ledger.ItemLotEntry, error)
	CreateItemLot(ctx context.Context, batch ledger.BatchID, item ledger.ItemID) (ledger.ItemLot, []ledger.Violation, error)
	DeleteItemLot(ctx context.Context, lot ledger.LotID) ([]ledger.Violation, error)
	GetAccountActivity(ctx context.Context, f ledger.AccountActivityFilter) (ledger.AccountActivityReport, []ledger.Violation, error)
	GetTrialBalance(ctx context.Context, f ledger.TrialBalanceFilter) (ledger.TrialBalanceReport, []ledger.Violation, error)
	GetIncomeExpense(ctx context.Context, f ledger.IncomeExpenseFilter) (ledger.IncomeExpenseReport, []ledger.Violation, error)
	ReportParams(ctx context.Context, report string) (ledger.ReportParams, error)
	SaveReportParams(ctx context.Context, report string, params ledger.ReportParams) error
	ListOperations(ctx context.Context) ([]ledger.Operation, error)
	ListBatches(ctx context.Context, f ledger.BatchFilter) ([]ledger.Batch, error)
	SaveBatch(ctx context.Context, in ledger.BatchInput) (ledger.Batch, []ledger.Violation, error)
	PostBatch(ctx context.Context, id ledger.BatchID) (ledger.Batch, []ledger.Violation, error)
	UnpostBatch(ctx context.Context, id ledger.BatchID) (ledger.Batch, []ledger.Violation, error)
	DeleteBatch(ctx context.Context, id ledger.BatchID) ([]ledger.Violation, error)
	ListExchanges(ctx context.Context, f ledger.ExchangeFilter) ([]ledger.Exchange, error)
	CreateExchange(ctx context.Context, in ledger.ExchangeInput) (ledger.Exchange, []ledger.Violation, error)
	UpdateExchange(ctx context.Context, id ledger.ExchangeID, in ledger.ExchangeInput) (ledger.Exchange, []ledger.Violation, error)
	DeleteExchange(ctx context.Context, id ledger.ExchangeID) ([]ledger.Violation, error)
	PostExchange(ctx context.Context, id ledger.ExchangeID) (ledger.Exchange, []ledger.Violation, error)
	UnpostExchange(ctx context.Context, id ledger.ExchangeID) (ledger.Exchange, []ledger.Violation, error)
	ListInventOperations(ctx context.Context) ([]ledger.InventOperation, error)
	ListInventJournals(ctx context.Context, f ledger.InventFilter) ([]ledger.InventJournal, error)
	CreateInventJournal(ctx context.Context, in ledger.InventInput) (ledger.InventJournal, []ledger.Violation, error)
	UpdateInventJournal(ctx context.Context, id ledger.InventJournalID,
		in ledger.InventInput) (ledger.InventJournal, []ledger.Violation, error)
	DeleteInventJournal(ctx context.Context, id ledger.InventJournalID) ([]ledger.Violation, error)
	PostInventJournal(ctx context.Context, id ledger.InventJournalID) (ledger.InventJournal, []ledger.Violation, error)
	UnpostInventJournal(ctx context.Context, id ledger.InventJournalID) (ledger.InventJournal, []ledger.Violation, error)
	ListPurchTables(ctx context.Context, f ledger.PurchFilter) ([]ledger.PurchTable, error)
	ResolvePurchDefaults(ctx context.Context, items []ledger.ItemID) (ledger.PurchDefaults, error)
	CreatePurchTable(ctx context.Context, in ledger.PurchInput) (ledger.PurchTable, []ledger.Violation, error)
	UpdatePurchTable(ctx context.Context, id ledger.PurchID, in ledger.PurchInput) (ledger.PurchTable, []ledger.Violation, error)
	DeletePurchTable(ctx context.Context, id ledger.PurchID) ([]ledger.Violation, error)
	PostPurchTable(ctx context.Context, id ledger.PurchID) (ledger.PurchTable, []ledger.Violation, error)
	UnpostPurchTable(ctx context.Context, id ledger.PurchID) (ledger.PurchTable, []ledger.Violation, error)
	ListAccountMovements(ctx context.Context, f ledger.AccountMovementFilter) ([]ledger.AccountMovementTable, error)
	GetAccountMovement(ctx context.Context, id ledger.AccountMovementID) (ledger.AccountMovementTable, error)
	CreateAccountMovement(ctx context.Context, in ledger.AccountMovementInput) (ledger.AccountMovementTable, []ledger.Violation, error)
	UpdateAccountMovement(ctx context.Context, id ledger.AccountMovementID,
		in ledger.AccountMovementInput) (ledger.AccountMovementTable, []ledger.Violation, error)
	DeleteAccountMovement(ctx context.Context, id ledger.AccountMovementID) ([]ledger.Violation, error)
	PostAccountMovement(ctx context.Context, id ledger.AccountMovementID) (ledger.AccountMovementTable, []ledger.Violation, error)
	UnpostAccountMovement(ctx context.Context, id ledger.AccountMovementID) (ledger.AccountMovementTable, []ledger.Violation, error)
	ListPeriodCloses(ctx context.Context) (ledger.PeriodCloseList, error)
	PreviewPeriodClose(ctx context.Context, in ledger.PeriodCloseInput) (ledger.PeriodClosePreview, error)
	ClosePeriod(ctx context.Context, in ledger.PeriodCloseInput) (ledger.PeriodClose, []ledger.Violation, error)
	ReopenLastPeriod(ctx context.Context) ([]ledger.Violation, error)
	RecountAccountBalances(ctx context.Context, mode ledger.RecountMode) (ledger.BalanceRecount, error)
	RecountItemStocks(ctx context.Context, mode ledger.RecountMode) (ledger.StockRecount, error)
	ListSalesTables(ctx context.Context, f ledger.SalesFilter) ([]ledger.SalesTable, error)
	CreateSalesTable(ctx context.Context, in ledger.SalesInput) (ledger.SalesTable, []ledger.Violation, error)
	UpdateSalesTable(ctx context.Context, id ledger.SalesID, in ledger.SalesInput) (ledger.SalesTable, []ledger.Violation, error)
	DeleteSalesTable(ctx context.Context, id ledger.SalesID) ([]ledger.Violation, error)
	PostSalesTable(ctx context.Context, id ledger.SalesID) (ledger.SalesTable, []ledger.Violation, error)
	UnpostSalesTable(ctx context.Context, id ledger.SalesID) (ledger.SalesTable, []ledger.Violation, error)
	ListContractKinds(ctx context.Context) ([]ledger.ContractKind, error)
	ListContractStates(ctx context.Context) ([]ledger.ContractState, error)
	ListContractOperations(ctx context.Context, kind ledger.ContractKindID) ([]ledger.ContractOperation, error)
	ListContracts(ctx context.Context, f ledger.ContractFilter) ([]ledger.Contract, error)
	GetContract(ctx context.Context, id ledger.ContractID) (ledger.Contract, error)
	CreateContractWithDepositStart(ctx context.Context, in ledger.ContractInput, start *ledger.ContractDepositStartInput,
		confirmWarnings bool) (ledger.Contract, []ledger.Violation, error)
	UpdateContract(ctx context.Context, id ledger.ContractID, in ledger.ContractInput,
		confirmWarnings bool) (ledger.Contract, []ledger.Violation, error)
	DeleteContract(ctx context.Context, id ledger.ContractID) ([]ledger.Violation, error)
	ListContractBatches(ctx context.Context, f ledger.ContractBatchFilter) ([]ledger.ContractBatch, error)
	GetContractBatch(ctx context.Context, id ledger.ContractBatchID) (ledger.ContractBatch, error)
	CreatePayout(ctx context.Context, in ledger.ContractPayoutInput) (ledger.ContractBatch, []ledger.Violation, error)
	UpdatePayout(ctx context.Context, id ledger.ContractBatchID,
		in ledger.ContractPayoutInput) (ledger.ContractBatch, []ledger.Violation, error)
	CreateStateOperation(ctx context.Context, in ledger.ContractStateOperationInput) (ledger.ContractBatch, []ledger.Violation, error)
	UpdateStateOperation(ctx context.Context, id ledger.ContractBatchID,
		in ledger.ContractStateOperationInput) (ledger.ContractBatch, []ledger.Violation, error)
	DeleteContractBatch(ctx context.Context, id ledger.ContractBatchID) ([]ledger.Violation, error)
	PostContractBatch(ctx context.Context, id ledger.ContractBatchID) (ledger.ContractBatch, []ledger.Violation, error)
	UnpostContractBatch(ctx context.Context, id ledger.ContractBatchID) (ledger.ContractBatch, []ledger.Violation, error)
	CreateDepositOperation(ctx context.Context, in ledger.ContractDepositOperationInput) (ledger.ContractBatch, []ledger.Violation, error)
	UpdateDepositOperation(ctx context.Context, id ledger.ContractBatchID,
		in ledger.ContractDepositOperationInput) (ledger.ContractBatch, []ledger.Violation, error)
	CreateContractAmend(ctx context.Context, in ledger.ContractAmendInput) (ledger.ContractBatch, []ledger.Violation, error)
	UpdateContractAmend(ctx context.Context, id ledger.ContractBatchID,
		in ledger.ContractAmendInput) (ledger.ContractBatch, []ledger.Violation, error)
	CreateOtherPayment(ctx context.Context, in ledger.ContractOtherPaymentInput) (ledger.ContractBatch, []ledger.Violation, error)
	UpdateOtherPayment(ctx context.Context, id ledger.ContractBatchID,
		in ledger.ContractOtherPaymentInput) (ledger.ContractBatch, []ledger.Violation, error)
	ListContractRemindRules(ctx context.Context, id ledger.ContractID) ([]ledger.ContractRemindRule, error)
	ReplaceContractRemindRules(ctx context.Context, id ledger.ContractID,
		rules []ledger.ContractRemindRuleInput) ([]ledger.ContractRemindRule, []ledger.Violation, error)
	CreateRemindDrafts(ctx context.Context, in ledger.RemindDraftsInput) (ledger.RemindDraftsResult, []ledger.Violation, error)
	ListNearestContractOperations(ctx context.Context, notifyOnly bool) ([]ledger.NearestContractOperation, error)
	ListContractRepaymentKinds(ctx context.Context) ([]ledger.ContractRepaymentKind, error)
	CreateLoanDrawdown(ctx context.Context, in ledger.ContractLoanDrawdownInput) (ledger.ContractBatch, []ledger.Violation, error)
	UpdateLoanDrawdown(ctx context.Context, id ledger.ContractBatchID,
		in ledger.ContractLoanDrawdownInput) (ledger.ContractBatch, []ledger.Violation, error)
	CreateLoanPayment(ctx context.Context, in ledger.ContractLoanPaymentInput) (ledger.ContractBatch, []ledger.Violation, error)
	UpdateLoanPayment(ctx context.Context, id ledger.ContractBatchID,
		in ledger.ContractLoanPaymentInput) (ledger.ContractBatch, []ledger.Violation, error)
	PreviewLoanPayments(ctx context.Context, in ledger.LoanPaymentsInput) (ledger.LoanSchedule, []ledger.Violation, error)
	CreateLoanPayments(ctx context.Context, in ledger.LoanPaymentsInput) (ledger.LoanSchedule, []ledger.Violation, error)
	CreateVendorDelivery(ctx context.Context, in ledger.ContractVendorDeliveryInput) (ledger.ContractBatch, []ledger.Violation, error)
	UpdateVendorDelivery(ctx context.Context, id ledger.ContractBatchID,
		in ledger.ContractVendorDeliveryInput) (ledger.ContractBatch, []ledger.Violation, error)
	CreateVendorPayment(ctx context.Context, in ledger.ContractVendorPaymentInput) (ledger.ContractBatch, []ledger.Violation, error)
	UpdateVendorPayment(ctx context.Context, id ledger.ContractBatchID,
		in ledger.ContractVendorPaymentInput) (ledger.ContractBatch, []ledger.Violation, error)
	GetVendorDefaults(ctx context.Context, id ledger.ContractID) (ledger.VendorDefaults, error)
	ListSalaryAccounts(ctx context.Context) ([]ledger.SalaryAccount, error)
	GetSalaryAccount(ctx context.Context, id ledger.SalaryAccountID) (ledger.SalaryAccount, error)
	CreateSalaryAccount(ctx context.Context, in ledger.SalaryAccountInput) (ledger.SalaryAccount, []ledger.Violation, error)
	UpdateSalaryAccount(ctx context.Context, id ledger.SalaryAccountID,
		in ledger.SalaryAccountInput) (ledger.SalaryAccount, []ledger.Violation, error)
	DeleteSalaryAccount(ctx context.Context, id ledger.SalaryAccountID) ([]ledger.Violation, error)
}

// Shell хранит состояние оболочки и сохраняет каждое изменение через Store.
type Shell struct {
	mu      sync.Mutex
	store   *appstate.Store
	db      db
	state   appstate.State
	version string
	log     *slog.Logger
	// dbTitle - название открытой БД (кэш settings.title); пусто, если БД не открыта.
	dbTitle string
	// startupError - текст ошибки открытия последней БД при старте.
	startupError string
	// fatal - реакция на ошибку, после которой приложение закрывается (SetFatalHandler); nil - только лог.
	fatal FatalHandler
}

// New создает оболочку с уже загруженным состоянием.
func New(store *appstate.Store, db db, state appstate.State, version string, log *slog.Logger) *Shell {
	return &Shell{store: store, db: db, state: state, version: version, log: log}
}

// Snapshot возвращает текущее состояние оболочки.
func (s *Shell) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Snapshot{
		Language:     s.state.Language,
		Languages:    i18n.Languages(),
		Theme:        s.state.Theme,
		DBPath:       s.state.DBPath,
		DBTitle:      s.dbTitle,
		WAL:          s.state.WAL,
		StartupError: s.startupError,
		Version:      s.version,
		RecentDBs:    append([]database.Path(nil), s.state.RecentDBs...),
	}
}

// Language возвращает текущий язык.
func (s *Shell) Language() i18n.Lang {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Language
}

// Window возвращает сохраненное состояние окна.
func (s *Shell) Window(key appstate.WindowKey) appstate.Window {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Window(key)
}

// SetLanguage переключает язык; неизвестный язык - ошибка.
func (s *Shell) SetLanguage(lang i18n.Lang) error {
	if !i18n.Exists(lang) {
		return fmt.Errorf("unknown language %q", lang)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Language = lang
	s.persistLocked()
	return nil
}

// SetTheme переключает тему оформления; неизвестное значение - ошибка. Если состояние
// сохранить не удалось, тема в памяти возвращается к прежней.
func (s *Shell) SetTheme(theme string) error {
	if !appstate.ValidTheme(theme) {
		return fmt.Errorf("unknown theme %q", theme)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.state.Theme
	s.state.Theme = theme
	if err := s.store.Save(s.state); err != nil {
		s.state.Theme = prev
		return fmt.Errorf("save theme: %w", err)
	}
	return nil
}

// SetWAL включает или выключает режим WAL: флаг запоминается между запусками и сразу
// применяется к открытой БД. Если применить не удалось, флаг не меняется.
func (s *Shell) SetWAL(ctx context.Context, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.db.SetWAL(ctx, enabled); err != nil {
		return fmt.Errorf("set WAL mode: %w", err)
	}
	s.state.WAL = enabled
	s.persistLocked()
	return nil
}

// OpenDatabase открывает БД по выбранному пути и запоминает его. Фатальная ошибка (FatalMessage) передается
// обработчику SetFatalHandler.
func (s *Shell) OpenDatabase(ctx context.Context, path database.Path) error {
	err := s.openDatabase(ctx, path)
	s.checkFatal(err)
	return err
}

func (s *Shell) openDatabase(ctx context.Context, path database.Path) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.db.Open(ctx, path, s.optionsLocked()); err != nil {
		return fmt.Errorf("open database %q: %w", path, err)
	}
	s.opened(ctx, path)
	return nil
}

// CreateDatabase создает БД по выбранному пути, открывает ее и запоминает путь. При нарушениях проверки
// параметров возвращает их и ничего не меняет. Фатальная ошибка (FatalMessage) передается обработчику
// SetFatalHandler.
func (s *Shell) CreateDatabase(ctx context.Context, path database.Path,
	params database.CreateParams) (database.Info, []ledger.Violation, error) {
	info, vs, err := s.createDatabase(ctx, path, params)
	s.checkFatal(err)
	return info, vs, err
}

func (s *Shell) createDatabase(ctx context.Context, path database.Path,
	params database.CreateParams) (database.Info, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	vs, err := s.db.Create(ctx, path, params, s.optionsLocked())
	if err != nil {
		return database.Info{}, nil, fmt.Errorf("create database %q: %w", path, err)
	}
	if len(vs) > 0 {
		return database.Info{}, vs, nil
	}
	s.opened(ctx, path)
	return database.Info{Path: path, Title: s.dbTitle}, nil, nil
}

func (s *Shell) optionsLocked() database.Options {
	return database.Options{WAL: s.state.WAL}
}

// opened запоминает путь и название только что открытой БД.
func (s *Shell) opened(ctx context.Context, path database.Path) {
	s.state.DBPath = path
	s.state.AddRecentDB(path)
	s.startupError = ""
	s.dbTitle = ""
	if st, err := s.db.Settings(ctx); err != nil {
		s.log.Error("failed to read database settings", "path", path, "err", err)
	} else {
		s.dbTitle = st.Title
	}
	s.persistLocked()
}

// Settings возвращает настройки открытой БД.
func (s *Shell) Settings(ctx context.Context) (database.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Settings(ctx)
}

// ValidateSettings проверяет новые настройки открытой БД, ничего не сохраняя.
func (s *Shell) ValidateSettings(ctx context.Context, u database.SettingsUpdate) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ValidateSettings(ctx, u)
}

// UpdateSettings сохраняет настройки открытой БД и обновляет кэш названия БД. При нарушениях
// возвращает их, ничего не сохраняя.
func (s *Shell) UpdateSettings(ctx context.Context, u database.SettingsUpdate) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	vs, err := s.db.UpdateSettings(ctx, u)
	if err != nil || len(vs) > 0 {
		return vs, err
	}
	s.dbTitle = u.Title
	return nil, nil
}

// ListCurrencies возвращает справочник валют открытой БД.
func (s *Shell) ListCurrencies(ctx context.Context) ([]ledger.Currency, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListCurrencies(ctx)
}

// ListCurrencyRows возвращает валюты открытой БД с признаком использования.
func (s *Shell) ListCurrencyRows(ctx context.Context) ([]ledger.CurrencyRow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListCurrencyRows(ctx)
}

// ListStandardCurrencies возвращает валюты ISO 4217 с названиями на языке открытой БД.
func (s *Shell) ListStandardCurrencies(ctx context.Context) ([]ledger.Currency, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListStandardCurrencies(ctx)
}

// CreateCurrency добавляет валюту вместе с ее торговым счетом; при нарушениях возвращает их, ничего не сохраняя.
func (s *Shell) CreateCurrency(ctx context.Context, c ledger.Currency) (ledger.Currency, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateCurrency(ctx, c)
}

// UpdateCurrency изменяет валюту с кодом id; при нарушениях возвращает их, ничего не меняя.
func (s *Shell) UpdateCurrency(ctx context.Context, id ledger.CurrencyID,
	c ledger.Currency) (ledger.Currency, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateCurrency(ctx, id, c)
}

// DeleteCurrency удаляет валюту; если на нее есть ссылки, возвращает нарушение, ничего не удаляя.
func (s *Shell) DeleteCurrency(ctx context.Context, id ledger.CurrencyID) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.DeleteCurrency(ctx, id)
}

// ListExchangeRates возвращает курсы валют открытой БД по фильтру.
func (s *Shell) ListExchangeRates(ctx context.Context, f ledger.RateFilter) ([]ledger.ExchangeRate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListExchangeRates(ctx, f)
}

// ResolveRate ищет курс пары на момент at (см. database.Service.ResolveRate).
func (s *Shell) ResolveRate(ctx context.Context, from, to ledger.CurrencyID, at int64) (ledger.Amount, ledger.Amount, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ResolveRate(ctx, from, to, at)
}

// CreateExchangeRate добавляет курс; при нарушениях возвращает их, ничего не сохраняя.
func (s *Shell) CreateExchangeRate(ctx context.Context, in ledger.ExchangeRateInput) (ledger.ExchangeRate, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateExchangeRate(ctx, in)
}

// UpdateExchangeRate изменяет курс с заданным id; при нарушениях возвращает их, ничего не меняя.
func (s *Shell) UpdateExchangeRate(ctx context.Context, id ledger.RateID,
	in ledger.ExchangeRateInput) (ledger.ExchangeRate, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateExchangeRate(ctx, id, in)
}

// DeleteExchangeRate удаляет курс с заданным id; неизвестный id - ошибка.
func (s *Shell) DeleteExchangeRate(ctx context.Context, id ledger.RateID) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.DeleteExchangeRate(ctx, id)
}

// ListAccounts возвращает счета открытой БД в порядке обхода дерева с остатками и итогами.
func (s *Shell) ListAccounts(ctx context.Context) ([]ledger.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListAccounts(ctx)
}

// ListKinds возвращает виды счетов открытой БД в каноническом порядке.
func (s *Shell) ListKinds(ctx context.Context) ([]ledger.Kind, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListKinds(ctx)
}

// CreateAccount добавляет счет последним потомком in.Parent в открытой БД; при нарушениях возвращает их.
func (s *Shell) CreateAccount(ctx context.Context, in ledger.AccountInput) (ledger.Account, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateAccount(ctx, in)
}

// UpdateAccount изменяет счет открытой БД (с переносом поддерева); при нарушениях возвращает их.
func (s *Shell) UpdateAccount(ctx context.Context, id ledger.AccountID,
	in ledger.AccountInput) (ledger.Account, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateAccount(ctx, id, in)
}

// GetAccountUsage возвращает использование счета открытой БД (сводку ссылок и предупреждения удаления).
func (s *Shell) GetAccountUsage(ctx context.Context, id ledger.AccountID) (ledger.AccountUsage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.GetAccountUsage(ctx, id)
}

// DeleteAccount удаляет счет открытой БД с переносом ссылок и субсчетов на целевой счет target (0 - без переноса);
// если нельзя, возвращает нарушения.
func (s *Shell) DeleteAccount(ctx context.Context, id, target ledger.AccountID) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.DeleteAccount(ctx, id, target)
}

// ListLocations возвращает места хранения открытой БД по коду.
func (s *Shell) ListLocations(ctx context.Context) ([]ledger.Location, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListLocations(ctx)
}

// CreateLocation добавляет место хранения в открытой БД; при нарушениях возвращает их.
func (s *Shell) CreateLocation(ctx context.Context, in ledger.LocationInput) (ledger.Location, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateLocation(ctx, in)
}

// UpdateLocation изменяет место хранения открытой БД; при нарушениях возвращает их.
func (s *Shell) UpdateLocation(ctx context.Context, id ledger.LocationID,
	in ledger.LocationInput) (ledger.Location, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateLocation(ctx, id, in)
}

// DeleteLocation удаляет место хранения открытой БД; если нельзя, возвращает нарушения.
func (s *Shell) DeleteLocation(ctx context.Context, id ledger.LocationID) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.DeleteLocation(ctx, id)
}

// ListUnits возвращает единицы измерения открытой БД по коду.
func (s *Shell) ListUnits(ctx context.Context) ([]ledger.Unit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListUnits(ctx)
}

// CreateUnit добавляет единицу измерения в открытой БД; при нарушениях возвращает их.
func (s *Shell) CreateUnit(ctx context.Context, in ledger.UnitInput) (ledger.Unit, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateUnit(ctx, in)
}

// UpdateUnit изменяет единицу измерения открытой БД; при нарушениях возвращает их.
func (s *Shell) UpdateUnit(ctx context.Context, id ledger.UnitID, in ledger.UnitInput) (ledger.Unit, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateUnit(ctx, id, in)
}

// DeleteUnit удаляет единицу измерения открытой БД; если нельзя, возвращает нарушения.
func (s *Shell) DeleteUnit(ctx context.Context, id ledger.UnitID) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.DeleteUnit(ctx, id)
}

// ListEnumItems возвращает строки перечисления открытой БД по порядку показа.
func (s *Shell) ListEnumItems(ctx context.Context, code ledger.EnumCode) ([]ledger.EnumItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListEnumItems(ctx, code)
}

// UpdateEnumItems изменяет названия и порядок показа строк перечисления открытой БД; при нарушениях возвращает их.
func (s *Shell) UpdateEnumItems(ctx context.Context, code ledger.EnumCode,
	items []ledger.EnumItem) ([]ledger.EnumItem, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateEnumItems(ctx, code, items)
}

// ListItemGroups возвращает группы номенклатуры открытой БД в порядке обхода дерева.
func (s *Shell) ListItemGroups(ctx context.Context) ([]ledger.ItemGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListItemGroups(ctx)
}

// CreateItemGroup добавляет группу номенклатуры в открытой БД; при нарушениях возвращает их.
func (s *Shell) CreateItemGroup(ctx context.Context, in ledger.ItemGroupInput) (ledger.ItemGroup, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateItemGroup(ctx, in)
}

// UpdateItemGroup изменяет группу номенклатуры открытой БД (с переносом поддерева); при нарушениях возвращает их.
func (s *Shell) UpdateItemGroup(ctx context.Context, id ledger.ItemGroupID,
	in ledger.ItemGroupInput) (ledger.ItemGroup, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateItemGroup(ctx, id, in)
}

// DeleteItemGroup удаляет группу номенклатуры открытой БД; если нельзя, возвращает нарушения.
func (s *Shell) DeleteItemGroup(ctx context.Context, id ledger.ItemGroupID) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.DeleteItemGroup(ctx, id)
}

// ListItems возвращает номенклатуру открытой БД по фильтру.
func (s *Shell) ListItems(ctx context.Context, f ledger.ItemFilter) ([]ledger.Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListItems(ctx, f)
}

// ListItemTypes возвращает типы номенклатуры открытой БД.
func (s *Shell) ListItemTypes(ctx context.Context) ([]ledger.ItemType, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListItemTypes(ctx)
}

// CreateItem добавляет номенклатуру в открытой БД; при нарушениях возвращает их.
func (s *Shell) CreateItem(ctx context.Context, in ledger.ItemInput) (ledger.Item, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateItem(ctx, in)
}

// UpdateItem изменяет номенклатуру открытой БД; при нарушениях возвращает их.
func (s *Shell) UpdateItem(ctx context.Context, id ledger.ItemID, in ledger.ItemInput) (ledger.Item, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateItem(ctx, id, in)
}

// DeleteItem удаляет номенклатуру открытой БД; если нельзя, возвращает нарушения.
func (s *Shell) DeleteItem(ctx context.Context, id ledger.ItemID) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.DeleteItem(ctx, id)
}

// ListItemStocks возвращает остатки номенклатуры открытой БД по фильтру.
func (s *Shell) ListItemStocks(ctx context.Context, f ledger.ItemStockFilter) ([]ledger.ItemStock, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListItemStocks(ctx, f)
}

// ListItemLots возвращает партии FIFO открытой БД по фильтру.
func (s *Shell) ListItemLots(ctx context.Context, f ledger.ItemLotFilter) ([]ledger.ItemLot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListItemLots(ctx, f)
}

// ListItemLotEntries возвращает проводки партии FIFO открытой БД.
func (s *Shell) ListItemLotEntries(ctx context.Context, lot ledger.LotID) ([]ledger.ItemLotEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListItemLotEntries(ctx, lot)
}

// CreateItemLot создает партию номенклатуры для непроведенной ручной операции открытой БД; при нарушениях возвращает
// их, ничего не создавая.
func (s *Shell) CreateItemLot(ctx context.Context, batch ledger.BatchID, item ledger.ItemID) (ledger.ItemLot, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateItemLot(ctx, batch, item)
}

// DeleteItemLot удаляет неиспользованную партию непроведенной операции открытой БД; при нарушениях возвращает их.
func (s *Shell) DeleteItemLot(ctx context.Context, lot ledger.LotID) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.DeleteItemLot(ctx, lot)
}

// GetAccountActivity строит отчет «Движение по счету» открытой БД; неверные параметры - нарушения.
func (s *Shell) GetAccountActivity(ctx context.Context, f ledger.AccountActivityFilter) (ledger.AccountActivityReport,
	[]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.GetAccountActivity(ctx, f)
}

// GetTrialBalance строит отчет «Оборотно-сальдовая ведомость» открытой БД; неверные параметры - нарушения.
func (s *Shell) GetTrialBalance(ctx context.Context, f ledger.TrialBalanceFilter) (ledger.TrialBalanceReport,
	[]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.GetTrialBalance(ctx, f)
}

// GetIncomeExpense строит отчет «Доходы и расходы» открытой БД; неверные параметры - нарушения.
func (s *Shell) GetIncomeExpense(ctx context.Context, f ledger.IncomeExpenseFilter) (ledger.IncomeExpenseReport,
	[]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.GetIncomeExpense(ctx, f)
}

// ReportParams возвращает сохраненные параметры отчета открытой БД; нет сохраненных - пустой набор.
func (s *Shell) ReportParams(ctx context.Context, report string) (ledger.ReportParams, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ReportParams(ctx, report)
}

// SaveReportParams заменяет сохраненные параметры отчета открытой БД.
func (s *Shell) SaveReportParams(ctx context.Context, report string, params ledger.ReportParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.SaveReportParams(ctx, report, params)
}

// ListOperations возвращает типы операций открытой БД.
func (s *Shell) ListOperations(ctx context.Context) ([]ledger.Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListOperations(ctx)
}

// ListBatches возвращает операции открытой БД с проводками по фильтру.
func (s *Shell) ListBatches(ctx context.Context, f ledger.BatchFilter) ([]ledger.Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListBatches(ctx, f)
}

// SaveBatch создает или изменяет непроведенную операцию; при нарушениях возвращает их, ничего не сохраняя.
func (s *Shell) SaveBatch(ctx context.Context, in ledger.BatchInput) (ledger.Batch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.SaveBatch(ctx, in)
}

// PostBatch проводит операцию; при нарушениях возвращает их, ничего не меняя.
func (s *Shell) PostBatch(ctx context.Context, id ledger.BatchID) (ledger.Batch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.PostBatch(ctx, id)
}

// UnpostBatch снимает проведение операции; при нарушениях возвращает их, ничего не меняя.
func (s *Shell) UnpostBatch(ctx context.Context, id ledger.BatchID) (ledger.Batch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UnpostBatch(ctx, id)
}

// DeleteBatch удаляет непроведенную операцию вместе с проводками; операция автоматического типа - нарушение.
func (s *Shell) DeleteBatch(ctx context.Context, id ledger.BatchID) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.DeleteBatch(ctx, id)
}

// ListExchanges возвращает обмены валюты открытой БД по фильтру.
func (s *Shell) ListExchanges(ctx context.Context, f ledger.ExchangeFilter) ([]ledger.Exchange, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListExchanges(ctx, f)
}

// CreateExchange добавляет обмен; при нарушениях возвращает их, ничего не сохраняя.
func (s *Shell) CreateExchange(ctx context.Context, in ledger.ExchangeInput) (ledger.Exchange, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateExchange(ctx, in)
}

// UpdateExchange изменяет неразнесенный обмен; при нарушениях возвращает их, ничего не меняя.
func (s *Shell) UpdateExchange(ctx context.Context, id ledger.ExchangeID,
	in ledger.ExchangeInput) (ledger.Exchange, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateExchange(ctx, id, in)
}

// DeleteExchange удаляет неразнесенный обмен; разнесенный - нарушение.
func (s *Shell) DeleteExchange(ctx context.Context, id ledger.ExchangeID) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.DeleteExchange(ctx, id)
}

// PostExchange разносит обмен: создает и проводит операцию главной книги; при нарушениях ничего не создает.
func (s *Shell) PostExchange(ctx context.Context, id ledger.ExchangeID) (ledger.Exchange, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.PostExchange(ctx, id)
}

// UnpostExchange отменяет разноску обмена: снимает проведение и удаляет операцию главной книги.
func (s *Shell) UnpostExchange(ctx context.Context, id ledger.ExchangeID) (ledger.Exchange, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UnpostExchange(ctx, id)
}

// ListInventOperations возвращает типы складских операций открытой БД.
func (s *Shell) ListInventOperations(ctx context.Context) ([]ledger.InventOperation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListInventOperations(ctx)
}

// ListInventJournals возвращает складские журналы открытой БД по фильтру.
func (s *Shell) ListInventJournals(ctx context.Context, f ledger.InventFilter) ([]ledger.InventJournal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListInventJournals(ctx, f)
}

// CreateInventJournal добавляет журнал; при нарушениях возвращает их, ничего не сохраняя.
func (s *Shell) CreateInventJournal(ctx context.Context, in ledger.InventInput) (ledger.InventJournal, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateInventJournal(ctx, in)
}

// UpdateInventJournal изменяет неразнесенный журнал; при нарушениях возвращает их, ничего не меняя.
func (s *Shell) UpdateInventJournal(ctx context.Context, id ledger.InventJournalID,
	in ledger.InventInput) (ledger.InventJournal, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateInventJournal(ctx, id, in)
}

// DeleteInventJournal удаляет неразнесенный журнал; разнесенный - нарушение.
func (s *Shell) DeleteInventJournal(ctx context.Context, id ledger.InventJournalID) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.DeleteInventJournal(ctx, id)
}

// PostInventJournal разносит журнал: создает и проводит операцию главной книги; при нарушениях ничего не создает.
func (s *Shell) PostInventJournal(ctx context.Context, id ledger.InventJournalID) (ledger.InventJournal, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.PostInventJournal(ctx, id)
}

// UnpostInventJournal отменяет разноску журнала: снимает проведение и удаляет операцию главной книги.
func (s *Shell) UnpostInventJournal(ctx context.Context, id ledger.InventJournalID) (ledger.InventJournal, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UnpostInventJournal(ctx, id)
}

// SwitchDatabase закрывает открытую БД и открывает БД path (выбор из истории открытых). Если открыть не удалось,
// БД остается закрытой, путь забывается и возвращается ошибка; путь из истории не убирается. Фатальная ошибка
// (FatalMessage) передается обработчику SetFatalHandler.
func (s *Shell) SwitchDatabase(ctx context.Context, path database.Path) error {
	err := s.switchDatabase(ctx, path)
	s.checkFatal(err)
	return err
}

func (s *Shell) switchDatabase(ctx context.Context, path database.Path) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.closeLocked(); err != nil {
		return err
	}
	if err := s.db.Open(ctx, path, s.optionsLocked()); err != nil {
		return fmt.Errorf("open database %q: %w", path, err)
	}
	s.opened(ctx, path)
	return nil
}

// CloseDatabase закрывает БД и забывает путь.
func (s *Shell) CloseDatabase() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closeLocked()
}

func (s *Shell) closeLocked() error {
	if err := s.db.Close(); err != nil {
		return fmt.Errorf("close database: %w", err)
	}
	s.state.DBPath = ""
	s.dbTitle = ""
	s.persistLocked()
	return nil
}

// OpenLastDatabase открывает БД, запомненную в прошлом запуске. При ошибке пишет в лог,
// запоминает текст ошибки для фронтенда (Snapshot.StartupError) и забывает путь; фатальная ошибка (FatalMessage)
// передается обработчику SetFatalHandler.
func (s *Shell) OpenLastDatabase(ctx context.Context) {
	s.checkFatal(s.openLastDatabase(ctx))
}

func (s *Shell) openLastDatabase(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.state.DBPath
	if path == "" {
		return nil
	}
	if err := s.db.Open(ctx, path, s.optionsLocked()); err != nil {
		s.log.Error("failed to open the last database", "path", path, "err", err)
		s.startupError = fmt.Sprintf("open database %q: %v", path, err)
		s.state.DBPath = ""
		s.persistLocked()
		return err
	}
	s.opened(ctx, path)
	return nil
}

// SaveWindow сохраняет состояние окна. Для развернутого окна запоминается только флаг,
// размер и позиция остаются прежними.
func (s *Shell) SaveWindow(key appstate.WindowKey, w appstate.Window) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if w.Maximised {
		prev := s.state.Window(key)
		prev.Maximised = true
		w = prev
	} else {
		w.HasPosition = true
	}
	s.state.Windows[key] = w
	s.persistLocked()
}

// DialogBounds возвращает сохраненные положение и размер диалога; HasBounds=false, если ничего не сохранено.
func (s *Shell) DialogBounds(key string) appstate.DialogBounds {
	s.mu.Lock()
	defer s.mu.Unlock()
	if b, ok := s.state.Dialogs[key]; ok {
		return b
	}
	return appstate.DialogBounds{}
}

// SaveDialogBounds запоминает положение и размер диалога между запусками. Пустой ключ и
// неположительный размер - ошибка; при ошибке записи состояние в памяти откатывается.
func (s *Shell) SaveDialogBounds(key string, b appstate.DialogBounds) error {
	if key == "" {
		return errors.New("dialog key is empty")
	}
	if b.Width <= 0 || b.Height <= 0 {
		return fmt.Errorf("invalid dialog size %dx%d", b.Width, b.Height)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Dialogs == nil {
		s.state.Dialogs = map[string]appstate.DialogBounds{}
	}
	prev, had := s.state.Dialogs[key]
	b.HasBounds = true
	s.state.Dialogs[key] = b
	if err := s.store.Save(s.state); err != nil {
		if had {
			s.state.Dialogs[key] = prev
		} else {
			delete(s.state.Dialogs, key)
		}
		return fmt.Errorf("save dialog bounds: %w", err)
	}
	return nil
}

// ColumnWidths возвращает копию сохраненных ширин столбцов таблицы; пустая карта, если ничего нет.
func (s *Shell) ColumnWidths(table string) map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]int, len(s.state.Columns[table]))
	for k, w := range s.state.Columns[table] {
		out[k] = w
	}
	return out
}

// SaveColumnWidths запоминает ширины столбцов таблицы между запусками. Пустой ключ таблицы и
// неположительная ширина - ошибка; пустая карта удаляет запись; при ошибке записи
// состояние в памяти откатывается.
func (s *Shell) SaveColumnWidths(table string, widths map[string]int) error {
	if table == "" {
		return errors.New("table key is empty")
	}
	for c, w := range widths {
		if w <= 0 {
			return fmt.Errorf("invalid width %d of column %q", w, c)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Columns == nil {
		s.state.Columns = map[string]map[string]int{}
	}
	prev, had := s.state.Columns[table]
	if len(widths) == 0 {
		delete(s.state.Columns, table)
	} else {
		cp := make(map[string]int, len(widths))
		for k, w := range widths {
			cp[k] = w
		}
		s.state.Columns[table] = cp
	}
	if err := s.store.Save(s.state); err != nil {
		if had {
			s.state.Columns[table] = prev
		} else {
			delete(s.state.Columns, table)
		}
		return fmt.Errorf("save column widths: %w", err)
	}
	return nil
}

// OpenTabs возвращает копию сохраненных открытых вкладок.
func (s *Shell) OpenTabs() appstate.OpenTabs {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.state.Tabs
	out.IDs = append([]string{}, out.IDs...)
	return out
}

// SaveOpenTabs запоминает открытые вкладки между запусками. Пустой id - ошибка; повторы
// и неизвестная активная вкладка нормализуются; при ошибке записи состояние в памяти откатывается.
func (s *Shell) SaveOpenTabs(t appstate.OpenTabs) error {
	for _, id := range t.IDs {
		if id == "" {
			return errors.New("tab id is empty")
		}
	}
	t = t.Normalise()
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.state.Tabs
	s.state.Tabs = t
	if err := s.store.Save(s.state); err != nil {
		s.state.Tabs = prev
		return fmt.Errorf("save open tabs: %w", err)
	}
	return nil
}

// OpenAsTab возвращает копию карты справочников, открываемых вкладкой (ключ -> true); пустая карта, если ничего нет.
func (s *Shell) OpenAsTab() map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]bool, len(s.state.OpenAsTab))
	for k, v := range s.state.OpenAsTab {
		out[k] = v
	}
	return out
}

// SetOpenAsTab запоминает, открывать ли справочник kind вкладкой (true) или диалогом (false, умолчание).
// Пустой ключ - ошибка; при ошибке записи состояние в памяти откатывается.
func (s *Shell) SetOpenAsTab(kind string, asTab bool) error {
	if kind == "" {
		return errors.New("reference key is empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.OpenAsTab == nil {
		s.state.OpenAsTab = map[string]bool{}
	}
	prev, had := s.state.OpenAsTab[kind]
	if asTab {
		s.state.OpenAsTab[kind] = true
	} else {
		delete(s.state.OpenAsTab, kind)
	}
	if err := s.store.Save(s.state); err != nil {
		if had {
			s.state.OpenAsTab[kind] = prev
		} else {
			delete(s.state.OpenAsTab, kind)
		}
		return fmt.Errorf("save open as tab: %w", err)
	}
	return nil
}

// persistLocked сохраняет состояние; ошибка только пишется в лог, действие пользователя
// в текущем сеансе остается в силе.
func (s *Shell) persistLocked() {
	if err := s.store.Save(s.state); err != nil {
		s.log.Error("failed to save state", "err", err)
	}
}

// ListPurchTables возвращает закупки открытой БД по фильтру.
func (s *Shell) ListPurchTables(ctx context.Context, f ledger.PurchFilter) ([]ledger.PurchTable, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListPurchTables(ctx, f)
}

// ResolvePurchDefaults подбирает значения строк по умолчанию для ввода закупки.
func (s *Shell) ResolvePurchDefaults(ctx context.Context, items []ledger.ItemID) (ledger.PurchDefaults, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ResolvePurchDefaults(ctx, items)
}

// CreatePurchTable добавляет закупку; при нарушениях возвращает их, ничего не сохраняя.
func (s *Shell) CreatePurchTable(ctx context.Context, in ledger.PurchInput) (ledger.PurchTable, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreatePurchTable(ctx, in)
}

// UpdatePurchTable изменяет неразнесенную закупку; при нарушениях возвращает их, ничего не меняя.
func (s *Shell) UpdatePurchTable(ctx context.Context, id ledger.PurchID,
	in ledger.PurchInput) (ledger.PurchTable, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdatePurchTable(ctx, id, in)
}

// DeletePurchTable удаляет неразнесенную закупку; разнесенная - нарушение.
func (s *Shell) DeletePurchTable(ctx context.Context, id ledger.PurchID) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.DeletePurchTable(ctx, id)
}

// PostPurchTable разносит закупку: создает и проводит операцию главной книги; при нарушениях ничего не создает.
func (s *Shell) PostPurchTable(ctx context.Context, id ledger.PurchID) (ledger.PurchTable, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.PostPurchTable(ctx, id)
}

// UnpostPurchTable отменяет разноску закупки: снимает проведение и удаляет операцию главной книги.
func (s *Shell) UnpostPurchTable(ctx context.Context, id ledger.PurchID) (ledger.PurchTable, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UnpostPurchTable(ctx, id)
}

// ListAccountMovements возвращает документы «Движение по счету» открытой БД по фильтру.
func (s *Shell) ListAccountMovements(ctx context.Context, f ledger.AccountMovementFilter) ([]ledger.AccountMovementTable, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListAccountMovements(ctx, f)
}

// GetAccountMovement возвращает документ «Движение по счету» со строками.
func (s *Shell) GetAccountMovement(ctx context.Context, id ledger.AccountMovementID) (ledger.AccountMovementTable, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.GetAccountMovement(ctx, id)
}

// CreateAccountMovement добавляет документ «Движение по счету»; при нарушениях возвращает их, ничего не сохраняя.
func (s *Shell) CreateAccountMovement(ctx context.Context,
	in ledger.AccountMovementInput) (ledger.AccountMovementTable, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateAccountMovement(ctx, in)
}

// UpdateAccountMovement изменяет неразнесенный документ; при нарушениях возвращает их, ничего не меняя.
func (s *Shell) UpdateAccountMovement(ctx context.Context, id ledger.AccountMovementID,
	in ledger.AccountMovementInput) (ledger.AccountMovementTable, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateAccountMovement(ctx, id, in)
}

// DeleteAccountMovement удаляет неразнесенный документ; разнесенный - нарушение.
func (s *Shell) DeleteAccountMovement(ctx context.Context, id ledger.AccountMovementID) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.DeleteAccountMovement(ctx, id)
}

// PostAccountMovement разносит документ: создает и проводит операцию главной книги; при нарушениях ничего не создает.
func (s *Shell) PostAccountMovement(ctx context.Context,
	id ledger.AccountMovementID) (ledger.AccountMovementTable, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.PostAccountMovement(ctx, id)
}

// UnpostAccountMovement отменяет разноску документа: снимает проведение и удаляет операцию главной книги.
func (s *Shell) UnpostAccountMovement(ctx context.Context,
	id ledger.AccountMovementID) (ledger.AccountMovementTable, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UnpostAccountMovement(ctx, id)
}

// ListPeriodCloses возвращает закрытия периода открытой БД и дату действующего запрета изменений.
func (s *Shell) ListPeriodCloses(ctx context.Context) (ledger.PeriodCloseList, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListPeriodCloses(ctx)
}

// PreviewPeriodClose считает закрытие периода без записи: проводки, итоги, счета капитала и нарушения.
func (s *Shell) PreviewPeriodClose(ctx context.Context, in ledger.PeriodCloseInput) (ledger.PeriodClosePreview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.PreviewPeriodClose(ctx, in)
}

// ClosePeriod закрывает период; при нарушениях ничего не меняет.
func (s *Shell) ClosePeriod(ctx context.Context, in ledger.PeriodCloseInput) (ledger.PeriodClose, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ClosePeriod(ctx, in)
}

// ReopenLastPeriod отменяет последнее закрытие периода.
func (s *Shell) ReopenLastPeriod(ctx context.Context) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ReopenLastPeriod(ctx)
}

// RecountAccountBalances сверяет остатки счетов с проведенными проводками; в режиме RecountFix исправляет расхождения.
func (s *Shell) RecountAccountBalances(ctx context.Context, mode ledger.RecountMode) (ledger.BalanceRecount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.RecountAccountBalances(ctx, mode)
}

// RecountItemStocks сверяет остатки номенклатуры с проведенными проводками; в режиме RecountFix исправляет расхождения.
func (s *Shell) RecountItemStocks(ctx context.Context, mode ledger.RecountMode) (ledger.StockRecount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.RecountItemStocks(ctx, mode)
}

// ListSalesTables возвращает продажи открытой БД по фильтру.
func (s *Shell) ListSalesTables(ctx context.Context, f ledger.SalesFilter) ([]ledger.SalesTable, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListSalesTables(ctx, f)
}

// CreateSalesTable добавляет продажу; при нарушениях возвращает их, ничего не сохраняя.
func (s *Shell) CreateSalesTable(ctx context.Context, in ledger.SalesInput) (ledger.SalesTable, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateSalesTable(ctx, in)
}

// UpdateSalesTable изменяет неразнесенную продажу; при нарушениях возвращает их, ничего не меняя.
func (s *Shell) UpdateSalesTable(ctx context.Context, id ledger.SalesID,
	in ledger.SalesInput) (ledger.SalesTable, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateSalesTable(ctx, id, in)
}

// DeleteSalesTable удаляет неразнесенную продажу; разнесенная - нарушение.
func (s *Shell) DeleteSalesTable(ctx context.Context, id ledger.SalesID) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.DeleteSalesTable(ctx, id)
}

// PostSalesTable разносит продажу: создает и проводит операцию главной книги; при нарушениях ничего не создает.
func (s *Shell) PostSalesTable(ctx context.Context, id ledger.SalesID) (ledger.SalesTable, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.PostSalesTable(ctx, id)
}

// UnpostSalesTable отменяет разноску продажи: снимает проведение и удаляет операцию главной книги.
func (s *Shell) UnpostSalesTable(ctx context.Context, id ledger.SalesID) (ledger.SalesTable, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UnpostSalesTable(ctx, id)
}

// ListContractKinds возвращает виды договоров открытой БД.
func (s *Shell) ListContractKinds(ctx context.Context) ([]ledger.ContractKind, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListContractKinds(ctx)
}

// ListContractStates возвращает состояния договора открытой БД.
func (s *Shell) ListContractStates(ctx context.Context) ([]ledger.ContractState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListContractStates(ctx)
}

// ListContractOperations возвращает операции договоров заданного вида (пустой вид - всех видов).
func (s *Shell) ListContractOperations(ctx context.Context, kind ledger.ContractKindID) ([]ledger.ContractOperation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListContractOperations(ctx, kind)
}

// ListContracts возвращает договоры открытой БД по фильтру.
func (s *Shell) ListContracts(ctx context.Context, f ledger.ContractFilter) ([]ledger.Contract, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListContracts(ctx, f)
}

// GetContract возвращает договор; неизвестный id - ошибка.
func (s *Shell) GetContract(ctx context.Context, id ledger.ContractID) (ledger.Contract, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.GetContract(ctx, id)
}

// CreateContract добавляет договор: при запрещающих нарушениях и при неподтвержденных предупреждениях возвращает все
// нарушения, ничего не сохраняя; иначе - договор и подтвержденные предупреждения. Если задан начальный взнос вклада
// start, в той же транзакции открывает и пополняет вклад (любое нарушение откатывает все).
func (s *Shell) CreateContract(ctx context.Context, in ledger.ContractInput, start *ledger.ContractDepositStartInput,
	confirmWarnings bool) (ledger.Contract, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateContractWithDepositStart(ctx, in, start, confirmWarnings)
}

// UpdateContract изменяет договор (нарушения и предупреждения - как в CreateContract).
func (s *Shell) UpdateContract(ctx context.Context, id ledger.ContractID, in ledger.ContractInput,
	confirmWarnings bool) (ledger.Contract, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateContract(ctx, id, in, confirmWarnings)
}

// DeleteContract удаляет договор без операций; иначе возвращает нарушения.
func (s *Shell) DeleteContract(ctx context.Context, id ledger.ContractID) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.DeleteContract(ctx, id)
}

// ListContractBatches возвращает операции договоров по фильтру.
func (s *Shell) ListContractBatches(ctx context.Context, f ledger.ContractBatchFilter) ([]ledger.ContractBatch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListContractBatches(ctx, f)
}

// GetContractBatch возвращает операцию договора со строками; неизвестный id - ошибка.
func (s *Shell) GetContractBatch(ctx context.Context, id ledger.ContractBatchID) (ledger.ContractBatch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.GetContractBatch(ctx, id)
}

// CreatePayout добавляет выплату по договору; при нарушениях возвращает их, ничего не сохраняя.
func (s *Shell) CreatePayout(ctx context.Context, in ledger.ContractPayoutInput) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreatePayout(ctx, in)
}

// UpdatePayout изменяет неразнесенную выплату; при нарушениях возвращает их, ничего не меняя.
func (s *Shell) UpdatePayout(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractPayoutInput) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdatePayout(ctx, id, in)
}

// CreateStateOperation добавляет непроведенную операцию открытия или закрытия договора; при нарушениях возвращает
// их, ничего не сохраняя.
func (s *Shell) CreateStateOperation(ctx context.Context,
	in ledger.ContractStateOperationInput) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateStateOperation(ctx, in)
}

// UpdateStateOperation изменяет дату-время и примечание непроведенной операции открытия или закрытия.
func (s *Shell) UpdateStateOperation(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractStateOperationInput) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateStateOperation(ctx, id, in)
}

// DeleteContractBatch удаляет непроведенную операцию договора; проведенная - нарушение.
func (s *Shell) DeleteContractBatch(ctx context.Context, id ledger.ContractBatchID) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.DeleteContractBatch(ctx, id)
}

// PostContractBatch проводит операцию договора: выплату разносит в главную книгу, открытие и закрытие переводят
// состояние договора; при нарушениях ничего не меняет.
func (s *Shell) PostContractBatch(ctx context.Context, id ledger.ContractBatchID) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.PostContractBatch(ctx, id)
}

// UnpostContractBatch отменяет проведение операции договора.
func (s *Shell) UnpostContractBatch(ctx context.Context, id ledger.ContractBatchID) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UnpostContractBatch(ctx, id)
}

// CreateDepositOperation добавляет непроведенную операцию вклада; при нарушениях возвращает их, ничего не сохраняя.
func (s *Shell) CreateDepositOperation(ctx context.Context,
	in ledger.ContractDepositOperationInput) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateDepositOperation(ctx, in)
}

// UpdateDepositOperation изменяет непроведенную операцию вклада.
func (s *Shell) UpdateDepositOperation(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractDepositOperationInput) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateDepositOperation(ctx, id, in)
}

// CreateContractAmend добавляет непроведенное изменение условий договора; при нарушениях ничего не сохраняет.
func (s *Shell) CreateContractAmend(ctx context.Context,
	in ledger.ContractAmendInput) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateContractAmend(ctx, in)
}

// UpdateContractAmend изменяет непроведенное изменение условий договора.
func (s *Shell) UpdateContractAmend(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractAmendInput) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateContractAmend(ctx, id, in)
}

// CreateOtherPayment добавляет непроведенный прочий платеж по договору; при нарушениях ничего не сохраняет.
func (s *Shell) CreateOtherPayment(ctx context.Context,
	in ledger.ContractOtherPaymentInput) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateOtherPayment(ctx, in)
}

// UpdateOtherPayment изменяет непроведенный прочий платеж по договору.
func (s *Shell) UpdateOtherPayment(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractOtherPaymentInput) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateOtherPayment(ctx, id, in)
}

// ListContractRemindRules возвращает правила напоминаний договора.
func (s *Shell) ListContractRemindRules(ctx context.Context, id ledger.ContractID) ([]ledger.ContractRemindRule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListContractRemindRules(ctx, id)
}

// ReplaceContractRemindRules заменяет правила напоминаний договора; при нарушениях ничего не меняет.
func (s *Shell) ReplaceContractRemindRules(ctx context.Context, id ledger.ContractID,
	rules []ledger.ContractRemindRuleInput) ([]ledger.ContractRemindRule, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ReplaceContractRemindRules(ctx, id, rules)
}

// CreateRemindDrafts создает черновики операции договора по правилам напоминаний (все или ничего).
func (s *Shell) CreateRemindDrafts(ctx context.Context,
	in ledger.RemindDraftsInput) (ledger.RemindDraftsResult, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateRemindDrafts(ctx, in)
}

// ListNearestContractOperations возвращает отчет ближайших операций договоров (notifyOnly - только с датой в
// диапазоне уведомления).
func (s *Shell) ListNearestContractOperations(ctx context.Context, notifyOnly bool) ([]ledger.NearestContractOperation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListNearestContractOperations(ctx, notifyOnly)
}

// ListContractRepaymentKinds возвращает виды погашения кредита открытой БД.
func (s *Shell) ListContractRepaymentKinds(ctx context.Context) ([]ledger.ContractRepaymentKind, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListContractRepaymentKinds(ctx)
}

// CreateLoanDrawdown добавляет непроведенное получение кредита; при нарушениях ничего не сохраняет.
func (s *Shell) CreateLoanDrawdown(ctx context.Context,
	in ledger.ContractLoanDrawdownInput) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateLoanDrawdown(ctx, in)
}

// UpdateLoanDrawdown изменяет непроведенное получение кредита.
func (s *Shell) UpdateLoanDrawdown(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractLoanDrawdownInput) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateLoanDrawdown(ctx, id, in)
}

// CreateLoanPayment добавляет непроведенный платеж по кредиту; при нарушениях ничего не сохраняет.
func (s *Shell) CreateLoanPayment(ctx context.Context,
	in ledger.ContractLoanPaymentInput) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateLoanPayment(ctx, in)
}

// UpdateLoanPayment изменяет непроведенный платеж по кредиту.
func (s *Shell) UpdateLoanPayment(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractLoanPaymentInput) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateLoanPayment(ctx, id, in)
}

// PreviewLoanPayments рассчитывает платежи по кредиту, ничего не сохраняя.
func (s *Shell) PreviewLoanPayments(ctx context.Context, in ledger.LoanPaymentsInput) (ledger.LoanSchedule, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.PreviewLoanPayments(ctx, in)
}

// CreateLoanPayments рассчитывает платежи по кредиту и создает их черновики (все или ничего).
func (s *Shell) CreateLoanPayments(ctx context.Context, in ledger.LoanPaymentsInput) (ledger.LoanSchedule, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateLoanPayments(ctx, in)
}

// CreateVendorDelivery добавляет непроведенную поставку по договору с поставщиком; при нарушениях ничего не сохраняет.
func (s *Shell) CreateVendorDelivery(ctx context.Context,
	in ledger.ContractVendorDeliveryInput) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateVendorDelivery(ctx, in)
}

// UpdateVendorDelivery изменяет непроведенную поставку.
func (s *Shell) UpdateVendorDelivery(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractVendorDeliveryInput) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateVendorDelivery(ctx, id, in)
}

// CreateVendorPayment добавляет непроведенный платеж поставщику или возврат средств; при нарушениях ничего не сохраняет.
func (s *Shell) CreateVendorPayment(ctx context.Context,
	in ledger.ContractVendorPaymentInput) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateVendorPayment(ctx, in)
}

// UpdateVendorPayment изменяет непроведенный платеж поставщику или возврат средств.
func (s *Shell) UpdateVendorPayment(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractVendorPaymentInput) (ledger.ContractBatch, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateVendorPayment(ctx, id, in)
}

// GetVendorDefaults возвращает значения по умолчанию новых операций договора с поставщиком.
func (s *Shell) GetVendorDefaults(ctx context.Context, id ledger.ContractID) (ledger.VendorDefaults, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.GetVendorDefaults(ctx, id)
}

// ListSalaryAccounts возвращает справочник начислений и удержаний открытой БД.
func (s *Shell) ListSalaryAccounts(ctx context.Context) ([]ledger.SalaryAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListSalaryAccounts(ctx)
}

// GetSalaryAccount возвращает вид начисления или удержания; неизвестный id - ошибка.
func (s *Shell) GetSalaryAccount(ctx context.Context, id ledger.SalaryAccountID) (ledger.SalaryAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.GetSalaryAccount(ctx, id)
}

// CreateSalaryAccount добавляет вид начисления или удержания; при нарушениях возвращает их, ничего не сохраняя.
func (s *Shell) CreateSalaryAccount(ctx context.Context, in ledger.SalaryAccountInput) (ledger.SalaryAccount, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateSalaryAccount(ctx, in)
}

// UpdateSalaryAccount изменяет вид начисления или удержания; при нарушениях возвращает их, ничего не меняя.
func (s *Shell) UpdateSalaryAccount(ctx context.Context, id ledger.SalaryAccountID,
	in ledger.SalaryAccountInput) (ledger.SalaryAccount, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateSalaryAccount(ctx, id, in)
}

// DeleteSalaryAccount удаляет вид, не используемый в выплатах; иначе возвращает нарушения.
func (s *Shell) DeleteSalaryAccount(ctx context.Context, id ledger.SalaryAccountID) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.DeleteSalaryAccount(ctx, id)
}
