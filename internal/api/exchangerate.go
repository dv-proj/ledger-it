package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// exchangeRateShell - то, что сервис курсов требует от оболочки: курсы открытой БД.
//
//go:generate minimock -i exchangeRateShell -o exchangerateshell_mock_test.go -n ExchangeRateShellMock -p api
type exchangeRateShell interface {
	ListExchangeRates(ctx context.Context, f ledger.RateFilter) ([]ledger.ExchangeRate, error)
	CreateExchangeRate(ctx context.Context, in ledger.ExchangeRateInput) (ledger.ExchangeRate, []ledger.Violation, error)
	UpdateExchangeRate(ctx context.Context, id ledger.RateID, in ledger.ExchangeRateInput) (ledger.ExchangeRate, []ledger.Violation, error)
	DeleteExchangeRate(ctx context.Context, id ledger.RateID) ([]ledger.Violation, error)
	ResolveRate(ctx context.Context, from, to ledger.CurrencyID, at int64) (ledger.Amount, ledger.Amount, bool, error)
}

// ExchangeRateService реализует ledgerpb.ExchangeRateServiceServer.
type ExchangeRateService struct {
	shell exchangeRateShell
}

var _ ledgerpb.ExchangeRateServiceServer = (*ExchangeRateService)(nil)

// NewExchangeRateService создает сервис курсов валют поверх оболочки.
func NewExchangeRateService(sh exchangeRateShell) *ExchangeRateService {
	return &ExchangeRateService{shell: sh}
}

// ListExchangeRates возвращает курсы по фильтру.
func (s *ExchangeRateService) ListExchangeRates(ctx context.Context,
	req *ledgerpb.ListExchangeRatesRequest) (*ledgerpb.ListExchangeRatesResponse, error) {
	list, err := s.shell.ListExchangeRates(ctx, ledger.RateFilter{DateFrom: req.GetDateFrom(), DateTo: req.GetDateTo(),
		Currency: ledger.CurrencyID(req.GetCurrencyId())})
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListExchangeRatesResponse{Rates: make([]*ledgerpb.ExchangeRate, len(list))}
	for i, r := range list {
		res.Rates[i] = rateToProto(r)
	}
	return res, nil
}

// ResolveRate ищет курс пары на момент date_time (прямой, иначе кросс-курс через валюту БД по умолчанию).
func (s *ExchangeRateService) ResolveRate(ctx context.Context,
	req *ledgerpb.ResolveRateRequest) (*ledgerpb.ResolveRateResponse, error) {
	from, to, found, err := s.shell.ResolveRate(ctx, ledger.CurrencyID(req.GetFromCurrencyId()),
		ledger.CurrencyID(req.GetToCurrencyId()), req.GetDateTime())
	if err != nil {
		return nil, err
	}
	return &ledgerpb.ResolveRateResponse{Found: found, FromAmount: int64(from), ToAmount: int64(to)}, nil
}

// CreateExchangeRate добавляет курс; при нарушениях возвращает их, ничего не сохраняя.
func (s *ExchangeRateService) CreateExchangeRate(ctx context.Context,
	req *ledgerpb.ExchangeRateInput) (*ledgerpb.ExchangeRateResult, error) {
	rate, vs, err := s.shell.CreateExchangeRate(ctx, rateInput(req))
	if err != nil {
		return nil, err
	}
	return rateResult(rate, vs), nil
}

// UpdateExchangeRate изменяет курс с заданным id; неизвестный id - ошибка.
func (s *ExchangeRateService) UpdateExchangeRate(ctx context.Context,
	req *ledgerpb.UpdateExchangeRateRequest) (*ledgerpb.ExchangeRateResult, error) {
	if req.GetRate() == nil {
		return nil, invalidParams("rate is required")
	}
	rate, vs, err := s.shell.UpdateExchangeRate(ctx, ledger.RateID(req.GetId()), rateInput(req.GetRate()))
	if err != nil {
		return nil, err
	}
	return rateResult(rate, vs), nil
}

// DeleteExchangeRate удаляет курс с заданным id; неизвестный id - ошибка.
func (s *ExchangeRateService) DeleteExchangeRate(ctx context.Context,
	req *ledgerpb.DeleteExchangeRateRequest) (*ledgerpb.DeleteExchangeRateResponse, error) {
	vs, err := s.shell.DeleteExchangeRate(ctx, ledger.RateID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteExchangeRateResponse{Violations: validationResult(vs).Violations}, nil
}

// rateInput переводит запрос в доменные типы.
func rateInput(req *ledgerpb.ExchangeRateInput) ledger.ExchangeRateInput {
	return ledger.ExchangeRateInput{
		DateTime:   req.GetDateTime(),
		From:       ledger.CurrencyID(req.GetFromCurrencyId()),
		To:         ledger.CurrencyID(req.GetToCurrencyId()),
		FromAmount: ledger.Amount(req.GetFromAmount()),
		ToAmount:   ledger.Amount(req.GetToAmount()),
	}
}

// rateResult строит ответ: курс при успехе, иначе нарушения.
func rateResult(rate ledger.ExchangeRate, vs []ledger.Violation) *ledgerpb.ExchangeRateResult {
	if len(vs) > 0 {
		return &ledgerpb.ExchangeRateResult{Violations: validationResult(vs).Violations}
	}
	return &ledgerpb.ExchangeRateResult{Rate: rateToProto(rate), Violations: []*ledgerpb.Violation{}}
}

// rateToProto переводит курс в сообщение API.
func rateToProto(r ledger.ExchangeRate) *ledgerpb.ExchangeRate {
	return &ledgerpb.ExchangeRate{Id: int64(r.ID), DateTime: r.DateTime, FromCurrency: currencyToProto(r.From),
		ToCurrency: currencyToProto(r.To), FromAmount: int64(r.FromAmount), ToAmount: int64(r.ToAmount)}
}
