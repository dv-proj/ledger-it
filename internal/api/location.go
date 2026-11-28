package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// locationShell - то, что сервис мест хранения требует от оболочки: места хранения открытой БД.
//
//go:generate minimock -i locationShell -o locationshell_mock_test.go -n LocationShellMock -p api
type locationShell interface {
	ListLocations(ctx context.Context) ([]ledger.Location, error)
	CreateLocation(ctx context.Context, in ledger.LocationInput) (ledger.Location, []ledger.Violation, error)
	UpdateLocation(ctx context.Context, id ledger.LocationID, in ledger.LocationInput) (ledger.Location, []ledger.Violation, error)
	DeleteLocation(ctx context.Context, id ledger.LocationID) ([]ledger.Violation, error)
}

// LocationService реализует ledgerpb.LocationServiceServer.
type LocationService struct {
	shell locationShell
}

var _ ledgerpb.LocationServiceServer = (*LocationService)(nil)

// NewLocationService создает сервис мест хранения поверх оболочки.
func NewLocationService(sh locationShell) *LocationService {
	return &LocationService{shell: sh}
}

// ListLocations возвращает места хранения по коду.
func (s *LocationService) ListLocations(ctx context.Context,
	_ *ledgerpb.ListLocationsRequest) (*ledgerpb.ListLocationsResponse, error) {
	list, err := s.shell.ListLocations(ctx)
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListLocationsResponse{Locations: make([]*ledgerpb.Location, len(list))}
	for i, l := range list {
		res.Locations[i] = locationToProto(l)
	}
	return res, nil
}

// CreateLocation добавляет место хранения; при нарушениях возвращает их, ничего не сохраняя.
func (s *LocationService) CreateLocation(ctx context.Context, req *ledgerpb.LocationInput) (*ledgerpb.LocationResult, error) {
	l, vs, err := s.shell.CreateLocation(ctx, locationInput(req))
	if err != nil {
		return nil, err
	}
	return locationResult(l, vs), nil
}

// UpdateLocation изменяет место хранения с заданным id; неизвестный id - ошибка.
func (s *LocationService) UpdateLocation(ctx context.Context,
	req *ledgerpb.UpdateLocationRequest) (*ledgerpb.LocationResult, error) {
	if req.GetLocation() == nil {
		return nil, invalidParams("location is required")
	}
	l, vs, err := s.shell.UpdateLocation(ctx, ledger.LocationID(req.GetId()), locationInput(req.GetLocation()))
	if err != nil {
		return nil, err
	}
	return locationResult(l, vs), nil
}

// DeleteLocation удаляет место хранения без остатков; иначе возвращает нарушения. Неизвестный id - ошибка.
func (s *LocationService) DeleteLocation(ctx context.Context,
	req *ledgerpb.DeleteLocationRequest) (*ledgerpb.DeleteLocationResponse, error) {
	vs, err := s.shell.DeleteLocation(ctx, ledger.LocationID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteLocationResponse{Violations: validationResult(vs).Violations}, nil
}

// locationInput переводит запрос в доменные типы.
func locationInput(req *ledgerpb.LocationInput) ledger.LocationInput {
	return ledger.LocationInput{Code: req.GetCode(), Name: req.GetName(), Account: ledger.AccountID(req.GetAccountId())}
}

// locationResult строит ответ: место хранения при успехе, иначе нарушения.
func locationResult(l ledger.Location, vs []ledger.Violation) *ledgerpb.LocationResult {
	if len(vs) > 0 {
		return &ledgerpb.LocationResult{Violations: validationResult(vs).Violations}
	}
	return &ledgerpb.LocationResult{Location: locationToProto(l), Violations: []*ledgerpb.Violation{}}
}

// locationToProto переводит место хранения в сообщение API.
func locationToProto(l ledger.Location) *ledgerpb.Location {
	return &ledgerpb.Location{Id: int64(l.ID), Code: l.Code, Name: l.Name, HasStocks: l.HasStocks,
		HasOperations: l.HasOperations, Account: accountRefToProto(l.Account), Currency: currencyToProto(l.Currency)}
}
