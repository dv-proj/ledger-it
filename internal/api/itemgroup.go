package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// itemGroupShell - то, что сервис групп номенклатуры требует от оболочки: группы номенклатуры открытой БД.
//
//go:generate minimock -i itemGroupShell -o itemgroupshell_mock_test.go -n ItemGroupShellMock -p api
type itemGroupShell interface {
	ListItemGroups(ctx context.Context) ([]ledger.ItemGroup, error)
	CreateItemGroup(ctx context.Context, in ledger.ItemGroupInput) (ledger.ItemGroup, []ledger.Violation, error)
	UpdateItemGroup(ctx context.Context, id ledger.ItemGroupID,
		in ledger.ItemGroupInput) (ledger.ItemGroup, []ledger.Violation, error)
	DeleteItemGroup(ctx context.Context, id ledger.ItemGroupID) ([]ledger.Violation, error)
}

// ItemGroupService реализует ledgerpb.ItemGroupServiceServer.
type ItemGroupService struct {
	shell itemGroupShell
}

var _ ledgerpb.ItemGroupServiceServer = (*ItemGroupService)(nil)

// NewItemGroupService создает сервис групп номенклатуры поверх оболочки.
func NewItemGroupService(sh itemGroupShell) *ItemGroupService {
	return &ItemGroupService{shell: sh}
}

// ListItemGroups возвращает группы в порядке обхода дерева.
func (s *ItemGroupService) ListItemGroups(ctx context.Context,
	_ *ledgerpb.ListItemGroupsRequest) (*ledgerpb.ListItemGroupsResponse, error) {
	list, err := s.shell.ListItemGroups(ctx)
	if err != nil {
		return nil, err
	}
	res := &ledgerpb.ListItemGroupsResponse{ItemGroups: make([]*ledgerpb.ItemGroup, len(list))}
	for i, g := range list {
		res.ItemGroups[i] = itemGroupToProto(g)
	}
	return res, nil
}

// CreateItemGroup добавляет группу; при нарушениях возвращает их, ничего не сохраняя.
func (s *ItemGroupService) CreateItemGroup(ctx context.Context, req *ledgerpb.ItemGroupInput) (*ledgerpb.ItemGroupResult, error) {
	g, vs, err := s.shell.CreateItemGroup(ctx, itemGroupInput(req))
	if err != nil {
		return nil, err
	}
	return itemGroupResult(g, vs), nil
}

// UpdateItemGroup изменяет группу с заданным id; неизвестный id - ошибка.
func (s *ItemGroupService) UpdateItemGroup(ctx context.Context,
	req *ledgerpb.UpdateItemGroupRequest) (*ledgerpb.ItemGroupResult, error) {
	if req.GetItemGroup() == nil {
		return nil, invalidParams("item_group is required")
	}
	g, vs, err := s.shell.UpdateItemGroup(ctx, ledger.ItemGroupID(req.GetId()), itemGroupInput(req.GetItemGroup()))
	if err != nil {
		return nil, err
	}
	return itemGroupResult(g, vs), nil
}

// DeleteItemGroup удаляет группу без подгрупп и номенклатуры; иначе возвращает нарушения. Неизвестный id - ошибка.
func (s *ItemGroupService) DeleteItemGroup(ctx context.Context,
	req *ledgerpb.DeleteItemGroupRequest) (*ledgerpb.DeleteItemGroupResponse, error) {
	vs, err := s.shell.DeleteItemGroup(ctx, ledger.ItemGroupID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteItemGroupResponse{Violations: validationResult(vs).Violations}, nil
}

// itemGroupInput переводит запрос в доменные типы.
func itemGroupInput(req *ledgerpb.ItemGroupInput) ledger.ItemGroupInput {
	return ledger.ItemGroupInput{Parent: ledger.ItemGroupID(req.GetParentId()), Code: ledger.ItemGroupCode(req.GetCode()),
		Name: req.GetName(), DefaultAccount: ledger.AccountID(req.GetDefaultAccountId()),
		ExpenseOnPurchase: expenseOnPurchaseFromProto(req.GetExpenseOnPurchase()), ExpenseAccount: ledger.AccountID(req.GetExpenseAccountId()),
		IncomeAccount: ledger.AccountID(req.GetIncomeAccountId()), CostAccount: ledger.AccountID(req.GetCostAccountId())}
}

// expenseOnPurchaseFromProto переводит признак "сразу в расход" из API в доменный; неизвестное значение - как есть
// (его отклонит проверка значений группы).
func expenseOnPurchaseFromProto(e ledgerpb.ExpenseOnPurchase) ledger.ExpenseOnPurchase {
	switch e {
	case ledgerpb.ExpenseOnPurchase_EXPENSE_ON_PURCHASE_UNSPECIFIED:
		return ledger.ExpenseInherit
	case ledgerpb.ExpenseOnPurchase_EXPENSE_ON_PURCHASE_YES:
		return ledger.ExpenseYes
	case ledgerpb.ExpenseOnPurchase_EXPENSE_ON_PURCHASE_NO:
		return ledger.ExpenseNo
	}
	return ledger.ExpenseOnPurchase(e)
}

// expenseOnPurchaseToProto переводит признак "сразу в расход" в значение API.
func expenseOnPurchaseToProto(e ledger.ExpenseOnPurchase) ledgerpb.ExpenseOnPurchase {
	switch e {
	case ledger.ExpenseYes:
		return ledgerpb.ExpenseOnPurchase_EXPENSE_ON_PURCHASE_YES
	case ledger.ExpenseNo:
		return ledgerpb.ExpenseOnPurchase_EXPENSE_ON_PURCHASE_NO
	}
	return ledgerpb.ExpenseOnPurchase_EXPENSE_ON_PURCHASE_UNSPECIFIED
}

// itemGroupResult строит ответ: группа при успехе, иначе нарушения.
func itemGroupResult(g ledger.ItemGroup, vs []ledger.Violation) *ledgerpb.ItemGroupResult {
	if len(vs) > 0 {
		return &ledgerpb.ItemGroupResult{Violations: validationResult(vs).Violations}
	}
	return &ledgerpb.ItemGroupResult{ItemGroup: itemGroupToProto(g), Violations: []*ledgerpb.Violation{}}
}

// itemGroupToProto переводит группу в сообщение API.
func itemGroupToProto(g ledger.ItemGroup) *ledgerpb.ItemGroup {
	return &ledgerpb.ItemGroup{Id: int64(g.ID), Level: g.Level, HasChildren: g.HasChildren, ParentId: int64(g.ParentID),
		Code: string(g.Code), FullCode: g.FullCode, Name: g.Name, HasItems: g.HasItems,
		DefaultAccount: accountRefToProto(g.DefaultAccount), DefaultAccountEffective: accountRefToProto(g.DefaultAccountEffective),
		ExpenseOnPurchase: expenseOnPurchaseToProto(g.ExpenseOnPurchase), ExpenseOnPurchaseEffective: g.ExpenseOnPurchaseEffective,
		ExpenseAccount: accountRefToProto(g.ExpenseAccount), ExpenseAccountEffective: accountRefToProto(g.ExpenseAccountEffective),
		IncomeAccount: accountRefToProto(g.IncomeAccount), IncomeAccountEffective: accountRefToProto(g.IncomeAccountEffective),
		CostAccount: accountRefToProto(g.CostAccount), CostAccountEffective: accountRefToProto(g.CostAccountEffective)}
}
