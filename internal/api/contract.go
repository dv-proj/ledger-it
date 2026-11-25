package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// contractShell - то, что сервис договоров требует от оболочки: договоры и их операции открытой БД.
//
//go:generate minimock -i contractShell -o contractshell_mock_test.go -n ContractShellMock -p api
type contractShell interface {
	ListContractKinds(ctx context.Context) ([]ledger.ContractKind, error)
	ListContractStates(ctx context.Context) ([]ledger.ContractState, error)
	ListContractOperations(ctx context.Context, kind ledger.ContractKindID) ([]ledger.ContractOperation, error)
	ListContracts(ctx context.Context, f ledger.ContractFilter) ([]ledger.Contract, error)
	GetContract(ctx context.Context, id ledger.ContractID) (ledger.Contract, error)
	CreateContract(ctx context.Context, in ledger.ContractInput) (ledger.Contract, []ledger.Violation, error)
	UpdateContract(ctx context.Context, id ledger.ContractID, in ledger.ContractInput) (ledger.Contract, []ledger.Violation, error)
	DeleteContract(ctx context.Context, id ledger.ContractID) ([]ledger.Violation, error)
	ListContractBatches(ctx context.Context, f ledger.ContractBatchFilter) ([]ledger.ContractBatch, error)
	GetContractBatch(ctx context.Context, id ledger.ContractBatchID) (ledger.ContractBatch, error)
	CreatePayout(ctx context.Context, in ledger.ContractPayoutInput) (ledger.ContractBatch, []ledger.Violation, error)
	UpdatePayout(ctx context.Context, id ledger.ContractBatchID,
		in ledger.ContractPayoutInput) (ledger.ContractBatch, []ledger.Violation, error)
	CreateStateOperation(ctx context.Context, in ledger.ContractStateOperationInput) (ledger.ContractBatch, []ledger.Violation, error)
	UpdateStateOperation(ctx context.Context, id ledger.ContractBatchID,
		in ledger.ContractStateOperationInput) (ledger.ContractBatch, []ledger.Violation, error)
	DeleteContractBatch(ctx context.Context, id ledger.ContractBatchID) ([]ledger.Violation, error)
	PostContractBatch(ctx context.Context, id ledger.ContractBatchID) (ledger.ContractBatch, []ledger.Violation, error)
	UnpostContractBatch(ctx context.Context, id ledger.ContractBatchID) (ledger.ContractBatch, []ledger.Violation, error)
}

// ContractService реализует ledgerpb.ContractServiceServer.
type ContractService struct {
	shell contractShell
}

var _ ledgerpb.ContractServiceServer = (*ContractService)(nil)

// NewContractService создает сервис договоров поверх оболочки.
func NewContractService(sh contractShell) *ContractService {
	return &ContractService{shell: sh}
}

// ListContractKinds возвращает виды договоров.
func (s *ContractService) ListContractKinds(ctx context.Context,
	_ *ledgerpb.ListContractKindsRequest) (*ledgerpb.ListContractKindsResponse, error) {
	list, err := s.shell.ListContractKinds(ctx)
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListContractKindsResponse{Kinds: make([]*ledgerpb.ContractKind, len(list))}
	for i, k := range list {
		res.Kinds[i] = contractKindToProto(k)
	}
	return res, nil
}

// ListContractStates возвращает состояния договора.
func (s *ContractService) ListContractStates(ctx context.Context,
	_ *ledgerpb.ListContractStatesRequest) (*ledgerpb.ListContractStatesResponse, error) {
	list, err := s.shell.ListContractStates(ctx)
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListContractStatesResponse{States: make([]*ledgerpb.ContractState, len(list))}
	for i, st := range list {
		res.States[i] = contractStateToProto(st)
	}
	return res, nil
}

