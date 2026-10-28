package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"

	"github.com/dv-proj/ledger-it/internal/domain/catalog"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// filterSQL собирает WHERE по условиям (AND); пустой список → "".
func filterSQL(conds []string) string {
	if len(conds) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(conds, " AND ")
}

// textFilter добавляет условия поиска подстроки по коду/имени, kind и активности.
func textFilter(conds []string, args []any, query string, kind string, active bool) ([]string, []any) {
	if query != "" {
		conds = append(conds, "(instr(code, ?) > 0 OR instr(name, ?) > 0)")
		args = append(args, query, query)
	}
	if kind != "" {
		conds = append(conds, "kind = ?")
		args = append(args, kind)
	}
	if active {
		conds = append(conds, "is_active = 1")
	}
	return conds, args
}

func notFound(err error, what string, key any) error {
	if errors.Is(err, sql.ErrNoRows) {
		return shared.NotFound(what, key)
	}
	return mapErr(err)
}

// ---- commodities ----

type commodityRepo struct{ q dbtx }

const commodityCols = `id, code, name, kind, unit, scale,
	COALESCE(default_expense_account_id,0), is_active, COALESCE(note,''), created_at, updated_at`

func scanCommodity(sc interface{ Scan(...any) error }) (*catalog.Commodity, error) {
	var s catalog.CommoditySnapshot
	var id, scale, acc, created, updated int64
	var code, name, kind, unit, note string
	var active int
	if err := sc.Scan(&id, &code, &name, &kind, &unit, &scale, &acc, &active, &note, &created, &updated); err != nil {
		return nil, err
	}
	//nolint:gosec // значение ограничено схемой БД
	s = catalog.CommoditySnapshot{ID: shared.CommodityID(id), Code: shared.Code(code), Name: shared.Name(name),
		Kind: shared.CommodityKind(kind), Unit: shared.Unit(unit), Scale: shared.Scale(scale),
		DefaultExpenseAccountID: shared.AccountID(acc), Active: active == 1, Note: shared.Note(note),
		CreatedAt: shared.DateTime(created), UpdatedAt: shared.DateTime(updated)}
	return catalog.RestoreCommodity(s), nil
}

func (r commodityRepo) Insert(ctx context.Context, c *catalog.Commodity) (shared.CommodityID, error) {
	s := c.Snapshot()
	res, err := r.q.ExecContext(ctx, `INSERT INTO commodities (code, name, kind, unit, scale,
		default_expense_account_id, is_active, note, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, string(s.Code), string(s.Name), string(s.Kind), string(s.Unit), int(s.Scale),
		nz(s.DefaultExpenseAccountID), b2i(s.Active), nzs(s.Note), int64(s.CreatedAt), int64(s.UpdatedAt))
	if err != nil {
		return 0, mapErr(err)
	}
	id, err := res.LastInsertId()
	return shared.CommodityID(id), err
}

func (r commodityRepo) Save(ctx context.Context, c *catalog.Commodity) error {
	s := c.Snapshot()
	_, err := r.q.ExecContext(ctx, `UPDATE commodities SET code=?, name=?, kind=?, unit=?, scale=?, default_expense_account_id=?,
		is_active=?, note=?, updated_at=? WHERE id=?`, string(s.Code), string(s.Name), string(s.Kind), string(s.Unit), int(s.Scale),
		nz(s.DefaultExpenseAccountID), b2i(s.Active), nzs(s.Note), int64(s.UpdatedAt), int64(s.ID))
	return mapErr(err)
}

func (r commodityRepo) Get(ctx context.Context, id shared.CommodityID) (*catalog.Commodity, error) {
	c, err := scanCommodity(r.q.QueryRowContext(ctx, "SELECT "+commodityCols+" FROM commodities WHERE id = ?", int64(id)))
	return c, notFound(err, "commodity", int64(id))
}

func (r commodityRepo) GetByCode(ctx context.Context, code shared.Code) (*catalog.Commodity, error) {
	c, err := scanCommodity(r.q.QueryRowContext(ctx, "SELECT "+commodityCols+" FROM commodities WHERE code = ?", string(code)))
	return c, notFound(err, "commodity", string(code))
}

func (r commodityRepo) List(ctx context.Context, f catalog.CommodityFilter) ([]*catalog.Commodity, error) {
	conds, args := textFilter(nil, nil, f.Query, string(f.Kind), f.ActiveOnly)
	rows, err := r.q.QueryContext(ctx, "SELECT "+commodityCols+" FROM commodities"+filterSQL(conds)+" ORDER BY id", args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var res []*catalog.Commodity
	for rows.Next() {
		c, serr := scanCommodity(rows)
		if serr != nil {
			return nil, serr
		}
		res = append(res, c)
	}
	return res, rows.Err()
}

func (r commodityRepo) InUse(ctx context.Context, id shared.CommodityID) (bool, error) {
	var used bool
	err := r.q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM postings WHERE commodity_id = ?1)
		OR EXISTS(SELECT 1 FROM prices WHERE commodity_id = ?1)`,
		int64(id)).Scan(&used)
	return used, mapErr(err)
}

