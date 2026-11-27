package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// batchShell - то, что сервис операций требует от оболочки: операции главной книги открытой БД.
//
//go:generate minimock -i batchShell -o batchshell_mock_test.go -n BatchShellMock -p api
type batchShell interface {
	ListOperations(ctx context.Context) ([]ledger.Operation, error)
	ListBatches(ctx context.Context, f ledger.BatchFilter) ([]ledger.Batch, error)
	SaveBatch(ctx context.Context, in ledger.BatchInput) (ledger.Batch, []ledger.Violation, error)
	PostBatch(ctx context.Context, id ledger.BatchID) (ledger.Batch, []ledger.Violation, error)
	UnpostBatch(ctx context.Context, id ledger.BatchID) (ledger.Batch, []ledger.Violation, error)
	DeleteBatch(ctx context.Context, id ledger.BatchID) ([]ledger.Violation, error)
}

// BatchService реализует ledgerpb.BatchServiceServer.
type BatchService struct {
	shell batchShell
}

var _ ledgerpb.BatchServiceServer = (*BatchService)(nil)

// NewBatchService создает сервис операций главной книги поверх оболочки.
func NewBatchService(sh batchShell) *BatchService {
	return &BatchService{shell: sh}
}

// ListOperations возвращает типы операций в порядке показа (sort_order).
func (s *BatchService) ListOperations(ctx context.Context,
	_ *ledgerpb.ListOperationsRequest) (*ledgerpb.ListOperationsResponse, error) {
	list, err := s.shell.ListOperations(ctx)
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListOperationsResponse{Operations: make([]*ledgerpb.Operation, len(list))}
	for i, o := range list {
		res.Operations[i] = operationToProto(o)
	}
	return res, nil
}

// ListBatches возвращает операции с проводками по фильтру.
func (s *BatchService) ListBatches(ctx context.Context,
	req *ledgerpb.ListBatchesRequest) (*ledgerpb.ListBatchesResponse, error) {
	var ops []ledger.OperationID
	for _, o := range req.GetOperationIds() {
		ops = append(ops, ledger.OperationID(o))
	}
	list, err := s.shell.ListBatches(ctx, ledger.BatchFilter{DateFrom: req.GetDateFrom(), DateTo: req.GetDateTo(),
		Account: ledger.AccountID(req.GetAccountId()), Counterparty: ledger.CounterpartyID(req.GetCounterpartyId()),
		Posted: postedFilterFromProto(req.GetPosted()), Operations: ops, Number: req.GetNumber()})
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListBatchesResponse{Batches: make([]*ledgerpb.Batch, len(list))}
	for i, b := range list {
		res.Batches[i] = batchToProto(b)
	}
	return res, nil
}

// SaveBatch создает или изменяет непроведенную операцию без проверки полноты и баланса.
func (s *BatchService) SaveBatch(ctx context.Context, req *ledgerpb.BatchInput) (*ledgerpb.BatchResult, error) {
	lines := make([]ledger.BatchLineInput, len(req.GetLines()))
	for i, l := range req.GetLines() {
		lines[i] = ledger.BatchLineInput{AccountID: ledger.AccountID(l.GetAccountId()), Amount: ledger.Amount(l.GetAmount()),
			CounterpartyID: ledger.CounterpartyID(l.GetCounterpartyId()), LocationID: ledger.LocationID(l.GetLocationId()),
			ItemID: ledger.ItemID(l.GetItemId()), Qty: ledger.Quantity(l.GetQty()), Note: l.GetNote()}
	}
	b, vs, err := s.shell.SaveBatch(ctx, ledger.BatchInput{ID: ledger.BatchID(req.GetId()), DateTime: req.GetDateTime(),
		Notes: req.GetNotes(), OperationID: ledger.OperationID(req.GetOperationId()), Lines: lines})
	if err != nil {
		return nil, err
	}
	return batchResult(b, vs), nil
}

