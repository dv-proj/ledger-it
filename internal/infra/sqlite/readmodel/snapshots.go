package readmodel

import (
	"context"
	"database/sql"
)

// lastSnapshot — CTE: последний закрытый период с date_to ≤ :d (его снимок остатков — база расчёта на дату).
const lastSnapshot = `WITH sp AS (SELECT id, date_to FROM periods WHERE status = 'closed' AND date_to <= :d ORDER BY date_to DESC LIMIT 1) `

// balanceExpr — остаток счёта на дату :d: снимок + проводки после него.
func balanceExpr(col, acc string) string {
	return `COALESCE((SELECT s.` + col + ` FROM balance_snapshots s WHERE s.period_id = (SELECT id FROM sp) AND ` +
		`s.account_id = ` + acc + `), 0) +
		COALESCE((SELECT SUM(p.` + col + `) FROM postings p WHERE p.account_id = ` + acc +
		` AND p.date > COALESCE((SELECT date_to FROM sp), 0) AND p.date <= :d), 0)`
}

// BalanceAt — остаток счёта на дату d (включительно): снимок последнего закрытого периода с date_to ≤ d плюс
// проводки после него (infra/sqlite/readmodel/README.md).
func BalanceAt(ctx context.Context, db DB, acc, d int64) (qty, value int64, err error) {
	q := lastSnapshot + `SELECT ` + balanceExpr("qty", ":a") + `, ` + balanceExpr("value", ":a")
	err = db.QueryRowContext(ctx, q, sql.Named("d", d), sql.Named("a", acc)).Scan(&qty, &value)
	return qty, value, err
}
