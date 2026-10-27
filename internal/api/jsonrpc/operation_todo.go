package jsonrpc

import (
	"context"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

// Заглушки методов OperationService этапов 3–5: при реализации метод переносится в operation.go.

func (s *Operation) Salary(context.Context, *ledgerv1.SalaryRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.Salary")
}

func (s *Operation) Income(context.Context, *ledgerv1.IncomeRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.Income")
}

func (s *Operation) Transfer(context.Context, *ledgerv1.TransferRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.Transfer")
}

func (s *Operation) Exchange(context.Context, *ledgerv1.ExchangeRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.Exchange")
}

func (s *Operation) DebtGive(context.Context, *ledgerv1.DebtRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.DebtGive")
}

func (s *Operation) DebtCollect(context.Context, *ledgerv1.DebtRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.DebtCollect")
}

func (s *Operation) DebtTake(context.Context, *ledgerv1.DebtRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.DebtTake")
}

func (s *Operation) DebtRepay(context.Context, *ledgerv1.DebtRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.DebtRepay")
}

func (s *Operation) DebtWriteOff(context.Context, *ledgerv1.DebtWriteOffRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.DebtWriteOff")
}

func (s *Operation) DepositPut(context.Context, *ledgerv1.DepositMoveRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.DepositPut")
}

func (s *Operation) DepositWithdraw(context.Context, *ledgerv1.DepositMoveRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.DepositWithdraw")
}

func (s *Operation) DepositInterest(context.Context, *ledgerv1.DepositInterestRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.DepositInterest")
}

func (s *Operation) LoanReceive(context.Context, *ledgerv1.LoanReceiveRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.LoanReceive")
}

func (s *Operation) LoanPayment(context.Context, *ledgerv1.LoanPaymentRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.LoanPayment")
}

func (s *Operation) LoanAccrueInterest(context.Context, *ledgerv1.LoanAccrueInterestRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.LoanAccrueInterest")
}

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

func (s *Operation) Revalue(context.Context, *ledgerv1.RevalueRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.Revalue")
}

func (s *Operation) RevalueAll(context.Context, *ledgerv1.RevalueAllRequest) (*ledgerv1.TransactionResponse, error) {
	return nil, notImplemented("Operation.RevalueAll")
}
