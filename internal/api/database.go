// Package api - реализации JSON-RPC сервисов приложения (интерфейсы генерируются в ledgerpb).
package api

import (
	"context"
	"errors"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// databaseShell - то, что сервис БД требует от оболочки: создание БД и настройки открытой БД.
//
//go:generate minimock -i databaseShell -o databaseshell_mock_test.go -n DatabaseShellMock -p api
type databaseShell interface {
	CreateDatabase(ctx context.Context, path database.Path, params database.CreateParams) (database.Info, error)
	Settings(ctx context.Context) (database.Settings, error)
	ValidateSettings(ctx context.Context, u database.SettingsUpdate) ([]ledger.Violation, error)
	UpdateSettings(ctx context.Context, u database.SettingsUpdate) ([]ledger.Violation, error)
	ListCurrencies(ctx context.Context) ([]ledger.Currency, error)
}

// DatabaseService реализует ledgerpb.DatabaseServiceServer.
type DatabaseService struct {
	shell databaseShell
}

var _ ledgerpb.DatabaseServiceServer = (*DatabaseService)(nil)

// NewDatabaseService создает сервис БД поверх оболочки.
func NewDatabaseService(sh databaseShell) *DatabaseService {
	return &DatabaseService{shell: sh}
}

// invalidParams создает ошибку JSON-RPC "неверные параметры".
func invalidParams(msg string) error { return invalidParamsError(msg) }

// invalidParamsError создает *jsonrpc.Error "неверные параметры".
func invalidParamsError(msg string) *jsonrpc.Error {
	return &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "Invalid params: " + msg}
}

// invalidParamsViolations создает ошибку "неверные параметры" с нарушениями в Data.
func invalidParamsViolations(verr *database.ValidationError) error {
	err := invalidParamsError(verr.Error())
	if len(verr.Violations) > 0 {
		err.Data = map[string]any{"violations": violationsJSON(verr.Violations)}
	}
	return err
}

// violationJSON - нарушение в Data ошибки JSON-RPC (имена полей как в protobuf JSON).
type violationJSON struct {
	Field   string            `json:"field"`
	Key     string            `json:"key"`
	Params  map[string]string `json:"params"`
	Message string            `json:"message"`
}

func violationsJSON(vs []ledger.Violation) []violationJSON {
	res := make([]violationJSON, len(vs))
	for i, v := range vs {
		params := v.Params
		if params == nil {
			params = map[string]string{}
		}
		res[i] = violationJSON{Field: v.Field, Key: v.Key, Params: params, Message: v.Message}
	}
	return res
}

// ValidateCreateDatabase проверяет параметры создания БД; нарушения возвращаются в ответе.
func (s *DatabaseService) ValidateCreateDatabase(_ context.Context,
	req *ledgerpb.CreateDatabaseRequest) (*ledgerpb.ValidationResult, error) {
	p := createParams(req)
	return validationResult(ledger.ValidateCreateParams(p.Title, p.Language, p.Currency, p.Formats())), nil
}

// validationResult переводит нарушения в ответ API (пустой список - ответ без нарушений).
func validationResult(vs []ledger.Violation) *ledgerpb.ValidationResult {
	res := &ledgerpb.ValidationResult{Violations: make([]*ledgerpb.Violation, len(vs))}
	for i, v := range vs {
		res.Violations[i] = &ledgerpb.Violation{Field: v.Field, Key: v.Key, Params: v.Params, Message: v.Message}
	}
	return res
}

// GetSettings возвращает настройки открытой БД.
func (s *DatabaseService) GetSettings(ctx context.Context, _ *ledgerpb.GetSettingsRequest) (*ledgerpb.Settings, error) {
	st, err := s.shell.Settings(ctx)
	if err != nil {
		return nil, err
	}
	return &ledgerpb.Settings{
		CreatedAt:         database.FormatDateTime(st.CreatedAt),
		Title:             st.Title,
		DefaultCurrencyId: string(st.DefaultCurrency),
		Language:          string(st.Language),
		CodeSeparator:     st.CodeSeparator,
		DateFormat:        st.DateFormat,
		TimeFormat:        st.TimeFormat,
		DecimalSeparator:  st.DecimalSeparator,
	}, nil
}

