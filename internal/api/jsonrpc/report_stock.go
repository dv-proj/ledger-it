package jsonrpc

import (
	"context"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Stock — остатки запасов по складам и товарам.
func (s *Report) Stock(ctx context.Context, req *ledgerv1.StockRequest) (*ledgerv1.StockResponse, error) {
	var f app.StockFilter
	var err error
	if f.AsOf, err = dateOf("as_of", req.GetAsOf()); err != nil {
		return nil, mapErr(err)
	}
	if f.Warehouse, err = id[shared.WarehouseID]("warehouse_id", req.GetWarehouseId()); err != nil {
		return nil, mapErr(err)
	}
	f.CommodityKind = shared.CommodityKind(req.GetCommodityKind())
	rows, err := s.qry.Stock(ctx, f)
	return call(rows, err, func(rs []app.StockRow) *ledgerv1.StockResponse {
		return &ledgerv1.StockResponse{Rows: mapSlice(rs, func(r app.StockRow) *ledgerv1.StockRow {
			return &ledgerv1.StockRow{WarehouseId: int64(r.Warehouse), CommodityId: int64(r.Commodity), Qty: int64(r.Qty), Value: int64(r.Value),
				AvgCost: int64(r.AvgCost), AccountId: int64(r.AccountID)}
		})}
	})
}

// Consumption — потребление за период.
func (s *Report) Consumption(ctx context.Context, req *ledgerv1.ConsumptionRequest) (*ledgerv1.ConsumptionResponse, error) {
	var f app.ConsumptionFilter
	var err error
	if f.From, err = dateOf("date_from", req.GetDateFrom()); err != nil {
		return nil, mapErr(err)
	}
	if f.To, err = dateOf("date_to", req.GetDateTo()); err != nil {
		return nil, mapErr(err)
	}
	var r idReader
	f.Warehouse, f.Commodity = r.wh("warehouse_id", req.GetWarehouseId()), r.commodity("commodity_id", req.GetCommodityId())
	if r.err != nil {
		return nil, mapErr(r.err)
	}
	rows, err := s.qry.Consumption(ctx, f)
	return call(rows, err, func(rs []app.ConsumptionRow) *ledgerv1.ConsumptionResponse {
		return &ledgerv1.ConsumptionResponse{Rows: mapSlice(rs, func(r app.ConsumptionRow) *ledgerv1.ConsumptionRow {
			return &ledgerv1.ConsumptionRow{CommodityId: int64(r.Commodity), WarehouseId: int64(r.Warehouse), Qty: int64(r.Qty),
				Value: int64(r.Value)}
		})}
	})
}
