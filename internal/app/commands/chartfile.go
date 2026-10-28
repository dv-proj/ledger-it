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
	err = c.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := app.RequireInit(ctx, r)
		if err != nil {
			return err
		}
		existing, err := r.Accounts().List(ctx, chart.Filter{IncludeClosed: true, IncludeGroups: true})
		if err != nil {
			return err
		}
		if len(existing) > 0 {
			return shared.Conflict("the chart of accounts is not empty: import needs a database without accounts").With("accounts", len(existing))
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
	if err := f.Validate(sep, known); err != nil {
		return 0, err
	}
	nodes := f.Nodes()
	params, err := c.resolve(ctx, r, nodes)
	if err != nil {
		return 0, err
	}
	now := c.clock.Now()
	// Проход 1 — проверки без записи: форма счёта, база для доходов/расходов/капитала, соответствие системному коду.
	for i, n := range nodes {
		params[i].Separator, params[i].Now = sep, now
		a, err := chart.NewAccount(params[i])
		if err == nil {
			err = baseOnly(st, a)
		}
		if err == nil && n.Account.SystemCode != "" {
			err = a.MatchesSystem(byCode[shared.SystemAccountCode(n.Account.SystemCode)])
		}
		if err != nil {
			return 0, atPath(err, n.Path)
		}
	}
	// Проход 2 — вставка: родители раньше детей, позиция и full_code — по порядку кодов.
	tree := chart.NewAccountTree(r.Accounts())
	sys := chart.NewSystemAccounts(r.Accounts(), r.SystemAccounts())
	ids := make([]shared.AccountID, len(nodes))
	for i, n := range nodes {
		p := params[i]
		if n.Parent >= 0 {
			p.ParentID = ids[n.Parent]
		}
		a, err := chart.NewAccount(p)
		if err == nil {
			err = chart.ValidatePurpose(ctx, app.Deps(r), a)
		}
		if err == nil {
			err = tree.Insert(ctx, a)
		}
		if err == nil && n.Account.SystemCode != "" {
			_, err = sys.Bind(ctx, shared.SystemAccountCode(n.Account.SystemCode), a.ID())
		}
		if err != nil {
			return 0, atPath(err, n.Path)
		}
		ids[i] = a.ID()
	}
	return int64(len(nodes)), nil
}

// missingRef — не найденный в БД справочный объект.
type missingRef struct {
	Field  string `json:"field"`
	Object string `json:"object"`
	Code   string `json:"code"`
}

// resolve заменяет коды справочных объектов идентификаторами. Все отсутствующие в БД коды собираются
// в details.missing_refs (одна ошибка VALIDATION, field = первый из них).
func (c *ChartImporter) resolve(ctx context.Context, r app.Repositories, nodes []chart.FileNode) ([]chart.NewAccountParams, error) {
	type key struct{ object, code string }
	cache := map[key]int64{}
	var missing []missingRef
	lookup := func(path, field, object, code string, get func() (int64, error)) (int64, error) {
		if code == "" {
			return 0, nil
		}
		k := key{object, code}
		id, ok := cache[k]
		if !ok {
			var err error
			if id, err = get(); err != nil && !shared.IsNotFound(err) {
				return 0, err
			}
			cache[k] = id // 0 = не найден
		}
		if id == 0 {
			missing = append(missing, missingRef{path + "." + field, object, code})
		}
		return id, nil
	}
	getters := map[string]func(code string) func() (int64, error){
		"commodity": func(code string) func() (int64, error) {
			return func() (int64, error) {
				v, err := r.Commodities().GetByCode(ctx, shared.Code(code))
				if err != nil {
					return 0, err
				}
				return int64(v.Snapshot().ID), nil
			}
		},
		"warehouse": func(code string) func() (int64, error) {
			return func() (int64, error) {
				v, err := r.Warehouses().GetByCode(ctx, shared.Code(code))
				if err != nil {
					return 0, err
				}
				return int64(v.Snapshot().ID), nil
			}
		},
		"counterparty": func(code string) func() (int64, error) {
			return func() (int64, error) {
				v, err := r.Counterparties().GetByCode(ctx, shared.Code(code))
				if err != nil {
					return 0, err
				}
				return int64(v.Snapshot().ID), nil
			}
		},
	}
	get := func(path, field, object, code string) (int64, error) {
		return lookup(path, field, object, code, getters[object](code))
	}

	params := make([]chart.NewAccountParams, len(nodes))
	for i, n := range nodes {
		a := n.Account
		p := chart.NewAccountParams{Code: shared.Code(a.Code), Name: shared.Name(a.Name), Type: shared.AccountType(a.Type),
			Role: shared.AccountRole(a.Role), IsGroup: a.IsGroup, PurposeKind: shared.PurposeKind(a.PurposeKind),
			IsAuto: a.IsAuto, AutoCode: shared.Code(a.AutoCode), AutoName: shared.Name(a.AutoName),
			OpenedOn: shared.Date(a.OpenedOn), Note: shared.Note(a.Note)}
		var err error
		var id int64
		if id, err = get(n.Path, "commodity_code", "commodity", a.CommodityCode); err != nil {
			return nil, err
		}
		p.CommodityID = shared.CommodityID(id)
		if id, err = get(n.Path, "warehouse_code", "warehouse", a.WarehouseCode); err != nil {
			return nil, err
		}
		p.WarehouseID = shared.WarehouseID(id)
		if id, err = get(n.Path, "counterparty_code", "counterparty", a.CounterCode); err != nil {
			return nil, err
		}
		p.CounterpartyID = shared.CounterpartyID(id)
		if a.PurposeKind != "" {
			object, err := c.purposeObject(ctx, r, a.PurposeKind, n.Path)
			if err != nil {
				return nil, err
			}
			if id, err = get(n.Path, "purpose_code", object, a.PurposeCode); err != nil {
				return nil, err
			}
			p.PurposeID = shared.PurposeID(id)
		}
		params[i] = p
	}
	if len(missing) > 0 {
		return nil, shared.Validation(missing[0].Field, "referenced dictionary objects not found in the database").With("missing_refs", missing)
	}
	return params, nil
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
	if mapped, ok := fieldNames[field]; ok {
		field = mapped
	}
	if field == "" {
		return e.With("field", path)
	}
	return e.With("field", path+"."+field)
}
