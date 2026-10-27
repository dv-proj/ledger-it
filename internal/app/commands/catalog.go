package commands

import (
	"context"
	"strings"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/catalog"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Catalog — сценарии справочников: единицы учёта, склады, контрагенты.
type Catalog struct {
	uow   app.UnitOfWork
	clock shared.Clock
}

// NewCatalog создаёт сценарии справочников.
func NewCatalog(uow app.UnitOfWork, clock shared.Clock) *Catalog { return &Catalog{uow, clock} }

// regenerate пересчитывает автосчета после смены кода/имени объекта.
func (c *Catalog) regenerate(ctx context.Context, r app.Repositories, sep shared.Separator, ref shared.RefTable, id int64) ([]chart.Regenerated, error) {
	return chart.NewAutoAccounts(app.Deps(r), sep, c.clock.Now()).Regenerate(ctx, ref, shared.PurposeID(id))
}

// CreateCommodity создаёт единицу учёта.
func (c *Catalog) CreateCommodity(ctx context.Context, p catalog.NewCommodityParams) (catalog.CommoditySnapshot, error) {
	var res catalog.CommoditySnapshot
	err := c.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		p.Now = c.clock.Now()
		m, err := catalog.NewCommodity(p)
		if err != nil {
			return err
		}
		id, err := r.Commodities().Insert(ctx, m)
		if err != nil {
			return err
		}
		m.SetID(id)
		res = m.Snapshot()
		return nil
	})
	return res, err
}

// UpdateCommodity меняет единицу учёта и пересчитывает зависящие автосчета.
func (c *Catalog) UpdateCommodity(ctx context.Context, id shared.CommodityID, p catalog.CommodityPatch) (catalog.CommoditySnapshot, []chart.Regenerated, error) {
	var res catalog.CommoditySnapshot
	var regen []chart.Regenerated
	err := c.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := app.RequireInit(ctx, r)
		if err != nil {
			return err
		}
		m, err := r.Commodities().Get(ctx, id)
		if err != nil {
			return err
		}
		inUse := false
		if p.Scale != nil && *p.Scale != m.Snapshot().Scale {
			if inUse, err = r.Commodities().InUse(ctx, id); err != nil {
				return err
			}
		}
		renamed, err := m.Update(p, inUse, c.clock.Now())
		if err != nil {
			return err
		}
		if err := r.Commodities().Save(ctx, m); err != nil {
			return err
		}
		if renamed {
			if regen, err = c.regenerate(ctx, r, st.Separator(), shared.RefCommodities, int64(id)); err != nil {
				return err
			}
		}
		res = m.Snapshot()
		return nil
	})
	return res, regen, err
}

// CreateWarehouse создаёт склад.
func (c *Catalog) CreateWarehouse(ctx context.Context, code shared.Code, name shared.Name, note shared.Note) (catalog.WarehouseSnapshot, error) {
	var res catalog.WarehouseSnapshot
	err := c.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		w, err := catalog.NewWarehouse(code, name, note, c.clock.Now())
		if err != nil {
			return err
		}
		id, err := r.Warehouses().Insert(ctx, w)
		if err != nil {
			return err
		}
		w.SetID(id)
		res = w.Snapshot()
		return nil
	})
	return res, err
}

// UpdateWarehouse меняет склад и пересчитывает зависящие автосчета.
func (c *Catalog) UpdateWarehouse(ctx context.Context, id shared.WarehouseID, p catalog.WarehousePatch) (catalog.WarehouseSnapshot, []chart.Regenerated, error) {
	var res catalog.WarehouseSnapshot
	var regen []chart.Regenerated
	err := c.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := app.RequireInit(ctx, r)
		if err != nil {
			return err
		}
		w, err := r.Warehouses().Get(ctx, id)
		if err != nil {
			return err
		}
		renamed, err := w.Update(p, c.clock.Now())
		if err != nil {
			return err
		}
		if err := r.Warehouses().Save(ctx, w); err != nil {
			return err
		}
		if renamed {
			if regen, err = c.regenerate(ctx, r, st.Separator(), shared.RefWarehouses, int64(id)); err != nil {
				return err
			}
		}
		res = w.Snapshot()
		return nil
	})
	return res, regen, err
}