// ValidateSettings проверяет новые настройки открытой БД, ничего не сохраняя.
func (s *DatabaseService) ValidateSettings(ctx context.Context,
	req *ledgerpb.UpdateSettingsRequest) (*ledgerpb.ValidationResult, error) {
	vs, err := s.shell.ValidateSettings(ctx, settingsUpdate(req))
	if err != nil {
		return nil, err
	}
	return validationResult(vs), nil
}

// UpdateSettings сохраняет настройки открытой БД; при нарушениях возвращает их и ничего не сохраняет.
func (s *DatabaseService) UpdateSettings(ctx context.Context,
	req *ledgerpb.UpdateSettingsRequest) (*ledgerpb.ValidationResult, error) {
	vs, err := s.shell.UpdateSettings(ctx, settingsUpdate(req))
	if err != nil {
		return nil, err
	}
	return validationResult(vs), nil
}

// ListDatabaseCurrencies возвращает справочник валют открытой БД, отсортированный по коду.
func (s *DatabaseService) ListDatabaseCurrencies(ctx context.Context,
	_ *ledgerpb.ListDatabaseCurrenciesRequest) (*ledgerpb.ListCurrenciesResponse, error) {
	list, err := s.shell.ListCurrencies(ctx)
	if err != nil {
		return nil, err
	}
	return currenciesToProto(list), nil
}

// currenciesToProto переводит список валют в ответ API.
func currenciesToProto(list []ledger.Currency) *ledgerpb.ListCurrenciesResponse {
	res := &ledgerpb.ListCurrenciesResponse{Currencies: make([]*ledgerpb.Currency, len(list))}
	for i, c := range list {
		res.Currencies[i] = currencyToProto(c)
	}
	return res
}

// currencyToProto переводит валюту в сообщение API.
func currencyToProto(c ledger.Currency) *ledgerpb.Currency {
	return &ledgerpb.Currency{Id: string(c.ID), Symbol: c.Symbol, Name: c.Name, Denom: denomToProto(c.Denom)}
}

// settingsUpdate переводит запрос в доменные типы.
func settingsUpdate(req *ledgerpb.UpdateSettingsRequest) database.SettingsUpdate {
	return database.SettingsUpdate{
		Title:            req.GetTitle(),
		DefaultCurrency:  ledger.CurrencyID(req.GetDefaultCurrencyId()),
		Language:         i18n.Lang(req.GetLanguage()),
		CodeSeparator:    req.GetCodeSeparator(),
		DateFormat:       req.GetDateFormat(),
		TimeFormat:       req.GetTimeFormat(),
		DecimalSeparator: req.GetDecimalSeparator(),
	}
}

// CreateDatabase создает БД, открывает ее и возвращает путь (с расширением) и название.
func (s *DatabaseService) CreateDatabase(ctx context.Context, req *ledgerpb.CreateDatabaseRequest) (*ledgerpb.DatabaseInfo, error) {
	if req.GetPath() == "" {
		return nil, invalidParams(database.ErrEmptyPath.Error())
	}
	if req.GetCurrency() == nil {
		return nil, invalidParams("currency is required")
	}
	path := database.WithExtension(database.Path(req.GetPath()))
	info, err := s.shell.CreateDatabase(ctx, path, createParams(req))
	if err != nil {
		var verr *database.ValidationError
		if errors.As(err, &verr) {
			return nil, invalidParamsViolations(verr)
		}
		return nil, err
	}
	return &ledgerpb.DatabaseInfo{Path: string(info.Path), Title: info.Title}, nil
}

// createParams переводит запрос в доменные типы.
func createParams(req *ledgerpb.CreateDatabaseRequest) database.CreateParams {
	c := req.GetCurrency()
	return database.CreateParams{
		Title:    req.GetTitle(),
		Language: i18n.Lang(req.GetLanguage()),
		Currency: ledger.Currency{
			ID:     ledger.CurrencyID(c.GetId()),
			Symbol: c.GetSymbol(),
			Name:   c.GetName(),
			Denom:  ledger.Denom(c.GetDenom()),
		},
		CodeSeparator:    req.GetCodeSeparator(),
		DateFormat:       req.GetDateFormat(),
		TimeFormat:       req.GetTimeFormat(),
		DecimalSeparator: req.GetDecimalSeparator(),
		TestData:         req.GetTestData(),
	}
}
