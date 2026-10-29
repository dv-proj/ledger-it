package sqlite

import (
	"context"
	"strings"

	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
	"github.com/dv-proj/ledger-it/internal/domain/shared/tree"
	"github.com/dv-proj/ledger-it/internal/infra/sqlite/readmodel"
)

type accountRepo struct{ q dbtx }

var _ chart.Repository = accountRepo{}

var accountSelect = "SELECT " + readmodel.AccountColumns("") + " FROM accounts"

func (r accountRepo) one(ctx context.Context, where string, what string, key any, args ...any) (*chart.Account, error) {
	a, err := readmodel.ScanAccount(r.q.QueryRowContext(ctx, accountSelect+" WHERE "+where, args...))
	if err != nil {
		return nil, notFound(err, what, key)
	}
	return a, nil
}

func (r accountRepo) Get(ctx context.Context, id shared.AccountID) (*chart.Account, error) {
	return r.one(ctx, "id = ?", "account", int64(id), int64(id))
}

func (r accountRepo) GetByFullCode(ctx context.Context, code shared.FullCode) (*chart.Account, error) {
	return r.one(ctx, "full_code = ?", "account", string(code), string(code))
}

func (r accountRepo) list(ctx context.Context, where string, args ...any) ([]*chart.Account, error) {
	rows, err := r.q.QueryContext(ctx, accountSelect+where+" ORDER BY lft", args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var res []*chart.Account
	for rows.Next() {
		a, serr := readmodel.ScanAccount(rows)
		if serr != nil {
			return nil, serr
		}
		res = append(res, a)
	}
	return res, rows.Err()
}

func (r accountRepo) List(ctx context.Context, f chart.Filter) ([]*chart.Account, error) {
	var conds []string
	var args []any
	add := func(cond string, a ...any) { conds = append(conds, cond); args = append(args, a...) }
	if f.Type != "" {
		add("type = ?", string(f.Type))
	}
	if f.Role != "" {
		add("role = ?", string(f.Role))
	}
	if f.CommodityID != 0 {
		add("commodity_id = ?", int64(f.CommodityID))
	}
	if f.CounterpartyID != 0 {
		add("counterparty_id = ?", int64(f.CounterpartyID))
	}
	if f.WarehouseID != 0 {
		add("warehouse_id = ?", int64(f.WarehouseID))
	}
	if f.PurposeKind != "" {
		add("purpose_kind = ?", string(f.PurposeKind))
	}
	if f.PurposeID != 0 {
		add("purpose_id = ?", int64(f.PurposeID))
	}
	if f.IsAuto != nil {
		add("is_auto = ?", b2i(*f.IsAuto))
	}
	if f.SubtreeOf != 0 {
		add("lft BETWEEN (SELECT lft FROM accounts WHERE id = ?1) AND (SELECT rgt FROM accounts WHERE id = ?1)", int64(f.SubtreeOf))
	}
	if !f.IncludeClosed {
		add("closed_on IS NULL")
	}
	if !f.IncludeGroups {
		add("is_group = 0")
	}
	return r.list(ctx, filterSQL(conds), args...)
}

func (r accountRepo) Insert(ctx context.Context, a *chart.Account) (shared.AccountID, error) {
	s := a.Snapshot()
	res, err := r.q.ExecContext(ctx, `INSERT INTO accounts (parent_id, lft, rgt, depth, code, full_code, name, type, role, is_group,
		commodity_id, counterparty_id, warehouse_id, purpose_kind, purpose_id, is_auto, auto_code, auto_name, opened_on, closed_on,
		balance_qty, balance_value, note, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?, ?, ?)`,
		nz(s.ParentID), s.Set.Left, s.Set.Right, s.Set.Depth, string(s.Code), string(s.FullCode), string(s.Name),
		string(s.Type), string(s.Role), b2i(s.IsGroup), nz(s.CommodityID), nz(s.CounterpartyID), nz(s.WarehouseID),
		nzs(s.PurposeKind), nz(s.PurposeID), b2i(s.IsAuto), nzs(s.AutoCode), nzs(s.AutoName), nz(s.OpenedOn), nz(s.ClosedOn),
		nzs(s.Note), int64(s.CreatedAt), int64(s.UpdatedAt))
	if err != nil {
		return 0, mapErr(err)
	}
	id, err := res.LastInsertId()
	return shared.AccountID(id), err
}

func (r accountRepo) Save(ctx context.Context, a *chart.Account) error {
	s := a.Snapshot()
	_, err := r.q.ExecContext(ctx, `UPDATE accounts SET name=?, type=?, role=?, commodity_id=?, counterparty_id=?, warehouse_id=?,
		purpose_kind=?, purpose_id=?, is_auto=?, auto_code=?, auto_name=?, opened_on=?, closed_on=?, note=?, updated_at=? WHERE id=?`,
		string(s.Name), string(s.Type), string(s.Role), nz(s.CommodityID), nz(s.CounterpartyID), nz(s.WarehouseID),
		nzs(s.PurposeKind), nz(s.PurposeID), b2i(s.IsAuto), nzs(s.AutoCode), nzs(s.AutoName), nz(s.OpenedOn), nz(s.ClosedOn),
		nzs(s.Note), int64(s.UpdatedAt), int64(s.ID))
	return mapErr(err)
}

func (r accountRepo) Delete(ctx context.Context, id shared.AccountID) error {
	_, err := r.q.ExecContext(ctx, "DELETE FROM accounts WHERE id = ?", int64(id))
	return mapErr(err)
}

func (r accountRepo) FindInventory(ctx context.Context, w shared.WarehouseID, c shared.CommodityID) (*chart.Account, error) {
	return r.one(ctx, "role = 'inventory' AND is_group = 0 AND warehouse_id = ? AND commodity_id = ?", "inventory account",
		[2]int64{int64(w), int64(c)}, int64(w), int64(c))
}

func (r accountRepo) FindDebt(ctx context.Context, role shared.AccountRole,
	cp shared.CounterpartyID, c shared.CommodityID) (*chart.Account, error) {
	return r.one(ctx, "role = ? AND is_group = 0 AND counterparty_id = ? AND commodity_id = ?", "debt account",
		[3]int64{int64(cp), int64(c)}, string(role), int64(cp), int64(c))
}

func (r accountRepo) FindByPurpose(ctx context.Context, k shared.PurposeKind, id shared.PurposeID) (*chart.Account, error) {
	return r.one(ctx, "purpose_kind = ? AND purpose_id = ?", "account with purpose", string(k)+":"+itoa(int64(id)), string(k), int64(id))
}

func (r accountRepo) ids(ctx context.Context, q string, args ...any) ([]shared.AccountID, error) {
	rows, err := r.q.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var res []shared.AccountID
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		res = append(res, shared.AccountID(id))
	}
	return res, rows.Err()
}

