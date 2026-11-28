package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// purchShell - то, что сервис закупок требует от оболочки: закупки открытой БД.
//
//go:generate minimock -i purchShell -o purchshell_mock_test.go -n PurchShellMock -p api
type purchShell interface {
	ListPurchTables(ctx context.Context, f ledger.PurchFilter) ([]ledger.PurchTable, error)
	ResolvePurchDefaults(ctx context.Context, counterparty ledger.CounterpartyID, items []ledger.ItemID) (ledger.PurchDefaults, error)
	CreatePurchTable(ctx context.Context, in ledger.PurchInput) (ledger.PurchTable, []ledger.Violation, error)
	UpdatePurchTable(ctx context.Context, id ledger.PurchID, in ledger.PurchInput) (ledger.PurchTable, []ledger.Violation, error)
	DeletePurchTable(ctx context.Context, id ledger.PurchID) ([]ledger.Violation, error)
	PostPurchTable(ctx context.Context, id ledger.PurchID) (ledger.PurchTable, []ledger.Violation, error)
	UnpostPurchTable(ctx context.Context, id ledger.PurchID) (ledger.PurchTable, []ledger.Violation, error)
}

// PurchService реализует ledgerpb.PurchServiceServer.
type PurchService struct {
	shell purchShell
}

var _ ledgerpb.PurchServiceServer = (*PurchService)(nil)

// NewPurchService создает сервис закупок поверх оболочки.
func NewPurchService(sh purchShell) *PurchService {
	return &PurchService{shell: sh}
}

// ListPurchTables возвращает закупки со строками по фильтру.
func (s *PurchService) ListPurchTables(ctx context.Context,
	req *ledgerpb.ListPurchTablesRequest) (*ledgerpb.ListPurchTablesResponse, error) {
	list, err := s.shell.ListPurchTables(ctx, ledger.PurchFilter{DateFrom: req.GetDateFrom(), DateTo: req.GetDateTo(),
		Counterparty: ledger.CounterpartyID(req.GetCounterpartyId()), Location: ledger.LocationID(req.GetLocationId()),
		Posted: postedFilterFromProto(req.GetPosted()), Number: req.GetNumber()})
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListPurchTablesResponse{PurchTables: make([]*ledgerpb.PurchTable, len(list))}
	for i, t := range list {
		res.PurchTables[i] = purchTableToProto(t)
	}
	return res, nil
}

// ResolvePurchDefaults подбирает счет шапки и признаки «сразу в расход» по умолчанию для ввода закупки.
func (s *PurchService) ResolvePurchDefaults(ctx context.Context,
	req *ledgerpb.ResolvePurchDefaultsRequest) (*ledgerpb.ResolvePurchDefaultsResponse, error) {
	items := make([]ledger.ItemID, len(req.GetItemIds()))
	for i, id := range req.GetItemIds() {
		items[i] = ledger.ItemID(id)
	}
	d, err := s.shell.ResolvePurchDefaults(ctx, ledger.CounterpartyID(req.GetCounterpartyId()), items)
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ResolvePurchDefaultsResponse{Account: accountRefToProto(d.Account.AccountRef),
		Currency: inventCurrencyToProto(d.Account), Items: make([]*ledgerpb.PurchItemDefault, len(d.Items))}
	for i, it := range d.Items {
		res.Items[i] = &ledgerpb.PurchItemDefault{ItemId: int64(it.Item), ExpenseOnPurchase: it.ExpenseOnPurchase}
	}
	return res, nil
}

// CreatePurchTable добавляет закупку; при нарушениях возвращает их, ничего не сохраняя.
func (s *PurchService) CreatePurchTable(ctx context.Context, req *ledgerpb.PurchTableInput) (*ledgerpb.PurchTableResult, error) {
	t, vs, err := s.shell.CreatePurchTable(ctx, purchInput(req))
	if err != nil {
		return nil, err
	}
	return purchResult(t, vs), nil
}

// UpdatePurchTable изменяет неразнесенную закупку с заданным id; неизвестный id - ошибка.
func (s *PurchService) UpdatePurchTable(ctx context.Context, req *ledgerpb.UpdatePurchTableRequest) (*ledgerpb.PurchTableResult, error) {
	if req.GetPurchTable() == nil {
		return nil, invalidParams("purch_table is required")
	}
	t, vs, err := s.shell.UpdatePurchTable(ctx, ledger.PurchID(req.GetId()), purchInput(req.GetPurchTable()))
	if err != nil {
		return nil, err
	}
	return purchResult(t, vs), nil
}

