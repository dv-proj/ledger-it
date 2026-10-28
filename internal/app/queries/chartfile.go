package queries

import (
	"context"
	"errors"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/export"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// ChartExporter — запрос выгрузки плана счетов в JSON-файл.
type ChartExporter struct {
	uow  app.UnitOfWork
	sink export.Sink
}

// NewChartExporter создаёт запрос: sink — приёмник файла.
func NewChartExporter(uow app.UnitOfWork, sink export.Sink) *ChartExporter {
	return &ChartExporter{uow: uow, sink: sink}
}

// ChartExportResult — итог выгрузки плана счетов.
type ChartExportResult struct {
	Path         string
	Accounts     int64
	BytesWritten int64
}

// Export читает план счетов в одной read-транзакции и атомарно пишет его в path (Sink: Commit при успехе).
func (q *ChartExporter) Export(ctx context.Context, path string) (ChartExportResult, error) {
	if err := export.ValidatePath(path, export.FormatJSON, false); err != nil {
		return ChartExportResult{}, err
	}
	var file chart.File
	var n int64
	err := q.uow.View(ctx, func(ctx context.Context, r app.Repositories) (err error) {
		file, n, err = buildChartFile(ctx, r)
		return err
	})
	if err != nil {
		return ChartExportResult{}, err
	}
	data, err := app.EncodeChartFile(file)
	if err != nil {
		return ChartExportResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return ChartExportResult{}, err
	}
	if err := writeSink(q.sink, path, data); err != nil {
		return ChartExportResult{}, err
	}
	return ChartExportResult{Path: path, Accounts: n, BytesWritten: int64(len(data))}, nil
}

// writeSink атомарно записывает data в path через Sink.
func writeSink(sink export.Sink, path string, data []byte) error {
	f, err := sink.Create(path)
	if err != nil {
		if errors.Is(err, export.ErrDirMissing) {
			return shared.Validation("path", "directory does not exist").With("reason", "DIR_MISSING")
		}
		return shared.ExportWriteFailed(err)
	}
	if _, err := f.Write(data); err != nil {
		f.Abort()
		return shared.ExportWriteFailed(err)
	}
	if err := f.Commit(); err != nil {
		f.Abort()
		return shared.ExportWriteFailed(err)
	}
	return nil
}

// buildChartFile собирает модель файла: счета в порядке lft, дерево по parent_id, справочные объекты — кодами.
func buildChartFile(ctx context.Context, r app.Repositories) (chart.File, int64, error) {
	st, err := app.RequireInit(ctx, r)
	if err != nil {
		return chart.File{}, 0, err
	}
	accounts, err := r.Accounts().List(ctx, chart.Filter{IncludeClosed: true, IncludeGroups: true})
	if err != nil {
		return chart.File{}, 0, err
	}
	bindings, err := r.SystemAccounts().List(ctx)
	if err != nil {
		return chart.File{}, 0, err
	}
	purposes, err := r.Purposes().List(ctx)
	if err != nil {
		return chart.File{}, 0, err
	}
	refOf := map[shared.PurposeKind]shared.RefTable{}
	for _, p := range purposes {
		refOf[p.Kind()] = p.Snapshot().RefTable
	}
	sysOf := map[shared.AccountID]shared.SystemAccountCode{}
	for _, b := range bindings {
		if b.AccountID != 0 {
			sysOf[b.AccountID] = b.Code
		}
	}
	type refKey struct {
		ref shared.RefTable
		id  int64
	}
	codes := map[refKey]string{}
	codeOf := func(ref shared.RefTable, id int64) (string, error) {
		if id == 0 {
			return "", nil
		}
		k := refKey{ref, id}
		if c, ok := codes[k]; ok {
			return c, nil
		}
		s, err := r.Subjects().Subject(ctx, ref, shared.PurposeID(id))
		if err != nil {
			return "", err
		}
		codes[k] = string(s.Code)
		return codes[k], nil
	}

	children := map[shared.AccountID][]*chart.Account{} // 0 = корни; порядок братьев = порядок lft
	for _, a := range accounts {
		children[a.ParentID()] = append(children[a.ParentID()], a)
	}
	var build func(list []*chart.Account) ([]chart.FileAccount, error)
	build = func(list []*chart.Account) ([]chart.FileAccount, error) {
		res := make([]chart.FileAccount, 0, len(list))
		for _, a := range list {
			s := a.Snapshot()
			fa := chart.FileAccount{Code: string(s.Code), Name: string(s.Name), Type: string(s.Type), Role: string(s.Role),
				IsGroup: s.IsGroup, IsAuto: s.IsAuto, OpenedOn: int32(s.OpenedOn), Note: string(s.Note),
				SystemCode: string(sysOf[s.ID]), PurposeKind: string(s.PurposeKind)}
			if s.IsAuto {
				fa.AutoCode, fa.AutoName = string(s.AutoCode), string(s.AutoName)
			}
			var err error
			if fa.CommodityCode, err = codeOf(shared.RefCommodities, int64(s.CommodityID)); err != nil {
				return nil, err
			}
			if fa.WarehouseCode, err = codeOf(shared.RefWarehouses, int64(s.WarehouseID)); err != nil {
				return nil, err
			}
			if fa.CounterCode, err = codeOf(shared.RefCounterparties, int64(s.CounterpartyID)); err != nil {
				return nil, err
			}
			if s.PurposeKind != "" {
				if fa.PurposeCode, err = codeOf(refOf[s.PurposeKind], int64(s.PurposeID)); err != nil {
					return nil, err
				}
			}
			if fa.Children, err = build(children[s.ID]); err != nil {
				return nil, err
			}
			res = append(res, fa)
		}
		return res, nil
	}
	roots, err := build(children[0])
	if err != nil {
		return chart.File{}, 0, err
	}
	return chart.File{Format: chart.FileFormat, Version: chart.FileVersion, Language: string(st.Language()), Accounts: roots},
		int64(len(accounts)), nil
}
