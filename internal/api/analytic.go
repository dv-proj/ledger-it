package api

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// analyticShell - то, что сервис аналитик требует от оболочки: аналитики, их значения и наборы открытой БД.
//
//go:generate minimock -i analyticShell -o analyticshell_mock_test.go -n AnalyticShellMock -p api
type analyticShell interface {
	ListAnalytics(ctx context.Context) ([]ledger.Analytic, error)
	CreateAnalytic(ctx context.Context, in ledger.AnalyticInput) (ledger.Analytic, []ledger.Violation, error)
	UpdateAnalytic(ctx context.Context, id ledger.AnalyticID, in ledger.AnalyticInput) (ledger.Analytic, []ledger.Violation, error)
	DeleteAnalytic(ctx context.Context, id ledger.AnalyticID) ([]ledger.Violation, error)
	MoveAnalytic(ctx context.Context, id ledger.AnalyticID, up bool) ([]ledger.Analytic, error)
	ListAnalyticValues(ctx context.Context, analytic ledger.AnalyticID) ([]ledger.AnalyticValue, error)
	CreateAnalyticValue(ctx context.Context, in ledger.AnalyticValueInput) (ledger.AnalyticValue, []ledger.Violation, error)
	UpdateAnalyticValue(ctx context.Context, id ledger.AnalyticValueID,
		in ledger.AnalyticValueInput) (ledger.AnalyticValue, []ledger.Violation, error)
	DeleteAnalyticValue(ctx context.Context, id ledger.AnalyticValueID) ([]ledger.Violation, error)
	ListAnalyticSets(ctx context.Context, f ledger.AnalyticSetFilter) ([]ledger.AnalyticSet, error)
	AddAnalyticSet(ctx context.Context, pairs []ledger.AnalyticPair) (ledger.AnalyticSet, bool, []ledger.Violation, error)
}

// AnalyticService реализует ledgerpb.AnalyticServiceServer.
type AnalyticService struct {
	shell analyticShell
}

var _ ledgerpb.AnalyticServiceServer = (*AnalyticService)(nil)

// NewAnalyticService создает сервис аналитик поверх оболочки.
func NewAnalyticService(sh analyticShell) *AnalyticService {
	return &AnalyticService{shell: sh}
}

// ListAnalytics возвращает аналитики в порядке приоритета.
func (s *AnalyticService) ListAnalytics(ctx context.Context,
	_ *ledgerpb.ListAnalyticsRequest) (*ledgerpb.ListAnalyticsResponse, error) {
	list, err := s.shell.ListAnalytics(ctx)
	if err != nil {
		return nil, err
	}
	return &ledgerpb.ListAnalyticsResponse{Analytics: mapSlice(list, analyticToProto)}, nil
}

// CreateAnalytic добавляет аналитику; при нарушениях возвращает их, ничего не сохраняя.
func (s *AnalyticService) CreateAnalytic(ctx context.Context, req *ledgerpb.AnalyticInput) (*ledgerpb.AnalyticResult, error) {
	return respond(analyticResult)(s.shell.CreateAnalytic(ctx, analyticInput(req)))
}

// UpdateAnalytic изменяет аналитику с заданным id.
func (s *AnalyticService) UpdateAnalytic(ctx context.Context,
	req *ledgerpb.UpdateAnalyticRequest) (*ledgerpb.AnalyticResult, error) {
	if req.GetAnalytic() == nil {
		return nil, invalidParams("analytic is required")
	}
	return respond(analyticResult)(s.shell.UpdateAnalytic(ctx, ledger.AnalyticID(req.GetId()), analyticInput(req.GetAnalytic())))
}

