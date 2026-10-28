// Package jsonrpc (api) — адаптеры сгенерированных серверов: proto ↔ домен, маппинг ошибок.
package jsonrpc

import (
	"context"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/app/commands"
	"github.com/dv-proj/ledger-it/internal/app/queries"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// System реализует ledgerv1.SystemServiceServer.
type System struct {
	clock   shared.Clock
	version string
	cmd     *commands.System
	qry     *queries.System
}

var _ ledgerv1.SystemServiceServer = (*System)(nil)

// NewSystem создаёт адаптер SystemService.
func NewSystem(clock shared.Clock, version string, cmd *commands.System, qry *queries.System) *System {
	return &System{clock: clock, version: version, cmd: cmd, qry: qry}
}

// Ping возвращает текущее время сервера.
func (s *System) Ping(context.Context, *ledgerv1.Empty) (*ledgerv1.PingResponse, error) {
	return &ledgerv1.PingResponse{Time: int64(s.clock.Now())}, nil
}

// Version возвращает версии сборки и схемы.
func (s *System) Version(ctx context.Context, _ *ledgerv1.Empty) (*ledgerv1.VersionResponse, error) {
	v, err := s.qry.SchemaVersion(ctx)
	return call(v, err, func(v int) *ledgerv1.VersionResponse {
		return &ledgerv1.VersionResponse{Version: s.version, SchemaVersion: int32(v)} //nolint:gosec // версия схемы мала
	})
}

// Init выполняет однократную инициализацию.
func (s *System) Init(ctx context.Context, req *ledgerv1.InitRequest) (*ledgerv1.SettingsListResponse, error) {
	code, err := codeOf(req.GetBaseCode())
	if err != nil {
		return nil, mapErr(err)
	}
	scale, err := scaleOf(req.GetBaseScale())
	if err != nil {
		return nil, mapErr(err)
	}
	cmd := commands.InitCmd{BaseCode: code, BaseName: shared.Name(req.GetBaseName()), BaseUnit: shared.Unit(req.GetBaseUnit()),
		BaseScale: scale, Separator: shared.Separator(req.GetAccountSeparator()), CreateDefaultChart: req.GetCreateDefaultChart(),
		Language:   shared.DataLanguage(req.GetLanguage()),
		DateFormat: shared.SettingValue(req.GetDateFormat()), TimeFormat: shared.SettingValue(req.GetTimeFormat())}
	if cmd.BaseName == "" {
		return nil, mapErr(shared.Validation("base_name", "base_name is required").Reason("REQUIRED"))
	}
	st, err := s.cmd.Init(ctx, cmd)
	if err != nil {
		return nil, mapErr(err)
	}
	return settingsList(st.Entries()), nil
}

// RecalculateBalances пересчитывает остатки счетов из проводок.
func (s *System) RecalculateBalances(ctx context.Context, req *ledgerv1.RecalculateRequest) (*ledgerv1.RecalculateResponse, error) {
	ids, err := idList("account_ids", req.GetAccountIds())
	if err != nil {
		return nil, mapErr(err)
	}
	fixes, err := s.cmd.RecalculateBalances(ctx, ids)
	return call(fixes, err, func(fs []app.BalanceFix) *ledgerv1.RecalculateResponse {
		return &ledgerv1.RecalculateResponse{Fixed: mapSlice(fs, func(f app.BalanceFix) *ledgerv1.BalanceFix {
			return &ledgerv1.BalanceFix{AccountId: int64(f.AccountID), OldQty: int64(f.OldQty), NewQty: int64(f.NewQty),
				OldValue: int64(f.OldValue), NewValue: int64(f.NewValue)}
		})}
	})
}

// CheckIntegrity проверяет целостность данных.
func (s *System) CheckIntegrity(ctx context.Context, _ *ledgerv1.Empty) (*ledgerv1.IntegrityResponse, error) {
	issues, err := s.qry.CheckIntegrity(ctx)
	return call(issues, err, func(is []app.IntegrityIssue) *ledgerv1.IntegrityResponse {
		return &ledgerv1.IntegrityResponse{Issues: mapSlice(is, func(i app.IntegrityIssue) *ledgerv1.IntegrityIssue {
			return &ledgerv1.IntegrityIssue{Code: string(i.Code), Message: i.Message, TxnId: int64(i.TxnID), AccountId: int64(i.AccountID)}
		})}
	})
}

// RebuildTree пересчитывает nested sets и full_code плана счетов.
func (s *System) RebuildTree(ctx context.Context, _ *ledgerv1.Empty) (*ledgerv1.RebuildTreeResponse, error) {
	n, err := s.cmd.RebuildTree(ctx)
	return call(n, err, func(n int) *ledgerv1.RebuildTreeResponse {
		return &ledgerv1.RebuildTreeResponse{Changed: int32(n)} //nolint:gosec // число узлов мало
	})
}
