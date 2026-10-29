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
func (c *Catalog) regenerate(ctx context.Context, r app.Repositories, sep shared.Separator, ref shared.RefTable,
	id int64) ([]chart.Regenerated, error) {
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
func (c *Catalog) UpdateCommodity(ctx context.Context, id shared.CommodityID, p catalog.CommodityPatch) (catalog.CommoditySnapshot,
	[]chart.Regenerated, error) {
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
		if err = r.Commodities().Save(ctx, m); err != nil {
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
func (c *Catalog) CreateWarehouse(ctx context.Context, code shared.Code, name shared.Name, note shared.Note) (catalog.WarehouseSnapshot,
	error) {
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
func (c *Catalog) UpdateWarehouse(ctx context.Context, id shared.WarehouseID, p catalog.WarehousePatch) (catalog.WarehouseSnapshot,
	[]chart.Regenerated, error) {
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
		if err = r.Warehouses().Save(ctx, w); err != nil {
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
func (c *Catalog) CreateCounterparty(ctx context.Context, code shared.Code, name shared.Name, kindID shared.CounterpartyKindID,
	note shared.Note) (catalog.CounterpartySnapshot, error) {
	var res catalog.CounterpartySnapshot
	err := c.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		cp, err := catalog.NewCounterparty(code, name, kindID, note, c.clock.Now())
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
func (c *Catalog) UpdateCounterparty(ctx context.Context, id shared.CounterpartyID,
	p catalog.CounterpartyPatch) (catalog.CounterpartySnapshot, []chart.Regenerated, error) {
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
		if err = r.Counterparties().Save(ctx, cp); err != nil {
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
func (c *Catalog) CreateCounterpartyKind(ctx context.Context, name shared.Name) (catalog.CounterpartyKindSnapshot, error) {
	var res catalog.CounterpartyKindSnapshot
	err := c.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		k, err := catalog.NewCounterpartyKind(name)
		if err != nil {
			return err
		}
		if err = requireFreeKindName(ctx, r, k); err != nil {
			return err
		}
		id, err := r.CounterpartyKinds().Insert(ctx, k)
		if err != nil {
			return err
		}
		k.SetID(id)
		res = k.Snapshot()
		return nil
	})
	return res, err
}

// UpdateCounterpartyKind переименовывает вид контрагента.
func (c *Catalog) UpdateCounterpartyKind(ctx context.Context, id shared.CounterpartyKindID,
	name shared.Name) (catalog.CounterpartyKindSnapshot, error) {
	var res catalog.CounterpartyKindSnapshot
	err := c.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		k, err := r.CounterpartyKinds().Get(ctx, id)
		if err != nil {
			return err
		}
		if err = k.Rename(name); err != nil {
			return err
		}
		if err = requireFreeKindName(ctx, r, k); err != nil {
			return err
		}
		if err = r.CounterpartyKinds().Save(ctx, k); err != nil {
			return err
		}
		res = k.Snapshot()
		return nil
	})
	return res, err
}

// DeleteCounterpartyKind удаляет вид контрагента, если ни один контрагент его не использует (иначе CONFLICT).
func (c *Catalog) DeleteCounterpartyKind(ctx context.Context, id shared.CounterpartyKindID) error {
	return c.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		if _, err := r.CounterpartyKinds().Get(ctx, id); err != nil {
			return err
		}
		used, err := r.Counterparties().List(ctx, catalog.CounterpartyFilter{KindID: id})
		if err != nil {
			return err
		}
		if len(used) > 0 {
			return shared.Conflict("counterparty kind %d is used by %d counterparties", id, len(used)).Reason("KIND_IN_USE").With("count", len(used))
		}
		return r.CounterpartyKinds().Delete(ctx, id)
	})
}

// requireFreeKindName запрещает два вида с одинаковым наименованием (без учёта регистра).
func requireFreeKindName(ctx context.Context, r app.Repositories, k *catalog.CounterpartyKind) error {
	all, err := r.CounterpartyKinds().List(ctx)
	if err != nil {
		return err
	}
	me := k.Snapshot()
	for _, o := range all {
		s := o.Snapshot()
		if s.ID != me.ID && strings.EqualFold(string(s.Name), string(me.Name)) {
			return shared.Conflict("counterparty kind %q already exists", me.Name).Reason("KIND_NAME_EXISTS").With("name", me.Name).With("constraint", "counterparty_kinds.name")
		}
	}
	return nil
}
