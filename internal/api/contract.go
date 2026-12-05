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
	CreateContract(ctx context.Context, in ledger.ContractInput, start *ledger.ContractDepositStartInput,
		confirmWarnings bool) (ledger.Contract, []ledger.Violation, error)
	UpdateContract(ctx context.Context, id ledger.ContractID, in ledger.ContractInput,
		confirmWarnings bool) (ledger.Contract, []ledger.Violation, error)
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
	CreateDepositOperation(ctx context.Context, in ledger.ContractDepositOperationInput) (ledger.ContractBatch, []ledger.Violation, error)
	UpdateDepositOperation(ctx context.Context, id ledger.ContractBatchID,
		in ledger.ContractDepositOperationInput) (ledger.ContractBatch, []ledger.Violation, error)
	CreateContractAmend(ctx context.Context, in ledger.ContractAmendInput) (ledger.ContractBatch, []ledger.Violation, error)
	UpdateContractAmend(ctx context.Context, id ledger.ContractBatchID,
		in ledger.ContractAmendInput) (ledger.ContractBatch, []ledger.Violation, error)
	CreateOtherPayment(ctx context.Context, in ledger.ContractOtherPaymentInput) (ledger.ContractBatch, []ledger.Violation, error)
	UpdateOtherPayment(ctx context.Context, id ledger.ContractBatchID,
		in ledger.ContractOtherPaymentInput) (ledger.ContractBatch, []ledger.Violation, error)
	ListContractRemindRules(ctx context.Context, id ledger.ContractID) ([]ledger.ContractRemindRule, error)
	ReplaceContractRemindRules(ctx context.Context, id ledger.ContractID,
		rules []ledger.ContractRemindRuleInput) ([]ledger.ContractRemindRule, []ledger.Violation, error)
	CreateRemindDrafts(ctx context.Context, in ledger.RemindDraftsInput) (ledger.RemindDraftsResult, []ledger.Violation, error)
	ListNearestContractOperations(ctx context.Context, notifyOnly bool) ([]ledger.NearestContractOperation, error)
	ListContractRepaymentKinds(ctx context.Context) ([]ledger.ContractRepaymentKind, error)
	CreateLoanDrawdown(ctx context.Context, in ledger.ContractLoanDrawdownInput) (ledger.ContractBatch, []ledger.Violation, error)
	UpdateLoanDrawdown(ctx context.Context, id ledger.ContractBatchID,
		in ledger.ContractLoanDrawdownInput) (ledger.ContractBatch, []ledger.Violation, error)
	CreateLoanPayment(ctx context.Context, in ledger.ContractLoanPaymentInput) (ledger.ContractBatch, []ledger.Violation, error)
	UpdateLoanPayment(ctx context.Context, id ledger.ContractBatchID,
		in ledger.ContractLoanPaymentInput) (ledger.ContractBatch, []ledger.Violation, error)
	PreviewLoanPayments(ctx context.Context, in ledger.LoanPaymentsInput) (ledger.LoanSchedule, []ledger.Violation, error)
	CreateLoanPayments(ctx context.Context, in ledger.LoanPaymentsInput) (ledger.LoanSchedule, []ledger.Violation, error)
	CreateVendorDelivery(ctx context.Context, in ledger.ContractVendorDeliveryInput) (ledger.ContractBatch, []ledger.Violation, error)
	UpdateVendorDelivery(ctx context.Context, id ledger.ContractBatchID,
		in ledger.ContractVendorDeliveryInput) (ledger.ContractBatch, []ledger.Violation, error)
	CreateVendorPayment(ctx context.Context, in ledger.ContractVendorPaymentInput) (ledger.ContractBatch, []ledger.Violation, error)
	UpdateVendorPayment(ctx context.Context, id ledger.ContractBatchID,
		in ledger.ContractVendorPaymentInput) (ledger.ContractBatch, []ledger.Violation, error)
	GetVendorDefaults(ctx context.Context, id ledger.ContractID) (ledger.VendorDefaults, error)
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
	return &ledgerpb.ListContractKindsResponse{Kinds: mapSlice(list, contractKindToProto)}, nil
}

// ListContractStates возвращает состояния договора.
func (s *ContractService) ListContractStates(ctx context.Context,
	_ *ledgerpb.ListContractStatesRequest) (*ledgerpb.ListContractStatesResponse, error) {
	list, err := s.shell.ListContractStates(ctx)
	if err != nil {
		return nil, err
	}
	return &ledgerpb.ListContractStatesResponse{States: mapSlice(list, contractStateToProto)}, nil
}