// DeleteAnalytic удаляет аналитику вместе со значениями и наборами; иначе возвращает нарушения.
func (s *AnalyticService) DeleteAnalytic(ctx context.Context,
	req *ledgerpb.DeleteAnalyticRequest) (*ledgerpb.DeleteAnalyticResponse, error) {
	vs, err := s.shell.DeleteAnalytic(ctx, ledger.AnalyticID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteAnalyticResponse{Violations: validationResult(vs).Violations}, nil
}

// MoveAnalytic меняет аналитику местами с соседней и возвращает аналитики в новом порядке.
func (s *AnalyticService) MoveAnalytic(ctx context.Context,
	req *ledgerpb.MoveAnalyticRequest) (*ledgerpb.ListAnalyticsResponse, error) {
	list, err := s.shell.MoveAnalytic(ctx, ledger.AnalyticID(req.GetId()), req.GetUp())
	if err != nil {
		return nil, err
	}
	return &ledgerpb.ListAnalyticsResponse{Analytics: mapSlice(list, analyticToProto)}, nil
}

// ListAnalyticValues возвращает значения аналитики (0 - всех) в порядке обхода дерева.
func (s *AnalyticService) ListAnalyticValues(ctx context.Context,
	req *ledgerpb.ListAnalyticValuesRequest) (*ledgerpb.ListAnalyticValuesResponse, error) {
	list, err := s.shell.ListAnalyticValues(ctx, ledger.AnalyticID(req.GetAnalyticId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.ListAnalyticValuesResponse{Values: mapSlice(list, analyticValueToProto)}, nil
}

// CreateAnalyticValue добавляет значение аналитики; при нарушениях возвращает их, ничего не сохраняя.
func (s *AnalyticService) CreateAnalyticValue(ctx context.Context,
	req *ledgerpb.AnalyticValueInput) (*ledgerpb.AnalyticValueResult, error) {
	return respond(analyticValueResult)(s.shell.CreateAnalyticValue(ctx, analyticValueInput(req)))
}

// UpdateAnalyticValue изменяет значение аналитики с заданным id.
func (s *AnalyticService) UpdateAnalyticValue(ctx context.Context,
	req *ledgerpb.UpdateAnalyticValueRequest) (*ledgerpb.AnalyticValueResult, error) {
	if req.GetValue() == nil {
		return nil, invalidParams("value is required")
	}
	return respond(analyticValueResult)(s.shell.UpdateAnalyticValue(ctx, ledger.AnalyticValueID(req.GetId()),
		analyticValueInput(req.GetValue())))
}

// DeleteAnalyticValue удаляет значение без потомков вместе с его наборами; иначе возвращает нарушения.
func (s *AnalyticService) DeleteAnalyticValue(ctx context.Context,
	req *ledgerpb.DeleteAnalyticValueRequest) (*ledgerpb.DeleteAnalyticValueResponse, error) {
	vs, err := s.shell.DeleteAnalyticValue(ctx, ledger.AnalyticValueID(req.GetId()))
	if err != nil {
		return nil, err
	}
	return &ledgerpb.DeleteAnalyticValueResponse{Violations: validationResult(vs).Violations}, nil
}

// ListAnalyticSets возвращает наборы, удовлетворяющие всем условиям фильтра.
func (s *AnalyticService) ListAnalyticSets(ctx context.Context,
	req *ledgerpb.ListAnalyticSetsRequest) (*ledgerpb.ListAnalyticSetsResponse, error) {
	list, err := s.shell.ListAnalyticSets(ctx, ledger.AnalyticSetFilter{Conditions: analyticPairs(req.GetConditions())})
	if err != nil {
		return nil, err
	}
	return &ledgerpb.ListAnalyticSetsResponse{Sets: mapSlice(list, analyticSetToProto)}, nil
}

// AddAnalyticSet находит набор с заданным составом или создает его; при нарушениях возвращает их.
func (s *AnalyticService) AddAnalyticSet(ctx context.Context,
	req *ledgerpb.AddAnalyticSetRequest) (*ledgerpb.AddAnalyticSetResponse, error) {
	set, created, vs, err := s.shell.AddAnalyticSet(ctx, analyticPairs(req.GetItems()))
	if err != nil {
		return nil, err
	}
	if len(vs) > 0 {
		return &ledgerpb.AddAnalyticSetResponse{Violations: validationResult(vs).Violations}, nil
	}
	return &ledgerpb.AddAnalyticSetResponse{Set: analyticSetToProto(set), Created: created,
		Violations: []*ledgerpb.Violation{}}, nil
}

// analyticInput переводит запрос в доменные типы.
func analyticInput(req *ledgerpb.AnalyticInput) ledger.AnalyticInput {
	return ledger.AnalyticInput{Code: ledger.AnalyticCode(req.GetCode()), Name: req.GetName(),
		CheckHierarchy: req.GetCheckHierarchy()}
}

// analyticResult строит ответ: аналитика при успехе, иначе нарушения.
func analyticResult(a ledger.Analytic, vs []ledger.Violation) *ledgerpb.AnalyticResult {
	if len(vs) > 0 {
		return &ledgerpb.AnalyticResult{Violations: validationResult(vs).Violations}
	}
	return &ledgerpb.AnalyticResult{Analytic: analyticToProto(a), Violations: []*ledgerpb.Violation{}}
}

// analyticToProto переводит аналитику в сообщение API.
func analyticToProto(a ledger.Analytic) *ledgerpb.Analytic {
	return &ledgerpb.Analytic{Id: int64(a.ID), Code: string(a.Code), Name: a.Name, SortOrder: a.SortOrder,
		CheckHierarchy: a.CheckHierarchy}
}

// analyticValueInput переводит запрос в доменные типы.
func analyticValueInput(req *ledgerpb.AnalyticValueInput) ledger.AnalyticValueInput {
	return ledger.AnalyticValueInput{Analytic: ledger.AnalyticID(req.GetAnalyticId()),
		Parent: ledger.AnalyticValueID(req.GetParentId()), Code: ledger.AnalyticValueCode(req.GetCode()), Name: req.GetName()}
}

// analyticValueResult строит ответ: значение при успехе, иначе нарушения.
func analyticValueResult(v ledger.AnalyticValue, vs []ledger.Violation) *ledgerpb.AnalyticValueResult {
	if len(vs) > 0 {
		return &ledgerpb.AnalyticValueResult{Violations: validationResult(vs).Violations}
	}
	return &ledgerpb.AnalyticValueResult{Value: analyticValueToProto(v), Violations: []*ledgerpb.Violation{}}
}

// analyticValueToProto переводит значение аналитики в сообщение API; полный код - внутренний (через '~'), как у
// наборов аналитик: разделитель кодов БД подставляет интерфейс.
func analyticValueToProto(v ledger.AnalyticValue) *ledgerpb.AnalyticValue {
	return &ledgerpb.AnalyticValue{Id: int64(v.ID), AnalyticId: int64(v.Analytic), Level: v.Level,
		HasChildren: v.HasChildren, ParentId: int64(v.ParentID), Code: string(v.Code), FullCode: v.FullCode, Name: v.Name}
}

// analyticPairs переводит условия или состав набора в доменные пары.
func analyticPairs(items []*ledgerpb.AnalyticSetCondition) []ledger.AnalyticPair {
	return mapSlice(items, func(c *ledgerpb.AnalyticSetCondition) ledger.AnalyticPair {
		return ledger.AnalyticPair{Analytic: ledger.AnalyticID(c.GetAnalyticId()), Value: ledger.AnalyticValueID(c.GetValueId())}
	})
}

// analyticSetToProto переводит набор в сообщение API.
func analyticSetToProto(s ledger.AnalyticSet) *ledgerpb.AnalyticSet {
	return &ledgerpb.AnalyticSet{Id: int64(s.ID), Signature: s.Signature,
		Items: mapSlice(s.Items, func(it ledger.AnalyticSetItem) *ledgerpb.AnalyticSetItem {
			return &ledgerpb.AnalyticSetItem{AnalyticId: int64(it.Analytic), Value: analyticValueToProto(it.Value)}
		})}
}

// analyticSetRefToProto переводит краткие сведения о наборе аналитик проводки или документа в сообщение API.
func analyticSetRefToProto(r ledger.AnalyticSetRef) *ledgerpb.AnalyticSetRef {
	return &ledgerpb.AnalyticSetRef{Id: int64(r.ID), Code: r.Code, Name: r.Name}
}
