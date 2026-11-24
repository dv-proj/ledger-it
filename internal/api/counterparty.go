package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// counterpartyShell - то, что сервис контрагентов требует от оболочки: справочник контрагентов открытой БД.
//
//go:generate minimock -i counterpartyShell -o counterpartyshell_mock_test.go -n CounterpartyShellMock -p api
type counterpartyShell interface {
	ListCounterparties(ctx context.Context) ([]ledger.Counterparty, error)
	CreateCounterparty(ctx context.Context, in ledger.CounterpartyInput) (ledger.Counterparty, []ledger.Violation, error)
	UpdateCounterparty(ctx context.Context, id ledger.CounterpartyID,
		in ledger.CounterpartyInput) (ledger.Counterparty, []ledger.Violation, error)
	DeleteCounterparty(ctx context.Context, id ledger.CounterpartyID) ([]ledger.Violation, error)
}

// CounterpartyService реализует ledgerpb.CounterpartyServiceServer.
type CounterpartyService struct {
	shell counterpartyShell
}

var _ ledgerpb.CounterpartyServiceServer = (*CounterpartyService)(nil)

// NewCounterpartyService создает сервис справочника контрагентов поверх оболочки.
func NewCounterpartyService(sh counterpartyShell) *CounterpartyService {
	return &CounterpartyService{shell: sh}
}

// ListCounterparties возвращает контрагентов в порядке обхода дерева.
func (s *CounterpartyService) ListCounterparties(ctx context.Context,
	_ *ledgerpb.ListCounterpartiesRequest) (*ledgerpb.ListCounterpartiesResponse, error) {
	list, err := s.shell.ListCounterparties(ctx)
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListCounterpartiesResponse{Counterparties: make([]*ledgerpb.Counterparty, len(list))}
	for i, c := range list {
		res.Counterparties[i] = counterpartyToProto(c)
	}
	return res, nil
}

// CreateCounterparty добавляет контрагента; при нарушениях возвращает их, ничего не сохраняя.
func (s *CounterpartyService) CreateCounterparty(ctx context.Context,
	req *ledgerpb.CounterpartyInput) (*ledgerpb.CounterpartyResult, error) {
	c, vs, err := s.shell.CreateCounterparty(ctx, counterpartyInput(req))
	if err != nil {
		return nil, err
	}
	return counterpartyResult(c, vs), nil
}

// UpdateCounterparty изменяет контрагента с заданным id; неизвестный id - ошибка.
func (s *CounterpartyService) UpdateCounterparty(ctx context.Context,
	req *ledgerpb.UpdateCounterpartyRequest) (*ledgerpb.CounterpartyResult, error) {
	if req.GetCounterparty() == nil {
		return nil, invalidParams("counterparty is required")
	}
	c, vs, err := s.shell.UpdateCounterparty(ctx, ledger.CounterpartyID(req.GetId()), counterpartyInput(req.GetCounterparty()))
	if err != nil {
		return nil, err
	}
	return counterpartyResult(c, vs), nil
}

// DeleteCounterparty удаляет контрагента без потомков и проводок; иначе возвращает нарушения. Неизвестный id - ошибка.
func (s *CounterpartyService) DeleteCounterparty(ctx context.Context,
	req *ledgerpb.DeleteCounterpartyRequest) (*ledgerpb.DeleteCounterpartyResponse, error) {
	vs, err := s.shell.DeleteCounterparty(ctx, ledger.CounterpartyID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteCounterpartyResponse{Violations: validationResult(vs).Violations}, nil
}

// counterpartyInput переводит запрос в доменные типы.
func counterpartyInput(req *ledgerpb.CounterpartyInput) ledger.CounterpartyInput {
	return ledger.CounterpartyInput{Parent: ledger.CounterpartyID(req.GetParentId()),
		Code: ledger.CounterpartyCode(req.GetCode()), Name: req.GetName(), IncomeAccount: ledger.AccountID(req.GetIncomeAccountId()),
		WriteoffAccount: ledger.AccountID(req.GetWriteoffAccountId())}
}

// counterpartyResult строит ответ: контрагент при успехе, иначе нарушения.
func counterpartyResult(c ledger.Counterparty, vs []ledger.Violation) *ledgerpb.CounterpartyResult {
	if len(vs) > 0 {
		return &ledgerpb.CounterpartyResult{Violations: validationResult(vs).Violations}
	}
	return &ledgerpb.CounterpartyResult{Counterparty: counterpartyToProto(c), Violations: []*ledgerpb.Violation{}}
}

// counterpartyToProto переводит контрагента в сообщение API.
func counterpartyToProto(c ledger.Counterparty) *ledgerpb.Counterparty {
	return &ledgerpb.Counterparty{Id: int64(c.ID), Level: c.Level, HasChildren: c.HasChildren,
		ParentId: int64(c.ParentID), Code: string(c.Code), FullCode: c.FullCode, Name: c.Name,
		HasOperations: c.HasOperations, IncomeAccount: accountRefToProto(c.IncomeAccount),
		IncomeAccountEffective: accountRefToProto(c.IncomeAccountEffective), WriteoffAccount: accountRefToProto(c.WriteoffAccount),
		WriteoffAccountEffective: accountRefToProto(c.WriteoffAccountEffective)}
}

// counterpartyRefToProto переводит краткие сведения о контрагенте проводки в сообщение API.
func counterpartyRefToProto(r ledger.CounterpartyRef) *ledgerpb.CounterpartyRef {
	return &ledgerpb.CounterpartyRef{Id: int64(r.ID), FullCode: r.FullCode, Name: r.Name}
}