// ListContractOperations возвращает операции договоров заданного вида (пустой вид - всех видов).
func (s *ContractService) ListContractOperations(ctx context.Context,
	req *ledgerpb.ListContractOperationsRequest) (*ledgerpb.ListContractOperationsResponse, error) {
	list, err := s.shell.ListContractOperations(ctx, ledger.ContractKindID(req.GetKindId()))
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListContractOperationsResponse{Operations: make([]*ledgerpb.ContractOperation, len(list))}
	for i, o := range list {
		res.Operations[i] = contractOperationToProto(o)
	}
	return res, nil
}

// ListContracts возвращает договоры по фильтру.
func (s *ContractService) ListContracts(ctx context.Context,
	req *ledgerpb.ListContractsRequest) (*ledgerpb.ListContractsResponse, error) {
	list, err := s.shell.ListContracts(ctx, ledger.ContractFilter{Number: req.GetNumber(), Kind: ledger.ContractKindID(req.GetKindId()),
		State: ledger.ContractStateID(req.GetStateId()), Counterparty: ledger.CounterpartyID(req.GetCounterpartyId())})
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListContractsResponse{Contracts: make([]*ledgerpb.Contract, len(list))}
	for i, c := range list {
		res.Contracts[i] = contractToProto(c)
	}
	return res, nil
}

