package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// itemShell - то, что сервис номенклатуры требует от оболочки: номенклатура открытой БД.
//
//go:generate minimock -i itemShell -o itemshell_mock_test.go -n ItemShellMock -p api
type itemShell interface {
	ListItems(ctx context.Context, f ledger.ItemFilter) ([]ledger.Item, error)
	ListItemTypes(ctx context.Context) ([]ledger.ItemType, error)
	CreateItem(ctx context.Context, in ledger.ItemInput) (ledger.Item, []ledger.Violation, error)
	UpdateItem(ctx context.Context, id ledger.ItemID, in ledger.ItemInput) (ledger.Item, []ledger.Violation, error)
	DeleteItem(ctx context.Context, id ledger.ItemID) ([]ledger.Violation, error)
}

// ItemService реализует ledgerpb.ItemServiceServer.
type ItemService struct {
	shell itemShell
}

var _ ledgerpb.ItemServiceServer = (*ItemService)(nil)

// NewItemService создает сервис номенклатуры поверх оболочки.
func NewItemService(sh itemShell) *ItemService {
	return &ItemService{shell: sh}
}

// ListItems возвращает номенклатуру по фильтру.
func (s *ItemService) ListItems(ctx context.Context, req *ledgerpb.ListItemsRequest) (*ledgerpb.ListItemsResponse, error) {
	list, err := s.shell.ListItems(ctx, ledger.ItemFilter{Group: ledger.ItemGroupID(req.GetItemGroupId()),
		Subgroups: req.GetIncludeSubgroups(), Search: req.GetSearch()})
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListItemsResponse{Items: make([]*ledgerpb.Item, len(list))}
	for i, it := range list {
		res.Items[i] = itemToProto(it)
	}
	return res, nil
}

// ListItemTypes возвращает типы номенклатуры с названиями на языке БД.
func (s *ItemService) ListItemTypes(ctx context.Context,
	_ *ledgerpb.ListItemTypesRequest) (*ledgerpb.ListItemTypesResponse, error) {
	list, err := s.shell.ListItemTypes(ctx)
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListItemTypesResponse{ItemTypes: make([]*ledgerpb.ItemType, len(list))}
	for i, t := range list {
		res.ItemTypes[i] = itemTypeToProto(t)
	}
	return res, nil
}

// CreateItem добавляет номенклатуру; при нарушениях возвращает их, ничего не сохраняя.
func (s *ItemService) CreateItem(ctx context.Context, req *ledgerpb.ItemInput) (*ledgerpb.ItemResult, error) {
	it, vs, err := s.shell.CreateItem(ctx, itemInput(req))
	if err != nil {
		return nil, err
	}
	return itemResult(it, vs), nil
}

// UpdateItem изменяет номенклатуру с заданным id; неизвестный id - ошибка.
func (s *ItemService) UpdateItem(ctx context.Context, req *ledgerpb.UpdateItemRequest) (*ledgerpb.ItemResult, error) {
	if req.GetItem() == nil {
		return nil, invalidParams("item is required")
	}
	it, vs, err := s.shell.UpdateItem(ctx, ledger.ItemID(req.GetId()), itemInput(req.GetItem()))
	if err != nil {
		return nil, err
	}
	return itemResult(it, vs), nil
}

// DeleteItem удаляет номенклатуру без остатков; иначе возвращает нарушения. Неизвестный id - ошибка.
func (s *ItemService) DeleteItem(ctx context.Context, req *ledgerpb.DeleteItemRequest) (*ledgerpb.DeleteItemResponse, error) {
	vs, err := s.shell.DeleteItem(ctx, ledger.ItemID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteItemResponse{Violations: validationResult(vs).Violations}, nil
}

// itemInput переводит запрос в доменные типы.
func itemInput(req *ledgerpb.ItemInput) ledger.ItemInput {
	return ledger.ItemInput{Group: ledger.ItemGroupID(req.GetItemGroupId()), SKU: req.GetSku(), Name: req.GetName(),
		Type: ledger.ItemTypeID(req.GetItemTypeId()), Unit: ledger.UnitID(req.GetUnitId())}
}

// itemResult строит ответ: номенклатура при успехе, иначе нарушения.
func itemResult(it ledger.Item, vs []ledger.Violation) *ledgerpb.ItemResult {
	if len(vs) > 0 {
		return &ledgerpb.ItemResult{Violations: validationResult(vs).Violations}
	}
	return &ledgerpb.ItemResult{Item: itemToProto(it), Violations: []*ledgerpb.Violation{}}
}

// itemToProto переводит номенклатуру в сообщение API.
func itemToProto(it ledger.Item) *ledgerpb.Item {
	return &ledgerpb.Item{Id: int64(it.ID), Sku: it.SKU, Name: it.Name,
		Group:     &ledgerpb.ItemGroupRef{Id: int64(it.Group.ID), FullCode: it.Group.FullCode, Name: it.Group.Name},
		Type:      itemTypeToProto(it.Type),
		Unit:      unitRefToProto(it.Unit),
		HasStocks: it.HasStocks, HasOperations: it.HasOperations}
}

// itemTypeToProto переводит тип номенклатуры в сообщение API.
func itemTypeToProto(t ledger.ItemType) *ledgerpb.ItemType {
	return &ledgerpb.ItemType{Id: string(t.ID), Label: t.Label}
}