// PostBatch проводит сохраненную операцию; при нарушениях возвращает их, ничего не меняя.
func (s *BatchService) PostBatch(ctx context.Context, req *ledgerpb.BatchIdRequest) (*ledgerpb.BatchResult, error) {
	b, vs, err := s.shell.PostBatch(ctx, ledger.BatchID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return batchResult(b, vs), nil
}

// UnpostBatch снимает проведение операции.
func (s *BatchService) UnpostBatch(ctx context.Context, req *ledgerpb.BatchIdRequest) (*ledgerpb.BatchResult, error) {
	b, vs, err := s.shell.UnpostBatch(ctx, ledger.BatchID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return batchResult(b, vs), nil
}

// DeleteBatch удаляет непроведенную операцию вместе с проводками; операцию автоматического типа не удаляет -
// возвращает нарушение.
func (s *BatchService) DeleteBatch(ctx context.Context,
	req *ledgerpb.BatchIdRequest) (*ledgerpb.DeleteBatchResponse, error) {
	vs, err := s.shell.DeleteBatch(ctx, ledger.BatchID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteBatchResponse{Violations: validationResult(vs).Violations}, nil
}

// batchResult строит ответ: операция при успехе, иначе нарушения.
func batchResult(b ledger.Batch, vs []ledger.Violation) *ledgerpb.BatchResult {
	if len(vs) > 0 {
		return &ledgerpb.BatchResult{Violations: validationResult(vs).Violations}
	}
	return &ledgerpb.BatchResult{Batch: batchToProto(b), Violations: []*ledgerpb.Violation{}}
}

// operationToProto переводит тип операции в сообщение API.
func operationToProto(o ledger.Operation) *ledgerpb.Operation {
	return &ledgerpb.Operation{Id: string(o.ID), Label: o.Label, IsAuto: o.IsAuto}
}

// batchToProto переводит операцию с проводками в сообщение API.
func batchToProto(b ledger.Batch) *ledgerpb.Batch {
	lines := make([]*ledgerpb.BatchLine, len(b.Lines))
	for i, l := range b.Lines {
		line := &ledgerpb.BatchLine{Id: l.ID, AccountId: int64(l.AccountID), AccountFullCode: l.AccountFullCode,
			AccountName: l.AccountName, Amount: int64(l.Amount), Qty: int64(l.Qty),
			AccountIsTrading: l.AccountIsTrading, Note: l.Note}
		if l.Currency.ID != "" {
			line.Currency = currencyToProto(l.Currency)
		}
		if l.Counterparty.ID != 0 {
			line.Counterparty = counterpartyRefToProto(l.Counterparty)
		}
		if l.Location.ID != 0 {
			line.Location = &ledgerpb.LocationRef{Id: int64(l.Location.ID), Code: l.Location.Code, Name: l.Location.Name}
		}
		if l.Item.ID != 0 {
			line.Item = lineItemToProto(l.Item)
		}
		lines[i] = line
	}
	return &ledgerpb.Batch{Id: int64(b.ID), DateTime: b.DateTime, Notes: b.Notes, Operation: operationToProto(b.Operation),
		Posted: b.Posted, Lines: lines, IsAuto: b.Operation.IsAuto}
}

// postedFilterFromProto переводит фильтр проведения из API в доменный; неизвестное значение - любые.
func postedFilterFromProto(p ledgerpb.PostedFilter) ledger.PostedFilter {
	switch p {
	case ledgerpb.PostedFilter_POSTED_FILTER_YES:
		return ledger.PostedYes
	case ledgerpb.PostedFilter_POSTED_FILTER_NO:
		return ledger.PostedNo
	default:
		return ledger.PostedAny
	}
}

// lineItemToProto переводит номенклатуру строки (проводки или журнала) в сообщение API.
func lineItemToProto(it ledger.LineItem) *ledgerpb.BatchLineItem {
	return &ledgerpb.BatchLineItem{Id: int64(it.ID), Sku: it.SKU, Name: it.Name, GroupFullCode: it.GroupFullCode,
		Type: itemTypeToProto(it.Type), Unit: unitRefToProto(it.Unit)}
}
