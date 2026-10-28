package sqlite

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

type maintenance struct{ q dbtx }

func (m maintenance) SchemaVersion(ctx context.Context) (int, error) { return SchemaVersion(ctx, m.q) }

// balanceDiffs возвращает счета, у которых accounts.balance_* расходится с суммой проводок.
func (m maintenance) balanceDiffs(ctx context.Context, ids []shared.AccountID) ([]app.BalanceFix, error) {
	q := `SELECT a.id, a.balance_qty, a.balance_value, COALESCE(SUM(p.qty), 0), COALESCE(SUM(p.value), 0)
		FROM accounts a LEFT JOIN postings p ON p.account_id = a.id`
	var args []any
	if len(ids) > 0 {
		q += " WHERE a.id IN (" + strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",") + ")"
		for _, id := range ids {
			args = append(args, int64(id))
		}
	}
	q += ` GROUP BY a.id HAVING a.balance_qty <> COALESCE(SUM(p.qty), 0) OR a.balance_value <> COALESCE(SUM(p.value), 0) ORDER BY a.id`
	rows, err := m.q.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var res []app.BalanceFix
	for rows.Next() {
		var id, oq, ov, nq, nv int64
		if err = rows.Scan(&id, &oq, &ov, &nq, &nv); err != nil {
			return nil, err
		}
		res = append(res, app.BalanceFix{AccountID: shared.AccountID(id), OldQty: shared.Quantity(oq), NewQty: shared.Quantity(nq),
			OldValue: shared.Amount(ov), NewValue: shared.Amount(nv)})
	}
	return res, rows.Err()
}

func (m maintenance) RecalculateBalances(ctx context.Context, ids []shared.AccountID) ([]app.BalanceFix, error) {
	fixes, err := m.balanceDiffs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, f := range fixes {
		if _, err = m.q.ExecContext(ctx, "UPDATE accounts SET balance_qty = ?, balance_value = ? WHERE id = ?",
			int64(f.NewQty), int64(f.NewValue), int64(f.AccountID)); err != nil {
			return nil, mapErr(err)
		}
	}
	return fixes, nil
}

// issueQuery — проверка: запрос возвращает (txn_id, account_id) проблемных строк.
type issueQuery struct {
	code app.IntegrityCode
	msg  string
	sql  string
}

var issueQueries = []issueQuery{
	{app.IssueTxnUnbalanced, "SUM(value) of the transaction is not zero",
		"SELECT txn_id, 0 FROM postings GROUP BY txn_id HAVING SUM(value) <> 0"},
	{app.IssueTxnFewPostings, "transaction has fewer than two postings",
		"SELECT t.id, 0 FROM transactions t LEFT JOIN postings p ON p.txn_id = t.id WHERE t.is_draft = 0 GROUP BY t.id HAVING COUNT(p.id) < 2"},
	{app.IssueBaseQtyValue, "posting in the base currency has qty <> value",
		`SELECT txn_id, account_id FROM postings WHERE qty <> value AND commodity_id =
			(SELECT base_commodity_id FROM settings)`},
	{app.IssuePostingOnGroup, "posting on a group account",
		"SELECT p.txn_id, p.account_id FROM postings p JOIN accounts a ON a.id = p.account_id WHERE a.is_group = 1"},
	{app.IssuePurposeRef, "purpose_id points to a missing object",
		`SELECT 0, a.id FROM accounts a JOIN account_purpose_kinds k ON k.purpose_kind = a.purpose_kind
			WHERE k.ref_table = 'warehouses' AND NOT EXISTS (SELECT 1 FROM warehouses w WHERE w.id = a.purpose_id)
			UNION ALL
			SELECT 0, a.id FROM accounts a JOIN account_purpose_kinds k ON k.purpose_kind = a.purpose_kind
			WHERE k.ref_table = 'counterparties' AND NOT EXISTS (SELECT 1 FROM counterparties c WHERE c.id = a.purpose_id)`},
}

func (m maintenance) Integrity(ctx context.Context) ([]app.IntegrityIssue, error) {
	var res []app.IntegrityIssue
	for _, iq := range slices.Concat(issueQueries, periodIssueQueries) {
		found, err := m.runIssueQuery(ctx, iq)
		if err != nil {
			return nil, err
		}
		res = append(res, found...)
	}
	diffs, err := m.balanceDiffs(ctx, nil)
	if err != nil {
		return nil, err
	}
	for _, d := range diffs {
		res = append(res, app.IntegrityIssue{Code: app.IssueBalanceMismatch, AccountID: d.AccountID,
			Message: fmt.Sprintf("stored balance (%d, %d) differs from postings (%d, %d)", d.OldQty, d.OldValue, d.NewQty, d.NewValue)})
	}
	return res, nil
}

// runIssueQuery выполняет одну SQL-проверку целостности.
func (m maintenance) runIssueQuery(ctx context.Context, iq issueQuery) ([]app.IntegrityIssue, error) {
	rows, err := m.q.QueryContext(ctx, iq.sql)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var res []app.IntegrityIssue
	for rows.Next() {
		var txn, acc int64
		if err = rows.Scan(&txn, &acc); err != nil {
			return nil, err
		}
		res = append(res, app.IntegrityIssue{Code: iq.code, Message: iq.msg, TxnID: shared.TransactionID(txn),
			AccountID: shared.AccountID(acc)})
	}
	return res, rows.Err()
}
