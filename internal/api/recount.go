package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// recountShell - то, что сервис пересчета остатков требует от оболочки: пересчет остатков открытой БД.
//
//go:generate minimock -i recountShell -o recountshell_mock_test.go -n RecountShellMock -p api
type recountShell interface {
	RecountAccountBalances(ctx context.Context, mode ledger.RecountMode) (ledger.BalanceRecount, error)
	RecountItemStocks(ctx context.Context, mode ledger.RecountMode) (ledger.StockRecount, error)
}

// RecountService реализует ledgerpb.RecountServiceServer.
type RecountService struct {
	shell recountShell
}

var _ ledgerpb.RecountServiceServer = (*RecountService)(nil)

// NewRecountService создает сервис пересчета остатков поверх оболочки.
func NewRecountService(sh recountShell) *RecountService {
	return &RecountService{shell: sh}
}

// recountMode переводит флаг fix запроса в режим пересчета.
func recountMode(req *ledgerpb.RecountRequest) ledger.RecountMode {
	if req.GetFix() {
		return ledger.RecountFix
	}
	return ledger.RecountCheck
}

// RecountAccountBalances сверяет остатки счетов с проведенными проводками; при fix исправляет расхождения.
func (s *RecountService) RecountAccountBalances(ctx context.Context,
	req *ledgerpb.RecountRequest) (*ledgerpb.RecountAccountBalancesResponse, error) {
	r, err := s.shell.RecountAccountBalances(ctx, recountMode(req))
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.RecountAccountBalancesResponse{Checked: int64(r.Checked), Diffs: make([]*ledgerpb.BalanceDiff, len(r.Diffs))}
	for i, d := range r.Diffs {
		res.Diffs[i] = &ledgerpb.BalanceDiff{AccountId: int64(d.Account), FullCode: d.FullCode, Was: int64(d.Was),
			Became: int64(d.Became)}
	}
	return res, nil
}

// RecountItemStocks сверяет остатки номенклатуры с проведенными проводками; при fix исправляет расхождения.
func (s *RecountService) RecountItemStocks(ctx context.Context,
	req *ledgerpb.RecountRequest) (*ledgerpb.RecountItemStocksResponse, error) {
	r, err := s.shell.RecountItemStocks(ctx, recountMode(req))
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.RecountItemStocksResponse{Checked: int64(r.Checked), Diffs: make([]*ledgerpb.StockDiff, len(r.Diffs))}
	for i, d := range r.Diffs {
		res.Diffs[i] = &ledgerpb.StockDiff{ItemId: int64(d.Item), LocationId: int64(d.Location), LotId: int64(d.Lot),
			WasQty: int64(d.WasQty), WasAmount: int64(d.WasAmount), BecameQty: int64(d.BecameQty), BecameAmount: int64(d.BecameAmount)}
	}
	return res, nil
}
