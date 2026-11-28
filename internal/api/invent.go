package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// inventShell - то, что сервис складских журналов требует от оболочки: журналы открытой БД.
//
//go:generate minimock -i inventShell -o inventshell_mock_test.go -n InventShellMock -p api
type inventShell interface {
	ListInventOperations(ctx context.Context) ([]ledger.InventOperation, error)
	ListInventJournals(ctx context.Context, f ledger.InventFilter) ([]ledger.InventJournal, error)
	ResolveInventDefaults(ctx context.Context, op ledger.InventOperationID, counterparty ledger.CounterpartyID,
		location ledger.LocationID, currency ledger.CurrencyID) (ledger.InventDefaults, error)
	CreateInventJournal(ctx context.Context, in ledger.InventInput) (ledger.InventJournal, []ledger.Violation, error)
	UpdateInventJournal(ctx context.Context, id ledger.InventJournalID,
		in ledger.InventInput) (ledger.InventJournal, []ledger.Violation, error)
	DeleteInventJournal(ctx context.Context, id ledger.InventJournalID) ([]ledger.Violation, error)
	PostInventJournal(ctx context.Context, id ledger.InventJournalID) (ledger.InventJournal, []ledger.Violation, error)
	UnpostInventJournal(ctx context.Context, id ledger.InventJournalID) (ledger.InventJournal, []ledger.Violation, error)
}

// InventService реализует ledgerpb.InventServiceServer.
type InventService struct {
	shell inventShell
}

var _ ledgerpb.InventServiceServer = (*InventService)(nil)

// NewInventService создает сервис складских журналов поверх оболочки.
func NewInventService(sh inventShell) *InventService {
	return &InventService{shell: sh}
}

// ListInventOperations возвращает типы складских операций в порядке показа.
func (s *InventService) ListInventOperations(ctx context.Context,
	_ *ledgerpb.ListInventOperationsRequest) (*ledgerpb.ListInventOperationsResponse, error) {
	list, err := s.shell.ListInventOperations(ctx)
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListInventOperationsResponse{Operations: make([]*ledgerpb.InventOperation, len(list))}
	for i, o := range list {
		res.Operations[i] = inventOperationToProto(o)
	}
	return res, nil
}

// ListInventJournals возвращает журналы со строками по фильтру.
func (s *InventService) ListInventJournals(ctx context.Context,
	req *ledgerpb.ListInventJournalsRequest) (*ledgerpb.ListInventJournalsResponse, error) {
	var ops []ledger.InventOperationID
	for _, o := range req.GetOperationIds() {
		ops = append(ops, ledger.InventOperationID(o))
	}
	list, err := s.shell.ListInventJournals(ctx, ledger.InventFilter{DateFrom: req.GetDateFrom(), DateTo: req.GetDateTo(),
		Operation: ledger.InventOperationID(req.GetOperationId()), Operations: ops, Posted: postedFilterFromProto(req.GetPosted()),
		Number: req.GetNumber()})
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListInventJournalsResponse{Journals: make([]*ledgerpb.InventJournal, len(list))}
	for i, j := range list {
		res.Journals[i] = inventJournalToProto(j)
	}
	return res, nil
}

