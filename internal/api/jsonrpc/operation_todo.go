package jsonrpc

import (
	"context"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

// Заглушки методов OperationService этапов 4–5: при реализации метод переносится в operation.go.

func (s *Operation) Purchase(context.Context, *ledgerv1.PurchaseRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.Purchase")
}

func (s *Operation) Consume(context.Context, *ledgerv1.ConsumeRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.Consume")
}

func (s *Operation) StockTransfer(context.Context, *ledgerv1.StockTransferRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.StockTransfer")
}

func (s *Operation) Sale(context.Context, *ledgerv1.SaleRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.Sale")
}

func (s *Operation) InventoryAdjust(context.Context, *ledgerv1.InventoryAdjustRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.InventoryAdjust")
}
