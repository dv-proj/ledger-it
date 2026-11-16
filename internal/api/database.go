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

// databaseCreator - то, что сервис БД требует от оболочки.
//
//go:generate minimock -i databaseCreator -o databasecreator_mock_test.go -n DatabaseCreatorMock -p api
type databaseCreator interface {
	CreateDatabase(ctx context.Context, path database.Path, params database.CreateParams) (database.Info, error)
}

// DatabaseService реализует ledgerpb.DatabaseServiceServer.
type DatabaseService struct {
	creator databaseCreator
}

var _ ledgerpb.DatabaseServiceServer = (*DatabaseService)(nil)

// NewDatabaseService создает сервис БД поверх оболочки.
func NewDatabaseService(creator databaseCreator) *DatabaseService {
	return &DatabaseService{creator: creator}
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
	vs := ledger.ValidateCreateParams(p.Title, p.Language, p.Currency, p.Separator)
	res := &ledgerpb.ValidationResult{Violations: make([]*ledgerpb.Violation, len(vs))}
	for i, v := range vs {
		res.Violations[i] = &ledgerpb.Violation{Field: v.Field, Key: v.Key, Params: v.Params, Message: v.Message}
	}
	return res, nil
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
	info, err := s.creator.CreateDatabase(ctx, path, createParams(req))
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
		Separator: req.GetSeparator(),
		TestData:  req.GetTestData(),
	}
}
