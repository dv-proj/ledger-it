package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// accountMovementShell - то, что сервис документа «Движение по счету» требует от оболочки: документы открытой БД.
//
//go:generate minimock -i accountMovementShell -o accountmovementshell_mock_test.go -n AccountMovementShellMock -p api
type accountMovementShell interface {
	ListAccountMovements(ctx context.Context, f ledger.AccountMovementFilter) ([]ledger.AccountMovementTable, error)
	GetAccountMovement(ctx context.Context, id ledger.AccountMovementID) (ledger.AccountMovementTable, error)
	CreateAccountMovement(ctx context.Context, in ledger.AccountMovementInput) (ledger.AccountMovementTable, []ledger.Violation, error)
	UpdateAccountMovement(ctx context.Context, id ledger.AccountMovementID,
		in ledger.AccountMovementInput) (ledger.AccountMovementTable, []ledger.Violation, error)
	DeleteAccountMovement(ctx context.Context, id ledger.AccountMovementID) ([]ledger.Violation, error)
	PostAccountMovement(ctx context.Context, id ledger.AccountMovementID) (ledger.AccountMovementTable, []ledger.Violation, error)
	UnpostAccountMovement(ctx context.Context, id ledger.AccountMovementID) (ledger.AccountMovementTable, []ledger.Violation, error)
}

// AccountMovementService реализует ledgerpb.AccountMovementServiceServer.
type AccountMovementService struct {
	shell accountMovementShell
}

var _ ledgerpb.AccountMovementServiceServer = (*AccountMovementService)(nil)

// NewAccountMovementService создает сервис документа «Движение по счету» поверх оболочки.
func NewAccountMovementService(sh accountMovementShell) *AccountMovementService {
	return &AccountMovementService{shell: sh}
}

