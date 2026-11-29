package api

import (
	"context"
	"errors"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// enumShell - то, что сервис перечислений требует от оболочки: строки таблиц-перечислений открытой БД.
//
//go:generate minimock -i enumShell -o enumshell_mock_test.go -n EnumShellMock -p api
type enumShell interface {
	ListEnumItems(ctx context.Context, code ledger.EnumCode) ([]ledger.EnumItem, error)
	UpdateEnumItems(ctx context.Context, code ledger.EnumCode, items []ledger.EnumItem) ([]ledger.EnumItem, []ledger.Violation, error)
}

// EnumService реализует ledgerpb.EnumServiceServer.
type EnumService struct {
	shell enumShell
}

var _ ledgerpb.EnumServiceServer = (*EnumService)(nil)

// NewEnumService создает сервис перечислений поверх оболочки.
func NewEnumService(sh enumShell) *EnumService {
	return &EnumService{shell: sh}
}

// ListEnumItems возвращает строки перечисления по sort_order, id; неизвестный код перечисления - неверные параметры.
func (s *EnumService) ListEnumItems(ctx context.Context, req *ledgerpb.ListEnumItemsRequest) (*ledgerpb.ListEnumItemsResponse, error) {
	list, err := s.shell.ListEnumItems(ctx, ledger.EnumCode(req.GetEnumCode()))
	if err != nil {
		return nil, enumError(err)
	}
	return &ledgerpb.ListEnumItemsResponse{Items: mapSlice(list, enumItemToProto)}, nil
}

// UpdateEnumItems изменяет названия и порядок показа строк перечисления; при нарушениях возвращает их, ничего не
// сохраняя. Неизвестный код перечисления - неверные параметры, неизвестный id строки - ошибка.
func (s *EnumService) UpdateEnumItems(ctx context.Context,
	req *ledgerpb.UpdateEnumItemsRequest) (*ledgerpb.UpdateEnumItemsResponse, error) {
	items := make([]ledger.EnumItem, len(req.GetItems()))
	for i, it := range req.GetItems() {
		items[i] = ledger.EnumItem{ID: ledger.EnumItemID(it.GetId()), Label: it.GetLabel(), SortOrder: it.GetSortOrder()}
	}
	list, vs, err := s.shell.UpdateEnumItems(ctx, ledger.EnumCode(req.GetEnumCode()), items)
	if err != nil {
		return nil, enumError(err)
	}
	if len(vs) > 0 {
		return &ledgerpb.UpdateEnumItemsResponse{Items: []*ledgerpb.EnumItem{}, Violations: validationResult(vs).Violations}, nil
	}
	return &ledgerpb.UpdateEnumItemsResponse{Items: mapSlice(list, enumItemToProto), Violations: []*ledgerpb.Violation{}}, nil
}

// enumError переводит неизвестный код перечисления в ошибку "неверные параметры"; прочие ошибки - как есть.
func enumError(err error) error {
	if errors.Is(err, ledger.ErrUnknownEnum) {
		return invalidParams(err.Error())
	}
	return err
}

// enumItemToProto переводит строку перечисления в сообщение API.
func enumItemToProto(it ledger.EnumItem) *ledgerpb.EnumItem {
	return &ledgerpb.EnumItem{Id: string(it.ID), Label: it.Label, SortOrder: it.SortOrder}
}
