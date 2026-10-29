package queries

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/catalog"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/settings"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// System — служебные запросы.
type System struct{ uow app.UnitOfWork }

// NewSystem создаёт запросы System.
func NewSystem(uow app.UnitOfWork) *System { return &System{uow} }

// SchemaVersion возвращает PRAGMA user_version.
func (s *System) SchemaVersion(ctx context.Context) (int, error) {
	var v int
	err := s.uow.View(ctx, func(ctx context.Context, r app.Repositories) (err error) {
		v, err = r.Maintenance().SchemaVersion(ctx)
		return err
	})
	return v, err
}

// ListKinds возвращает строки справочной таблицы (доступно до инициализации).
func (s *System) ListKinds(ctx context.Context, t shared.LookupTable) ([]app.KindItem, error) {
	if !shared.IsLookupTable(t) {
		return nil, shared.Validation("table", "unknown dictionary table "+string(t)).Reason("UNKNOWN_VALUE").With("value", string(t))
	}
	var res []app.KindItem
	err := s.uow.View(ctx, func(ctx context.Context, r app.Repositories) (err error) {
		res, err = r.Lookups().List(ctx, t)
		return err
	})
	return res, err
}

// CheckIntegrity проверяет целостность: дерево счетов (nested sets, full_code) и SQL-проверки.
func (s *System) CheckIntegrity(ctx context.Context) ([]app.IntegrityIssue, error) {
	var res []app.IntegrityIssue
	err := s.uow.View(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		tree, err := chart.NewAccountTree(r.Accounts()).Check(ctx)
		if err != nil {
			return err
		}
		for _, t := range tree {
			res = append(res, app.IntegrityIssue{Code: app.IssueTreeInvariant, Message: t.Message, AccountID: t.AccountID})
		}
		sqlIssues, err := r.Maintenance().Integrity(ctx)
		res = append(res, sqlIssues...)
		return err
	})
	return res, err
}

// Settings — запросы настроек и шаблонов.
type Settings struct{ uow app.UnitOfWork }

// NewSettings создаёт запросы Settings.
func NewSettings(uow app.UnitOfWork) *Settings { return &Settings{uow} }

// List возвращает все настройки (доступно до инициализации).
func (s *Settings) List(ctx context.Context) ([]settings.Entry, error) {
	var res []settings.Entry
	err := s.uow.View(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := r.Settings().Load(ctx)
		if err == nil {
			res = st.Entries()
		}
		return err
	})
	return res, err
}

// Get возвращает настройку по ключу (доступно до инициализации).
func (s *Settings) Get(ctx context.Context, key shared.SettingKey) (settings.Entry, error) {
	var res settings.Entry
	err := s.uow.View(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := r.Settings().Load(ctx)
		if err != nil {
			return err
		}
		res, err = st.Get(key)
		return err
	})
	return res, err
}

// ListAccountTemplates возвращает виды назначения с шаблонами.
func (s *Settings) ListAccountTemplates(ctx context.Context) ([]*chart.Purpose, error) {
	var res []*chart.Purpose
	err := s.uow.View(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		var err error
		res, err = r.Purposes().List(ctx)
		return err
	})
	return res, err
}

// PreviewAccountCode показывает результат шаблонов без создания счетов.
func (s *Settings) PreviewAccountCode(ctx context.Context, k shared.PurposeKind, id shared.PurposeID,
	c shared.CommodityID) (chart.Preview, error) {
	var res chart.Preview
	err := s.uow.View(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := app.RequireInit(ctx, r)
		if err != nil {
			return err
		}
		res, err = chart.PreviewFor(ctx, app.Deps(r), k, id, c, st.Separator())
		return err
	})
	return res, err
}

// Catalog — запросы справочников.
type Catalog struct{ uow app.UnitOfWork }

// NewCatalog создаёт запросы справочников.
func NewCatalog(uow app.UnitOfWork) *Catalog { return &Catalog{uow} }

func view[T any](ctx context.Context, uow app.UnitOfWork, f func(ctx context.Context, r app.Repositories) (T, error)) (T, error) {
	var res T
	err := uow.View(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		var err error
		res, err = f(ctx, r)
		return err
	})
	return res, err
}

// need проверяет, что задан id или code.
func need(id int64, code string) error {
	if id == 0 && code == "" {
		return shared.Validation("id", "id or code is required").Reason("ID_OR_CODE_REQUIRED")
	}
	return nil
}

