package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/period"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

type periodRepo struct{ q dbtx }

var _ period.Repository = periodRepo{}

const periodCols = "id, date_from, date_to, status, COALESCE(closed_at, 0), COALESCE(note, '')"

func scanPeriod(sc interface{ Scan(...any) error }) (*period.Period, error) {
	var id, from, to, closed int64
	var status, note string
	if err := sc.Scan(&id, &from, &to, &status, &closed, &note); err != nil {
		return nil, err
	}
	//nolint:gosec // значение ограничено схемой БД
	return period.Restore(period.Snapshot{ID: shared.PeriodID(id), DateFrom: shared.Date(from), DateTo: shared.Date(to),
		Status: shared.PeriodStatus(status), ClosedAt: shared.DateTime(closed), Note: shared.Note(note)}), nil
}

func (r periodRepo) Insert(ctx context.Context, p *period.Period) error {
	s := p.Snapshot()
	res, err := r.q.ExecContext(ctx, "INSERT INTO periods (date_from, date_to, status, closed_at, note) VALUES (?, ?, ?, ?, ?)",
		int64(s.DateFrom), int64(s.DateTo), string(s.Status), nz(s.ClosedAt), nzs(s.Note))
	if err != nil {
		return mapErr(err)
	}
	id, err := res.LastInsertId()
	p.Stored(shared.PeriodID(id))
	return err
}

func (r periodRepo) Get(ctx context.Context, id shared.PeriodID) (*period.Period, error) {
	p, err := scanPeriod(r.q.QueryRowContext(ctx, "SELECT "+periodCols+" FROM periods WHERE id = ?", int64(id)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, shared.NotFound("period", int64(id))
	}
	return p, mapErr(err)
}

func (r periodRepo) List(ctx context.Context) ([]*period.Period, error) {
	rows, err := r.q.QueryContext(ctx, "SELECT "+periodCols+" FROM periods ORDER BY date_from")
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var res []*period.Period
	for rows.Next() {
		p, serr := scanPeriod(rows)
		if serr != nil {
			return nil, serr
		}
		res = append(res, p)
	}
	return res, rows.Err()
}

func (r periodRepo) Save(ctx context.Context, p *period.Period) error {
	s := p.Snapshot()
	_, err := r.q.ExecContext(ctx, "UPDATE periods SET status = ?, closed_at = ? WHERE id = ?", string(s.Status), nz(s.ClosedAt), int64(s.ID))
	return mapErr(err)
}

func (r periodRepo) Delete(ctx context.Context, id shared.PeriodID) error {
	_, err := r.q.ExecContext(ctx, "DELETE FROM periods WHERE id = ?", int64(id))
	return mapErr(err)
}

func (r periodRepo) ClosingTxn(ctx context.Context, id shared.PeriodID) (shared.TransactionID, error) {
	var t int64
	err := r.q.QueryRowContext(ctx, "SELECT COALESCE(MIN(id), 0) FROM transactions WHERE kind = 'closing' AND period_id = ?",
		int64(id)).Scan(&t)
	return shared.TransactionID(t), mapErr(err)
}

func (r periodRepo) ResultBalances(ctx context.Context, d shared.Date) ([]period.Balance, error) {
	rows, err := r.q.QueryContext(ctx, `SELECT a.id, a.commodity_id, SUM(p.qty), SUM(p.value) FROM accounts a JOIN postings p ON p.account_id = a.id
		WHERE a.is_group = 0 AND a.type IN ('income', 'expense') AND p.date <= ?
		GROUP BY a.id HAVING SUM(p.qty) <> 0 OR SUM(p.value) <> 0 ORDER BY a.lft`, int64(d))
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var res []period.Balance
	for rows.Next() {
		var id, c, q, v int64
		if err = rows.Scan(&id, &c, &q, &v); err != nil {
			return nil, err
		}
		res = append(res, period.Balance{AccountID: shared.AccountID(id), CommodityID: shared.CommodityID(c), Qty: shared.Quantity(q),
			Value: shared.Amount(v)})
	}
	return res, rows.Err()
}

func (r periodRepo) WriteSnapshots(ctx context.Context, id shared.PeriodID, d shared.Date) error {
	_, err := r.q.ExecContext(ctx, `INSERT INTO balance_snapshots (period_id, account_id, qty, value)
		SELECT ?, a.id, COALESCE(SUM(p.qty), 0), COALESCE(SUM(p.value), 0)
		FROM accounts a LEFT JOIN postings p ON p.account_id = a.id AND p.date <= ? WHERE a.is_group = 0 GROUP BY a.id`, int64(id), int64(d))
	return mapErr(err)
}

func (r periodRepo) DeleteSnapshots(ctx context.Context, id shared.PeriodID) error {
	_, err := r.q.ExecContext(ctx, "DELETE FROM balance_snapshots WHERE period_id = ?", int64(id))
	return mapErr(err)
}

// guardClosing: пока период в статусе closing, операции вида regular и прочие (кроме closing и revaluation)
// с датой внутри него запрещены (PERIOD_CLOSING, domain/period/README.md).
func guardClosing(ctx context.Context, q dbtx, h ledger.Header) error {
	if h.Kind == shared.KindClosing || h.Kind == shared.KindRevaluation {
		return nil
	}
	var busy bool
	if err := q.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM periods WHERE status = 'closing' AND ? BETWEEN date_from AND date_to)",
		int64(h.Date)).Scan(&busy); err != nil {
		return mapErr(err)
	}
	if busy {
		return shared.NewError(shared.NamePeriodClosing, "the period containing %d is being closed", h.Date).Reason("PERIOD_CLOSING_IN_PROGRESS")
	}
	return nil
}

