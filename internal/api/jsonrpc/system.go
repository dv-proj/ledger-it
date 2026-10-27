// Пакет jsonrpc (api) — адаптеры сгенерированных серверов: proto ↔ домен, маппинг ошибок.
package jsonrpc

import (
	"context"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// SystemSchemaVersion — версия схемы БД до появления миграций (этап 1).
const SystemSchemaVersion = 0

// System реализует ledgerv1.SystemServiceServer.
type System struct {
	clock   shared.Clock
	version string
}

var _ ledgerv1.SystemServiceServer = (*System)(nil)

// NewSystem создаёт адаптер SystemService.
func NewSystem(clock shared.Clock, version string) *System {
	return &System{clock: clock, version: version}
}

// Ping возвращает текущее время сервера.
func (s *System) Ping(context.Context, *ledgerv1.Empty) (*ledgerv1.PingResponse, error) {
	return &ledgerv1.PingResponse{Time: int64(s.clock.Now())}, nil
}

// Version возвращает версии сборки и схемы.
func (s *System) Version(context.Context, *ledgerv1.Empty) (*ledgerv1.VersionResponse, error) {
	return &ledgerv1.VersionResponse{Version: s.version, SchemaVersion: SystemSchemaVersion}, nil
}
