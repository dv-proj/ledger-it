package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// accountShell - то, что сервис счетов требует от оболочки: счета открытой БД.
//
//go:generate minimock -i accountShell -o accountshell_mock_test.go -n AccountShellMock -p api
type accountShell interface {
	ListAccounts(ctx context.Context) ([]ledger.Account, error)
}

// AccountService реализует ledgerpb.AccountServiceServer.
type AccountService struct {
	shell accountShell
}

var _ ledgerpb.AccountServiceServer = (*AccountService)(nil)

// NewAccountService создает сервис счетов поверх оболочки.
func NewAccountService(sh accountShell) *AccountService {
	return &AccountService{shell: sh}
}

// ListAccounts возвращает счета в порядке обхода дерева с остатками и итогами.
func (s *AccountService) ListAccounts(ctx context.Context,
	_ *ledgerpb.ListAccountsRequest) (*ledgerpb.ListAccountsResponse, error) {
	list, err := s.shell.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListAccountsResponse{Accounts: make([]*ledgerpb.Account, len(list))}
	for i, a := range list {
		res.Accounts[i] = accountToProto(a)
	}
	return res, nil
}

// accountToProto переводит счет в сообщение API.
func accountToProto(a ledger.Account) *ledgerpb.Account {
	missing := make([]*ledgerpb.CurrencyPair, len(a.MissingRates))
	for i, p := range a.MissingRates {
		missing[i] = &ledgerpb.CurrencyPair{FromCurrencyId: string(p.From), ToCurrencyId: string(p.To)}
	}
	return &ledgerpb.Account{
		Id:           int64(a.ID),
		Level:        a.Level,
		HasChildren:  a.HasChildren,
		ParentId:     int64(a.ParentID),
		Code:         string(a.Code),
		Name:         a.Name,
		KindId:       string(a.Kind),
		KindName:     a.KindName,
		Currency:     currencyToProto(a.Currency),
		Balance:      int64(a.Balance),
		TotalBalance: int64(a.TotalBalance),
		MissingRates: missing,
	}
}