func (r accountRepo) AutoGroups(ctx context.Context, k shared.PurposeKind, id shared.PurposeID) ([]shared.AccountID, error) {
	return r.ids(ctx, "SELECT id FROM accounts WHERE is_auto = 1 AND is_group = 1 AND purpose_kind = ? "+
		"AND purpose_id = ? ORDER BY lft", string(k), int64(id))
}

func (r accountRepo) AutoLeaves(ctx context.Context, ref shared.RefTable, id shared.PurposeID) ([]shared.AccountID, error) {
	col := map[shared.RefTable]string{shared.RefWarehouses: "warehouse_id",
		shared.RefCounterparties: "counterparty_id", shared.RefCommodities: "commodity_id"}[ref]
	if col == "" {
		return nil, shared.Validation("ref_table", "unknown ref table "+string(ref)).Reason("UNKNOWN_VALUE").With("value", string(ref))
	}
	return r.ids(ctx, "SELECT id FROM accounts WHERE is_auto = 1 AND is_group = 0 AND "+col+" = ? ORDER BY lft", int64(id))
}

func (r accountRepo) HasPostings(ctx context.Context, id shared.AccountID) (bool, error) {
	var has bool
	err := r.q.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM postings WHERE account_id = ?)", int64(id)).Scan(&has)
	return has, mapErr(err)
}

