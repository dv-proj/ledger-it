package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// itemStockShell - то, что сервис остатков требует от оболочки: остатки номенклатуры открытой БД.
//
//go:generate minimock -i itemStockShell -o itemstockshell_mock_test.go -n ItemStockShellMock -p api
type itemStockShell interface {
	ListItemStocks(ctx context.Context, f ledger.ItemStockFilter) ([]ledger.ItemStock, error)
}

// ItemStockService реализует ledgerpb.ItemStockServiceServer (только чтение).
type ItemStockService struct {
	shell itemStockShell
}

var _ ledgerpb.ItemStockServiceServer = (*ItemStockService)(nil)

// NewItemStockService создает сервис остатков номенклатуры поверх оболочки.
func NewItemStockService(sh itemStockShell) *ItemStockService {
	return &ItemStockService{shell: sh}
}

// ListItemStocks возвращает остатки по фильтру.
func (s *ItemStockService) ListItemStocks(ctx context.Context,
	req *ledgerpb.ListItemStocksRequest) (*ledgerpb.ListItemStocksResponse, error) {
	list, err := s.shell.ListItemStocks(ctx, ledger.ItemStockFilter{Location: ledger.LocationID(req.GetLocationId()),
		Group: ledger.ItemGroupID(req.GetItemGroupId()), Item: ledger.ItemID(req.GetItemId()),
		Currency: ledger.CurrencyID(req.GetCurrencyId()), Account: ledger.AccountID(req.GetAccountId()),
		Search: req.GetSearch(), HideZero: req.GetHideZero(), ByLots: req.GetByLots()})
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListItemStocksResponse{ItemStocks: make([]*ledgerpb.ItemStock, len(list))}
	for i, st := range list {
		res.ItemStocks[i] = itemStockToProto(st)
	}
	return res, nil
}

// itemStockToProto переводит остаток в сообщение API; партия - только у строки партии FIFO.
func itemStockToProto(st ledger.ItemStock) *ledgerpb.ItemStock {
	res := &ledgerpb.ItemStock{
		Item: &ledgerpb.StockItem{Id: int64(st.Item.ID), Sku: st.Item.SKU, Name: st.Item.Name,
			GroupFullCode: st.Item.GroupFullCode},
		Type:     itemTypeToProto(st.Type),
		Location: &ledgerpb.LocationRef{Id: int64(st.Location.ID), Code: st.Location.Code, Name: st.Location.Name},
		Account:  &ledgerpb.StockAccount{Id: int64(st.Account.ID), FullCode: st.Account.FullCode, Name: st.Account.Name},
		Currency: &ledgerpb.StockCurrency{Id: string(st.Currency.ID), Denom: denomToProto(st.Currency.Denom),
			Symbol: st.Currency.Symbol},
		Unit:   unitRefToProto(st.Unit),
		Qty:    int64(st.Qty),
		Amount: int64(st.Amount)}
	if st.Lot.ID != 0 {
		res.Lot = &ledgerpb.StockLot{Id: int64(st.Lot.ID), DateTime: st.Lot.DateTime, BatchId: int64(st.Lot.Batch),
			Operation: operationToProto(st.Lot.Operation), DocId: st.Lot.DocID}
	}
	return res
}
