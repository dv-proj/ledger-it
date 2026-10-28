package commands

import (
	"context"
	"errors"
	"io/fs"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/export"
	"github.com/dv-proj/ledger-it/internal/domain/settings"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// ChartImporter — загрузка плана счетов из JSON-файла (domain/chart/README.md, «Chart file»).
type ChartImporter struct {
	uow    app.UnitOfWork
	clock  shared.Clock
	reader export.Reader
}

// NewChartImporter создаёт сценарий: reader — чтение файла импорта.
func NewChartImporter(uow app.UnitOfWork, clock shared.Clock, reader export.Reader) *ChartImporter {
	return &ChartImporter{uow, clock, reader}
}

// Import создаёт счета файла и привязывает системные коды в одной транзакции (всё или ничего).
// БД должна быть инициализирована, а план счетов — пуст (иначе CONFLICT). Возвращает число созданных счетов.
func (c *ChartImporter) Import(ctx context.Context, path string) (int64, error) {
	if err := export.ValidatePath(path, export.FormatJSON, false); err != nil {
		return 0, err
	}
	data, err := c.reader.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return 0, shared.Validation("path", "file does not exist").With("reason", "FILE_MISSING")
	case errors.Is(err, export.ErrFileTooLarge):
		return 0, shared.Validation("path", "file is too large").With("reason", "FILE_TOO_LARGE")
	case err != nil:
		return 0, shared.Validation("path", "file cannot be read: "+err.Error()).With("reason", "READ_FAILED")
	}
	file, err := app.DecodeChartFile(data)
	if err != nil {
		return 0, err
	}
	var n int64
	err = c.uow.Do(ctx, func(ctx context.Context, r app.Repositories) (err error) {
		st, err := app.RequireInit(ctx, r)
		if err != nil {
			return err
		}
		existing, err := r.Accounts().List(ctx, chart.Filter{IncludeClosed: true, IncludeGroups: true})
		if err != nil {
			return err
		}
		if len(existing) > 0 {
			return shared.Conflict("the chart of accounts is not empty: import needs a database without accounts").
				With("accounts", len(existing))
		}
		n, err = c.importFile(ctx, r, st, &file)
		return err
	})
	return n, err
}

// importFile проверяет файл целиком (форма, ссылки, инварианты счетов), затем вставляет счета родитель-первым.
func (c *ChartImporter) importFile(ctx context.Context, r app.Repositories, st *settings.Settings, f *chart.File) (int64, error) {
	bindings, err := r.SystemAccounts().List(ctx)
	if err != nil {
		return 0, err
	}
	known := make([]shared.SystemAccountCode, len(bindings))
	byCode := make(map[shared.SystemAccountCode]chart.SystemBinding, len(bindings))
	for i, b := range bindings {
		known[i], byCode[b.Code] = b.Code, b
	}
	sep := st.Separator()
	if err = f.Validate(sep, known); err != nil {
		return 0, err
	}
	nodes := f.Nodes()
	params, err := c.resolve(ctx, r, nodes)
	if err != nil {
		return 0, err
	}
	// Проход 1 — проверки без записи: форма счёта, база для доходов/расходов/капитала, соответствие системному коду.
	now := c.clock.Now()
	for i, n := range nodes {
		params[i].Separator, params[i].Now = sep, now
		if err = checkNode(st, params[i], n, byCode); err != nil {
			return 0, atPath(err, n.Path)
		}
	}
	return insertNodes(ctx, r, nodes, params)
}

// checkNode проверяет узел файла без записи.
func checkNode(st *settings.Settings, p chart.NewAccountParams, n chart.FileNode,
	byCode map[shared.SystemAccountCode]chart.SystemBinding) error {
	a, err := chart.NewAccount(p)
	if err != nil {
		return err
	}
	if err = baseOnly(st, a); err != nil {
		return err
	}
	if n.Account.SystemCode != "" {
		return a.MatchesSystem(byCode[shared.SystemAccountCode(n.Account.SystemCode)])
	}
	return nil
}

// insertNodes вставляет счета: родители раньше детей, позиция и full_code — по порядку кодов.
func insertNodes(ctx context.Context, r app.Repositories, nodes []chart.FileNode, params []chart.NewAccountParams) (int64, error) {
	tree := chart.NewAccountTree(r.Accounts())
	sys := chart.NewSystemAccounts(r.Accounts(), r.SystemAccounts())
	ids := make([]shared.AccountID, len(nodes))
	for i, n := range nodes {
		p := params[i]
		if n.Parent >= 0 {
			p.ParentID = ids[n.Parent]
		}
		id, err := insertNode(ctx, r, tree, sys, p, n)
		if err != nil {
			return 0, atPath(err, n.Path)
		}
		ids[i] = id
	}
	return int64(len(nodes)), nil
}

// insertNode создаёт счёт узла, вставляет его в дерево и привязывает системный код.
func insertNode(ctx context.Context, r app.Repositories, tree *chart.AccountTree, sys *chart.SystemAccounts,
	p chart.NewAccountParams, n chart.FileNode) (shared.AccountID, error) {
	a, err := chart.NewAccount(p)
	if err != nil {
		return 0, err
	}
	if err = chart.ValidatePurpose(ctx, app.Deps(r), a); err != nil {
		return 0, err
	}
	if err = tree.Insert(ctx, a); err != nil {
		return 0, err
	}
	if n.Account.SystemCode != "" {
		if _, err = sys.Bind(ctx, shared.SystemAccountCode(n.Account.SystemCode), a.ID()); err != nil {
			return 0, err
		}
	}
	return a.ID(), nil
}

// missingRef — не найденный в БД справочный объект.
type missingRef struct {
	Field  string `json:"field"`
	Object string `json:"object"`
	Code   string `json:"code"`
}