// Проверки целостности периодов (System.CheckIntegrity): добавляются к общему списку SQL-проверок.
const nextDay = `CAST(strftime('%Y%m%d', substr(pt, 1, 4) || '-' || substr(pt, 5, 2) || '-' ||
	substr(pt, 7, 2), '+1 day') AS INTEGER)`

var periodIssueQueries = []issueQuery{
	issueQuery{app.IssuePeriodGap, "period does not start the day after the previous one ends",
		"SELECT 0, 0 FROM (SELECT date_from, LAG(date_to) OVER (ORDER BY date_from) AS pt FROM periods) " +
			"WHERE pt IS NOT NULL AND date_from <> " + nextDay},
	issueQuery{app.IssuePeriodStuck, "period is stuck in status closing",
		"SELECT 0, 0 FROM periods WHERE status = 'closing'"},
	issueQuery{app.IssueClosingTxn, "closing transaction is inconsistent with its period",
		`SELECT t.id, 0 FROM transactions t LEFT JOIN periods p ON p.id = t.period_id
			WHERE (t.kind = 'closing' AND (p.id IS NULL OR p.status <> 'closed' OR t.date <> p.date_to OR t.operation_type <> 'period_closing'))
			   OR (t.kind <> 'closing' AND t.period_id IS NOT NULL)
			UNION SELECT MIN(t.id), 0 FROM transactions t WHERE t.kind = 'closing' GROUP BY t.period_id HAVING COUNT(*) > 1`},
	issueQuery{app.IssueClosingNotZero, "income/expense balance is not zero at the date_to of a closed period",
		`SELECT 0, a.id FROM periods p JOIN postings x ON x.date <= p.date_to JOIN accounts a ON a.id = x.account_id
			WHERE p.status = 'closed' AND a.type IN ('income', 'expense')
			GROUP BY p.id, a.id HAVING SUM(x.qty) <> 0 OR SUM(x.value) <> 0`},
	issueQuery{app.IssueSnapshotMismatch, "balance snapshot differs from postings up to date_to",
		`SELECT 0, a.id FROM periods p JOIN accounts a ON a.is_group = 0
			LEFT JOIN balance_snapshots s ON s.period_id = p.id AND s.account_id = a.id
			WHERE p.status = 'closed' AND (COALESCE(s.qty, 0) <>
					(SELECT COALESCE(SUM(qty), 0) FROM postings WHERE account_id = a.id AND date <= p.date_to)
				OR COALESCE(s.value, 0) <> (SELECT COALESCE(SUM(value), 0) FROM postings WHERE account_id = a.id AND date <= p.date_to))
			UNION SELECT 0, s.account_id FROM balance_snapshots s JOIN periods p ON p.id = s.period_id WHERE p.status <> 'closed'`},
}
