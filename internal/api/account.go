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
	ListKinds(ctx context.Context) ([]ledger.Kind, error)
	CreateAccount(ctx context.Context, in ledger.AccountInput) (ledger.Account, []ledger.Violation, error)
	UpdateAccount(ctx context.Context, id ledger.AccountID, in ledger.AccountInput) (ledger.Account, []ledger.Violation, error)
	DeleteAccount(ctx context.Context, id ledger.AccountID) ([]ledger.Violation, error)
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

// ListKinds возвращает виды счетов в каноническом порядке с названиями на языке БД.
func (s *AccountService) ListKinds(ctx context.Context,
	_ *ledgerpb.ListKindsRequest) (*ledgerpb.ListKindsResponse, error) {
	list, err := s.shell.ListKinds(ctx)
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListKindsResponse{Kinds: make([]*ledgerpb.Kind, len(list))}
	for i, k := range list {
		res.Kinds[i] = &ledgerpb.Kind{Id: string(k.ID), Name: k.Name, InvertSign: k.InvertSign}
	}
	return res, nil
}

// CreateAccount добавляет счет; при нарушениях возвращает их, ничего не сохраняя.
func (s *AccountService) CreateAccount(ctx context.Context, req *ledgerpb.AccountInput) (*ledgerpb.AccountResult, error) {
	acc, vs, err := s.shell.CreateAccount(ctx, accountInput(req))
	if err != nil {
		return nil, err
	}
	return accountResult(acc, vs), nil
}

// UpdateAccount изменяет счет с заданным id; неизвестный id - ошибка.
func (s *AccountService) UpdateAccount(ctx context.Context, req *ledgerpb.UpdateAccountRequest) (*ledgerpb.AccountResult, error) {
	if req.GetAccount() == nil {
		return nil, invalidParams("account is required")
	}
	acc, vs, err := s.shell.UpdateAccount(ctx, ledger.AccountID(req.GetId()), accountInput(req.GetAccount()))
	if err != nil {
		return nil, err
	}
	return accountResult(acc, vs), nil
}

// DeleteAccount удаляет счет без субсчетов и проводок; иначе возвращает нарушения. Неизвестный id - ошибка.
func (s *AccountService) DeleteAccount(ctx context.Context,
	req *ledgerpb.DeleteAccountRequest) (*ledgerpb.DeleteAccountResponse, error) {
	vs, err := s.shell.DeleteAccount(ctx, ledger.AccountID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteAccountResponse{Violations: validationResult(vs).Violations}, nil
}

// accountInput переводит запрос в доменные типы.
func accountInput(req *ledgerpb.AccountInput) ledger.AccountInput {
	return ledger.AccountInput{Parent: ledger.AccountID(req.GetParentId()), Code: ledger.AccountCode(req.GetCode()),
		Name: req.GetName(), Currency: ledger.CurrencyID(req.GetCurrencyId()), Kind: ledger.KindID(req.GetKindId())}
}

// accountResult строит ответ: счет при успехе, иначе нарушения.
func accountResult(acc ledger.Account, vs []ledger.Violation) *ledgerpb.AccountResult {
	if len(vs) > 0 {
		return &ledgerpb.AccountResult{Violations: validationResult(vs).Violations}
	}
	return &ledgerpb.AccountResult{Account: accountToProto(acc), Violations: []*ledgerpb.Violation{}}
}

// accountToProto переводит счет в сообщение API.
func accountToProto(a ledger.Account) *ledgerpb.Account {
	missing := make([]*ledgerpb.CurrencyPair, len(a.MissingRates))
	for i, p := range a.MissingRates {
		missing[i] = &ledgerpb.CurrencyPair{FromCurrencyId: string(p.From), ToCurrencyId: string(p.To)}
	}
	return &ledgerpb.Account{
		Id:            int64(a.ID),
		Level:         a.Level,
		HasChildren:   a.HasChildren,
		ParentId:      int64(a.ParentID),
		Code:          string(a.Code),
		Name:          a.Name,
		KindId:        string(a.Kind),
		KindName:      a.KindName,
		Currency:      currencyToProto(a.Currency),
		Balance:       int64(a.Balance),
		TotalBalance:  int64(a.TotalBalance),
		MissingRates:  missing,
		HasOperations: a.HasOperations,
		IsTrading:     a.IsTrading,
		FullCode:      a.FullCode,
	}
}
