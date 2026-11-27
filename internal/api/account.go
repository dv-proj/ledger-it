package api

import (
	"context"
	"fmt"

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
	GetAccountUsage(ctx context.Context, id ledger.AccountID) (ledger.AccountUsage, error)
	DeleteAccount(ctx context.Context, id, target ledger.AccountID) ([]ledger.Violation, error)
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
	in, err := accountInput(req)
	if err != nil {
		return nil, err
	}
	acc, vs, err := s.shell.CreateAccount(ctx, in)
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
	in, err := accountInput(req.GetAccount())
	if err != nil {
		return nil, err
	}
	acc, vs, err := s.shell.UpdateAccount(ctx, ledger.AccountID(req.GetId()), in)
	if err != nil {
		return nil, err
	}
	return accountResult(acc, vs), nil
}

// GetAccountUsage возвращает использование счета: сводку ссылок, нужен ли целевой счет и предупреждения удаления.
// Неизвестный id - ошибка.
func (s *AccountService) GetAccountUsage(ctx context.Context, req *ledgerpb.AccountUsageRequest) (*ledgerpb.AccountUsage, error) {
	u, err := s.shell.GetAccountUsage(ctx, ledger.AccountID(req.GetId()))
	if err != nil {
		return nil, err
	}
	items := make([]*ledgerpb.AccountUsageItem, len(u.Items))
	for i, it := range u.Items {
		items[i] = &ledgerpb.AccountUsageItem{LabelKey: it.LabelKey, Count: it.Count}
	}
	return &ledgerpb.AccountUsage{NeedsTarget: u.NeedsTarget, NeedsPostableTarget: u.NeedsPostableTarget, Items: items,
		Warnings: validationResult(u.Warnings).Violations}, nil
}

// DeleteAccount удаляет счет с переносом ссылок и субсчетов на целевой счет; при нарушениях возвращает их, ничего не
// меняя. Неизвестный id - ошибка.
func (s *AccountService) DeleteAccount(ctx context.Context,
	req *ledgerpb.DeleteAccountRequest) (*ledgerpb.DeleteAccountResponse, error) {
	vs, err := s.shell.DeleteAccount(ctx, ledger.AccountID(req.GetId()), ledger.AccountID(req.GetTargetAccountId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteAccountResponse{Violations: validationResult(vs).Violations}, nil
}

// accountInput переводит запрос в доменные типы; неизвестное значение признака счета - неверные параметры.
func accountInput(req *ledgerpb.AccountInput) (ledger.AccountInput, error) {
	required, ok := flagFromProto(req.GetCounterpartyRequired())
	if !ok {
		return ledger.AccountInput{}, invalidParams(fmt.Sprintf("unknown counterparty_required %d", req.GetCounterpartyRequired()))
	}
	money, ok := flagFromProto(req.GetMoneyAccount())
	if !ok {
		return ledger.AccountInput{}, invalidParams(fmt.Sprintf("unknown money_account %d", req.GetMoneyAccount()))
	}
	return ledger.AccountInput{Parent: ledger.AccountID(req.GetParentId()), Code: ledger.AccountCode(req.GetCode()),
		Name: req.GetName(), Currency: ledger.CurrencyID(req.GetCurrencyId()), Kind: ledger.KindID(req.GetKindId()),
		CounterpartyRequired: required, MoneyAccount: money,
		DefaultCounterparty: ledger.CounterpartyID(req.GetDefaultCounterpartyId())}, nil
}

// flagFromProto переводит наследуемый признак счета из API в доменный; ok == false для неизвестного значения.
func flagFromProto(r ledgerpb.InheritedFlag) (req ledger.InheritedFlag, ok bool) {
	switch r {
	case ledgerpb.InheritedFlag_INHERITED_FLAG_UNSPECIFIED:
		return ledger.FlagInherit, true
	case ledgerpb.InheritedFlag_INHERITED_FLAG_YES:
		return ledger.FlagYes, true
	case ledgerpb.InheritedFlag_INHERITED_FLAG_NO:
		return ledger.FlagNo, true
	}
	return ledger.FlagInherit, false
}

// flagToProto переводит наследуемый признак счета в сообщение API.
func flagToProto(r ledger.InheritedFlag) ledgerpb.InheritedFlag {
	switch r {
	case ledger.FlagYes:
		return ledgerpb.InheritedFlag_INHERITED_FLAG_YES
	case ledger.FlagNo:
		return ledgerpb.InheritedFlag_INHERITED_FLAG_NO
	}
	return ledgerpb.InheritedFlag_INHERITED_FLAG_UNSPECIFIED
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
		IsVirtual:     a.IsVirtual,
		FullCode:      a.FullCode,

		CounterpartyRequired:          flagToProto(a.CounterpartyRequired),
		CounterpartyRequiredEffective: a.CounterpartyRequiredEffective,
		DefaultCounterparty:           counterpartyRefToProto(a.DefaultCounterparty),
		DefaultCounterpartyEffective:  counterpartyRefToProto(a.DefaultCounterpartyEffective),
		MoneyAccount:                  flagToProto(a.MoneyAccount),
		MoneyAccountEffective:         a.MoneyAccountEffective,
	}
}

// accountRefToProto переводит краткие сведения о счете в сообщение API; нулевой ID - счет не задан.
func accountRefToProto(r ledger.AccountRef) *ledgerpb.AccountRef {
	return &ledgerpb.AccountRef{Id: int64(r.ID), FullCode: r.FullCode, Name: r.Name}
}
