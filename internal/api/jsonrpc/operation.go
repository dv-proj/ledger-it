package jsonrpc

import (
	"context"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/app/commands"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Operation реализует ledgerv1.OperationServiceServer; этапы 4–5 — в operation_finance.go и operation_stock.go.
type Operation struct {
	cmd *commands.Operations
}

var _ ledgerv1.OperationServiceServer = (*Operation)(nil)

// NewOperation создаёт адаптер OperationService.
func NewOperation(cmd *commands.Operations) *Operation { return &Operation{cmd} }

// OpeningBalance вводит начальный остаток счёта.
func (s *Operation) OpeningBalance(ctx context.Context, req *ledgerv1.OpeningBalanceRequest) (*ledgerv1.TransactionResponse, error) {
	b, err := opBase("Operation.OpeningBalance", req)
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

// Revalue переоценивает счёт.
func (s *Operation) Revalue(ctx context.Context, req *ledgerv1.RevalueRequest) (*ledgerv1.TransactionResponse, error) {
	b, err := opBase("Operation.Revalue", req)
	if err != nil {
		return nil, mapErr(err)
	}
	acc, err := id[shared.AccountID]("account_id", req.GetAccountId())
	if err != nil {
		return nil, mapErr(err)
	}
	res, err := s.cmd.Revalue(ctx, b, acc, amountPtr(req.NewValue))
	return call(res, err, txnResponse)
}

// RevalueAll переоценивает все подходящие счета одной операцией.
func (s *Operation) RevalueAll(ctx context.Context, req *ledgerv1.RevalueAllRequest) (*ledgerv1.TransactionResponse, error) {
	b, err := opBase("Operation.RevalueAll", req)
	if err != nil {
		return nil, mapErr(err)
	}
	roles := mapSlice(req.GetRoles(), func(s string) shared.AccountRole { return shared.AccountRole(s) })
	kinds := mapSlice(req.GetCommodityKinds(), func(s string) shared.CommodityKind { return shared.CommodityKind(s) })
	res, err := s.cmd.RevalueAll(ctx, b, roles, kinds)
	return call(res, err, txnResponse)
}