// DeletePurchTable удаляет неразнесенную закупку; иначе возвращает нарушения. Неизвестный id - ошибка.
func (s *PurchService) DeletePurchTable(ctx context.Context,
	req *ledgerpb.PurchTableIdRequest) (*ledgerpb.DeletePurchTableResponse, error) {
	vs, err := s.shell.DeletePurchTable(ctx, ledger.PurchID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeletePurchTableResponse{Violations: validationResult(vs).Violations}, nil
}

// PostPurchTable разносит закупку; при нарушениях возвращает их, ничего не создавая.
func (s *PurchService) PostPurchTable(ctx context.Context, req *ledgerpb.PurchTableIdRequest) (*ledgerpb.PurchTableResult, error) {
	t, vs, err := s.shell.PostPurchTable(ctx, ledger.PurchID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return purchResult(t, vs), nil
}

// UnpostPurchTable отменяет разноску закупки.
func (s *PurchService) UnpostPurchTable(ctx context.Context, req *ledgerpb.PurchTableIdRequest) (*ledgerpb.PurchTableResult, error) {
	t, vs, err := s.shell.UnpostPurchTable(ctx, ledger.PurchID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return purchResult(t, vs), nil
}

// purchInput переводит запрос в доменные типы.
func purchInput(req *ledgerpb.PurchTableInput) ledger.PurchInput {
	lines := make([]ledger.PurchLineInput, len(req.GetLines()))
	for i, l := range req.GetLines() {
		lines[i] = ledger.PurchLineInput{ItemID: ledger.ItemID(l.GetItemId()), Qty: ledger.Quantity(l.GetQty()),
			Amount: ledger.Amount(l.GetAmount()), Expensed: l.GetExpensed()}
	}
	return ledger.PurchInput{DateTime: req.GetDateTime(), Note: req.GetNote(), CounterpartyID: ledger.CounterpartyID(req.GetCounterpartyId()),
		LocationID: ledger.LocationID(req.GetLocationId()), AccountID: ledger.AccountID(req.GetAccountId()),
		LocationAmount: ledger.Amount(req.GetLocationAmount()), Lines: lines}
}

// purchResult строит ответ: закупка при успехе, иначе нарушения.
func purchResult(t ledger.PurchTable, vs []ledger.Violation) *ledgerpb.PurchTableResult {
	if len(vs) > 0 {
		return &ledgerpb.PurchTableResult{Violations: validationResult(vs).Violations}
	}
	return &ledgerpb.PurchTableResult{PurchTable: purchTableToProto(t), Violations: []*ledgerpb.Violation{}}
}

// purchTableToProto переводит закупку со строками в сообщение API.
func purchTableToProto(t ledger.PurchTable) *ledgerpb.PurchTable {
	lines := make([]*ledgerpb.PurchLine, len(t.Lines))
	for i, l := range t.Lines {
		lines[i] = &ledgerpb.PurchLine{Id: l.ID, Item: lineItemToProto(l.Item), Qty: int64(l.Qty), Amount: int64(l.Amount),
			Account: accountRefToProto(l.Account.AccountRef), Currency: inventCurrencyToProto(l.Account),
			Expensed: l.Expensed, ExpenseAccount: accountRefToProto(l.ExpenseAccount.AccountRef),
			ExpenseCurrency: inventCurrencyToProto(l.ExpenseAccount)}
	}
	res := &ledgerpb.PurchTable{Id: int64(t.ID), DateTime: t.DateTime, Note: t.Note, Location: locationRefToProto(t.Location),
		Account: accountRefToProto(t.Account.AccountRef), Currency: inventCurrencyToProto(t.Account), AmountSum: int64(t.AmountSum),
		LedgerBatchId: int64(t.BatchID), Posted: t.Posted, Lines: lines,
		LocationAccount: accountRefToProto(t.LocationAccount.AccountRef), LocationCurrency: inventCurrencyToProto(t.LocationAccount),
		LocationAmount: int64(t.LocationAmount)}
	if t.Counterparty.ID != 0 {
		res.Counterparty = counterpartyRefToProto(t.Counterparty)
	}
	return res
}