// ListContractRepaymentKinds возвращает виды погашения кредита.
func (s *ContractService) ListContractRepaymentKinds(ctx context.Context,
	_ *ledgerpb.ListContractRepaymentKindsRequest) (*ledgerpb.ListContractRepaymentKindsResponse, error) {
	list, err := s.shell.ListContractRepaymentKinds(ctx)
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListContractRepaymentKindsResponse{Kinds: make([]*ledgerpb.ContractRepaymentKind, len(list))}
	for i, k := range list {
		res.Kinds[i] = &ledgerpb.ContractRepaymentKind{Id: string(k.ID), Label: k.Label}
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
	return &ledgerpb.ListContractOperationsResponse{Operations: mapSlice(list, contractOperationToProto)}, nil
}

// ListContracts возвращает договоры по фильтру.
func (s *ContractService) ListContracts(ctx context.Context,
	req *ledgerpb.ListContractsRequest) (*ledgerpb.ListContractsResponse, error) {
	list, err := s.shell.ListContracts(ctx, ledger.ContractFilter{Number: req.GetNumber(), Kind: ledger.ContractKindID(req.GetKindId()),
		State: ledger.ContractStateID(req.GetStateId()), AnalyticSet: ledger.AnalyticSetID(req.GetAnalyticSetId())})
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

// CreateContract добавляет договор: при запрещающих нарушениях и неподтвержденных предупреждениях возвращает их, ничего
// не сохраняя (см. ContractResult). Заданный начальный взнос вклада (deposit_start) открывает и пополняет вклад вместе с
// договором.
func (s *ContractService) CreateContract(ctx context.Context, req *ledgerpb.CreateContractRequest) (*ledgerpb.ContractResult, error) {
	if req.GetContract() == nil {
		return nil, invalidParams("contract is required")
	}
	return respond(contractResult)(s.shell.CreateContract(ctx, contractInput(req.GetContract()), depositStartInput(req.GetDepositStart()),
		req.GetConfirmWarnings()))
}

// UpdateContract изменяет договор с заданным id; неизвестный id - ошибка.
func (s *ContractService) UpdateContract(ctx context.Context, req *ledgerpb.UpdateContractRequest) (*ledgerpb.ContractResult, error) {
	if req.GetContract() == nil {
		return nil, invalidParams("contract is required")
	}
	return respond(contractResult)(s.shell.UpdateContract(ctx,
		ledger.ContractID(req.GetId()), contractInput(req.GetContract()), req.GetConfirmWarnings()))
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
	return respond(contractBatchResult)(s.shell.CreatePayout(ctx, in))
}

// UpdatePayout изменяет неразнесенную выплату с заданным id; неизвестный id - ошибка.
func (s *ContractService) UpdatePayout(ctx context.Context, req *ledgerpb.UpdatePayoutRequest) (*ledgerpb.ContractBatchResult, error) {
	if req.GetPayout() == nil {
		return nil, invalidParams("payout is required")
	}
	return respond(contractBatchResult)(s.shell.UpdatePayout(ctx, ledger.ContractBatchID(req.GetId()), payoutInput(req.GetPayout())))
}

// CreateStateOperation добавляет непроведенную операцию открытия или закрытия договора; при нарушениях возвращает их,
// ничего не сохраняя.
func (s *ContractService) CreateStateOperation(ctx context.Context,
	req *ledgerpb.CreateStateOperationRequest) (*ledgerpb.ContractBatchResult, error) {
	return respond(contractBatchResult)(s.shell.CreateStateOperation(ctx,
		ledger.ContractStateOperationInput{ContractID: ledger.ContractID(req.GetContractId()),
			Operation: ledger.ContractOperationID(req.GetOperationId()), DateTime: req.GetDateTime(), Note: req.GetNote()}))
}

// UpdateStateOperation изменяет дату-время и примечание непроведенной операции открытия или закрытия; неизвестный id -
// ошибка.
func (s *ContractService) UpdateStateOperation(ctx context.Context,
	req *ledgerpb.UpdateStateOperationRequest) (*ledgerpb.ContractBatchResult, error) {
	return respond(contractBatchResult)(s.shell.UpdateStateOperation(ctx, ledger.ContractBatchID(req.GetId()),
		ledger.ContractStateOperationInput{DateTime: req.GetDateTime(), Note: req.GetNote()}))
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
	return respond(contractBatchResult)(s.shell.PostContractBatch(ctx, ledger.ContractBatchID(req.GetId())))
}

// UnpostContractBatch отменяет проведение операции договора.
func (s *ContractService) UnpostContractBatch(ctx context.Context,
	req *ledgerpb.ContractBatchIdRequest) (*ledgerpb.ContractBatchResult, error) {
	return respond(contractBatchResult)(s.shell.UnpostContractBatch(ctx, ledger.ContractBatchID(req.GetId())))
}

// CreateDepositOperation добавляет непроведенную операцию вклада; при нарушениях возвращает их, ничего не сохраняя.
func (s *ContractService) CreateDepositOperation(ctx context.Context,
	req *ledgerpb.CreateDepositOperationRequest) (*ledgerpb.ContractBatchResult, error) {
	if req.GetDepositOperation() == nil {
		return nil, invalidParams("deposit_operation is required")
	}
	in := depositOperationInput(req.GetDepositOperation())
	in.ContractID, in.Operation = ledger.ContractID(req.GetContractId()), ledger.ContractOperationID(req.GetOperationId())
	return respond(contractBatchResult)(s.shell.CreateDepositOperation(ctx, in))
}

// UpdateDepositOperation изменяет непроведенную операцию вклада с заданным id; неизвестный id - ошибка.
func (s *ContractService) UpdateDepositOperation(ctx context.Context,
	req *ledgerpb.UpdateDepositOperationRequest) (*ledgerpb.ContractBatchResult, error) {
	if req.GetDepositOperation() == nil {
		return nil, invalidParams("deposit_operation is required")
	}
	return respond(contractBatchResult)(s.shell.UpdateDepositOperation(ctx,
		ledger.ContractBatchID(req.GetId()), depositOperationInput(req.GetDepositOperation())))
}

// CreateContractAmend добавляет непроведенное изменение условий договора; при нарушениях возвращает их, ничего не
// сохраняя.
func (s *ContractService) CreateContractAmend(ctx context.Context,
	req *ledgerpb.CreateContractAmendRequest) (*ledgerpb.ContractBatchResult, error) {
	if req.GetAmend() == nil {
		return nil, invalidParams("amend is required")
	}
	in := amendInput(req.GetAmend())
	in.ContractID = ledger.ContractID(req.GetContractId())
	return respond(contractBatchResult)(s.shell.CreateContractAmend(ctx, in))
}

// UpdateContractAmend изменяет непроведенное изменение условий с заданным id; неизвестный id - ошибка.
func (s *ContractService) UpdateContractAmend(ctx context.Context,
	req *ledgerpb.UpdateContractAmendRequest) (*ledgerpb.ContractBatchResult, error) {
	if req.GetAmend() == nil {
		return nil, invalidParams("amend is required")
	}
	return respond(contractBatchResult)(s.shell.UpdateContractAmend(ctx, ledger.ContractBatchID(req.GetId()), amendInput(req.GetAmend())))
}

// CreateOtherPayment добавляет непроведенный прочий платеж по договору; при нарушениях возвращает их, ничего не сохраняя.
func (s *ContractService) CreateOtherPayment(ctx context.Context,
	req *ledgerpb.CreateOtherPaymentRequest) (*ledgerpb.ContractBatchResult, error) {
	if req.GetOtherPayment() == nil {
		return nil, invalidParams("other_payment is required")
	}
	in := otherPaymentInput(req.GetOtherPayment())
	in.ContractID = ledger.ContractID(req.GetContractId())
	return respond(contractBatchResult)(s.shell.CreateOtherPayment(ctx, in))
}

// UpdateOtherPayment изменяет непроведенный прочий платеж с заданным id; неизвестный id - ошибка.
func (s *ContractService) UpdateOtherPayment(ctx context.Context,
	req *ledgerpb.UpdateOtherPaymentRequest) (*ledgerpb.ContractBatchResult, error) {
	if req.GetOtherPayment() == nil {
		return nil, invalidParams("other_payment is required")
	}
	return respond(contractBatchResult)(s.shell.UpdateOtherPayment(ctx,
		ledger.ContractBatchID(req.GetId()), otherPaymentInput(req.GetOtherPayment())))
}

// CreateLoanDrawdown добавляет непроведенное получение кредита; при нарушениях возвращает их, ничего не сохраняя.
func (s *ContractService) CreateLoanDrawdown(ctx context.Context,
	req *ledgerpb.CreateLoanDrawdownRequest) (*ledgerpb.ContractBatchResult, error) {
	if req.GetDrawdown() == nil {
		return nil, invalidParams("drawdown is required")
	}
	in := drawdownInput(req.GetDrawdown())
	in.ContractID = ledger.ContractID(req.GetContractId())
	return respond(contractBatchResult)(s.shell.CreateLoanDrawdown(ctx, in))
}

// UpdateLoanDrawdown изменяет непроведенное получение кредита с заданным id; неизвестный id - ошибка.
func (s *ContractService) UpdateLoanDrawdown(ctx context.Context,
	req *ledgerpb.UpdateLoanDrawdownRequest) (*ledgerpb.ContractBatchResult, error) {
	if req.GetDrawdown() == nil {
		return nil, invalidParams("drawdown is required")
	}
	return respond(contractBatchResult)(s.shell.UpdateLoanDrawdown(ctx, ledger.ContractBatchID(req.GetId()), drawdownInput(req.GetDrawdown())))
}

// CreateLoanPayment добавляет непроведенный платеж по кредиту; при нарушениях возвращает их, ничего не сохраняя.
func (s *ContractService) CreateLoanPayment(ctx context.Context,
	req *ledgerpb.CreateLoanPaymentRequest) (*ledgerpb.ContractBatchResult, error) {
	if req.GetPayment() == nil {
		return nil, invalidParams("payment is required")
	}
	in := loanPaymentInput(req.GetPayment())
	in.ContractID = ledger.ContractID(req.GetContractId())
	return respond(contractBatchResult)(s.shell.CreateLoanPayment(ctx, in))
}

// UpdateLoanPayment изменяет непроведенный платеж по кредиту с заданным id; неизвестный id - ошибка.
func (s *ContractService) UpdateLoanPayment(ctx context.Context,
	req *ledgerpb.UpdateLoanPaymentRequest) (*ledgerpb.ContractBatchResult, error) {
	if req.GetPayment() == nil {
		return nil, invalidParams("payment is required")
	}
	return respond(contractBatchResult)(s.shell.UpdateLoanPayment(ctx,
		ledger.ContractBatchID(req.GetId()), loanPaymentInput(req.GetPayment())))
}

// CreateVendorDelivery добавляет непроведенную поставку по договору с поставщиком; при нарушениях возвращает их, ничего
// не сохраняя.
func (s *ContractService) CreateVendorDelivery(ctx context.Context,
	req *ledgerpb.CreateVendorDeliveryRequest) (*ledgerpb.ContractBatchResult, error) {
	if req.GetDelivery() == nil {
		return nil, invalidParams("delivery is required")
	}
	in := vendorDeliveryInput(req.GetDelivery())
	in.ContractID = ledger.ContractID(req.GetContractId())
	return respond(contractBatchResult)(s.shell.CreateVendorDelivery(ctx, in))
}

// UpdateVendorDelivery изменяет непроведенную поставку с заданным id; неизвестный id - ошибка.
func (s *ContractService) UpdateVendorDelivery(ctx context.Context,
	req *ledgerpb.UpdateVendorDeliveryRequest) (*ledgerpb.ContractBatchResult, error) {
	if req.GetDelivery() == nil {
		return nil, invalidParams("delivery is required")
	}
	return respond(contractBatchResult)(s.shell.UpdateVendorDelivery(ctx,
		ledger.ContractBatchID(req.GetId()), vendorDeliveryInput(req.GetDelivery())))
}

// CreateVendorPayment добавляет непроведенный платеж поставщику или возврат средств от него; при нарушениях возвращает
// их, ничего не сохраняя.
func (s *ContractService) CreateVendorPayment(ctx context.Context,
	req *ledgerpb.CreateVendorPaymentRequest) (*ledgerpb.ContractBatchResult, error) {
	if req.GetPayment() == nil {
		return nil, invalidParams("payment is required")
	}
	in := vendorPaymentInput(req.GetPayment())
	in.ContractID, in.Operation = ledger.ContractID(req.GetContractId()), ledger.ContractOperationID(req.GetOperationId())
	return respond(contractBatchResult)(s.shell.CreateVendorPayment(ctx, in))
}

// UpdateVendorPayment изменяет непроведенный платеж или возврат с заданным id; неизвестный id - ошибка.
func (s *ContractService) UpdateVendorPayment(ctx context.Context,
	req *ledgerpb.UpdateVendorPaymentRequest) (*ledgerpb.ContractBatchResult, error) {
	if req.GetPayment() == nil {
		return nil, invalidParams("payment is required")
	}
	return respond(contractBatchResult)(s.shell.UpdateVendorPayment(ctx,
		ledger.ContractBatchID(req.GetId()), vendorPaymentInput(req.GetPayment())))
}

// GetVendorDefaults возвращает значения по умолчанию новых операций договора с поставщиком; неизвестный договор или
// договор другого вида - ошибка.
func (s *ContractService) GetVendorDefaults(ctx context.Context, req *ledgerpb.ContractIdRequest) (*ledgerpb.VendorDefaults, error) {
	d, err := s.shell.GetVendorDefaults(ctx, ledger.ContractID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.VendorDefaults{PaymentAccount: accountRefToProto(d.PaymentAccount.AccountRef), Debt: int64(d.Debt),
		Advance: int64(d.Advance)}, nil
}

// PreviewLoanPayments рассчитывает платежи по кредиту, ничего не сохраняя.
func (s *ContractService) PreviewLoanPayments(ctx context.Context,
	req *ledgerpb.LoanPaymentsRequest) (*ledgerpb.LoanPaymentsResponse, error) {
	return respond(loanPaymentsResponse)(s.shell.PreviewLoanPayments(ctx, loanPaymentsInput(req)))
}

// CreateLoanPayments рассчитывает платежи по кредиту и создает их черновики; при нарушениях ничего не создает.
func (s *ContractService) CreateLoanPayments(ctx context.Context,
	req *ledgerpb.LoanPaymentsRequest) (*ledgerpb.LoanPaymentsResponse, error) {
	return respond(loanPaymentsResponse)(s.shell.CreateLoanPayments(ctx, loanPaymentsInput(req)))
}

// ListContractRemindRules возвращает правила напоминаний договора; неизвестный договор - ошибка.
func (s *ContractService) ListContractRemindRules(ctx context.Context,
	req *ledgerpb.ContractIdRequest) (*ledgerpb.ListContractRemindRulesResponse, error) {
	rules, err := s.shell.ListContractRemindRules(ctx, ledger.ContractID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.ListContractRemindRulesResponse{Rules: remindRulesToProto(rules)}, nil
}

// ReplaceContractRemindRules заменяет правила напоминаний договора; при нарушениях возвращает их, ничего не меняя.
func (s *ContractService) ReplaceContractRemindRules(ctx context.Context,
	req *ledgerpb.ReplaceContractRemindRulesRequest) (*ledgerpb.ContractRemindRulesResult, error) {
	rules := make([]ledger.ContractRemindRuleInput, len(req.GetRules()))
	for i, r := range req.GetRules() {
		rules[i] = ledger.ContractRemindRuleInput{Operation: ledger.ContractOperationID(r.GetOperationId()),
			Period: ledger.RemindPeriod(r.GetPeriodKind()), DayNo: int(r.GetDayNo()), NotifyDays: notifyDaysInput(r.NotifyDays)}
	}
	saved, vs, err := s.shell.ReplaceContractRemindRules(ctx, ledger.ContractID(req.GetContractId()), rules)
	if err != nil {
		return nil, err
	}
	if len(vs) > 0 {
		return &ledgerpb.ContractRemindRulesResult{Violations: validationResult(vs).Violations}, nil
	}
	return &ledgerpb.ContractRemindRulesResult{Rules: remindRulesToProto(saved), Violations: []*ledgerpb.Violation{}}, nil
}

// ListNearestContractOperations возвращает отчет ближайших операций договоров.
func (s *ContractService) ListNearestContractOperations(ctx context.Context,
	req *ledgerpb.ListNearestContractOperationsRequest) (*ledgerpb.ListNearestContractOperationsResponse, error) {
	list, err := s.shell.ListNearestContractOperations(ctx, req.GetNotifyOnly())
	if err != nil {
		return nil, err
	}
	return &ledgerpb.ListNearestContractOperationsResponse{Operations: mapSlice(list, nearestContractOperationToProto)}, nil
}

// CreateRemindDrafts создает черновики операции договора по правилам напоминаний; при нарушениях возвращает их, ничего
// не создавая.
func (s *ContractService) CreateRemindDrafts(ctx context.Context,
	req *ledgerpb.CreateRemindDraftsRequest) (*ledgerpb.CreateRemindDraftsResponse, error) {
	res, vs, err := s.shell.CreateRemindDrafts(ctx, ledger.RemindDraftsInput{ContractID: ledger.ContractID(req.GetContractId()),
		Operation: ledger.ContractOperationID(req.GetOperationId()), Mode: ledger.RemindDraftMode(req.GetMode()),
		From: req.GetDateFrom(), To: req.GetDateTo(), Count: int(req.GetCount()), SampleID: ledger.ContractBatchID(req.GetSampleId()),
		TimeOfDay: req.GetTimeOfDay()})
	if err != nil {
		return nil, err
	}
	if len(vs) > 0 {
		return &ledgerpb.CreateRemindDraftsResponse{Violations: validationResult(vs).Violations}, nil
	}
	out := &ledgerpb.CreateRemindDraftsResponse{CreatedIds: make([]int64, len(res.Created)),
		Skipped: make([]*ledgerpb.RemindDraftSkip, len(res.Skipped)), Violations: []*ledgerpb.Violation{}}
	for i, id := range res.Created {
		out.CreatedIds[i] = int64(id)
	}
	for i, sk := range res.Skipped {
		out.Skipped[i] = &ledgerpb.RemindDraftSkip{Date: sk.Date, Reason: string(sk.Reason)}
	}
	return out, nil
}

// contractInput переводит запрос в доменные типы.
func contractInput(req *ledgerpb.ContractInput) ledger.ContractInput {
	in := ledger.ContractInput{AnalyticSetID: ledger.AnalyticSetID(req.GetAnalyticSetId()), Kind: ledger.ContractKindID(req.GetKindId()),
		Currency: ledger.CurrencyID(req.GetCurrencyId()), DateStart: req.GetDateStart(), DateEnd: req.GetDateEnd(), Note: req.GetNote()}
	if d := req.GetDeposit(); d != nil {
		in.Deposit = &ledger.ContractDepositInput{Rate: d.GetRate(), Capitalization: d.GetCapitalization(),
			DepositAccountID: ledger.AccountID(d.GetDepositAccountId()), InterestAccountID: ledger.AccountID(d.GetInterestAccountId()),
			PayoutAccountID: ledger.AccountID(d.GetPayoutAccountId())}
	}
	if w := req.GetWork(); w != nil {
		in.Work = workInput(w)
	}
	if l := req.GetLoan(); l != nil {
		in.Loan = &ledger.ContractLoanInput{Rate: l.GetRate(), Amount: ledger.Amount(l.GetAmount()), PaymentsCount: int(l.GetPaymentsCount()),
			RepaymentKind: ledger.ContractRepaymentKindID(l.GetRepaymentKindId()), LoanAccountID: ledger.AccountID(l.GetLoanAccountId()),
			InterestAccountID: ledger.AccountID(l.GetInterestAccountId()), PaymentAccountID: ledger.AccountID(l.GetPaymentAccountId()),
			Revolving: l.GetRevolving()}
	}
	if v := req.GetVendor(); v != nil {
		in.Vendor = &ledger.ContractVendorInput{BalanceAccountID: ledger.AccountID(v.GetBalanceAccountId()),
			ExpenseAccountID: ledger.AccountID(v.GetExpenseAccountId()), LocationID: ledger.LocationID(v.GetLocationId()),
			Template: vendorLinesInput(v.GetTemplate())}
	}
	return in
}

// vendorLinesInput переводит строки шаблона или поставки договора с поставщиком в доменные типы.
func vendorLinesInput(lines []*ledgerpb.ContractVendorLineInput) []ledger.ContractVendorLineInput {
	if len(lines) == 0 {
		return nil
	}
	res := make([]ledger.ContractVendorLineInput, len(lines))
	for i, l := range lines {
		res[i] = ledger.ContractVendorLineInput{ItemID: ledger.ItemID(l.GetItemId()), Qty: ledger.Quantity(l.GetQty()),
			Amount: ledger.Amount(l.GetAmount()), Expensed: l.GetExpensed()}
	}
	return res
}

// vendorDeliveryInput переводит значения поставки в доменные типы (договор задает вызывающий).
func vendorDeliveryInput(req *ledgerpb.ContractVendorDeliveryInput) ledger.ContractVendorDeliveryInput {
	return ledger.ContractVendorDeliveryInput{DateTime: req.GetDateTime(), Note: req.GetNote(),
		LocationID: ledger.LocationID(req.GetLocationId()), AccountID: ledger.AccountID(req.GetAccountId()),
		Amount: ledger.Amount(req.GetAmount()), Lines: vendorLinesInput(req.GetLines())}
}

// vendorPaymentInput переводит значения платежа или возврата в доменные типы (договор и операцию задает вызывающий).
func vendorPaymentInput(req *ledgerpb.ContractVendorPaymentInput) ledger.ContractVendorPaymentInput {
	return ledger.ContractVendorPaymentInput{DateTime: req.GetDateTime(), Note: req.GetNote(),
		AccountID: ledger.AccountID(req.GetAccountId()), Amount: ledger.Amount(req.GetAmount())}
}

// vendorTemplateToProto переводит строки шаблона поставки в сообщения API.
func vendorTemplateToProto(lines []ledger.ContractVendorLine) []*ledgerpb.ContractVendorTemplateLine {
	res := make([]*ledgerpb.ContractVendorTemplateLine, len(lines))
	for i, l := range lines {
		res[i] = &ledgerpb.ContractVendorTemplateLine{Id: l.ID, Item: lineItemToProto(l.Item), Qty: int64(l.Qty),
			Amount: int64(l.Amount), Expensed: l.Expensed}
	}
	return res
}

// workInput переводит реквизиты трудового договора в доменные типы.
func workInput(w *ledgerpb.ContractWorkInput) *ledger.ContractWorkInput {
	return &ledger.ContractWorkInput{Salary: ledger.Amount(w.GetSalary()), IncomeAccountID: ledger.AccountID(w.GetIncomeAccountId())}
}

// amendInput переводит значения изменения условий в доменные типы (договор задает вызывающий).
func amendInput(req *ledgerpb.ContractAmendInput) ledger.ContractAmendInput {
	t := req.GetTerms()
	in := ledger.ContractAmendInput{DateTime: req.GetDateTime(), Note: req.GetNote(),
		Terms: ledger.ContractTermsInput{DateEnd: t.GetDateEnd()}}
	if d := t.GetDeposit(); d != nil {
		in.Terms.Deposit = &ledger.ContractDepositTermsInput{Rate: d.GetRate(), Capitalization: d.GetCapitalization(),
			InterestAccountID: ledger.AccountID(d.GetInterestAccountId()), PayoutAccountID: ledger.AccountID(d.GetPayoutAccountId())}
	}
	if w := t.GetWork(); w != nil {
		in.Terms.Work = workInput(w)
	}
	if l := t.GetLoan(); l != nil {
		in.Terms.Loan = &ledger.ContractLoanTermsInput{Rate: l.GetRate(), Amount: ledger.Amount(l.GetAmount()),
			PaymentsCount: int(l.GetPaymentsCount()), RepaymentKind: ledger.ContractRepaymentKindID(l.GetRepaymentKindId()),
			InterestAccountID: ledger.AccountID(l.GetInterestAccountId()), PaymentAccountID: ledger.AccountID(l.GetPaymentAccountId()),
			PaymentRule: ledger.RemindRule{Period: ledger.RemindPeriod(l.GetPaymentPeriodKind()), DayNo: int(l.GetPaymentDayNo())}}
	}
	if v := t.GetVendor(); v != nil {
		in.Terms.Vendor = &ledger.ContractVendorTermsInput{ExpenseAccountID: ledger.AccountID(v.GetExpenseAccountId()),
			LocationID: ledger.LocationID(v.GetLocationId()), Template: vendorLinesInput(v.GetTemplate())}
	}
	return in
}

// drawdownInput переводит значения получения кредита в доменные типы (договор задает вызывающий).
func drawdownInput(req *ledgerpb.ContractLoanDrawdownInput) ledger.ContractLoanDrawdownInput {
	return ledger.ContractLoanDrawdownInput{DateTime: req.GetDateTime(), Note: req.GetNote(), AccountID: ledger.AccountID(req.GetAccountId()),
		Amount: ledger.Amount(req.GetAmount())}
}

// loanPaymentInput переводит значения платежа по кредиту в доменные типы (договор задает вызывающий).
func loanPaymentInput(req *ledgerpb.ContractLoanPaymentInput) ledger.ContractLoanPaymentInput {
	return ledger.ContractLoanPaymentInput{DateTime: req.GetDateTime(), Note: req.GetNote(), AccountID: ledger.AccountID(req.GetAccountId()),
		Body: ledger.Amount(req.GetBody()), Interest: ledger.Amount(req.GetInterest())}
}

// loanPaymentsInput переводит запрос расчета платежей в доменные типы; не заданный include_drafts - true.
func loanPaymentsInput(req *ledgerpb.LoanPaymentsRequest) ledger.LoanPaymentsInput {
	return ledger.LoanPaymentsInput{ContractID: ledger.ContractID(req.GetContractId()), Periods: int(req.GetPeriods()),
		IncludeDrafts: req.IncludeDrafts == nil || req.GetIncludeDrafts(), Value: ledger.Amount(req.GetValue()),
		TimeOfDay: req.GetTimeOfDay()}
}

// loanPaymentsResponse строит ответ расчета платежей: расчет при успехе, иначе нарушения.
func loanPaymentsResponse(res ledger.LoanSchedule, vs []ledger.Violation) *ledgerpb.LoanPaymentsResponse {
	if len(vs) > 0 {
		return &ledgerpb.LoanPaymentsResponse{Violations: validationResult(vs).Violations}
	}
	out := &ledgerpb.LoanPaymentsResponse{StartDate: res.StartDate, Debt: int64(res.Debt), Remaining: int64(res.Remaining),
		ComputedValue: int64(res.Computed), Value: int64(res.Value), Rows: make([]*ledgerpb.LoanPaymentRow, len(res.Rows)),
		Skipped: make([]*ledgerpb.RemindDraftSkip, len(res.Skipped)), CreatedIds: make([]int64, len(res.Created)),
		Violations: []*ledgerpb.Violation{}}
	for i, r := range res.Rows {
		out.Rows[i] = &ledgerpb.LoanPaymentRow{Date: r.Date, Body: int64(r.Body), Interest: int64(r.Interest), Total: int64(r.Total),
			DebtAfter: int64(r.DebtAfter)}
	}
	for i, sk := range res.Skipped {
		out.Skipped[i] = &ledgerpb.RemindDraftSkip{Date: sk.Date, Reason: string(sk.Reason)}
	}
	for i, id := range res.Created {
		out.CreatedIds[i] = int64(id)
	}
	return out
}

// otherPaymentInput переводит значения прочего платежа в доменные типы (договор задает вызывающий).
func otherPaymentInput(req *ledgerpb.ContractOtherPaymentInput) ledger.ContractOtherPaymentInput {
	return ledger.ContractOtherPaymentInput{DateTime: req.GetDateTime(), Note: req.GetNote(),
		ExpenseAccountID: ledger.AccountID(req.GetExpenseAccountId()), AccountID: ledger.AccountID(req.GetAccountId()),
		Amount: ledger.Amount(req.GetAmount())}
}

// depositOperationInput переводит значения операции вклада в доменные типы (договор и операцию задает вызывающий).
func depositOperationInput(req *ledgerpb.ContractDepositOperationInput) ledger.ContractDepositOperationInput {
	return ledger.ContractDepositOperationInput{DateTime: req.GetDateTime(), Note: req.GetNote(),
		AccountID: ledger.AccountID(req.GetAccountId()), Amount: ledger.Amount(req.GetAmount())}
}

// remindRulesToProto переводит правила напоминаний в сообщения API.
func remindRulesToProto(rules []ledger.ContractRemindRule) []*ledgerpb.ContractRemindRule {
	res := make([]*ledgerpb.ContractRemindRule, len(rules))
	for i, r := range rules {
		res[i] = &ledgerpb.ContractRemindRule{Id: r.ID, OperationId: string(r.Operation), PeriodKind: string(r.Period), DayNo: int64(r.DayNo)}
		if r.NotifyDays != nil {
			n := int64(*r.NotifyDays)
			res[i].NotifyDays = &n
		}
	}
	return res
}

// notifyDaysInput переводит диапазон уведомления правила из API (nil - не задан); значение далеко за пределами
// допустимого ограничивается соседним недопустимым (-1 или MaxRemindNotifyDays+1), чтобы проверка правил отклонила его.
func notifyDaysInput(v *int64) *int {
	if v == nil {
		return nil
	}
	n := int(min(max(*v, -1), ledger.MaxRemindNotifyDays+1))
	return &n
}

// nearestContractOperationToProto переводит строку отчета ближайших операций в сообщение API.
func nearestContractOperationToProto(r ledger.NearestContractOperation) *ledgerpb.NearestContractOperation {
	return &ledgerpb.NearestContractOperation{ContractId: int64(r.ContractID), Kind: contractKindToProto(r.Kind),
		AnalyticSet: analyticSetRefToProto(r.AnalyticSet), Note: r.Note, Date: r.Date, Overdue: r.Overdue,
		OperationId: string(r.Operation)}
}

// depositStartInput переводит начальный взнос вклада в доменный тип; не заданный - nil.
func depositStartInput(req *ledgerpb.ContractDepositStartInput) *ledger.ContractDepositStartInput {
	if req == nil {
		return nil
	}
	return &ledger.ContractDepositStartInput{Amount: ledger.Amount(req.GetAmount()), AccountID: ledger.AccountID(req.GetAccountId()),
		Note: req.GetNote()}
}

// payoutInput переводит значения выплаты в доменные типы (договор ContractID задает вызывающий).
func payoutInput(req *ledgerpb.ContractPayoutInput) ledger.ContractPayoutInput {
	lines := make([]ledger.ContractPayoutLineInput, len(req.GetLines()))
	for i, l := range req.GetLines() {
		lines[i] = ledger.ContractPayoutLineInput{SalaryAccountID: ledger.SalaryAccountID(l.GetSalaryAccountId()),
			AccountID: ledger.AccountID(l.GetAccountId()), AnalyticSetID: ledger.AnalyticSetID(l.GetAnalyticSetId()),
			Amount: ledger.Amount(l.GetAmount())}
	}
	return ledger.ContractPayoutInput{DateTime: req.GetDateTime(), Note: req.GetNote(),
		AccountID: ledger.AccountID(req.GetAccountId()), Lines: lines}
}

// contractResult строит ответ сохранения договора: нарушения делятся на запрещающие и предупреждения
// (ledger.SplitContractViolations); договор (ненулевой ID - сохранен) - вместе с подтвержденными предупреждениями.
func contractResult(c ledger.Contract, vs []ledger.Violation) *ledgerpb.ContractResult {
	blocking, warnings := ledger.SplitContractViolations(vs)
	res := &ledgerpb.ContractResult{Violations: validationResult(blocking).Violations, Warnings: validationResult(warnings).Violations}
	if c.ID != 0 {
		res.Contract = contractToProto(c)
	}
	return res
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
	res := &ledgerpb.Contract{Id: int64(c.ID), AnalyticSet: analyticSetRefToProto(c.AnalyticSet), Kind: contractKindToProto(c.Kind),
		State: contractStateToProto(c.State), Currency: currencyToProto(c.Currency), DateStart: c.DateStart, DateEnd: c.DateEnd,
		Note: c.Note, HasOperations: c.HasOperations, Balance: int64(c.Balance), RemindRules: remindRulesToProto(c.RemindRules),
		Available: int64(c.Available()), NotifyDate: c.NotifyDate, NotifyOverdue: c.NotifyOverdue,
		NotifyOperationId: string(c.NotifyOperation)}
	if d := c.Deposit; d != nil {
		res.Deposit = &ledgerpb.ContractDeposit{Rate: d.Rate, Capitalization: d.Capitalization,
			DepositAccount: accountRefToProto(d.DepositAccount.AccountRef), InterestAccount: accountRefToProto(d.InterestAccount.AccountRef),
			PayoutAccount: accountRefToProto(d.PayoutAccount.AccountRef)}
	}
	if w := c.Work; w != nil {
		res.Work = contractWorkToProto(*w)
	}
	if l := c.Loan; l != nil {
		res.Loan = &ledgerpb.ContractLoan{Rate: l.Rate, Amount: int64(l.Amount), PaymentsCount: int64(l.PaymentsCount),
			RepaymentKindId: string(l.RepaymentKind), LoanAccount: accountRefToProto(l.LoanAccount.AccountRef),
			InterestAccount: accountRefToProto(l.InterestAccount.AccountRef), PaymentAccount: accountRefToProto(l.PaymentAccount.AccountRef),
			Revolving: l.Revolving}
	}
	if v := c.Vendor; v != nil {
		res.Vendor = &ledgerpb.ContractVendor{BalanceAccount: accountRefToProto(v.BalanceAccount.AccountRef),
			ExpenseAccount: accountRefToProto(v.ExpenseAccount.AccountRef), Location: locationRefToProto(v.Location),
			Template: vendorTemplateToProto(v.Template), AmountSum: int64(v.AmountSum()),
			BalanceAccountLocked: c.VendorBalanceAccountLocked()}
	}
	return res
}

// contractWorkToProto переводит реквизиты трудового договора в сообщение API.
func contractWorkToProto(w ledger.ContractWork) *ledgerpb.ContractWork {
	return &ledgerpb.ContractWork{Salary: int64(w.Salary), IncomeAccount: accountRefToProto(w.IncomeAccount.AccountRef)}
}

// contractTermsToProto переводит условия договора в сообщение API.
func contractTermsToProto(t ledger.ContractTerms) *ledgerpb.ContractTerms {
	res := &ledgerpb.ContractTerms{DateEnd: t.DateEnd}
	if d := t.Deposit; d != nil {
		res.Deposit = &ledgerpb.ContractDepositTerms{Rate: d.Rate, Capitalization: d.Capitalization,
			InterestAccount: accountRefToProto(d.InterestAccount.AccountRef), PayoutAccount: accountRefToProto(d.PayoutAccount.AccountRef)}
	}
	if w := t.Work; w != nil {
		res.Work = contractWorkToProto(*w)
	}
	if l := t.Loan; l != nil {
		res.Loan = &ledgerpb.ContractLoanTerms{Rate: l.Rate, Amount: int64(l.Amount), PaymentsCount: int64(l.PaymentsCount),
			RepaymentKindId: string(l.RepaymentKind), InterestAccount: accountRefToProto(l.InterestAccount.AccountRef),
			PaymentAccount: accountRefToProto(l.PaymentAccount.AccountRef), PaymentPeriodKind: string(l.PaymentRule.Period),
			PaymentDayNo: int64(l.PaymentRule.DayNo)}
	}
	if v := t.Vendor; v != nil {
		res.Vendor = &ledgerpb.ContractVendorTerms{ExpenseAccount: accountRefToProto(v.ExpenseAccount.AccountRef),
			Location: locationRefToProto(v.Location), Template: vendorTemplateToProto(v.Template)}
	}
	return res
}

// contractBatchToProto переводит операцию договора со строками в сообщение API.
func contractBatchToProto(b ledger.ContractBatch) *ledgerpb.ContractBatch {
	lines := make([]*ledgerpb.ContractLine, len(b.Lines))
	for i, l := range b.Lines {
		lines[i] = &ledgerpb.ContractLine{Id: l.ID, Account: accountRefToProto(l.Account.AccountRef), Amount: int64(l.Amount)}
		if l.SalaryAccount.ID != 0 {
			lines[i].SalaryAccount = salaryAccountRefToProto(l.SalaryAccount)
		}
		if l.AnalyticSet.ID != 0 {
			lines[i].AnalyticSet = analyticSetRefToProto(l.AnalyticSet)
		}
	}
	res := &ledgerpb.ContractBatch{Id: int64(b.ID), ContractId: int64(b.ContractID), KindId: string(b.Kind),
		Currency: currencyToProto(b.Currency), Operation: contractOperationToProto(b.Operation), DateTime: b.DateTime,
		Note: b.Note, Account: accountRefToProto(b.Account.AccountRef),
		Net: int64(b.Net), LedgerBatchId: int64(b.BatchID), Posted: b.Posted, Lines: lines, Amount: int64(b.Amount),
		ExpenseAccount: accountRefToProto(b.ExpenseAccount.AccountRef), Body: int64(b.Body), Interest: int64(b.Interest),
		Location: locationRefToProto(b.Location), VendorLines: make([]*ledgerpb.ContractVendorLine, len(b.VendorLines))}
	for i, l := range b.VendorLines {
		res.VendorLines[i] = &ledgerpb.ContractVendorLine{Id: l.ID, Item: lineItemToProto(l.Item), Qty: int64(l.Qty),
			Amount: int64(l.Amount), Expensed: l.Expensed}
	}
	if a := b.Amend; a != nil {
		res.Amend = &ledgerpb.ContractAmend{NewTerms: contractTermsToProto(a.New)}
		if a.Old != nil {
			res.Amend.OldTerms = contractTermsToProto(*a.Old)
		}
	}
	return res
}
