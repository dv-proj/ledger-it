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
	if err = ctx.Err(); err != nil {
		return ChartExportResult{}, err
	}
	if err = writeSink(q.sink, path, data); err != nil {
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
	if _, err = f.Write(data); err != nil {
		f.Abort()
		return shared.ExportWriteFailed(err)
	}
	if err = f.Commit(); err != nil {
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
	cb, err := newChartBuilder(ctx, r, accounts)
	if err != nil {
		return chart.File{}, 0, err
	}
	roots, err := cb.build(cb.children[0])
	if err != nil {
		return chart.File{}, 0, err
	}
	return chart.File{Format: chart.FileFormat, Version: chart.FileVersion, Language: string(st.Language()), Accounts: roots},
		int64(len(accounts)), nil
}

// refKey — ключ кэша кодов справочных объектов.
type refKey struct {
	ref shared.RefTable
	id  int64
}

// chartBuilder строит дерево FileAccount; справочные объекты заменяет их кодами.
type chartBuilder struct {
	ctx      context.Context
	r        app.Repositories
	refOf    map[shared.PurposeKind]shared.RefTable
	sysOf    map[shared.AccountID]shared.SystemAccountCode
	codes    map[refKey]string
	children map[shared.AccountID][]*chart.Account // 0 = корни; порядок братьев = порядок lft
}

func newChartBuilder(ctx context.Context, r app.Repositories, accounts []*chart.Account) (*chartBuilder, error) {
	bindings, err := r.SystemAccounts().List(ctx)
	if err != nil {
		return nil, err
	}
	purposes, err := r.Purposes().List(ctx)
	if err != nil {
		return nil, err
	}
	cb := &chartBuilder{ctx: ctx, r: r, refOf: map[shared.PurposeKind]shared.RefTable{},
		sysOf: map[shared.AccountID]shared.SystemAccountCode{}, codes: map[refKey]string{},
		children: map[shared.AccountID][]*chart.Account{}}
	for _, p := range purposes {
		cb.refOf[p.Kind()] = p.Snapshot().RefTable
	}
	for _, b := range bindings {
		if b.AccountID != 0 {
			cb.sysOf[b.AccountID] = b.Code
		}
	}
	for _, a := range accounts {
		cb.children[a.ParentID()] = append(cb.children[a.ParentID()], a)
	}
	return cb, nil
}

// codeOf возвращает код справочного объекта (пусто для id = 0), кэшируя запросы.
func (cb *chartBuilder) codeOf(ref shared.RefTable, id int64) (string, error) {
	if id == 0 {
		return "", nil
	}
	k := refKey{ref, id}
	if c, ok := cb.codes[k]; ok {
		return c, nil
	}
	s, err := cb.r.Subjects().Subject(cb.ctx, ref, shared.PurposeID(id))
	if err != nil {
		return "", err
	}
	cb.codes[k] = string(s.Code)
	return cb.codes[k], nil
}

// build рекурсивно переводит счета списка (с потомками) в FileAccount.
func (cb *chartBuilder) build(list []*chart.Account) ([]chart.FileAccount, error) {
	res := make([]chart.FileAccount, 0, len(list))
	for _, a := range list {
		fa, err := cb.fileAccount(a.Snapshot())
		if err != nil {
			return nil, err
		}
		res = append(res, fa)
	}
	return res, nil
}

func (cb *chartBuilder) fileAccount(s chart.Snapshot) (chart.FileAccount, error) {
	fa := chart.FileAccount{Code: string(s.Code), Name: string(s.Name), Type: string(s.Type), Role: string(s.Role),
		IsGroup: s.IsGroup, IsAuto: s.IsAuto, OpenedOn: int32(s.OpenedOn), Note: string(s.Note),
		SystemCode: string(cb.sysOf[s.ID]), PurposeKind: string(s.PurposeKind)}
	if s.IsAuto {
		fa.AutoCode, fa.AutoName = string(s.AutoCode), string(s.AutoName)
	}
	var err error
	if fa.CommodityCode, err = cb.codeOf(shared.RefCommodities, int64(s.CommodityID)); err != nil {
		return fa, err
	}
	if fa.WarehouseCode, err = cb.codeOf(shared.RefWarehouses, int64(s.WarehouseID)); err != nil {
		return fa, err
	}
	if fa.CounterCode, err = cb.codeOf(shared.RefCounterparties, int64(s.CounterpartyID)); err != nil {
		return fa, err
	}
	if s.PurposeKind != "" {
		if fa.PurposeCode, err = cb.codeOf(cb.refOf[s.PurposeKind], int64(s.PurposeID)); err != nil {
			return fa, err
		}
	}
	fa.Children, err = cb.build(cb.children[s.ID])
	return fa, err
}
