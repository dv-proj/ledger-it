package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// unitShell - то, что сервис единиц измерения требует от оболочки: единицы измерения открытой БД.
//
//go:generate minimock -i unitShell -o unitshell_mock_test.go -n UnitShellMock -p api
type unitShell interface {
	ListUnits(ctx context.Context) ([]ledger.Unit, error)
	CreateUnit(ctx context.Context, in ledger.UnitInput) (ledger.Unit, []ledger.Violation, error)
	UpdateUnit(ctx context.Context, id ledger.UnitID, in ledger.UnitInput) (ledger.Unit, []ledger.Violation, error)
	DeleteUnit(ctx context.Context, id ledger.UnitID) ([]ledger.Violation, error)
}

// UnitService реализует ledgerpb.UnitServiceServer.
type UnitService struct {
	shell unitShell
}

var _ ledgerpb.UnitServiceServer = (*UnitService)(nil)

// NewUnitService создает сервис единиц измерения поверх оболочки.
func NewUnitService(sh unitShell) *UnitService {
	return &UnitService{shell: sh}
}

// ListUnits возвращает единицы измерения по коду.
func (s *UnitService) ListUnits(ctx context.Context, _ *ledgerpb.ListUnitsRequest) (*ledgerpb.ListUnitsResponse, error) {
	list, err := s.shell.ListUnits(ctx)
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListUnitsResponse{Units: make([]*ledgerpb.Unit, len(list))}
	for i, u := range list {
		res.Units[i] = unitToProto(u)
	}
	return res, nil
}

// CreateUnit добавляет единицу измерения; при нарушениях возвращает их, ничего не сохраняя.
func (s *UnitService) CreateUnit(ctx context.Context, req *ledgerpb.UnitInput) (*ledgerpb.UnitResult, error) {
	u, vs, err := s.shell.CreateUnit(ctx, unitInput(req))
	if err != nil {
		return nil, err
	}
	return unitResult(u, vs), nil
}

// UpdateUnit изменяет единицу измерения с заданным id; неизвестный id - ошибка.
func (s *UnitService) UpdateUnit(ctx context.Context, req *ledgerpb.UpdateUnitRequest) (*ledgerpb.UnitResult, error) {
	if req.GetUnit() == nil {
		return nil, invalidParams("unit is required")
	}
	u, vs, err := s.shell.UpdateUnit(ctx, ledger.UnitID(req.GetId()), unitInput(req.GetUnit()))
	if err != nil {
		return nil, err
	}
	return unitResult(u, vs), nil
}

// DeleteUnit удаляет единицу измерения без ссылок из номенклатуры; иначе возвращает нарушения. Неизвестный id - ошибка.
func (s *UnitService) DeleteUnit(ctx context.Context, req *ledgerpb.DeleteUnitRequest) (*ledgerpb.DeleteUnitResponse, error) {
	vs, err := s.shell.DeleteUnit(ctx, ledger.UnitID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteUnitResponse{Violations: validationResult(vs).Violations}, nil
}

// unitInput переводит запрос в доменные типы.
func unitInput(req *ledgerpb.UnitInput) ledger.UnitInput {
	return ledger.UnitInput{Code: req.GetCode(), Name: req.GetName(), Denom: ledger.Denom(req.GetDenom())}
}

// unitResult строит ответ: единица при успехе, иначе нарушения.
func unitResult(u ledger.Unit, vs []ledger.Violation) *ledgerpb.UnitResult {
	if len(vs) > 0 {
		return &ledgerpb.UnitResult{Violations: validationResult(vs).Violations}
	}
	return &ledgerpb.UnitResult{Unit: unitToProto(u), Violations: []*ledgerpb.Violation{}}
}

// unitToProto переводит единицу измерения в сообщение API.
func unitToProto(u ledger.Unit) *ledgerpb.Unit {
	return &ledgerpb.Unit{Id: int64(u.ID), Code: u.Code, Name: u.Name, Denom: denomToProto(u.Denom), Used: u.Used}
}

// unitRefToProto переводит краткие сведения о единице измерения в сообщение API.
func unitRefToProto(u ledger.UnitRef) *ledgerpb.UnitRef {
	return &ledgerpb.UnitRef{Id: int64(u.ID), Code: u.Code, Name: u.Name, Denom: denomToProto(u.Denom)}
}