// ListAccountMovements возвращает документы со строками по фильтру.
func (s *AccountMovementService) ListAccountMovements(ctx context.Context,
	req *ledgerpb.ListAccountMovementsRequest) (*ledgerpb.ListAccountMovementsResponse, error) {
	list, err := s.shell.ListAccountMovements(ctx, ledger.AccountMovementFilter{DateFrom: req.GetDateFrom(), DateTo: req.GetDateTo(),
		Account: ledger.AccountID(req.GetAccountId()), Posted: postedFilterFromProto(req.GetPosted()), Number: req.GetNumber()})
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListAccountMovementsResponse{AccountMovements: make([]*ledgerpb.AccountMovement, len(list))}
	for i, t := range list {
		if res.AccountMovements[i], err = accountMovementToProto(t); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// GetAccountMovement возвращает документ со строками; неизвестный id - ошибка.
func (s *AccountMovementService) GetAccountMovement(ctx context.Context,
	req *ledgerpb.AccountMovementIdRequest) (*ledgerpb.AccountMovement, error) {
	t, err := s.shell.GetAccountMovement(ctx, ledger.AccountMovementID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return accountMovementToProto(t)
}

// CreateAccountMovement добавляет документ; при нарушениях возвращает их, ничего не сохраняя.
func (s *AccountMovementService) CreateAccountMovement(ctx context.Context,
	req *ledgerpb.AccountMovementInput) (*ledgerpb.AccountMovementResult, error) {
	return accountMovementResult(s.shell.CreateAccountMovement(ctx, accountMovementInput(req)))
}

// UpdateAccountMovement изменяет неразнесенный документ с заданным id; неизвестный id - ошибка.
func (s *AccountMovementService) UpdateAccountMovement(ctx context.Context,
	req *ledgerpb.UpdateAccountMovementRequest) (*ledgerpb.AccountMovementResult, error) {
	if req.GetAccountMovement() == nil {
		return nil, invalidParams("account_movement is required")
	}
	return accountMovementResult(s.shell.UpdateAccountMovement(ctx, ledger.AccountMovementID(req.GetId()),
		accountMovementInput(req.GetAccountMovement())))
}

// DeleteAccountMovement удаляет неразнесенный документ; иначе возвращает нарушения. Неизвестный id - ошибка.
func (s *AccountMovementService) DeleteAccountMovement(ctx context.Context,
	req *ledgerpb.AccountMovementIdRequest) (*ledgerpb.DeleteAccountMovementResponse, error) {
	vs, err := s.shell.DeleteAccountMovement(ctx, ledger.AccountMovementID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteAccountMovementResponse{Violations: validationResult(vs).Violations}, nil
}

// PostAccountMovement разносит документ; при нарушениях возвращает их, ничего не создавая.
func (s *AccountMovementService) PostAccountMovement(ctx context.Context,
	req *ledgerpb.AccountMovementIdRequest) (*ledgerpb.AccountMovementResult, error) {
	return accountMovementResult(s.shell.PostAccountMovement(ctx, ledger.AccountMovementID(req.GetId())))
}

// UnpostAccountMovement отменяет разноску документа.
func (s *AccountMovementService) UnpostAccountMovement(ctx context.Context,
	req *ledgerpb.AccountMovementIdRequest) (*ledgerpb.AccountMovementResult, error) {
	return accountMovementResult(s.shell.UnpostAccountMovement(ctx, ledger.AccountMovementID(req.GetId())))
}

// accountMovementInput переводит запрос в доменные типы.
func accountMovementInput(req *ledgerpb.AccountMovementInput) ledger.AccountMovementInput {
	lines := make([]ledger.AccountMovementLineInput, len(req.GetLines()))
	for i, l := range req.GetLines() {
		lines[i] = ledger.AccountMovementLineInput{AccountID: ledger.AccountID(l.GetAccountId()), Amount: ledger.Amount(l.GetAmount()),
			CounterpartyID: ledger.CounterpartyID(l.GetCounterpartyId()), Note: l.GetNote()}
	}
	return ledger.AccountMovementInput{DateTime: req.GetDateTime(), Note: req.GetNote(), AccountID: ledger.AccountID(req.GetAccountId()),
		Lines: lines}
}

// accountMovementResult строит ответ по результату оболочки: документ при успехе, иначе нарушения.
func accountMovementResult(t ledger.AccountMovementTable, vs []ledger.Violation, err error) (*ledgerpb.AccountMovementResult, error) {
	if err != nil {
		return nil, err
	}
	if len(vs) > 0 {
		return &ledgerpb.AccountMovementResult{Violations: validationResult(vs).Violations}, nil
	}
	doc, err := accountMovementToProto(t)
	if err != nil {
		return nil, err
	}
	return &ledgerpb.AccountMovementResult{AccountMovement: doc, Violations: []*ledgerpb.Violation{}}, nil
}

// accountMovementToProto переводит документ со строками и итогами в сообщение API.
func accountMovementToProto(t ledger.AccountMovementTable) (*ledgerpb.AccountMovement, error) {
	tot, err := t.Totals()
	if err != nil {
		return nil, err
	}
	lines := make([]*ledgerpb.AccountMovementLine, len(t.Lines))
	for i, l := range t.Lines {
		lines[i] = &ledgerpb.AccountMovementLine{Id: l.ID, Account: accountRefToProto(l.Account.AccountRef), Amount: int64(l.Amount),
			Counterparty: counterpartyRefToProto(l.Counterparty), Note: l.Note}
	}
	return &ledgerpb.AccountMovement{Id: int64(t.ID), DateTime: t.DateTime, Note: t.Note, Account: accountRefToProto(t.Account.AccountRef),
		Currency: inventCurrencyToProto(t.Account), IncomeSum: int64(tot.Income), ExpenseSum: int64(tot.Expense), Saldo: int64(tot.Saldo),
		LedgerBatchId: int64(t.BatchID), Posted: t.Posted, Lines: lines}, nil
}
