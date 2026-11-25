package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// exchangeShell - то, что сервис обменов валюты требует от оболочки: обмены открытой БД.
//
//go:generate minimock -i exchangeShell -o exchangeshell_mock_test.go -n ExchangeShellMock -p api
type exchangeShell interface {
	ListExchanges(ctx context.Context, f ledger.ExchangeFilter) ([]ledger.Exchange, error)
	CreateExchange(ctx context.Context, in ledger.ExchangeInput) (ledger.Exchange, []ledger.Violation, error)
	UpdateExchange(ctx context.Context, id ledger.ExchangeID, in ledger.ExchangeInput) (ledger.Exchange, []ledger.Violation, error)
	DeleteExchange(ctx context.Context, id ledger.ExchangeID) ([]ledger.Violation, error)
	PostExchange(ctx context.Context, id ledger.ExchangeID) (ledger.Exchange, []ledger.Violation, error)
	UnpostExchange(ctx context.Context, id ledger.ExchangeID) (ledger.Exchange, []ledger.Violation, error)
}

// ExchangeService реализует ledgerpb.ExchangeServiceServer.
type ExchangeService struct {
	shell exchangeShell
}

var _ ledgerpb.ExchangeServiceServer = (*ExchangeService)(nil)

// NewExchangeService создает сервис обменов валюты поверх оболочки.
func NewExchangeService(sh exchangeShell) *ExchangeService {
	return &ExchangeService{shell: sh}
}

// ListExchanges возвращает обмены по фильтру дат.
func (s *ExchangeService) ListExchanges(ctx context.Context,
	req *ledgerpb.ListExchangesRequest) (*ledgerpb.ListExchangesResponse, error) {
	list, err := s.shell.ListExchanges(ctx, ledger.ExchangeFilter{DateFrom: req.GetDateFrom(), DateTo: req.GetDateTo(),
		Number: req.GetNumber()})
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListExchangesResponse{Exchanges: make([]*ledgerpb.Exchange, len(list))}
	for i, x := range list {
		res.Exchanges[i] = exchangeToProto(x)
	}
	return res, nil
}

// CreateExchange добавляет обмен; при нарушениях возвращает их, ничего не сохраняя.
func (s *ExchangeService) CreateExchange(ctx context.Context, req *ledgerpb.ExchangeInput) (*ledgerpb.ExchangeResult, error) {
	x, vs, err := s.shell.CreateExchange(ctx, exchangeInput(req))
	if err != nil {
		return nil, err
	}
	return exchangeResult(x, vs), nil
}

// UpdateExchange изменяет неразнесенный обмен с заданным id; неизвестный id - ошибка.
func (s *ExchangeService) UpdateExchange(ctx context.Context,
	req *ledgerpb.UpdateExchangeRequest) (*ledgerpb.ExchangeResult, error) {
	if req.GetExchange() == nil {
		return nil, invalidParams("exchange is required")
	}
	x, vs, err := s.shell.UpdateExchange(ctx, ledger.ExchangeID(req.GetId()), exchangeInput(req.GetExchange()))
	if err != nil {
		return nil, err
	}
	return exchangeResult(x, vs), nil
}

// DeleteExchange удаляет неразнесенный обмен; иначе возвращает нарушения. Неизвестный id - ошибка.
func (s *ExchangeService) DeleteExchange(ctx context.Context,
	req *ledgerpb.ExchangeIdRequest) (*ledgerpb.DeleteExchangeResponse, error) {
	vs, err := s.shell.DeleteExchange(ctx, ledger.ExchangeID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteExchangeResponse{Violations: validationResult(vs).Violations}, nil
}

// PostExchange разносит обмен; при нарушениях возвращает их, ничего не создавая.
func (s *ExchangeService) PostExchange(ctx context.Context, req *ledgerpb.ExchangeIdRequest) (*ledgerpb.ExchangeResult, error) {
	x, vs, err := s.shell.PostExchange(ctx, ledger.ExchangeID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return exchangeResult(x, vs), nil
}

// UnpostExchange отменяет разноску обмена.
func (s *ExchangeService) UnpostExchange(ctx context.Context, req *ledgerpb.ExchangeIdRequest) (*ledgerpb.ExchangeResult, error) {
	x, vs, err := s.shell.UnpostExchange(ctx, ledger.ExchangeID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return exchangeResult(x, vs), nil
}

// exchangeInput переводит запрос в доменные типы.
func exchangeInput(req *ledgerpb.ExchangeInput) ledger.ExchangeInput {
	return ledger.ExchangeInput{DateTime: req.GetDateTime(), CounterpartyID: ledger.CounterpartyID(req.GetCounterpartyId()),
		Note: req.GetNote(), FromAccountID: ledger.AccountID(req.GetFromAccountId()), FromAmount: ledger.Amount(req.GetFromAmount()),
		ToAccountID: ledger.AccountID(req.GetToAccountId()), ToAmount: ledger.Amount(req.GetToAmount())}
}

// exchangeResult строит ответ: обмен при успехе, иначе нарушения.
func exchangeResult(x ledger.Exchange, vs []ledger.Violation) *ledgerpb.ExchangeResult {
	if len(vs) > 0 {
		return &ledgerpb.ExchangeResult{Violations: validationResult(vs).Violations}
	}
	return &ledgerpb.ExchangeResult{Exchange: exchangeToProto(x), Violations: []*ledgerpb.Violation{}}
}

// exchangeToProto переводит обмен в сообщение API.
func exchangeToProto(x ledger.Exchange) *ledgerpb.Exchange {
	res := &ledgerpb.Exchange{Id: int64(x.ID), DateTime: x.DateTime, Note: x.Note, LedgerBatchId: int64(x.BatchID),
		Posted: x.Posted, FromAccount: exchangeAccountToProto(x.FromAccount), FromAmount: int64(x.FromAmount),
		ToAccount: exchangeAccountToProto(x.ToAccount), ToAmount: int64(x.ToAmount)}
	if x.Counterparty.ID != 0 {
		res.Counterparty = counterpartyRefToProto(x.Counterparty)
	}
	return res
}

// exchangeAccountToProto переводит счет обмена в сообщение API.
func exchangeAccountToProto(a ledger.ExchangeAccountRef) *ledgerpb.ExchangeAccount {
	return &ledgerpb.ExchangeAccount{Id: int64(a.ID), FullCode: a.FullCode, Name: a.Name, Currency: currencyToProto(a.Currency)}
}
