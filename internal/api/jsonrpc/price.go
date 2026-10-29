package jsonrpc

import (
	"context"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/app/commands"
	"github.com/dv-proj/ledger-it/internal/app/queries"
	"github.com/dv-proj/ledger-it/internal/domain/pricing"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Price реализует ledgerv1.PriceServiceServer.
type Price struct {
	cmd *commands.Prices
	qry *queries.Prices
}

var _ ledgerv1.PriceServiceServer = (*Price)(nil)

// NewPrice создаёт адаптер PriceService.
func NewPrice(cmd *commands.Prices, qry *queries.Prices) *Price { return &Price{cmd, qry} }

func priceMsg(p pricing.Price) *ledgerv1.Price {
	s := p.Snapshot()
	return &ledgerv1.Price{Id: int64(s.ID), CommodityId: int64(s.CommodityID), Date: int32(s.Date), Qty: int64(s.Qty),
		Value: int64(s.Value), Source: string(s.Source), CreatedAt: int64(s.CreatedAt)}
}

// priceKey проверяет commodity и обязательную дату.
func priceKey(c int64, d int32) (shared.CommodityID, shared.Date, error) {
	cid, err := id[shared.CommodityID]("commodity_id", c)
	if err != nil {
		return 0, 0, err
	}
	date, err := dateOf("date", d)
	if err == nil && date == 0 {
		err = shared.Validation("date", "date is required").Reason("REQUIRED")
	}
	return cid, date, err
}

// Set записывает цену на дату.
func (s *Price) Set(ctx context.Context, req *ledgerv1.SetPriceRequest) (*ledgerv1.Price, error) {
	c, d, err := priceKey(req.GetCommodityId(), req.GetDate())
	if err != nil {
		return nil, mapErr(err)
	}
	p, err := s.cmd.Set(ctx, commands.SetPriceCmd{CommodityID: c, Date: d, Qty: shared.Quantity(req.GetQty()),
		Value: shared.Amount(req.GetValue()), Source: pricing.Source(req.GetSource())})
	return call(p, err, priceMsg)
}

// Delete удаляет цену на дату.
func (s *Price) Delete(ctx context.Context, req *ledgerv1.PriceKeyRequest) (*ledgerv1.Empty, error) {
	c, d, err := priceKey(req.GetCommodityId(), req.GetDate())
	if err != nil {
		return nil, mapErr(err)
	}
	return call(struct{}{}, s.cmd.Delete(ctx, c, d), func(struct{}) *ledgerv1.Empty { return &ledgerv1.Empty{} })
}

// List возвращает цены за период.
func (s *Price) List(ctx context.Context, req *ledgerv1.ListPricesRequest) (*ledgerv1.ListPricesResponse, error) {
	var f pricing.Filter
	var err error
	if f.CommodityID, err = id[shared.CommodityID]("commodity_id", req.GetCommodityId()); err != nil {
		return nil, mapErr(err)
	}
	if f.From, err = dateOf("date_from", req.GetDateFrom()); err != nil {
		return nil, mapErr(err)
	}
	if f.To, err = dateOf("date_to", req.GetDateTo()); err != nil {
		return nil, mapErr(err)
	}
	ps, err := s.qry.List(ctx, f)
	return call(ps, err, func(ps []pricing.Price) *ledgerv1.ListPricesResponse {
		return &ledgerv1.ListPricesResponse{Items: mapSlice(ps, priceMsg)}
	})
}

// Get возвращает последнюю цену с date ≤ заданной.
func (s *Price) Get(ctx context.Context, req *ledgerv1.PriceKeyRequest) (*ledgerv1.Price, error) {
	c, d, err := priceKey(req.GetCommodityId(), req.GetDate())
	if err != nil {
		return nil, mapErr(err)
	}
	p, err := s.qry.Latest(ctx, c, d)
	return call(p, err, priceMsg)
}

// Convert оценивает количество по рыночному правилу.
func (s *Price) Convert(ctx context.Context, req *ledgerv1.ConvertRequest) (*ledgerv1.ConvertResponse, error) {
	c, d, err := priceKey(req.GetCommodityId(), req.GetDate())
	if err != nil {
		return nil, mapErr(err)
	}
	r, err := s.qry.Convert(ctx, c, shared.Quantity(req.GetQty()), d)
	return call(r, err, func(r queries.Converted) *ledgerv1.ConvertResponse {
		res := &ledgerv1.ConvertResponse{Value: int64(r.Value)}
		if r.Price != nil {
			res.Price = priceMsg(*r.Price)
		}
		return res
	})
}
