package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/catalog"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/export"
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/period"
	"github.com/dv-proj/ledger-it/internal/domain/pricing"
	"github.com/dv-proj/ledger-it/internal/domain/settings"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
	"github.com/dv-proj/ledger-it/internal/infra/sqlite/readmodel"
)

// dbtx — то, что нужно репозиториям: соединение внутри транзакции.
type dbtx = readmodel.DB

// UnitOfWork реализует app.UnitOfWork: одна транзакция SQLite на сценарий (одно соединение пула).
type UnitOfWork struct{ db *sql.DB }

var _ app.UnitOfWork = (*UnitOfWork)(nil)

// NewUnitOfWork создаёт UnitOfWork поверх открытой БД.
func NewUnitOfWork(db *sql.DB) *UnitOfWork { return &UnitOfWork{db: db} }

// Do выполняет fn в транзакции BEGIN IMMEDIATE.
func (u *UnitOfWork) Do(ctx context.Context, fn func(ctx context.Context, r app.Repositories) error) error {
	return u.run(ctx, "BEGIN IMMEDIATE", fn)
}

// View выполняет fn в читающей транзакции (BEGIN).
func (u *UnitOfWork) View(ctx context.Context, fn func(ctx context.Context, r app.Repositories) error) error {
	return u.run(ctx, "BEGIN", fn)
}

func (u *UnitOfWork) run(ctx context.Context, begin string, fn func(ctx context.Context, r app.Repositories) error) (err error) {
	conn, err := u.db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("sqlite conn: %w", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, begin); err != nil {
		return mapErr(err)
	}
	done := false
	defer func() { // откат при ошибке, панике или отмене контекста
		if !done {
			_, _ = conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK")
		}
	}()
	if err := fn(ctx, repos{conn}); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return mapErr(err)
	}
	done = true
	return nil
}

// repos — набор репозиториев одной транзакции.
type repos struct{ q dbtx }

var _ app.Repositories = repos{}

func (r repos) Settings() settings.Repository                  { return settingsRepo{r.q} }
func (r repos) Commodities() catalog.CommodityRepository       { return commodityRepo{r.q} }
func (r repos) Warehouses() catalog.WarehouseRepository        { return warehouseRepo{r.q} }
func (r repos) Counterparties() catalog.CounterpartyRepository { return counterpartyRepo{r.q} }
func (r repos) CounterpartyKinds() catalog.CounterpartyKindRepository {
	return counterpartyKindRepo{r.q}
}
func (r repos) Accounts() chart.Repository                    { return accountRepo{r.q} }
func (r repos) Purposes() chart.PurposeRepository             { return purposeRepo{r.q} }
func (r repos) SystemAccounts() chart.SystemAccountRepository { return systemRepo{r.q} }
func (r repos) Subjects() chart.SubjectSource                 { return subjectRepo{r.q} }
func (r repos) Seeder() app.Seeder                            { return seeder{r.q} }
func (r repos) Lookups() app.LookupReader                     { return lookupRepo{r.q} }
func (r repos) Maintenance() app.Maintenance                  { return maintenance{r.q} }
func (r repos) AccountTree() app.AccountTreeReader            { return readmodel.Accounts{DB: r.q} }
func (r repos) Transactions() ledger.Repository               { return txnRepo{r.q} }
func (r repos) Balances() ledger.BalanceReader                { return balanceRepo{r.q} }
func (r repos) Prices() pricing.Repository                    { return priceRepo{r.q} }
func (r repos) Journal() app.JournalReader                    { return readmodel.Journal{DB: r.q} }
func (r repos) Reports() app.ReportReader                     { return readmodel.Reports{DB: r.q} }
func (r repos) Periods() period.Repository                    { return periodRepo{r.q} }

func (r repos) ExportSource(from, to shared.Date) export.Source {
	lookups := lookupRepo{r.q}
	return readmodel.NewExportSource(r.q, func(ctx context.Context, t shared.LookupTable) ([]export.Kind, error) {
		items, err := lookups.List(ctx, t)
		kinds := make([]export.Kind, len(items))
		for i, it := range items {
			kinds[i] = export.Kind{Code: export.KindCode(it.Code), Name: it.Name, SortOrder: it.SortOrder, Extra: it.Extra}
		}
		return kinds, err
	}, from, to)
}

// b2i переводит флаг в 0/1.
func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// nz возвращает NULL для нулевого значения (0 = «не задано»).
func nz[T ~int64 | ~int32](v T) any {
	if v == 0 {
		return nil
	}
	return int64(v)
}

// nzs возвращает NULL для пустой строки.
func nzs[T ~string](v T) any {
	if v == "" {
		return nil
	}
	return string(v)
}
