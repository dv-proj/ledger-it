package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// salesShell - то, что сервис продаж требует от оболочки: продажи открытой БД.
//
//go:generate minimock -i salesShell -o salesshell_mock_test.go -n SalesShellMock -p api
type salesShell interface {
	ListSalesTables(ctx context.Context, f ledger.SalesFilter) ([]ledger.SalesTable, error)
	ResolveSalesDefaults(ctx context.Context, counterparty ledger.CounterpartyID) (ledger.SalesDefaults, error)
	CreateSalesTable(ctx context.Context, in ledger.SalesInput) (ledger.SalesTable, []ledger.Violation, error)
	UpdateSalesTable(ctx context.Context, id ledger.SalesID, in ledger.SalesInput) (ledger.SalesTable, []ledger.Violation, error)
	DeleteSalesTable(ctx context.Context, id ledger.SalesID) ([]ledger.Violation, error)
	PostSalesTable(ctx context.Context, id ledger.SalesID) (ledger.SalesTable, []ledger.Violation, error)
	UnpostSalesTable(ctx context.Context, id ledger.SalesID) (ledger.SalesTable, []ledger.Violation, error)
}

// SalesService реализует ledgerpb.SalesServiceServer.
type SalesService struct {
	shell salesShell
}

var _ ledgerpb.SalesServiceServer = (*SalesService)(nil)

// NewSalesService создает сервис продаж поверх оболочки.
func NewSalesService(sh salesShell) *SalesService {
	return &SalesService{shell: sh}
}

// ListSalesTables возвращает продажи со строками по фильтру.
func (s *SalesService) ListSalesTables(ctx context.Context,
	req *ledgerpb.ListSalesTablesRequest) (*ledgerpb.ListSalesTablesResponse, error) {
	list, err := s.shell.ListSalesTables(ctx, ledger.SalesFilter{DateFrom: req.GetDateFrom(), DateTo: req.GetDateTo(),
		Counterparty: ledger.CounterpartyID(req.GetCounterpartyId()), Location: ledger.LocationID(req.GetLocationId()),
		Posted: postedFilterFromProto(req.GetPosted()), Number: req.GetNumber()})
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListSalesTablesResponse{SalesTables: make([]*ledgerpb.SalesTable, len(list))}
	for i, t := range list {
		res.SalesTables[i] = salesTableToProto(t)
	}
	return res, nil
}