// ResolveInventDefaults подбирает парный счет по умолчанию для ввода журнала.
func (s *InventService) ResolveInventDefaults(ctx context.Context,
	req *ledgerpb.ResolveInventDefaultsRequest) (*ledgerpb.ResolveInventDefaultsResponse, error) {
	d, err := s.shell.ResolveInventDefaults(ctx, ledger.InventOperationID(req.GetOperationId()),
		ledger.CounterpartyID(req.GetCounterpartyId()), ledger.LocationID(req.GetLocationId()),
		ledger.CurrencyID(req.GetCurrencyId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.ResolveInventDefaultsResponse{PairAccount: accountRefToProto(d.PairAccount.AccountRef),
		PairCurrency: inventCurrencyToProto(d.PairAccount)}, nil
}

// CreateInventJournal добавляет журнал; при нарушениях возвращает их, ничего не сохраняя.
func (s *InventService) CreateInventJournal(ctx context.Context, req *ledgerpb.InventJournalInput) (*ledgerpb.InventJournalResult, error) {
	j, vs, err := s.shell.CreateInventJournal(ctx, inventInput(req))
	if err != nil {
		return nil, err
	}
	return inventResult(j, vs), nil
}

// UpdateInventJournal изменяет неразнесенный журнал с заданным id; неизвестный id - ошибка.
func (s *InventService) UpdateInventJournal(ctx context.Context,
	req *ledgerpb.UpdateInventJournalRequest) (*ledgerpb.InventJournalResult, error) {
	if req.GetJournal() == nil {
		return nil, invalidParams("journal is required")
	}
	j, vs, err := s.shell.UpdateInventJournal(ctx, ledger.InventJournalID(req.GetId()), inventInput(req.GetJournal()))
	if err != nil {
		return nil, err
	}
	return inventResult(j, vs), nil
}

// DeleteInventJournal удаляет неразнесенный журнал; иначе возвращает нарушения. Неизвестный id - ошибка.
func (s *InventService) DeleteInventJournal(ctx context.Context,
	req *ledgerpb.InventJournalIdRequest) (*ledgerpb.DeleteInventJournalResponse, error) {
	vs, err := s.shell.DeleteInventJournal(ctx, ledger.InventJournalID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteInventJournalResponse{Violations: validationResult(vs).Violations}, nil
}

// PostInventJournal разносит журнал; при нарушениях возвращает их, ничего не создавая.
func (s *InventService) PostInventJournal(ctx context.Context,
	req *ledgerpb.InventJournalIdRequest) (*ledgerpb.InventJournalResult, error) {
	j, vs, err := s.shell.PostInventJournal(ctx, ledger.InventJournalID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return inventResult(j, vs), nil
}

// UnpostInventJournal отменяет разноску журнала.
func (s *InventService) UnpostInventJournal(ctx context.Context,
	req *ledgerpb.InventJournalIdRequest) (*ledgerpb.InventJournalResult, error) {
	j, vs, err := s.shell.UnpostInventJournal(ctx, ledger.InventJournalID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return inventResult(j, vs), nil
}

// inventInput переводит запрос в доменные типы.
func inventInput(req *ledgerpb.InventJournalInput) ledger.InventInput {
	lines := make([]ledger.InventLineInput, len(req.GetLines()))
	for i, l := range req.GetLines() {
		lines[i] = ledger.InventLineInput{ItemID: ledger.ItemID(l.GetItemId()), Qty: ledger.Quantity(l.GetQty()),
			Amount: ledger.Amount(l.GetAmount())}
	}
	return ledger.InventInput{DateTime: req.GetDateTime(), Note: req.GetNote(),
		OperationID: ledger.InventOperationID(req.GetOperationId()), CounterpartyID: ledger.CounterpartyID(req.GetCounterpartyId()),
		FromLocationID: ledger.LocationID(req.GetFromLocationId()), ToLocationID: ledger.LocationID(req.GetToLocationId()),
		FromAccountID: ledger.AccountID(req.GetFromAccountId()), ToAccountID: ledger.AccountID(req.GetToAccountId()),
		CurrencyID: ledger.CurrencyID(req.GetCurrencyId()), AmountSum: ledger.Amount(req.GetAmountSum()), Lines: lines}
}

// inventResult строит ответ: журнал при успехе, иначе нарушения.
func inventResult(j ledger.InventJournal, vs []ledger.Violation) *ledgerpb.InventJournalResult {
	if len(vs) > 0 {
		return &ledgerpb.InventJournalResult{Violations: validationResult(vs).Violations}
	}
	return &ledgerpb.InventJournalResult{Journal: inventJournalToProto(j), Violations: []*ledgerpb.Violation{}}
}

// inventOperationToProto переводит тип складской операции в сообщение API.
func inventOperationToProto(o ledger.InventOperation) *ledgerpb.InventOperation {
	return &ledgerpb.InventOperation{Id: string(o.ID), Label: o.Label}
}

// inventCurrencyToProto переводит валюту счета журнала в сообщение API; у незаданного счета - nil.
func inventCurrencyToProto(a ledger.InventAccount) *ledgerpb.Currency {
	if a.ID == 0 {
		return nil
	}
	return currencyToProto(a.Currency)
}

// optionalCurrencyToProto переводит валюту в сообщение API; пустая валюта - nil.
func optionalCurrencyToProto(c ledger.Currency) *ledgerpb.Currency {
	if c.ID == "" {
		return nil
	}
	return currencyToProto(c)
}

// inventJournalToProto переводит журнал со строками в сообщение API.
func inventJournalToProto(j ledger.InventJournal) *ledgerpb.InventJournal {
	lines := make([]*ledgerpb.InventLine, len(j.Lines))
	for i, l := range j.Lines {
		lines[i] = &ledgerpb.InventLine{Id: l.ID, Item: lineItemToProto(l.Item), Qty: int64(l.Qty), Amount: int64(l.Amount),
			Account: accountRefToProto(l.Account.AccountRef), Currency: inventCurrencyToProto(l.Account)}
	}
	res := &ledgerpb.InventJournal{Id: int64(j.ID), DateTime: j.DateTime, Note: j.Note, Operation: inventOperationToProto(j.Operation),
		FromLocation: locationRefToProto(j.FromLocation), ToLocation: locationRefToProto(j.ToLocation),
		FromAccount: accountRefToProto(j.FromAccount.AccountRef), FromCurrency: inventCurrencyToProto(j.FromAccount),
		ToAccount: accountRefToProto(j.ToAccount.AccountRef), ToCurrency: inventCurrencyToProto(j.ToAccount),
		AmountSum: int64(j.AmountSum), LedgerBatchId: int64(j.BatchID), Posted: j.Posted, Lines: lines,
		Currency: optionalCurrencyToProto(j.Currency), LinesSum: int64(j.LinesSum),
		AmountCurrency:      optionalCurrencyToProto(j.AmountCurrency),
		FromLocationAccount: accountRefToProto(j.FromStock.AccountRef), FromLocationCurrency: optionalCurrencyToProto(j.FromStock.Currency),
		ToLocationAccount: accountRefToProto(j.ToStock.AccountRef), ToLocationCurrency: optionalCurrencyToProto(j.ToStock.Currency)}
	if j.Counterparty.ID != 0 {
		res.Counterparty = counterpartyRefToProto(j.Counterparty)
	}
	return res
}

// locationRefToProto переводит краткие сведения о месте хранения в сообщение API; у незаданного места (id = 0) - пустое
// сообщение.
func locationRefToProto(l ledger.LocationRef) *ledgerpb.LocationRef {
	return &ledgerpb.LocationRef{Id: int64(l.ID), Code: l.Code, Name: l.Name}
}