// GetContract возвращает договор; неизвестный id - ошибка.
func (s *ContractService) GetContract(ctx context.Context, req *ledgerpb.ContractIdRequest) (*ledgerpb.Contract, error) {
	c, err := s.shell.GetContract(ctx, ledger.ContractID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return contractToProto(c), nil
}

// CreateContract добавляет договор; при нарушениях возвращает их, ничего не сохраняя.
func (s *ContractService) CreateContract(ctx context.Context, req *ledgerpb.ContractInput) (*ledgerpb.ContractResult, error) {
	c, vs, err := s.shell.CreateContract(ctx, contractInput(req))
	if err != nil {
		return nil, err
	}
	return contractResult(c, vs), nil
}

// UpdateContract изменяет договор с заданным id; неизвестный id - ошибка.
func (s *ContractService) UpdateContract(ctx context.Context, req *ledgerpb.UpdateContractRequest) (*ledgerpb.ContractResult, error) {
	if req.GetContract() == nil {
		return nil, invalidParams("contract is required")
	}
	c, vs, err := s.shell.UpdateContract(ctx, ledger.ContractID(req.GetId()), contractInput(req.GetContract()))
	if err != nil {
		return nil, err
	}
	return contractResult(c, vs), nil
}

// DeleteContract удаляет договор без операций; иначе возвращает нарушения. Неизвестный id - ошибка.
func (s *ContractService) DeleteContract(ctx context.Context,
	req *ledgerpb.ContractIdRequest) (*ledgerpb.DeleteContractResponse, error) {
	vs, err := s.shell.DeleteContract(ctx, ledger.ContractID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteContractResponse{Violations: validationResult(vs).Violations}, nil
}

// ListContractBatches возвращает операции договоров по фильтру.
func (s *ContractService) ListContractBatches(ctx context.Context,
	req *ledgerpb.ListContractBatchesRequest) (*ledgerpb.ListContractBatchesResponse, error) {
	list, err := s.shell.ListContractBatches(ctx,
		ledger.ContractBatchFilter{Contract: ledger.ContractID(req.GetContractId()), Number: req.GetNumber()})
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListContractBatchesResponse{Batches: make([]*ledgerpb.ContractBatch, len(list))}
	for i, b := range list {
		res.Batches[i] = contractBatchToProto(b)
	}
	return res, nil
}

// GetContractBatch возвращает операцию договора со строками; неизвестный id - ошибка.
func (s *ContractService) GetContractBatch(ctx context.Context, req *ledgerpb.ContractBatchIdRequest) (*ledgerpb.ContractBatch, error) {
	b, err := s.shell.GetContractBatch(ctx, ledger.ContractBatchID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return contractBatchToProto(b), nil
}

// CreatePayout добавляет выплату по договору; при нарушениях возвращает их, ничего не сохраняя.
func (s *ContractService) CreatePayout(ctx context.Context, req *ledgerpb.CreatePayoutRequest) (*ledgerpb.ContractBatchResult, error) {
	if req.GetPayout() == nil {
		return nil, invalidParams("payout is required")
	}
	in := payoutInput(req.GetPayout())
	in.ContractID = ledger.ContractID(req.GetContractId())
	b, vs, err := s.shell.CreatePayout(ctx, in)
	if err != nil {
		return nil, err
	}
	return contractBatchResult(b, vs), nil
}

// UpdatePayout изменяет неразнесенную выплату с заданным id; неизвестный id - ошибка.
func (s *ContractService) UpdatePayout(ctx context.Context, req *ledgerpb.UpdatePayoutRequest) (*ledgerpb.ContractBatchResult, error) {
	if req.GetPayout() == nil {
		return nil, invalidParams("payout is required")
	}
	b, vs, err := s.shell.UpdatePayout(ctx, ledger.ContractBatchID(req.GetId()), payoutInput(req.GetPayout()))
	if err != nil {
		return nil, err
	}
	return contractBatchResult(b, vs), nil
}

// CreateStateOperation добавляет непроведенную операцию открытия или закрытия договора; при нарушениях возвращает их,
// ничего не сохраняя.
func (s *ContractService) CreateStateOperation(ctx context.Context,
	req *ledgerpb.CreateStateOperationRequest) (*ledgerpb.ContractBatchResult, error) {
	b, vs, err := s.shell.CreateStateOperation(ctx, ledger.ContractStateOperationInput{ContractID: ledger.ContractID(req.GetContractId()),
		Operation: ledger.ContractOperationID(req.GetOperationId()), DateTime: req.GetDateTime(), Note: req.GetNote()})
	if err != nil {
		return nil, err
	}
	return contractBatchResult(b, vs), nil
}

// UpdateStateOperation изменяет дату-время и примечание непроведенной операции открытия или закрытия; неизвестный id -
// ошибка.
func (s *ContractService) UpdateStateOperation(ctx context.Context,
	req *ledgerpb.UpdateStateOperationRequest) (*ledgerpb.ContractBatchResult, error) {
	b, vs, err := s.shell.UpdateStateOperation(ctx, ledger.ContractBatchID(req.GetId()),
		ledger.ContractStateOperationInput{DateTime: req.GetDateTime(), Note: req.GetNote()})
	if err != nil {
		return nil, err
	}
	return contractBatchResult(b, vs), nil
}

// DeleteContractBatch удаляет непроведенную операцию договора; иначе возвращает нарушения. Неизвестный id - ошибка.
func (s *ContractService) DeleteContractBatch(ctx context.Context,
	req *ledgerpb.ContractBatchIdRequest) (*ledgerpb.DeleteContractBatchResponse, error) {
	vs, err := s.shell.DeleteContractBatch(ctx, ledger.ContractBatchID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteContractBatchResponse{Violations: validationResult(vs).Violations}, nil
}

// PostContractBatch проводит операцию договора; при нарушениях возвращает их, ничего не меняя.
func (s *ContractService) PostContractBatch(ctx context.Context,
	req *ledgerpb.ContractBatchIdRequest) (*ledgerpb.ContractBatchResult, error) {
	b, vs, err := s.shell.PostContractBatch(ctx, ledger.ContractBatchID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return contractBatchResult(b, vs), nil
}

// UnpostContractBatch отменяет проведение операции договора.
func (s *ContractService) UnpostContractBatch(ctx context.Context,
	req *ledgerpb.ContractBatchIdRequest) (*ledgerpb.ContractBatchResult, error) {
	b, vs, err := s.shell.UnpostContractBatch(ctx, ledger.ContractBatchID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return contractBatchResult(b, vs), nil
}

// contractInput переводит запрос в доменные типы.
func contractInput(req *ledgerpb.ContractInput) ledger.ContractInput {
	return ledger.ContractInput{CounterpartyID: ledger.CounterpartyID(req.GetCounterpartyId()), Kind: ledger.ContractKindID(req.GetKindId()),
		Currency: ledger.CurrencyID(req.GetCurrencyId()), DateStart: req.GetDateStart(), DateEnd: req.GetDateEnd(), Note: req.GetNote()}
}

// payoutInput переводит значения выплаты в доменные типы (договор ContractID задает вызывающий).
func payoutInput(req *ledgerpb.ContractPayoutInput) ledger.ContractPayoutInput {
	lines := make([]ledger.ContractPayoutLineInput, len(req.GetLines()))
	for i, l := range req.GetLines() {
		lines[i] = ledger.ContractPayoutLineInput{SalaryAccountID: ledger.SalaryAccountID(l.GetSalaryAccountId()),
			AccountID: ledger.AccountID(l.GetAccountId()), CounterpartyID: ledger.CounterpartyID(l.GetCounterpartyId()),
			Amount: ledger.Amount(l.GetAmount())}
	}
	return ledger.ContractPayoutInput{DateTime: req.GetDateTime(), Note: req.GetNote(),
		AccountID: ledger.AccountID(req.GetAccountId()), Lines: lines}
}

// contractResult строит ответ: договор при успехе, иначе нарушения.
func contractResult(c ledger.Contract, vs []ledger.Violation) *ledgerpb.ContractResult {
	if len(vs) > 0 {
		return &ledgerpb.ContractResult{Violations: validationResult(vs).Violations}
	}
	return &ledgerpb.ContractResult{Contract: contractToProto(c), Violations: []*ledgerpb.Violation{}}
}

// contractBatchResult строит ответ: операция договора при успехе, иначе нарушения.
func contractBatchResult(b ledger.ContractBatch, vs []ledger.Violation) *ledgerpb.ContractBatchResult {
	if len(vs) > 0 {
		return &ledgerpb.ContractBatchResult{Violations: validationResult(vs).Violations}
	}
	return &ledgerpb.ContractBatchResult{Batch: contractBatchToProto(b), Violations: []*ledgerpb.Violation{}}
}

func contractKindToProto(k ledger.ContractKind) *ledgerpb.ContractKind {
	return &ledgerpb.ContractKind{Id: string(k.ID), Label: k.Label}
}

func contractStateToProto(s ledger.ContractState) *ledgerpb.ContractState {
	return &ledgerpb.ContractState{Id: string(s.ID), Label: s.Label}
}

func contractOperationToProto(o ledger.ContractOperation) *ledgerpb.ContractOperation {
	return &ledgerpb.ContractOperation{Id: string(o.ID), Label: o.Label}
}

// contractToProto переводит договор в сообщение API.
func contractToProto(c ledger.Contract) *ledgerpb.Contract {
	return &ledgerpb.Contract{Id: int64(c.ID), Counterparty: counterpartyRefToProto(c.Counterparty), Kind: contractKindToProto(c.Kind),
		State: contractStateToProto(c.State), Currency: currencyToProto(c.Currency), DateStart: c.DateStart, DateEnd: c.DateEnd,
		Note: c.Note, HasOperations: c.HasOperations}
}

// contractBatchToProto переводит операцию договора со строками в сообщение API.
func contractBatchToProto(b ledger.ContractBatch) *ledgerpb.ContractBatch {
	lines := make([]*ledgerpb.ContractLine, len(b.Lines))
	for i, l := range b.Lines {
		lines[i] = &ledgerpb.ContractLine{Id: l.ID, SalaryAccount: salaryAccountRefToProto(l.SalaryAccount),
			Account: accountRefToProto(l.Account.AccountRef), Amount: int64(l.Amount)}
		if l.Counterparty.ID != 0 {
			lines[i].Counterparty = counterpartyRefToProto(l.Counterparty)
		}
	}
	return &ledgerpb.ContractBatch{Id: int64(b.ID), ContractId: int64(b.ContractID), KindId: string(b.Kind),
		Currency: currencyToProto(b.Currency), Operation: contractOperationToProto(b.Operation), DateTime: b.DateTime,
		Note: b.Note, Account: accountRefToProto(b.Account.AccountRef),
		Net: int64(b.Net), LedgerBatchId: int64(b.BatchID), Posted: b.Posted, Lines: lines}
}
