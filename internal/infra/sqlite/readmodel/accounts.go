package readmodel

import (
	"context"
	"database/sql"
	"strings"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// DB — то, что нужно для запросов: *sql.DB, *sql.Conn или *sql.Tx.
type DB interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// accountCols — колонки счёта в порядке ScanAccount.
var accountCols = []string{
	"id", "COALESCE(parent_id,0)", "lft", "rgt", "depth", "code", "full_code", "name", "type", "role", "is_group",
	"COALESCE(commodity_id,0)", "COALESCE(counterparty_id,0)", "COALESCE(warehouse_id,0)",
	"COALESCE(purpose_kind,'')", "COALESCE(purpose_id,0)", "is_auto", "COALESCE(auto_code,'')", "COALESCE(auto_name,'')",
	"COALESCE(opened_on,0)", "COALESCE(closed_on,0)", "balance_qty", "balance_value", "COALESCE(note,'')",
	"created_at", "updated_at",
}

// AccountColumns возвращает список колонок счёта с префиксом таблицы (например "a.").
func AccountColumns(prefix string) string {
	cols := make([]string, len(accountCols))
	for i, c := range accountCols {
		if strings.HasPrefix(c, "COALESCE(") {
			c = "COALESCE(" + prefix + strings.TrimPrefix(c, "COALESCE(")
		} else {
			c = prefix + c
		}
		cols[i] = c
	}
	return strings.Join(cols, ", ")
}

// Scanner — *sql.Row или *sql.Rows.
type Scanner interface{ Scan(dest ...any) error }

// ScanAccount читает строку по AccountColumns; extra — дополнительные приёмники после колонок счёта.
func ScanAccount(sc Scanner, extra ...any) (*chart.Account, error) {
	var s chart.Snapshot
	var parent, commodity, cp, wh, pid, open, closed int64
	var lft, rgt, qty, val, created, updated int64
	var id int64
	var depth int32
	var group, auto int
	var typ, role, code, full, name, pk, ac, an, note string
	dest := append([]any{&id, &parent, &lft, &rgt, &depth, &code, &full, &name, &typ, &role, &group,
		&commodity, &cp, &wh, &pk, &pid, &auto, &ac, &an, &open, &closed, &qty, &val, &note, &created, &updated}, extra...)
	if err := sc.Scan(dest...); err != nil {
		return nil, err
	}
	s = chart.Snapshot{
		//nolint:gosec // значение ограничено схемой БД
		ID: shared.AccountID(id), ParentID: shared.AccountID(parent), Set: shared.NestedSet{Left: lft, Right: rgt, Depth: depth},
		Code: shared.Code(code), FullCode: shared.FullCode(full), Name: shared.Name(name),
		Type: shared.AccountType(typ), Role: shared.AccountRole(role), IsGroup: group == 1,
		CommodityID: shared.CommodityID(commodity), CounterpartyID: shared.CounterpartyID(cp), WarehouseID: shared.WarehouseID(wh),
		PurposeKind: shared.PurposeKind(pk), PurposeID: shared.PurposeID(pid), IsAuto: auto == 1,
		//nolint:gosec // значение ограничено схемой БД
		AutoCode: shared.Code(ac), AutoName: shared.Name(an), OpenedOn: shared.Date(open), ClosedOn: shared.Date(closed),
		BalanceQty: shared.Quantity(qty), BalanceValue: shared.Amount(val), Note: shared.Note(note),
		CreatedAt: shared.DateTime(created), UpdatedAt: shared.DateTime(updated),
	}
	return chart.Restore(s), nil
}

// Accounts — read-модель плана счетов.
type Accounts struct{ DB DB }

var _ app.AccountTreeReader = Accounts{}

// Tree возвращает поддерево по lft; остатки групп агрегируются по листьям через lft BETWEEN g.lft AND g.rgt.
func (r Accounts) Tree(ctx context.Context, root shared.AccountID, maxDepth int) ([]app.TreeRow, error) {
	var lo, hi int64 = 0, 1<<62 - 1
	var maxD int64 = 1<<31 - 1
	if root != 0 {
		var depth int64
		err := r.DB.QueryRowContext(ctx, "SELECT lft, rgt, depth FROM accounts WHERE id = ?", int64(root)).Scan(&lo, &hi, &depth)
		if err == sql.ErrNoRows {
			return nil, shared.NotFound("account", int64(root))
		} else if err != nil {
			return nil, err
		}
		if maxDepth > 0 {
			maxD = depth + int64(maxDepth) - 1
		}
	} else if maxDepth > 0 {
		maxD = int64(maxDepth) - 1 // корни лежат на глубине 0
	}
	const agg = `(SELECT %s FROM accounts l WHERE l.is_group = 0 AND l.lft BETWEEN a.lft AND a.rgt)`
	q := "SELECT " + AccountColumns("a.") + ", " +
		strings.Replace(agg, "%s", "COALESCE(SUM(l.balance_qty),0)", 1) + ", " +
		strings.Replace(agg, "%s", "COALESCE(SUM(l.balance_value),0)", 1) + ", " +
		strings.Replace(agg, "%s", "COUNT(DISTINCT l.commodity_id)", 1) +
		" FROM accounts a WHERE a.lft BETWEEN ? AND ? AND a.depth <= ? ORDER BY a.lft"
	rows, err := r.DB.QueryContext(ctx, q, lo, hi, maxD)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []app.TreeRow
	for rows.Next() {
		var qty, val, ncm int64
		a, serr := ScanAccount(rows, &qty, &val, &ncm)
		if serr != nil {
			return nil, serr
		}
		res = append(res, app.TreeRow{Account: a.Snapshot(), Qty: shared.Quantity(qty), QtyDefined: ncm <= 1, Value: shared.Amount(val)})
	}
	return res, rows.Err()
}
