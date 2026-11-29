package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ReportParams возвращает сохраненные параметры отчета report открытой БД; нет сохраненных - пустой набор.
func (s *Service) ReportParams(ctx context.Context, report string) (ledger.ReportParams, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	var raw string
	err := db.QueryRowContext(ctx, `SELECT params FROM report_params WHERE report = ?`, report).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return ledger.ReportParams{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read report params %q: %w", report, err)
	}
	params := ledger.ReportParams{}
	if err = json.Unmarshal([]byte(raw), &params); err != nil {
		return nil, fmt.Errorf("decode report params %q: %w", report, err)
	}
	return params, nil
}

// SaveReportParams заменяет сохраненные параметры отчета report открытой БД. Параметры проверяются
// ledger.ValidateReportParams; при ошибке ничего не сохраняется.
func (s *Service) SaveReportParams(ctx context.Context, report string, params ledger.ReportParams) error {
	db := s.DB()
	if db == nil {
		return ErrNoDatabase
	}
	if err := ledger.ValidateReportParams(report, params); err != nil {
		return err
	}
	if params == nil {
		params = ledger.ReportParams{}
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("encode report params %q: %w", report, err)
	}
	if _, err = db.ExecContext(ctx,
		`INSERT INTO report_params (report, params) VALUES (?, ?)
		 ON CONFLICT (report) DO UPDATE SET params = excluded.params`, report, string(raw)); err != nil {
		return fmt.Errorf("save report params %q: %w", report, err)
	}
	return nil
}