// ---- warehouses ----

type warehouseRepo struct{ q dbtx }

const warehouseCols = `id, code, name, is_active, COALESCE(note,''), created_at, updated_at`

func scanWarehouse(sc interface{ Scan(...any) error }) (*catalog.Warehouse, error) {
	var id, created, updated int64
	var code, name, note string
	var active int
	if err := sc.Scan(&id, &code, &name, &active, &note, &created, &updated); err != nil {
		return nil, err
	}
	return catalog.RestoreWarehouse(catalog.WarehouseSnapshot{ID: shared.WarehouseID(id), Code: shared.Code(code), Name: shared.Name(name),
		Active: active == 1, Note: shared.Note(note), CreatedAt: shared.DateTime(created), UpdatedAt: shared.DateTime(updated)}), nil
}

func (r warehouseRepo) Insert(ctx context.Context, w *catalog.Warehouse) (shared.WarehouseID, error) {
	s := w.Snapshot()
	res, err := r.q.ExecContext(ctx, `INSERT INTO warehouses (code, name, is_active, note, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		string(s.Code), string(s.Name), b2i(s.Active), nzs(s.Note), int64(s.CreatedAt), int64(s.UpdatedAt))
	if err != nil {
		return 0, mapErr(err)
	}
	id, err := res.LastInsertId()
	return shared.WarehouseID(id), err
}

func (r warehouseRepo) Save(ctx context.Context, w *catalog.Warehouse) error {
	s := w.Snapshot()
	_, err := r.q.ExecContext(ctx, `UPDATE warehouses SET code=?, name=?, is_active=?, note=?, updated_at=? WHERE id=?`,
		string(s.Code), string(s.Name), b2i(s.Active), nzs(s.Note), int64(s.UpdatedAt), int64(s.ID))
	return mapErr(err)
}

func (r warehouseRepo) Get(ctx context.Context, id shared.WarehouseID) (*catalog.Warehouse, error) {
	w, err := scanWarehouse(r.q.QueryRowContext(ctx, "SELECT "+warehouseCols+" FROM warehouses WHERE id = ?", int64(id)))
	return w, notFound(err, "warehouse", int64(id))
}

func (r warehouseRepo) GetByCode(ctx context.Context, code shared.Code) (*catalog.Warehouse, error) {
	w, err := scanWarehouse(r.q.QueryRowContext(ctx, "SELECT "+warehouseCols+" FROM warehouses WHERE code = ?", string(code)))
	return w, notFound(err, "warehouse", string(code))
}

func (r warehouseRepo) List(ctx context.Context, f catalog.WarehouseFilter) ([]*catalog.Warehouse, error) {
	conds, args := textFilter(nil, nil, f.Query, "", f.ActiveOnly)
	rows, err := r.q.QueryContext(ctx, "SELECT "+warehouseCols+" FROM warehouses"+filterSQL(conds)+" ORDER BY id", args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var res []*catalog.Warehouse
	for rows.Next() {
		w, serr := scanWarehouse(rows)
		if serr != nil {
			return nil, serr
		}
		res = append(res, w)
	}
	return res, rows.Err()
}

// ---- counterparties ----

type counterpartyRepo struct{ q dbtx }

const counterpartyCols = `id, code, name, kind_id, is_active, COALESCE(note,''), created_at, updated_at`

func scanCounterparty(sc interface{ Scan(...any) error }) (*catalog.Counterparty, error) {
	var id, created, updated int64
	var kindID int64
	var code, name, note string
	var active int
	if err := sc.Scan(&id, &code, &name, &kindID, &active, &note, &created, &updated); err != nil {
		return nil, err
	}
	return catalog.RestoreCounterparty(catalog.CounterpartySnapshot{ID: shared.CounterpartyID(id), Code: shared.Code(code),
		Name: shared.Name(name), KindID: shared.CounterpartyKindID(kindID), Active: active == 1, Note: shared.Note(note),
		CreatedAt: shared.DateTime(created), UpdatedAt: shared.DateTime(updated)}), nil
}

func (r counterpartyRepo) Insert(ctx context.Context, c *catalog.Counterparty) (shared.CounterpartyID, error) {
	s := c.Snapshot()
	res, err := r.q.ExecContext(ctx, `INSERT INTO counterparties (code, name, kind_id, is_active, note, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		string(s.Code), string(s.Name), int64(s.KindID), b2i(s.Active), nzs(s.Note), int64(s.CreatedAt), int64(s.UpdatedAt))
	if err != nil {
		return 0, mapErr(err)
	}
	id, err := res.LastInsertId()
	return shared.CounterpartyID(id), err
}

func (r counterpartyRepo) Save(ctx context.Context, c *catalog.Counterparty) error {
	s := c.Snapshot()
	_, err := r.q.ExecContext(ctx, `UPDATE counterparties SET code=?, name=?, kind_id=?, is_active=?, note=?, updated_at=? WHERE id=?`,
		string(s.Code), string(s.Name), int64(s.KindID), b2i(s.Active), nzs(s.Note), int64(s.UpdatedAt), int64(s.ID))
	return mapErr(err)
}

func (r counterpartyRepo) Get(ctx context.Context, id shared.CounterpartyID) (*catalog.Counterparty, error) {
	c, err := scanCounterparty(r.q.QueryRowContext(ctx, "SELECT "+counterpartyCols+" FROM counterparties WHERE id = ?", int64(id)))
	return c, notFound(err, "counterparty", int64(id))
}

func (r counterpartyRepo) GetByCode(ctx context.Context, code shared.Code) (*catalog.Counterparty, error) {
	c, err := scanCounterparty(r.q.QueryRowContext(ctx, "SELECT "+counterpartyCols+" FROM counterparties WHERE code = ?", string(code)))
	return c, notFound(err, "counterparty", string(code))
}

func (r counterpartyRepo) List(ctx context.Context, f catalog.CounterpartyFilter) ([]*catalog.Counterparty, error) {
	conds, args := textFilter(nil, nil, f.Query, "", f.ActiveOnly)
	if f.KindID != 0 {
		conds = append(conds, "kind_id = ?")
		args = append(args, int64(f.KindID))
	}
	rows, err := r.q.QueryContext(ctx, "SELECT "+counterpartyCols+" FROM counterparties"+filterSQL(conds)+" ORDER BY id", args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var res []*catalog.Counterparty
	for rows.Next() {
		c, serr := scanCounterparty(rows)
		if serr != nil {
			return nil, serr
		}
		res = append(res, c)
	}
	return res, rows.Err()
}

// ---- counterparty kinds ----

type counterpartyKindRepo struct{ q dbtx }

func (r counterpartyKindRepo) Insert(ctx context.Context, k *catalog.CounterpartyKind) (shared.CounterpartyKindID, error) {
	res, err := r.q.ExecContext(ctx, `INSERT INTO counterparty_kinds (name) VALUES (?)`, string(k.Snapshot().Name))
	if err != nil {
		return 0, mapErr(err)
	}
	id, err := res.LastInsertId()
	return shared.CounterpartyKindID(id), err
}

func (r counterpartyKindRepo) Save(ctx context.Context, k *catalog.CounterpartyKind) error {
	s := k.Snapshot()
	_, err := r.q.ExecContext(ctx, `UPDATE counterparty_kinds SET name=? WHERE id=?`, string(s.Name), int64(s.ID))
	return mapErr(err)
}

func (r counterpartyKindRepo) Delete(ctx context.Context, id shared.CounterpartyKindID) error {
	_, err := r.q.ExecContext(ctx, `DELETE FROM counterparty_kinds WHERE id=?`, int64(id))
	return mapErr(err)
}

func (r counterpartyKindRepo) Get(ctx context.Context, id shared.CounterpartyKindID) (*catalog.CounterpartyKind, error) {
	var name string
	if err := r.q.QueryRowContext(ctx, `SELECT name FROM counterparty_kinds WHERE id = ?`, int64(id)).Scan(&name); err != nil {
		return nil, notFound(err, "counterparty kind", int64(id))
	}
	return catalog.RestoreCounterpartyKind(catalog.CounterpartyKindSnapshot{ID: id, Name: shared.Name(name)}), nil
}

func (r counterpartyKindRepo) List(ctx context.Context) ([]*catalog.CounterpartyKind, error) {
	rows, err := r.q.QueryContext(ctx, `SELECT id, name FROM counterparty_kinds`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var res []*catalog.CounterpartyKind
	for rows.Next() {
		var id int64
		var name string
		if err = rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		res = append(res, catalog.RestoreCounterpartyKind(catalog.CounterpartyKindSnapshot{ID: shared.CounterpartyKindID(id),
			Name: shared.Name(name)}))
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	// алфавит без учёта регистра (SQLite NOCASE не знает кириллицу)
	sort.SliceStable(res, func(i, j int) bool {
		return strings.ToLower(string(res[i].Snapshot().Name)) < strings.ToLower(string(res[j].Snapshot().Name))
	})
	return res, nil
}
