package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// currencyShell - то, что сервис справочника валют требует от оболочки: валюты открытой БД.
//
//go:generate minimock -i currencyShell -o currencyshell_mock_test.go -n CurrencyShellMock -p api
type currencyShell interface {
	ListCurrencyRows(ctx context.Context) ([]ledger.CurrencyRow, error)
	ListStandardCurrencies(ctx context.Context) ([]ledger.Currency, error)
	CreateCurrency(ctx context.Context, c ledger.Currency) (ledger.Currency, []ledger.Violation, error)
	UpdateCurrency(ctx context.Context, id ledger.CurrencyID, c ledger.Currency) (ledger.Currency, []ledger.Violation, error)
	DeleteCurrency(ctx context.Context, id ledger.CurrencyID) ([]ledger.Violation, error)
}

// CurrencyService реализует ledgerpb.CurrencyServiceServer.
type CurrencyService struct {
	shell currencyShell
}

var _ ledgerpb.CurrencyServiceServer = (*CurrencyService)(nil)

// NewCurrencyService создает сервис справочника валют поверх оболочки.
func NewCurrencyService(sh currencyShell) *CurrencyService {
	return &CurrencyService{shell: sh}
}

// ListCurrencyRows возвращает все валюты БД по коду с признаком использования.
func (s *CurrencyService) ListCurrencyRows(ctx context.Context,
	_ *ledgerpb.ListCurrencyRowsRequest) (*ledgerpb.ListCurrencyRowsResponse, error) {
	list, err := s.shell.ListCurrencyRows(ctx)
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListCurrencyRowsResponse{Currencies: make([]*ledgerpb.CurrencyRow, len(list))}
	for i, r := range list {
		res.Currencies[i] = &ledgerpb.CurrencyRow{Currency: currencyToProto(r.Currency), Used: r.Used}
	}
	return res, nil
}

// ListStandardCurrencies возвращает валюты ISO 4217 с названиями на языке открытой БД, по коду.
func (s *CurrencyService) ListStandardCurrencies(ctx context.Context,
	_ *ledgerpb.ListStandardCurrenciesRequest) (*ledgerpb.ListCurrenciesResponse, error) {
	list, err := s.shell.ListStandardCurrencies(ctx)
	if err != nil {
		return nil, err
	}
	return currenciesToProto(list), nil
}

// CreateCurrency добавляет валюту вместе с ее торговым счетом; при нарушениях возвращает их, ничего не сохраняя.
func (s *CurrencyService) CreateCurrency(ctx context.Context, req *ledgerpb.Currency) (*ledgerpb.CurrencyResult, error) {
	c, vs, err := s.shell.CreateCurrency(ctx, currencyFromProto(req))
	if err != nil {
		return nil, err
	}
	return currencyResult(c, vs), nil
}

// UpdateCurrency изменяет валюту с кодом id; неизвестный id - ошибка.
func (s *CurrencyService) UpdateCurrency(ctx context.Context,
	req *ledgerpb.UpdateCurrencyRequest) (*ledgerpb.CurrencyResult, error) {
	if req.GetCurrency() == nil {
		return nil, invalidParams("currency is required")
	}
	c, vs, err := s.shell.UpdateCurrency(ctx, ledger.CurrencyID(req.GetId()), currencyFromProto(req.GetCurrency()))
	if err != nil {
		return nil, err
	}
	return currencyResult(c, vs), nil
}

// DeleteCurrency удаляет валюту; если на нее есть ссылки, возвращает нарушение. Неизвестный id - ошибка.
func (s *CurrencyService) DeleteCurrency(ctx context.Context,
	req *ledgerpb.DeleteCurrencyRequest) (*ledgerpb.DeleteCurrencyResponse, error) {
	vs, err := s.shell.DeleteCurrency(ctx, ledger.CurrencyID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteCurrencyResponse{Violations: validationResult(vs).Violations}, nil
}

// currencyFromProto переводит валюту из запроса в доменный тип.
func currencyFromProto(c *ledgerpb.Currency) ledger.Currency {
	return ledger.Currency{ID: ledger.CurrencyID(c.GetId()), Symbol: c.GetSymbol(), Name: c.GetName(),
		Denom: ledger.Denom(c.GetDenom())}
}

// currencyResult строит ответ: валюта при успехе, иначе нарушения.
func currencyResult(c ledger.Currency, vs []ledger.Violation) *ledgerpb.CurrencyResult {
	if len(vs) > 0 {
		return &ledgerpb.CurrencyResult{Violations: validationResult(vs).Violations}
	}
	return &ledgerpb.CurrencyResult{Currency: currencyToProto(c), Violations: []*ledgerpb.Violation{}}
}