func (r accountRepo) IsReferenced(ctx context.Context, id shared.AccountID) (bool, error) {
	var ref bool
	err := r.q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM system_accounts WHERE account_id = ?1)
		OR EXISTS(SELECT 1 FROM commodities WHERE default_expense_account_id = ?1)
		OR EXISTS(SELECT 1 FROM balance_snapshots WHERE account_id = ?1)`, int64(id)).Scan(&ref)
	return ref, mapErr(err)
}

func (r accountRepo) nodes(ctx context.Context, where string, args ...any) ([]tree.Node[shared.AccountID], error) {
	rows, err := r.q.QueryContext(ctx, "SELECT id, COALESCE(parent_id,0), code, lft, rgt, depth FROM accounts"+where+" ORDER BY lft", args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var res []tree.Node[shared.AccountID]
	for rows.Next() {
		var id, parent int64
		var code string
		var n tree.Node[shared.AccountID]
		if err = rows.Scan(&id, &parent, &code, &n.Set.Left, &n.Set.Right, &n.Set.Depth); err != nil {
			return nil, err
		}
		n.ID, n.Parent, n.Code = shared.AccountID(id), shared.AccountID(parent), shared.Code(code)
		res = append(res, n)
	}
	return res, rows.Err()
}

func (r accountRepo) Siblings(ctx context.Context, parent shared.AccountID) ([]tree.Node[shared.AccountID], error) {
	return r.nodes(ctx, " WHERE COALESCE(parent_id,0) = ?", int64(parent))
}

func (r accountRepo) Rows(ctx context.Context) ([]chart.Row, error) {
	rows, err := r.q.QueryContext(ctx, "SELECT id, COALESCE(parent_id,0), code, lft, rgt, depth, full_code FROM accounts ORDER BY lft, id")
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var res []chart.Row
	for rows.Next() {
		var id, parent int64
		var code, full string
		var row chart.Row
		if err = rows.Scan(&id, &parent, &code, &row.Set.Left, &row.Set.Right, &row.Set.Depth, &full); err != nil {
			return nil, err
		}
		row.ID, row.Parent, row.Code, row.FullCode = shared.AccountID(id), shared.AccountID(parent), shared.Code(code), shared.FullCode(full)
		res = append(res, row)
	}
	return res, rows.Err()
}

func (r accountRepo) Shift(ctx context.Context, s tree.Shift) error {
	_, err := r.q.ExecContext(ctx, `UPDATE accounts SET lft = CASE WHEN lft >= ?1 THEN lft + ?2 ELSE lft END,
		rgt = CASE WHEN rgt >= ?1 THEN rgt + ?2 ELSE rgt END WHERE rgt >= ?1`, s.From, s.Delta)
	return mapErr(err)
}

func (r accountRepo) Detach(ctx context.Context, sub shared.NestedSet) error {
	_, err := r.q.ExecContext(ctx, "UPDATE accounts SET lft = -rgt, rgt = -lft WHERE lft >= ? AND rgt <= ?", sub.Left, sub.Right)
	return mapErr(err)
}

func (r accountRepo) Attach(ctx context.Context, a chart.AttachSpec) error {
	_, err := r.q.ExecContext(ctx, `UPDATE accounts SET lft = ?1 - rgt, rgt = ?1 - lft, depth = depth + ?2,
		parent_id = CASE WHEN id = ?3 THEN ?4 ELSE parent_id END, code = CASE WHEN id = ?3 THEN ?5 ELSE code END
		WHERE lft < 0`, a.Offset, a.DepthDelta, int64(a.Root), nz(a.Parent), string(a.Code))
	return mapErr(err)
}

func (r accountRepo) RewriteFullCodes(ctx context.Context, sub shared.NestedSet, oldPrefix, newPrefix shared.FullCode) error {
	_, err := r.q.ExecContext(ctx, "UPDATE accounts SET full_code = ?1 || substr(full_code, length(?2) + 1) WHERE lft >= ?3 AND rgt <= ?4",
		string(newPrefix), string(oldPrefix), sub.Left, sub.Right)
	return mapErr(err)
}

func (r accountRepo) ApplyLayout(ctx context.Context, rows []chart.Row) error {
	for _, row := range rows {
		if _, err := r.q.ExecContext(ctx, "UPDATE accounts SET lft = ?, rgt = ?, depth = ?, full_code = ? WHERE id = ?",
			row.Set.Left, row.Set.Right, row.Set.Depth, string(row.FullCode), int64(row.ID)); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// ---- виды назначения ----

type purposeRepo struct{ q dbtx }

func (r purposeRepo) List(ctx context.Context) ([]*chart.Purpose, error) {
	rows, err := r.q.QueryContext(ctx, purposeSelect+" ORDER BY sort_order, purpose_kind")
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var res []*chart.Purpose
	for rows.Next() {
		p, serr := scanPurpose(rows)
		if serr != nil {
			return nil, serr
		}
		res = append(res, p)
	}
	return res, rows.Err()
}

func (r purposeRepo) Get(ctx context.Context, k shared.PurposeKind) (*chart.Purpose, error) {
	p, err := scanPurpose(r.q.QueryRowContext(ctx, purposeSelect+" WHERE purpose_kind = ?", string(k)))
	return p, notFound(err, "purpose kind", string(k))
}

func (r purposeRepo) Save(ctx context.Context, p *chart.Purpose, now shared.DateTime) error {
	s := p.Snapshot()
	var gc, gn any
	if s.GroupCode != nil {
		gc, gn = string(*s.GroupCode), string(*s.GroupName)
	}
	_, err := r.q.ExecContext(ctx, `UPDATE account_purpose_kinds SET group_code_template=?, group_name_template=?,
		item_code_template=?, item_name_template=?, updated_at=? WHERE purpose_kind=?`,
		gc, gn, string(s.ItemCode), string(s.ItemName), int64(now), string(s.Kind))
	return mapErr(err)
}

// ---- системные счета ----

type systemRepo struct{ q dbtx }

const systemSelect = `SELECT c.code, c.name, c.role, c.type, c.is_group, COALESCE(s.account_id, 0)
	FROM system_account_codes c LEFT JOIN system_accounts s ON s.code = c.code`

func scanBinding(sc interface{ Scan(...any) error }) (chart.SystemBinding, error) {
	var code, name, role, typ string
	var group int
	var id int64
	if err := sc.Scan(&code, &name, &role, &typ, &group, &id); err != nil {
		return chart.SystemBinding{}, err
	}
	return chart.SystemBinding{Code: shared.SystemAccountCode(code), Name: shared.Name(name), Role: shared.AccountRole(role),
		Type: shared.AccountType(typ), IsGroup: group == 1, AccountID: shared.AccountID(id)}, nil
}

func (r systemRepo) List(ctx context.Context) ([]chart.SystemBinding, error) {
	rows, err := r.q.QueryContext(ctx, systemSelect+" ORDER BY c.rowid")
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var res []chart.SystemBinding
	for rows.Next() {
		b, serr := scanBinding(rows)
		if serr != nil {
			return nil, serr
		}
		res = append(res, b)
	}
	return res, rows.Err()
}

func (r systemRepo) Get(ctx context.Context, code shared.SystemAccountCode) (chart.SystemBinding, error) {
	b, err := scanBinding(r.q.QueryRowContext(ctx, systemSelect+" WHERE c.code = ?", string(code)))
	return b, notFound(err, "system account code", string(code))
}

func (r systemRepo) Bind(ctx context.Context, code shared.SystemAccountCode, id shared.AccountID) error {
	_, err := r.q.ExecContext(ctx, `INSERT INTO system_accounts (code, account_id) VALUES (?, ?)
		ON CONFLICT(code) DO UPDATE SET account_id = excluded.account_id`, string(code), int64(id))
	return mapErr(err)
}

// ---- объекты назначения ----

type subjectRepo struct{ q dbtx }

func (r subjectRepo) Subject(ctx context.Context, ref shared.RefTable, id shared.PurposeID) (chart.Subject, error) {
	switch ref {
	case shared.RefWarehouses, shared.RefCounterparties, shared.RefCommodities:
	default:
		return chart.Subject{}, shared.Validation("ref_table", "unknown ref table "+string(ref)).Reason("UNKNOWN_VALUE").With("value", string(ref))
	}
	var code, name string
	err := r.q.QueryRowContext(ctx, "SELECT code, name FROM "+string(ref)+" WHERE id = ?", int64(id)).Scan(&code, &name)
	if err != nil {
		return chart.Subject{}, notFound(err, strings.TrimSuffix(string(ref), "s"), int64(id))
	}
	return chart.Subject{ID: id, Code: shared.Code(code), Name: shared.Name(name)}, nil
}
