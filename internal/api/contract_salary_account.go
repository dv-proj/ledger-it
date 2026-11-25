package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// salaryAccountShell - то, что сервис справочника начислений и удержаний требует от оболочки.
//
//go:generate minimock -i salaryAccountShell -o salaryaccountshell_mock_test.go -n SalaryAccountShellMock -p api
type salaryAccountShell interface {
	ListSalaryAccounts(ctx context.Context) ([]ledger.SalaryAccount, error)
	GetSalaryAccount(ctx context.Context, id ledger.SalaryAccountID) (ledger.SalaryAccount, error)
	CreateSalaryAccount(ctx context.Context, in ledger.SalaryAccountInput) (ledger.SalaryAccount, []ledger.Violation, error)
	UpdateSalaryAccount(ctx context.Context, id ledger.SalaryAccountID,
		in ledger.SalaryAccountInput) (ledger.SalaryAccount, []ledger.Violation, error)
	DeleteSalaryAccount(ctx context.Context, id ledger.SalaryAccountID) ([]ledger.Violation, error)
}

// ContractSalaryAccountService реализует ledgerpb.ContractSalaryAccountServiceServer.
type ContractSalaryAccountService struct {
	shell salaryAccountShell
}

var _ ledgerpb.ContractSalaryAccountServiceServer = (*ContractSalaryAccountService)(nil)

// NewContractSalaryAccountService создает сервис справочника начислений и удержаний поверх оболочки.
func NewContractSalaryAccountService(sh salaryAccountShell) *ContractSalaryAccountService {
	return &ContractSalaryAccountService{shell: sh}
}

// ListSalaryAccounts возвращает все виды начислений и удержаний.
func (s *ContractSalaryAccountService) ListSalaryAccounts(ctx context.Context,
	_ *ledgerpb.ListSalaryAccountsRequest) (*ledgerpb.ListSalaryAccountsResponse, error) {
	list, err := s.shell.ListSalaryAccounts(ctx)
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListSalaryAccountsResponse{SalaryAccounts: make([]*ledgerpb.SalaryAccount, len(list))}
	for i, a := range list {
		res.SalaryAccounts[i] = salaryAccountToProto(a)
	}
	return res, nil
}

// GetSalaryAccount возвращает вид по id; неизвестный id - ошибка.
func (s *ContractSalaryAccountService) GetSalaryAccount(ctx context.Context,
	req *ledgerpb.SalaryAccountIdRequest) (*ledgerpb.SalaryAccount, error) {
	a, err := s.shell.GetSalaryAccount(ctx, ledger.SalaryAccountID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return salaryAccountToProto(a), nil
}

// CreateSalaryAccount добавляет вид; при нарушениях возвращает их, ничего не сохраняя.
func (s *ContractSalaryAccountService) CreateSalaryAccount(ctx context.Context,
	req *ledgerpb.SalaryAccountInput) (*ledgerpb.SalaryAccountResult, error) {
	a, vs, err := s.shell.CreateSalaryAccount(ctx, salaryAccountInput(req))
	if err != nil {
		return nil, err
	}
	return salaryAccountResult(a, vs), nil
}

// UpdateSalaryAccount изменяет вид с заданным id; неизвестный id - ошибка.
func (s *ContractSalaryAccountService) UpdateSalaryAccount(ctx context.Context,
	req *ledgerpb.UpdateSalaryAccountRequest) (*ledgerpb.SalaryAccountResult, error) {
	if req.GetSalaryAccount() == nil {
		return nil, invalidParams("salary_account is required")
	}
	a, vs, err := s.shell.UpdateSalaryAccount(ctx, ledger.SalaryAccountID(req.GetId()), salaryAccountInput(req.GetSalaryAccount()))
	if err != nil {
		return nil, err
	}
	return salaryAccountResult(a, vs), nil
}

// DeleteSalaryAccount удаляет вид, не используемый в выплатах; иначе возвращает нарушения. Неизвестный id - ошибка.
func (s *ContractSalaryAccountService) DeleteSalaryAccount(ctx context.Context,
	req *ledgerpb.SalaryAccountIdRequest) (*ledgerpb.DeleteSalaryAccountResponse, error) {
	vs, err := s.shell.DeleteSalaryAccount(ctx, ledger.SalaryAccountID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteSalaryAccountResponse{Violations: validationResult(vs).Violations}, nil
}

// salaryAccountInput переводит запрос в доменные типы.
func salaryAccountInput(req *ledgerpb.SalaryAccountInput) ledger.SalaryAccountInput {
	return ledger.SalaryAccountInput{Name: req.GetName(), AccountID: ledger.AccountID(req.GetAccountId()),
		Direction: salaryDirectionFromProto(req.GetDirection()), CounterpartyID: ledger.CounterpartyID(req.GetCounterpartyId())}
}

// salaryAccountResult строит ответ: вид при успехе, иначе нарушения.
func salaryAccountResult(a ledger.SalaryAccount, vs []ledger.Violation) *ledgerpb.SalaryAccountResult {
	if len(vs) > 0 {
		return &ledgerpb.SalaryAccountResult{Violations: validationResult(vs).Violations}
	}
	return &ledgerpb.SalaryAccountResult{SalaryAccount: salaryAccountToProto(a), Violations: []*ledgerpb.Violation{}}
}

// salaryDirectionFromProto переводит направление из API в доменное; не заданное и неизвестное значения дают пустое
// направление, которое проверка вида отклоняет нарушением.
func salaryDirectionFromProto(d ledgerpb.SalaryDirection) ledger.SalaryDirection {
	switch d {
	case ledgerpb.SalaryDirection_SALARY_DIRECTION_ACCRUAL:
		return ledger.SalaryAccrual
	case ledgerpb.SalaryDirection_SALARY_DIRECTION_DEDUCTION:
		return ledger.SalaryDeduction
	case ledgerpb.SalaryDirection_SALARY_DIRECTION_UNSPECIFIED:
		return ""
	}
	return ""
}

// salaryDirectionToProto переводит направление в значение API.
func salaryDirectionToProto(d ledger.SalaryDirection) ledgerpb.SalaryDirection {
	switch d {
	case ledger.SalaryAccrual:
		return ledgerpb.SalaryDirection_SALARY_DIRECTION_ACCRUAL
	case ledger.SalaryDeduction:
		return ledgerpb.SalaryDirection_SALARY_DIRECTION_DEDUCTION
	}
	return ledgerpb.SalaryDirection_SALARY_DIRECTION_UNSPECIFIED
}

// salaryAccountRefToProto переводит краткие сведения о виде в сообщение API.
func salaryAccountRefToProto(r ledger.SalaryAccountRef) *ledgerpb.SalaryAccountRef {
	return &ledgerpb.SalaryAccountRef{Id: int64(r.ID), Name: r.Name, Direction: salaryDirectionToProto(r.Direction)}
}

// salaryAccountToProto переводит вид в сообщение API.
func salaryAccountToProto(a ledger.SalaryAccount) *ledgerpb.SalaryAccount {
	res := &ledgerpb.SalaryAccount{Id: int64(a.ID), Name: a.Name, Account: accountRefToProto(a.Account.AccountRef),
		Currency: inventCurrencyToProto(a.Account), Direction: salaryDirectionToProto(a.Direction), InUse: a.InUse}
	if a.Counterparty.ID != 0 {
		res.Counterparty = counterpartyRefToProto(a.Counterparty)
	}
	return res
}
