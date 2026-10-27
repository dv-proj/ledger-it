package jsonrpc

import (
	"context"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/app/commands"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Operation реализует ledgerv1.OperationServiceServer; ещё не реализованные методы — в operation_todo.go.
type Operation struct {
	cmd *commands.Operations
}

var _ ledgerv1.OperationServiceServer = (*Operation)(nil)

// NewOperation создаёт адаптер OperationService.
func NewOperation(cmd *commands.Operations) *Operation { return &Operation{cmd} }

// OpeningBalance вводит начальный остаток счёта.
func (s *Operation) OpeningBalance(ctx context.Context, req *ledgerv1.OpeningBalanceRequest) (*ledgerv1.TransactionResponse, error) {
	b, err := opBase(req.GetOp())
	if err != nil {
		return nil, mapErr(err)
	}
	acc, err := id[shared.AccountID]("account_id", req.GetAccountId())
	if err != nil {
		return nil, mapErr(err)
	}
	res, err := s.cmd.OpeningBalance(ctx, b, acc, shared.Quantity(req.GetQty()), amountPtr(req.Value))
	return call(res, err, txnResponse)
}