// ResolveSalesDefaults подбирает счет шапки по умолчанию для ввода продажи.
func (s *SalesService) ResolveSalesDefaults(ctx context.Context,
	req *ledgerpb.ResolveSalesDefaultsRequest) (*ledgerpb.ResolveSalesDefaultsResponse, error) {
	d, err := s.shell.ResolveSalesDefaults(ctx, ledger.CounterpartyID(req.GetCounterpartyId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.ResolveSalesDefaultsResponse{Account: accountRefToProto(d.Account.AccountRef),
		Currency: inventCurrencyToProto(d.Account)}, nil
}

// CreateSalesTable добавляет продажу; при нарушениях возвращает их, ничего не сохраняя.
func (s *SalesService) CreateSalesTable(ctx context.Context, req *ledgerpb.SalesTableInput) (*ledgerpb.SalesTableResult, error) {
	t, vs, err := s.shell.CreateSalesTable(ctx, salesInput(req))
	if err != nil {
		return nil, err
	}
	return salesResult(t, vs), nil
}

// UpdateSalesTable изменяет неразнесенную продажу с заданным id; неизвестный id - ошибка.
func (s *SalesService) UpdateSalesTable(ctx context.Context, req *ledgerpb.UpdateSalesTableRequest) (*ledgerpb.SalesTableResult, error) {
	if req.GetSalesTable() == nil {
		return nil, invalidParams("sales_table is required")
	}
	t, vs, err := s.shell.UpdateSalesTable(ctx, ledger.SalesID(req.GetId()), salesInput(req.GetSalesTable()))
	if err != nil {
		return nil, err
	}
	return salesResult(t, vs), nil
}

// DeleteSalesTable удаляет неразнесенную продажу; иначе возвращает нарушения. Неизвестный id - ошибка.
func (s *SalesService) DeleteSalesTable(ctx context.Context,
	req *ledgerpb.SalesTableIdRequest) (*ledgerpb.DeleteSalesTableResponse, error) {
	vs, err := s.shell.DeleteSalesTable(ctx, ledger.SalesID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteSalesTableResponse{Violations: validationResult(vs).Violations}, nil
}

// PostSalesTable разносит продажу; при нарушениях возвращает их, ничего не создавая.
func (s *SalesService) PostSalesTable(ctx context.Context, req *ledgerpb.SalesTableIdRequest) (*ledgerpb.SalesTableResult, error) {
	t, vs, err := s.shell.PostSalesTable(ctx, ledger.SalesID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return salesResult(t, vs), nil
}

// UnpostSalesTable отменяет разноску продажи.
func (s *SalesService) UnpostSalesTable(ctx context.Context, req *ledgerpb.SalesTableIdRequest) (*ledgerpb.SalesTableResult, error) {
	t, vs, err := s.shell.UnpostSalesTable(ctx, ledger.SalesID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return salesResult(t, vs), nil
}

// salesInput переводит запрос в доменные типы.
func salesInput(req *ledgerpb.SalesTableInput) ledger.SalesInput {
	lines := make([]ledger.SalesLineInput, len(req.GetLines()))
	for i, l := range req.GetLines() {
		lines[i] = ledger.SalesLineInput{ItemID: ledger.ItemID(l.GetItemId()), Qty: ledger.Quantity(l.GetQty()),
			Amount: ledger.Amount(l.GetAmount())}
	}
	return ledger.SalesInput{DateTime: req.GetDateTime(), Note: req.GetNote(), CounterpartyID: ledger.CounterpartyID(req.GetCounterpartyId()),
		LocationID: ledger.LocationID(req.GetLocationId()), AccountID: ledger.AccountID(req.GetAccountId()),
		LocationAmount: ledger.Amount(req.GetLocationAmount()), Lines: lines}
}

// salesResult строит ответ: продажа при успехе, иначе нарушения.
func salesResult(t ledger.SalesTable, vs []ledger.Violation) *ledgerpb.SalesTableResult {
	if len(vs) > 0 {
		return &ledgerpb.SalesTableResult{Violations: validationResult(vs).Violations}
	}
	return &ledgerpb.SalesTableResult{SalesTable: salesTableToProto(t), Violations: []*ledgerpb.Violation{}}
}

// salesTableToProto переводит продажу со строками в сообщение API.
func salesTableToProto(t ledger.SalesTable) *ledgerpb.SalesTable {
	lines := make([]*ledgerpb.SalesLine, len(t.Lines))
	for i, l := range t.Lines {
		lines[i] = &ledgerpb.SalesLine{Id: l.ID, Item: lineItemToProto(l.Item), Qty: int64(l.Qty), Amount: int64(l.Amount),
			Account: accountRefToProto(l.Account.AccountRef), Currency: inventCurrencyToProto(l.Account), Cost: int64(l.Cost),
			StockAccount: accountRefToProto(l.StockAccount.AccountRef), StockCurrency: inventCurrencyToProto(l.StockAccount),
			CostAccount: accountRefToProto(l.CostAccount.AccountRef), CostCurrency: inventCurrencyToProto(l.CostAccount)}
	}
	res := &ledgerpb.SalesTable{Id: int64(t.ID), DateTime: t.DateTime, Note: t.Note, Location: locationRefToProto(t.Location),
		Account: accountRefToProto(t.Account.AccountRef), Currency: inventCurrencyToProto(t.Account), AmountSum: int64(t.AmountSum),
		LedgerBatchId: int64(t.BatchID), Posted: t.Posted, Lines: lines,
		LocationAccount: accountRefToProto(t.LocationAccount.AccountRef), LocationCurrency: inventCurrencyToProto(t.LocationAccount),
		LocationAmount: int64(t.LocationAmount)}
	if t.Counterparty.ID != 0 {
		res.Counterparty = counterpartyRefToProto(t.Counterparty)
	}
	return res
}