// refResolver заменяет коды справочных объектов идентификаторами (с кэшем) и собирает ненайденные.
type refResolver struct {
	ctx     context.Context
	r       app.Repositories
	cache   map[refCacheKey]int64
	missing []missingRef
}

type refCacheKey struct{ object, code string }

// fetch читает идентификатор объекта по коду (0 + NOT_FOUND, если нет).
func (rs *refResolver) fetch(object, code string) (int64, error) {
	switch object {
	case "commodity":
		v, err := rs.r.Commodities().GetByCode(rs.ctx, shared.Code(code))
		if err != nil {
			return 0, err
		}
		return int64(v.Snapshot().ID), nil
	case "warehouse":
		v, err := rs.r.Warehouses().GetByCode(rs.ctx, shared.Code(code))
		if err != nil {
			return 0, err
		}
		return int64(v.Snapshot().ID), nil
	default:
		v, err := rs.r.Counterparties().GetByCode(rs.ctx, shared.Code(code))
		if err != nil {
			return 0, err
		}
		return int64(v.Snapshot().ID), nil
	}
}

// get возвращает идентификатор объекта по коду; пустой код → 0, ненайденный → 0 и запись в missing.
func (rs *refResolver) get(path, field, object, code string) (int64, error) {
	if code == "" {
		return 0, nil
	}
	k := refCacheKey{object, code}
	id, ok := rs.cache[k]
	if !ok {
		var err error
		if id, err = rs.fetch(object, code); err != nil && !shared.IsNotFound(err) {
			return 0, err
		}
		rs.cache[k] = id // 0 = не найден
	}
	if id == 0 {
		rs.missing = append(rs.missing, missingRef{path + "." + field, object, code})
	}
	return id, nil
}

// resolve заменяет коды справочных объектов идентификаторами. Все отсутствующие в БД коды собираются
// в details.missing_refs (одна ошибка VALIDATION, field = первый из них).
func (c *ChartImporter) resolve(ctx context.Context, r app.Repositories, nodes []chart.FileNode) ([]chart.NewAccountParams, error) {
	rs := &refResolver{ctx: ctx, r: r, cache: map[refCacheKey]int64{}}
	params := make([]chart.NewAccountParams, len(nodes))
	for i, n := range nodes {
		p, err := c.resolveNode(ctx, r, rs, n)
		if err != nil {
			return nil, err
		}
		params[i] = p
	}
	if len(rs.missing) > 0 {
		return nil, shared.Validation(rs.missing[0].Field, "referenced dictionary objects not found in the database").
			With("missing_refs", rs.missing)
	}
	return params, nil
}

// resolveNode строит параметры счёта узла, заменяя коды справочников идентификаторами.
func (c *ChartImporter) resolveNode(ctx context.Context, r app.Repositories, rs *refResolver, n chart.FileNode) (chart.NewAccountParams,
	error) {
	a := n.Account
	p := chart.NewAccountParams{Code: shared.Code(a.Code), Name: shared.Name(a.Name), Type: shared.AccountType(a.Type),
		Role: shared.AccountRole(a.Role), IsGroup: a.IsGroup, PurposeKind: shared.PurposeKind(a.PurposeKind),
		IsAuto: a.IsAuto, AutoCode: shared.Code(a.AutoCode), AutoName: shared.Name(a.AutoName),
		OpenedOn: shared.Date(a.OpenedOn), Note: shared.Note(a.Note)}
	var err error
	var id int64
	if id, err = rs.get(n.Path, "commodity_code", "commodity", a.CommodityCode); err != nil {
		return p, err
	}
	p.CommodityID = shared.CommodityID(id)
	if id, err = rs.get(n.Path, "warehouse_code", "warehouse", a.WarehouseCode); err != nil {
		return p, err
	}
	p.WarehouseID = shared.WarehouseID(id)
	if id, err = rs.get(n.Path, "counterparty_code", "counterparty", a.CounterCode); err != nil {
		return p, err
	}
	p.CounterpartyID = shared.CounterpartyID(id)
	if a.PurposeKind != "" {
		var object string
		if object, err = c.purposeObject(ctx, r, a.PurposeKind, n.Path); err != nil {
			return p, err
		}
		if id, err = rs.get(n.Path, "purpose_code", object, a.PurposeCode); err != nil {
			return p, err
		}
		p.PurposeID = shared.PurposeID(id)
	}
	return p, nil
}

// purposeObject возвращает справочник (warehouse/counterparty), на который указывает вид назначения.
func (c *ChartImporter) purposeObject(ctx context.Context, r app.Repositories, kind, path string) (string, error) {
	p, err := r.Purposes().Get(ctx, shared.PurposeKind(kind))
	if err != nil {
		if shared.IsNotFound(err) {
			return "", shared.Validation(path+".purpose_kind", "unknown purpose kind")
		}
		return "", err
	}
	if p.Snapshot().RefTable == shared.RefWarehouses {
		return "warehouse", nil
	}
	return "counterparty", nil
}

// fieldNames — имя поля доменной ошибки → имя поля файла (пусто = сам узел).
var fieldNames = map[string]string{
	"commodity_id": "commodity_code", "warehouse_id": "warehouse_code", "counterparty_id": "counterparty_code",
	"purpose_id": "purpose_code", "account_id": "system_code", "parent_id": "", "id": "",
}

// atPath привязывает доменную ошибку к узлу файла: details.field = путь.поле. Имя ошибки сохраняется.
func atPath(err error, path string) error {
	e, ok := shared.AsError(err)
	if !ok {
		return err
	}
	field, _ := e.Details["field"].(string)
	if mapped, has := fieldNames[field]; has {
		field = mapped
	}
	if field == "" {
		return e.With("field", path)
	}
	return e.With("field", path+"."+field)
}