// GetCommodity ищет единицу учёта по id или code.
func (c *Catalog) GetCommodity(ctx context.Context, id shared.CommodityID, code shared.Code) (catalog.CommoditySnapshot, error) {
	if err := need(int64(id), string(code)); err != nil {
		return catalog.CommoditySnapshot{}, err
	}
	return view(ctx, c.uow, func(ctx context.Context, r app.Repositories) (catalog.CommoditySnapshot, error) {
		var m *catalog.Commodity
		var err error
		if id != 0 {
			m, err = r.Commodities().Get(ctx, id)
		} else {
			m, err = r.Commodities().GetByCode(ctx, code)
		}
		if err != nil {
			return catalog.CommoditySnapshot{}, err
		}
		return m.Snapshot(), nil
	})
}

// ListCommodities возвращает единицы учёта по фильтру.
func (c *Catalog) ListCommodities(ctx context.Context, f catalog.CommodityFilter) ([]catalog.CommoditySnapshot, error) {
	return view(ctx, c.uow, func(ctx context.Context, r app.Repositories) ([]catalog.CommoditySnapshot, error) {
		ms, err := r.Commodities().List(ctx, f)
		res := make([]catalog.CommoditySnapshot, len(ms))
		for i, m := range ms {
			res[i] = m.Snapshot()
		}
		return res, err
	})
}

// GetWarehouse ищет склад по id или code.
func (c *Catalog) GetWarehouse(ctx context.Context, id shared.WarehouseID, code shared.Code) (catalog.WarehouseSnapshot, error) {
	if err := need(int64(id), string(code)); err != nil {
		return catalog.WarehouseSnapshot{}, err
	}
	return view(ctx, c.uow, func(ctx context.Context, r app.Repositories) (catalog.WarehouseSnapshot, error) {
		var w *catalog.Warehouse
		var err error
		if id != 0 {
			w, err = r.Warehouses().Get(ctx, id)
		} else {
			w, err = r.Warehouses().GetByCode(ctx, code)
		}
		if err != nil {
			return catalog.WarehouseSnapshot{}, err
		}
		return w.Snapshot(), nil
	})
}

// ListWarehouses возвращает склады по фильтру.
func (c *Catalog) ListWarehouses(ctx context.Context, f catalog.WarehouseFilter) ([]catalog.WarehouseSnapshot, error) {
	return view(ctx, c.uow, func(ctx context.Context, r app.Repositories) ([]catalog.WarehouseSnapshot, error) {
		ws, err := r.Warehouses().List(ctx, f)
		res := make([]catalog.WarehouseSnapshot, len(ws))
		for i, w := range ws {
			res[i] = w.Snapshot()
		}
		return res, err
	})
}

// GetCounterparty ищет контрагента по id или code.
func (c *Catalog) GetCounterparty(ctx context.Context, id shared.CounterpartyID, code shared.Code) (catalog.CounterpartySnapshot, error) {
	if err := need(int64(id), string(code)); err != nil {
		return catalog.CounterpartySnapshot{}, err
	}
	return view(ctx, c.uow, func(ctx context.Context, r app.Repositories) (catalog.CounterpartySnapshot, error) {
		var cp *catalog.Counterparty
		var err error
		if id != 0 {
			cp, err = r.Counterparties().Get(ctx, id)
		} else {
			cp, err = r.Counterparties().GetByCode(ctx, code)
		}
		if err != nil {
			return catalog.CounterpartySnapshot{}, err
		}
		return cp.Snapshot(), nil
	})
}

// ListCounterparties возвращает контрагентов по фильтру.
func (c *Catalog) ListCounterparties(ctx context.Context, f catalog.CounterpartyFilter) ([]catalog.CounterpartySnapshot, error) {
	return view(ctx, c.uow, func(ctx context.Context, r app.Repositories) ([]catalog.CounterpartySnapshot, error) {
		cs, err := r.Counterparties().List(ctx, f)
		res := make([]catalog.CounterpartySnapshot, len(cs))
		for i, cp := range cs {
			res[i] = cp.Snapshot()
		}
		return res, err
	})
}

// Accounts — запросы плана счетов.
type Accounts struct{ uow app.UnitOfWork }

// NewAccounts создаёт запросы плана счетов.
func NewAccounts(uow app.UnitOfWork) *Accounts { return &Accounts{uow} }

