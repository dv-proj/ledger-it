package jsonrpc

import (
	"context"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/app/commands"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Адаптеры хозяйственных операций (этап 5): proto → команды сценариев.

func (r *idReader) wh(field string, v int64) shared.WarehouseID {
	w, err := id[shared.WarehouseID](field, v)
	if r.err == nil {
		r.err = err
	}
	return w
}

func (r *idReader) commodity(field string, v int64) shared.CommodityID {
	c, err := id[shared.CommodityID](field, v)
	if r.err == nil {
		r.err = err
	}
	return c
}

// Purchase — покупка товаров и услуг.
func (s *Operation) Purchase(ctx context.Context, req *ledgerv1.PurchaseRequest) (*ledgerv1.TransactionResponse, error) {
	b, err := opBase("Operation.Purchase", req)
	if err != nil {
		return nil, mapErr(err)
	}
	var r idReader
	c := commands.PurchaseCmd{OpBase: b, Pay: r.acc("pay_account_id", req.GetPayAccountId()), PayAmount: shared.Quantity(req.GetPayAmount())}
	for _, l := range req.GetLines() {
		c.Lines = append(c.Lines, commands.PurchaseLineCmd{CommodityID: r.commodity("lines.commodity_id", l.GetCommodityId()),
			Qty: r.qty("lines.qty", l.GetQty()), Warehouse: r.wh("lines.warehouse_id", l.GetWarehouseId()),
			Target: r.acc("lines.target_account_id", l.GetTargetAccountId()), Amount: shared.Quantity(l.GetAmount()),
			ConsumeNow: l.GetConsumeImmediately(), Expense: r.acc("lines.expense_account_id", l.GetExpenseAccountId()),
			Memo: shared.Memo(l.GetMemo())})
	}
	if r.err != nil {
		return nil, mapErr(r.err)
	}
	res, err := s.cmd.Purchase(ctx, c)
	return call(res, err, txnResponse)
}

// Consume — списание запасов.
func (s *Operation) Consume(ctx context.Context, req *ledgerv1.ConsumeRequest) (*ledgerv1.TransactionResponse, error) {
	b, err := opBase("Operation.Consume", req)
	if err != nil {
		return nil, mapErr(err)
	}
	var r idReader
	c := commands.ConsumeCmd{OpBase: b}
	for _, l := range req.GetLines() {
		c.Lines = append(c.Lines, commands.ConsumeLineCmd{Account: r.acc("lines.account_id", l.GetAccountId()),
			Warehouse: r.wh("lines.warehouse_id", l.GetWarehouseId()), Commodity: r.commodity("lines.commodity_id", l.GetCommodityId()),
			Qty: r.qty("lines.qty", l.GetQty()), All: l.GetAll(), Expense: r.acc("lines.expense_account_id", l.GetExpenseAccountId()),
			Memo: shared.Memo(l.GetMemo())})
	}
	if r.err != nil {
		return nil, mapErr(r.err)
	}
	res, err := s.cmd.Consume(ctx, c)
	return call(res, err, txnResponse)
}

// StockTransfer — перемещение между складами.
func (s *Operation) StockTransfer(ctx context.Context, req *ledgerv1.StockTransferRequest) (*ledgerv1.TransactionResponse, error) {
	b, err := opBase("Operation.StockTransfer", req)
	if err != nil {
		return nil, mapErr(err)
	}
	var r idReader
	c := commands.StockTransferCmd{OpBase: b, From: r.wh("from_warehouse_id", req.GetFromWarehouseId()), To: r.wh("to_warehouse_id",
		req.GetToWarehouseId())}
	for _, l := range req.GetLines() {
		c.Lines = append(c.Lines, commands.StockTransferLineCmd{Commodity: r.commodity("lines.commodity_id", l.GetCommodityId()),
			Qty: r.qty("lines.qty", l.GetQty()), All: l.GetAll()})
	}
	if r.err != nil {
		return nil, mapErr(r.err)
	}
	res, err := s.cmd.StockTransfer(ctx, c)
	return call(res, err, txnResponse)
}

// Sale — продажа имущества.
func (s *Operation) Sale(ctx context.Context, req *ledgerv1.SaleRequest) (*ledgerv1.TransactionResponse, error) {
	b, err := opBase("Operation.Sale", req)
	if err != nil {
		return nil, mapErr(err)
	}
	var r idReader
	c := commands.SaleCmd{OpBase: b, Source: r.acc("source_account_id", req.GetSourceAccountId()), Warehouse: r.wh("warehouse_id",
		req.GetWarehouseId()),
		Commodity: r.commodity("commodity_id", req.GetCommodityId()), Qty: shared.Quantity(req.GetQty()), To: r.acc("to_account_id",
			req.GetToAccountId()),
		Amount: shared.Quantity(req.GetAmount()), ReceivedValue: amountPtr(req.ReceivedValue), Fee: r.qty("fee_amount", req.GetFeeAmount()),
		FeeAccount: r.acc("fee_account_id", req.GetFeeAccountId())}
	if r.err != nil {
		return nil, mapErr(r.err)
	}
	res, err := s.cmd.Sale(ctx, c)
	return call(res, err, txnResponse)
}

// InventoryAdjust — инвентаризация.
func (s *Operation) InventoryAdjust(ctx context.Context, req *ledgerv1.InventoryAdjustRequest) (*ledgerv1.TransactionResponse, error) {
	b, err := opBase("Operation.InventoryAdjust", req)
	if err != nil {
		return nil, mapErr(err)
	}
	var r idReader
	c := commands.InventoryAdjustCmd{OpBase: b, Account: r.acc("account_id", req.GetAccountId()), Warehouse: r.wh("warehouse_id",
		req.GetWarehouseId()),
		Commodity: r.commodity("commodity_id",
			req.GetCommodityId()), ActualQty: shared.Quantity(req.GetActualQty()), SurplusValue: amountPtr(req.SurplusValue)}
	if r.err != nil {
		return nil, mapErr(r.err)
	}
	res, err := s.cmd.InventoryAdjust(ctx, c)
	return call(res, err, txnResponse)
}
