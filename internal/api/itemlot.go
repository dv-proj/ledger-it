package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// itemLotShell - то, что сервис партий требует от оболочки: партии FIFO открытой БД и их проводки.
//
//go:generate minimock -i itemLotShell -o itemlotshell_mock_test.go -n ItemLotShellMock -p api
type itemLotShell interface {
	ListItemLots(ctx context.Context, f ledger.ItemLotFilter) ([]ledger.ItemLot, error)
	ListItemLotEntries(ctx context.Context, lot ledger.LotID) ([]ledger.ItemLotEntry, error)
	CreateItemLot(ctx context.Context, batch ledger.BatchID, item ledger.ItemID) (ledger.ItemLot, []ledger.Violation, error)
	DeleteItemLot(ctx context.Context, lot ledger.LotID) ([]ledger.Violation, error)
}

// ItemLotService реализует ledgerpb.ItemLotServiceServer.
type ItemLotService struct {
	shell itemLotShell
}

var _ ledgerpb.ItemLotServiceServer = (*ItemLotService)(nil)

// NewItemLotService создает сервис партий номенклатуры поверх оболочки.
func NewItemLotService(sh itemLotShell) *ItemLotService {
	return &ItemLotService{shell: sh}
}

// ListItemLots возвращает партии по фильтру.
func (s *ItemLotService) ListItemLots(ctx context.Context,
	req *ledgerpb.ListItemLotsRequest) (*ledgerpb.ListItemLotsResponse, error) {
	f := ledger.ItemLotFilter{NewestFirst: req.GetNewestFirst(), Location: ledger.LocationID(req.GetLocationId())}
	for _, id := range req.GetItemIds() {
		f.Items = append(f.Items, ledger.ItemID(id))
	}
	for _, id := range req.GetOperationIds() {
		f.Operations = append(f.Operations, ledger.OperationID(id))
	}
	list, err := s.shell.ListItemLots(ctx, f)
	if err != nil {
		return nil, err
	}
	return &ledgerpb.ListItemLotsResponse{ItemLots: mapSlice(list, itemLotToProto)}, nil
}

// itemLotToProto переводит партию в сообщение API.
func itemLotToProto(l ledger.ItemLot) *ledgerpb.ItemLot {
	return &ledgerpb.ItemLot{
		Id: int64(l.ID),
		Item: &ledgerpb.StockItem{Id: int64(l.Item.ID), Sku: l.Item.SKU, Name: l.Item.Name,
			GroupFullCode: l.Item.GroupFullCode},
		Unit:          unitRefToProto(l.Unit),
		DateTime:      l.DateTime,
		BatchId:       int64(l.Batch),
		BatchDateTime: l.BatchDateTime,
		Operation:     operationToProto(l.Operation),
		BatchNotes:    l.BatchNotes,
		Posted:        l.Posted,
		Qty:           int64(l.Qty),
		Amount:        int64(l.Amount),
		Currency:      stockCurrencyToProto(l.Currency),
	}
}

// CreateItemLot создает партию номенклатуры для непроведенной ручной операции; при нарушениях возвращает их.
func (s *ItemLotService) CreateItemLot(ctx context.Context,
	req *ledgerpb.CreateItemLotRequest) (*ledgerpb.ItemLotResult, error) {
	lot, vs, err := s.shell.CreateItemLot(ctx, ledger.BatchID(req.GetBatchId()), ledger.ItemID(req.GetItemId()))
	if err != nil {
		return nil, err
	}
	if len(vs) > 0 {
		return &ledgerpb.ItemLotResult{Violations: validationResult(vs).Violations}, nil
	}
	return &ledgerpb.ItemLotResult{ItemLot: itemLotToProto(lot)}, nil
}

// DeleteItemLot удаляет партию, на которую никто не ссылается; при нарушениях возвращает их.
func (s *ItemLotService) DeleteItemLot(ctx context.Context,
	req *ledgerpb.ItemLotIdRequest) (*ledgerpb.DeleteItemLotResponse, error) {
	vs, err := s.shell.DeleteItemLot(ctx, ledger.LotID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteItemLotResponse{Violations: validationResult(vs).Violations}, nil
}

// ListItemLotEntries возвращает проводки партии.
func (s *ItemLotService) ListItemLotEntries(ctx context.Context,
	req *ledgerpb.ListItemLotEntriesRequest) (*ledgerpb.ListItemLotEntriesResponse, error) {
	list, err := s.shell.ListItemLotEntries(ctx, ledger.LotID(req.GetLotId()))
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListItemLotEntriesResponse{Entries: make([]*ledgerpb.ItemLotEntry, len(list))}
	for i, e := range list {
		res.Entries[i] = &ledgerpb.ItemLotEntry{
			Id:            e.ID,
			BatchId:       int64(e.Batch),
			BatchDateTime: e.BatchDateTime,
			Operation:     operationToProto(e.Operation),
			Account:       &ledgerpb.StockAccount{Id: int64(e.Account.ID), FullCode: e.Account.FullCode, Name: e.Account.Name},
			Currency:      stockCurrencyToProto(e.Currency),
			Location:      &ledgerpb.LocationRef{Id: int64(e.Location.ID), Code: e.Location.Code, Name: e.Location.Name},
			Qty:           int64(e.Qty),
			Amount:        int64(e.Amount),
			Note:          e.Note,
		}
	}
	return res, nil
}

// stockCurrencyToProto переводит валюту остатка в сообщение API.
func stockCurrencyToProto(c ledger.StockCurrency) *ledgerpb.StockCurrency {
	return &ledgerpb.StockCurrency{Id: string(c.ID), Denom: denomToProto(c.Denom), Symbol: c.Symbol}
}