func accountView(ctx context.Context, r app.Repositories, find func(sep shared.Separator) (*chart.Account, error)) (app.AccountView,
	error) {
	st, err := r.Settings().Load(ctx)
	if err != nil {
		return app.AccountView{}, err
	}
	a, err := find(st.Separator())
	if err != nil {
		return app.AccountView{}, err
	}
	return app.ViewOf(a, st.Separator()), nil
}

// Get возвращает счёт по id.
func (q *Accounts) Get(ctx context.Context, id shared.AccountID) (app.AccountView, error) {
	return view(ctx, q.uow, func(ctx context.Context, r app.Repositories) (app.AccountView, error) {
		return accountView(ctx, r, func(shared.Separator) (*chart.Account, error) { return r.Accounts().Get(ctx, id) })
	})
}

// GetByFullCode ищет счёт по хранимому или отображаемому полному коду.
func (q *Accounts) GetByFullCode(ctx context.Context, code string) (app.AccountView, error) {
	return view(ctx, q.uow, func(ctx context.Context, r app.Repositories) (app.AccountView, error) {
		return accountView(ctx, r, func(sep shared.Separator) (*chart.Account, error) {
			full, err := shared.ParseDisplayCode(code, sep)
			if err != nil {
				return nil, err
			}
			return r.Accounts().GetByFullCode(ctx, full)
		})
	})
}

// FindByPurpose возвращает группу с заданным назначением.
func (q *Accounts) FindByPurpose(ctx context.Context, k shared.PurposeKind, id shared.PurposeID) (app.AccountView, error) {
	return view(ctx, q.uow, func(ctx context.Context, r app.Repositories) (app.AccountView, error) {
		return accountView(ctx, r, func(shared.Separator) (*chart.Account, error) { return r.Accounts().FindByPurpose(ctx, k, id) })
	})
}

// List возвращает счета по фильтру в порядке lft.
func (q *Accounts) List(ctx context.Context, f chart.Filter) ([]app.AccountView, error) {
	return view(ctx, q.uow, func(ctx context.Context, r app.Repositories) ([]app.AccountView, error) {
		st, err := r.Settings().Load(ctx)
		if err != nil {
			return nil, err
		}
		as, err := r.Accounts().List(ctx, f)
		res := make([]app.AccountView, len(as))
		for i, a := range as {
			res[i] = app.ViewOf(a, st.Separator())
		}
		return res, err
	})
}

// TreeNode — узел дерева счетов с агрегированными остатками.
type TreeNode struct {
	Account    app.AccountView
	Qty        shared.Quantity
	QtyDefined bool
	Value      shared.Amount
}

// Tree возвращает поддерево по lft.
func (q *Accounts) Tree(ctx context.Context, root shared.AccountID, maxDepth int) ([]TreeNode, error) {
	return view(ctx, q.uow, func(ctx context.Context, r app.Repositories) ([]TreeNode, error) {
		st, err := r.Settings().Load(ctx)
		if err != nil {
			return nil, err
		}
		rows, err := r.AccountTree().Tree(ctx, root, maxDepth)
		res := make([]TreeNode, len(rows))
		for i, row := range rows {
			res[i] = TreeNode{app.AccountView{Snapshot: row.Account, DisplayCode: row.Account.FullCode.Display(st.Separator())},
				row.Qty, row.QtyDefined, row.Value}
		}
		return res, err
	})
}

// ListSystem возвращает системные коды с привязкой.
func (q *Accounts) ListSystem(ctx context.Context) ([]chart.SystemBinding, error) {
	return view(ctx, q.uow, func(ctx context.Context, r app.Repositories) ([]chart.SystemBinding, error) {
		return r.SystemAccounts().List(ctx)
	})
}

// ListCounterpartyKinds возвращает виды контрагентов по алфавиту наименования.
func (c *Catalog) ListCounterpartyKinds(ctx context.Context) ([]catalog.CounterpartyKindSnapshot, error) {
	return view(ctx, c.uow, func(ctx context.Context, r app.Repositories) ([]catalog.CounterpartyKindSnapshot, error) {
		ks, err := r.CounterpartyKinds().List(ctx)
		res := make([]catalog.CounterpartyKindSnapshot, len(ks))
		for i, k := range ks {
			res[i] = k.Snapshot()
		}
		return res, err
	})
}