// CreateCounterparty создаёт контрагента.
func (c *Catalog) CreateCounterparty(ctx context.Context, code shared.Code, name shared.Name, kind shared.CounterpartyKind, note shared.Note) (catalog.CounterpartySnapshot, error) {
	var res catalog.CounterpartySnapshot
	err := c.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		cp, err := catalog.NewCounterparty(code, name, kind, note, c.clock.Now())
		if err != nil {
			return err
		}
		id, err := r.Counterparties().Insert(ctx, cp)
		if err != nil {
			return err
		}
		cp.SetID(id)
		res = cp.Snapshot()
		return nil
	})
	return res, err
}

// UpdateCounterparty меняет контрагента и пересчитывает зависящие автосчета.
func (c *Catalog) UpdateCounterparty(ctx context.Context, id shared.CounterpartyID, p catalog.CounterpartyPatch) (catalog.CounterpartySnapshot, []chart.Regenerated, error) {
	var res catalog.CounterpartySnapshot
	var regen []chart.Regenerated
	err := c.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := app.RequireInit(ctx, r)
		if err != nil {
			return err
		}
		cp, err := r.Counterparties().Get(ctx, id)
		if err != nil {
			return err
		}
		renamed, err := cp.Update(p, c.clock.Now())
		if err != nil {
			return err
		}
		if err := r.Counterparties().Save(ctx, cp); err != nil {
			return err
		}
		if renamed {
			if regen, err = c.regenerate(ctx, r, st.Separator(), shared.RefCounterparties, int64(id)); err != nil {
				return err
			}
		}
		res = cp.Snapshot()
		return nil
	})
	return res, regen, err
}

// CreateCounterpartyKind создаёт вид контрагента.
func (c *Catalog) CreateCounterpartyKind(ctx context.Context, kind shared.CounterpartyKind) (shared.CounterpartyKind, error) {
	err := c.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		k, err := catalog.NewCounterpartyKind(kind)
		if err != nil {
			return err
		}
		if err := requireFreeKind(ctx, r, "", kind); err != nil {
			return err
		}
		return r.CounterpartyKinds().Insert(ctx, k)
	})
	return kind, err
}

// RenameCounterpartyKind меняет значение вида контрагента; контрагенты этого вида переходят на новое значение.
func (c *Catalog) RenameCounterpartyKind(ctx context.Context, old, next shared.CounterpartyKind) (shared.CounterpartyKind, error) {
	err := c.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		if err := requireKind(ctx, r, old); err != nil {
			return err
		}
		k, err := catalog.NewCounterpartyKind(next)
		if err != nil {
			return err
		}
		if err := requireFreeKind(ctx, r, old, next); err != nil {
			return err
		}
		return r.CounterpartyKinds().Rename(ctx, old, k.Value())
	})
	return next, err
}

// DeleteCounterpartyKind удаляет вид контрагента, если ни один контрагент его не использует (иначе CONFLICT).
func (c *Catalog) DeleteCounterpartyKind(ctx context.Context, kind shared.CounterpartyKind) error {
	return c.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		if err := requireKind(ctx, r, kind); err != nil {
			return err
		}
		used, err := r.Counterparties().List(ctx, catalog.CounterpartyFilter{Kind: kind})
		if err != nil {
			return err
		}
		if len(used) > 0 {
			return shared.Conflict("counterparty kind %s is used by %d counterparties", kind, len(used)).With("reason", "KIND_IN_USE")
		}
		return r.CounterpartyKinds().Delete(ctx, kind)
	})
}

func requireKind(ctx context.Context, r app.Repositories, kind shared.CounterpartyKind) error {
	ok, err := r.CounterpartyKinds().Exists(ctx, kind)
	if err != nil {
		return err
	}
	if !ok {
		return shared.NotFound("counterparty kind", string(kind))
	}
	return nil
}

// requireFreeKind запрещает два вида с одинаковым значением (без учёта регистра); except — переименовываемый вид.
func requireFreeKind(ctx context.Context, r app.Repositories, except, kind shared.CounterpartyKind) error {
	all, err := r.CounterpartyKinds().List(ctx)
	if err != nil {
		return err
	}
	for _, o := range all {
		if o != except && strings.EqualFold(string(o), string(kind)) {
			return shared.Conflict("counterparty kind %q already exists", kind).With("constraint", "counterparty_kinds.kind")
		}
	}
	return nil
}
