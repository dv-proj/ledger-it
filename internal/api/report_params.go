package api

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/protobuf/types/known/structpb"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// reportParamsShell - то, что сервис параметров отчетов требует от оболочки: хранилище параметров открытой БД.
//
//go:generate minimock -i reportParamsShell -o reportparamsshell_mock_test.go -n ReportParamsShellMock -p api
type reportParamsShell interface {
	ReportParams(ctx context.Context, report string) (ledger.ReportParams, error)
	SaveReportParams(ctx context.Context, report string, params ledger.ReportParams) error
}

// ReportParamsService реализует ledgerpb.ReportParamsServiceServer.
type ReportParamsService struct {
	shell reportParamsShell
}

var _ ledgerpb.ReportParamsServiceServer = (*ReportParamsService)(nil)

// NewReportParamsService создает сервис параметров отчетов поверх оболочки.
func NewReportParamsService(sh reportParamsShell) *ReportParamsService {
	return &ReportParamsService{shell: sh}
}

// GetReportParams возвращает сохраненные параметры отчета; нет сохраненных - пустой объект.
func (s *ReportParamsService) GetReportParams(ctx context.Context,
	req *ledgerpb.GetReportParamsRequest) (*ledgerpb.ReportParams, error) {
	if req.GetReport() == "" {
		return nil, invalidParams("empty report id")
	}
	params, err := s.shell.ReportParams(ctx, req.GetReport())
	if err != nil {
		return nil, err
	}
	st, err := structpb.NewStruct(params)
	if err != nil {
		return nil, fmt.Errorf("convert report params %q: %w", req.GetReport(), err)
	}
	return &ledgerpb.ReportParams{Report: req.GetReport(), Params: st}, nil
}

// SaveReportParams заменяет сохраненные параметры отчета; неверные параметры - ошибка "неверные параметры".
func (s *ReportParamsService) SaveReportParams(ctx context.Context,
	req *ledgerpb.ReportParams) (*ledgerpb.SaveReportParamsResult, error) {
	err := s.shell.SaveReportParams(ctx, req.GetReport(), req.GetParams().AsMap())
	if errors.Is(err, ledger.ErrInvalidReportParams) {
		return nil, invalidParams(err.Error())
	}
	if err != nil {
		return nil, err
	}
	return &ledgerpb.SaveReportParamsResult{}, nil
}
